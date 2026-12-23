package app

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

func TestUserRemarkCreateUpdateAndList(t *testing.T) {
	_, admin := rbacApp(t)

	var created struct {
		Data struct {
			ID      string `json:"id"`
			Remark  string `json:"remark"`
			Version int    `json:"version"`
		} `json:"data"`
	}
	res := admin.do(http.MethodPost, "/api/v1/users", `{"username":"ops-note","nickname":"小周","remark":"夜班值班","password":"operator-password","role_ids":["`+roleOperatorID+`"]}`)
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("create status=%d", res.StatusCode)
	}
	_ = jsonDecode(res, &created)
	if created.Data.Remark != "夜班值班" {
		t.Fatalf("create remark=%q", created.Data.Remark)
	}

	res = admin.do(http.MethodPatch, "/api/v1/users/"+created.Data.ID, `{"remark":"白班","expected_version":`+strconv.Itoa(created.Data.Version)+`}`)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("patch remark status=%d", res.StatusCode)
	}
	_ = jsonDecode(res, &created)
	if created.Data.Remark != "白班" {
		t.Fatalf("patched remark=%q", created.Data.Remark)
	}

	res = admin.do(http.MethodPatch, "/api/v1/users/"+created.Data.ID, `{"remark":"  ","expected_version":`+strconv.Itoa(created.Data.Version)+`}`)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("clear remark status=%d", res.StatusCode)
	}
	_ = jsonDecode(res, &created)
	if created.Data.Remark != "" {
		t.Fatalf("cleared remark=%q", created.Data.Remark)
	}

	oversized := `{"remark":"` + strings.Repeat("注", remarkMaxRunes+1) + `"}`
	if res := admin.do(http.MethodPatch, "/api/v1/users/"+created.Data.ID, oversized); res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("long remark status=%d", res.StatusCode)
	}

	var list struct {
		Data []struct {
			ID     string `json:"id"`
			Remark string `json:"remark"`
		} `json:"data"`
	}
	_ = jsonDecode(admin.do(http.MethodGet, "/api/v1/users", ""), &list)
	found := false
	for _, row := range list.Data {
		if row.ID == created.Data.ID {
			found = true
			if row.Remark != "" {
				t.Fatalf("list remark=%q", row.Remark)
			}
		}
	}
	if !found {
		t.Fatal("created user missing from list")
	}
}

func TestUserRemarkMigrationAddsColumn(t *testing.T) {
	db, err := sql.Open("sqlite", "file:"+t.TempDir()+"/remark.db?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE users(id TEXT PRIMARY KEY,username TEXT UNIQUE NOT NULL,password_hash TEXT NOT NULL,enabled INTEGER NOT NULL DEFAULT 1,version INTEGER NOT NULL DEFAULT 1,created_at TEXT NOT NULL,updated_at TEXT NOT NULL,last_login_at TEXT)`); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		tx, err := db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		if err := migrateUserRemarkV28(tx); err != nil {
			tx.Rollback()
			t.Fatalf("pass %d: %v", i, err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('users') WHERE name='remark'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("users.remark present=%d err=%v", n, err)
	}
}
