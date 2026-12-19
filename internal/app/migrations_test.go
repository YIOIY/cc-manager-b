package app

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestLegacyBillMigrationPreservesDataAndIsIdempotent(t *testing.T) {
	db, err := sql.Open("sqlite", t.TempDir()+"/legacy.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec(`CREATE TABLE platform_metric_snapshots(account_id TEXT,connection_id TEXT);
CREATE TABLE platform_bill_daily(id TEXT,account_id TEXT,connection_id TEXT,upstream_id TEXT,bill_date TEXT,request_count INTEGER,prompt_tokens INTEGER,completion_tokens INTEGER,cache_read_input_tokens INTEGER,cache_write_input_tokens INTEGER,cost_fen INTEGER,source_range_json TEXT,fetched_at TEXT,revision INTEGER,finalized INTEGER,sync_generation INTEGER,UNIQUE(account_id,connection_id,bill_date));
CREATE TABLE sync_runs(id TEXT PRIMARY KEY,connection_id TEXT,kind TEXT,state TEXT,started_at TEXT,finished_at TEXT,last_success_at TEXT,error_message TEXT,processed INTEGER DEFAULT 0,failed INTEGER DEFAULT 0);
INSERT INTO platform_bill_daily VALUES('row','account','conn','42','2026-11-04',0,0,0,0,0,1234,'{}','2026-11-05T00:00:00Z',17,0,1793836800000000000);`)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err = runMigrations(db, 1); err != nil {
			t.Fatal(err)
		}
	}
	var amount, oldGeneration int64
	var revision, verified, generation int
	err = db.QueryRow(`SELECT cost_fen,revision,response_verified,write_generation,sync_generation FROM platform_bill_daily`).Scan(&amount, &revision, &verified, &generation, &oldGeneration)
	if err != nil {
		t.Fatal(err)
	}
	if amount != 1234 || revision != 17 || verified != 0 || generation != 0 || oldGeneration != 1793836800000000000 {
		t.Fatalf("migration changed historical values: %d %d %d %d %d", amount, revision, verified, generation, oldGeneration)
	}
	var count int
	if err = db.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version=1`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("versions=%d err=%v", count, err)
	}
}

func TestBillMigrationFailureRollsBackSchema(t *testing.T) {
	db, err := sql.Open("sqlite", t.TempDir()+"/invalid.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(`CREATE TABLE platform_metric_snapshots(account_id TEXT,connection_id TEXT);CREATE TABLE platform_bill_daily(account_id TEXT);CREATE TABLE sync_runs(id TEXT);`); err != nil {
		t.Fatal(err)
	}
	if err = runMigrations(db, 1); err == nil {
		t.Fatal("accepted invalid legacy schema")
	}
	var count int
	if err = db.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("failed migration was committed: %d %v", count, err)
	}
}

// A database whose users table came from migration 4 has role NOT NULL with
// no default, which made every user INSERT fail after RBAC moved roles out.
func TestLegacyUsersRoleColumnIsDroppedSoUsersCanBeCreated(t *testing.T) {
	t.Setenv("CC_MANAGER_ADMIN_PASSWORD", "correct-horse-battery")
	path := t.TempDir() + "/legacy-users.db"
	db, err := openDatabase(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`CREATE TABLE users(id TEXT PRIMARY KEY,username TEXT UNIQUE NOT NULL,password_hash TEXT NOT NULL,role TEXT NOT NULL,enabled INTEGER NOT NULL DEFAULT 1,version INTEGER NOT NULL DEFAULT 1,created_at TEXT NOT NULL,updated_at TEXT NOT NULL,last_login_at TEXT)`,
		`INSERT INTO users(id,username,password_hash,role,enabled,version,created_at,updated_at) VALUES('u-admin','admin','$argon2id$v=19$m=65536,t=3,p=4$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA','admin',1,1,'2026-11-08T00:00:00Z','2026-11-08T00:00:00Z')`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	a, err := newApp(path, false)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	var hasRole int
	_ = a.DB.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('users') WHERE name='role'`).Scan(&hasRole)
	if hasRole != 0 {
		t.Fatal("legacy role column still present")
	}
	var bound int
	_ = a.DB.QueryRow(`SELECT COUNT(*) FROM user_roles WHERE user_id='u-admin' AND role_id=?`, roleAdminID).Scan(&bound)
	if bound != 1 {
		t.Fatal("legacy admin lost its role binding")
	}
	// The stored hash above is a placeholder; reset so we can log in.
	if err := a.ResetPassword("admin", "correct-horse-battery"); err != nil {
		t.Fatal(err)
	}
	c := newTestClient(t, a)
	c.login("correct-horse-battery")
	if res := c.do(http.MethodPost, "/api/v1/users", `{"username":"anzhente","password":"anzhente-password-1","role_ids":["`+roleOperatorID+`"]}`); res.StatusCode != http.StatusCreated {
		var body struct {
			Error struct{ Code, Message string }
		}
		_ = jsonDecode(res, &body)
		t.Fatalf("create user status=%d %+v", res.StatusCode, body.Error)
	}
}

// A database that ran the first cut of v19 holds dispatch values the settings
// endpoint refuses (probe cache 120 s, preheat 0/0 and 300–900 s). v21 moves
// only those fields to the documented defaults and leaves in-range values an
// operator saved untouched.
func TestOAuthDispatchDefaultsMigrationRepairsOutOfRangeRow(t *testing.T) {
	for name, tc := range map[string]struct {
		row  string
		want [8]int
	}{
		"first-cut defaults": {"1,3,2,3,120,0,0,300,900,'[]',1", [8]int{3, 2, 3, 30, 1, 3, 5, 15}},
		"operator values":    {"1,5,1,10,10,2,2,6,9,'[]',4", [8]int{5, 1, 10, 10, 2, 2, 6, 9}},
	} {
		t.Run(name, func(t *testing.T) {
			db, err := sql.Open("sqlite", t.TempDir()+"/dispatch.db")
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			if _, err = db.Exec(baseSchema); err != nil {
				t.Fatal(err)
			}
			if err = runMigrations(db, 20); err != nil {
				t.Fatal(err)
			}
			if _, err = db.Exec(`DELETE FROM oauth_dispatch_settings; INSERT INTO oauth_dispatch_settings VALUES(` + tc.row + `)`); err != nil {
				t.Fatal(err)
			}
			if err = runMigrations(db, 21); err != nil {
				t.Fatal(err)
			}
			var got [8]int
			if err = db.QueryRow(`SELECT global_concurrency,exit_concurrency,exchange_interval_seconds,probe_cache_seconds,manual_preheat_seconds_min,manual_preheat_seconds_max,batch_preheat_seconds_min,batch_preheat_seconds_max FROM oauth_dispatch_settings WHERE id=1`).Scan(&got[0], &got[1], &got[2], &got[3], &got[4], &got[5], &got[6], &got[7]); err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Fatalf("after v21: %v want %v", got, tc.want)
			}
		})
	}
}

func TestAccountVendorMigrationRebuildsUnderForeignKeys(t *testing.T) {
	path := t.TempDir() + "/vendor-legacy.db"
	db, err := openDatabase(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	// Pre-v25 accounts: global UNIQUE(account), no vendor column. Child
	// account_secrets must survive the rebuild when foreign_keys stay on
	// for the connection DSN.
	_, err = db.Exec(`
CREATE TABLE accounts(
  id TEXT PRIMARY KEY, account TEXT NOT NULL UNIQUE,
  plan TEXT NOT NULL DEFAULT '', register_location TEXT NOT NULL DEFAULT '',
  register_time TEXT NOT NULL DEFAULT '', plan_start_time TEXT NOT NULL DEFAULT '',
  plan_end_time TEXT NOT NULL DEFAULT '', proxy_id TEXT NOT NULL DEFAULT '',
  metadata_json TEXT NOT NULL DEFAULT '{}', credentials_json TEXT NOT NULL DEFAULT '{}',
  version INTEGER NOT NULL DEFAULT 1, archived INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL DEFAULT '', updated_at TEXT NOT NULL DEFAULT '',
  created_by_user_id TEXT NOT NULL DEFAULT ''
);
CREATE TABLE account_secrets(
  account_id TEXT PRIMARY KEY REFERENCES accounts(id),
  password_secret TEXT NOT NULL DEFAULT '', credential_version INTEGER NOT NULL DEFAULT 0
);
INSERT INTO accounts(id,account,credentials_json) VALUES('acc-1','user@example.test','{}');
INSERT INTO account_secrets(account_id,password_secret) VALUES('acc-1','sealed');
CREATE TABLE schema_migrations(version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL);
`)
	if err != nil {
		t.Fatal(err)
	}
	// Pretend every prior step already ran; only exercise the vendor rebuild.
	for v := 1; v <= 24; v++ {
		if _, err = db.Exec(`INSERT INTO schema_migrations(version,applied_at) VALUES(?,'2026-01-01T00:00:00Z')`, v); err != nil {
			t.Fatal(err)
		}
	}
	if err = runMigrations(db, 25); err != nil {
		t.Fatal(err)
	}
	var vendor, secret string
	if err = db.QueryRow(`SELECT vendor FROM accounts WHERE id='acc-1'`).Scan(&vendor); err != nil || vendor != "claude" {
		t.Fatalf("vendor=%q err=%v", vendor, err)
	}
	if err = db.QueryRow(`SELECT password_secret FROM account_secrets WHERE account_id='acc-1'`).Scan(&secret); err != nil || secret != "sealed" {
		t.Fatalf("secret=%q err=%v", secret, err)
	}
	var sqlText string
	if err = db.QueryRow(`SELECT sql FROM sqlite_master WHERE type='table' AND name='accounts'`).Scan(&sqlText); err != nil {
		t.Fatal(err)
	}
	upper := strings.ToUpper(sqlText)
	if !strings.Contains(upper, "UNIQUE(VENDOR, ACCOUNT)") && !strings.Contains(upper, "UNIQUE(VENDOR,ACCOUNT)") {
		t.Fatalf("unique constraint missing: %s", sqlText)
	}
	// Mimic NewWithConfig reopen: baseSchema is a no-op on existing tables, then
	// the post-migrate vendor index must succeed now that the column exists.
	if _, err = db.Exec(baseSchema); err != nil {
		t.Fatalf("baseSchema on upgraded db: %v", err)
	}
	if _, err = db.Exec(`CREATE INDEX IF NOT EXISTS ix_accounts_vendor ON accounts(vendor)`); err != nil {
		t.Fatalf("vendor index after migrate: %v", err)
	}
}

func TestChannelUsagePermissionMigrationGrantsExistingBillViewers(t *testing.T) {
	db, err := sql.Open("sqlite", t.TempDir()+"/cu-perm.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(baseSchema); err != nil {
		t.Fatal(err)
	}
	if err = runMigrations(db, 21); err != nil {
		t.Fatal(err)
	}
	// Simulate a pre-split DB: strip channel_usage.view from operator and seed
	// a custom bills.view role that never had the new page permission.
	if _, err = db.Exec(`UPDATE roles SET permissions_json='["bills.view","jobs.view"]' WHERE id=?`, roleOperatorID); err != nil {
		t.Fatal(err)
	}
	stamp := strftimeNow()
	for _, row := range []struct{ id, perms string }{
		{"role-with-bills", `["bills.view","jobs.view"]`},
		{"role-without", `["jobs.view"]`},
	} {
		if _, err = db.Exec(`INSERT INTO roles(id,name,description,builtin,permissions_json,version,created_at,updated_at) VALUES(?,?,?,0,?,1,?,?)`, row.id, row.id, "", row.perms, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	if err = runMigrations(db, 22); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"role-with-bills", roleOperatorID} {
		var encoded string
		if err = db.QueryRow(`SELECT permissions_json FROM roles WHERE id=?`, id).Scan(&encoded); err != nil {
			t.Fatal(err)
		}
		var perms []string
		_ = json.Unmarshal([]byte(encoded), &perms)
		found := false
		for _, p := range perms {
			if p == string(PermChannelUsageView) {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("%s missing channel_usage.view: %v", id, perms)
		}
	}
	var encoded string
	if err = db.QueryRow(`SELECT permissions_json FROM roles WHERE id=?`, "role-without").Scan(&encoded); err != nil {
		t.Fatal(err)
	}
	var perms []string
	_ = json.Unmarshal([]byte(encoded), &perms)
	for _, p := range perms {
		if p == string(PermChannelUsageView) {
			t.Fatalf("role-without unexpectedly gained channel_usage.view: %v", perms)
		}
	}
}
