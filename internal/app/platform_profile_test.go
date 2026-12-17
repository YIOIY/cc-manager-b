package app

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"
)

type profileResponse struct {
	Data struct {
		Verified bool            `json:"verified"`
		Hint     string          `json:"hint"`
		Changed  []string        `json:"changed"`
		Platform json.RawMessage `json:"platform"`
	} `json:"data"`
}

// profileBase is the snapshot the fixtures hold for every account: what a
// client sends back as "base" to prove it edited the current record.
func profileBase(overrides map[string]string) map[string]string {
	base := map[string]string{"plan": "claude/cc-max-20x", "register_time": "2026-11-03", "plan_start_time": "2026-11-11", "plan_end_time": "2026-12-10", "register_location": "US", "balance": "100", "payment_method": "google_pay", "register_device": "Mac", "recharge_time": "", "warranty_period": "", "remark": ""}
	for k, v := range overrides {
		base[k] = v
	}
	return base
}

func profileRequest(t *testing.T, changes, base map[string]string) string {
	t.Helper()
	body, err := json.Marshal(map[string]any{"changes": changes, "base": base})
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func postProfile(t *testing.T, c *testClient, accountID, body string) (*http.Response, profileResponse) {
	t.Helper()
	res := c.do(http.MethodPost, "/api/v1/accounts/"+accountID+"/platform-profile", body)
	var out profileResponse
	if res.StatusCode == http.StatusOK {
		_ = jsonDecode(res, &out)
	}
	return res, out
}

func TestPlatformProfileChangesPlanAndModelTogether(t *testing.T) {
	a, stub, admin := routesFixture(t)
	id := queryString(t, a, `SELECT id FROM accounts WHERE account='one@example.test'`)
	res, out := postProfile(t, admin, id, profileRequest(t, map[string]string{"plan": "claude/cc-Team Premium"}, map[string]string{"plan": "claude/cc-max-20x"}))
	if res.StatusCode != http.StatusOK || !out.Data.Verified || len(out.Data.Changed) != 1 || out.Data.Changed[0] != "plan" {
		t.Fatalf("status=%d result=%+v", res.StatusCode, out.Data)
	}
	if len(stub.updates) != 1 {
		t.Fatalf("upstream updates=%d", len(stub.updates))
	}
	got := stub.updates[0]
	if got["cpa_plan"] != "claude/cc-Team Premium" || got["model"] != "claude/cc-Team Premium" {
		t.Fatalf("cpa_plan=%v model=%v", got["cpa_plan"], got["model"])
	}
	for _, query := range []string{
		`SELECT plan FROM accounts WHERE id=?`,
		`SELECT plan FROM platform_remote_accounts WHERE account_id=?`,
		`SELECT model FROM platform_remote_accounts WHERE account_id=?`,
	} {
		if got := queryString(t, a, query, id); got != "claude/cc-Team Premium" {
			t.Fatalf("%s = %q", query, got)
		}
	}
	if got["cpa_auth_json"] != "" || stub.decrypt(got["enc_adc_config"].(string)) != "" {
		t.Fatal("plan change must retain the upstream password and credentials")
	}
	if n := queryInt(t, a, `SELECT COUNT(*) FROM audit_events WHERE action='account.platform_profile_update' AND resource_id=? AND detail='plan'`, id); n != 1 {
		t.Fatalf("audit rows=%d", n)
	}
}

func TestPlatformProfileAgyOnlyAllowsAgyFields(t *testing.T) {
	a, stub, admin := routesFixture(t)
	remote := remoteAccount(897275, "agy@example.test", "using", "2026-11-11 19:36", nil, map[string]any{"plan": "agy/pro"})
	remote["provider"], remote["model"] = "agy", "agy/pro"
	stub.setAccounts(remote)
	if err := a.syncWebAccounts(context.Background(), "conn"); err != nil {
		t.Fatal(err)
	}
	id := queryString(t, a, `SELECT id FROM accounts WHERE account='agy@example.test' AND vendor='agy'`)
	if _, err := a.DB.Exec(`UPDATE accounts SET metadata_json='{"payment_method":"legacy"}' WHERE id=?`, id); err != nil {
		t.Fatal(err)
	}
	unsupported := map[string]string{"balance": "90", "payment_method": "other", "register_device": "Windows", "recharge_time": "2026-11-12", "warranty_period": "1"}
	res, _ := postProfile(t, admin, id, profileRequest(t, unsupported, profileBase(nil)))
	env := assertEnvelope(t, res, http.StatusUnprocessableEntity, "VALIDATION_FAILED")
	for _, field := range env.Error.Fields {
		delete(unsupported, field.Field)
	}
	if len(unsupported) != 0 || len(stub.updates) != 0 {
		t.Fatalf("missing field errors=%v, upstream updates=%d", unsupported, len(stub.updates))
	}

	res, out := postProfile(t, admin, id, profileRequest(t, map[string]string{"plan": "agy/ultra-20x", "remark": "updated"}, map[string]string{"plan": "agy/pro", "remark": "", "balance": "stale"}))
	if res.StatusCode != http.StatusOK || !out.Data.Verified || len(stub.updates) != 1 {
		t.Fatalf("status=%d result=%+v updates=%d", res.StatusCode, out.Data, len(stub.updates))
	}
	got := stub.updates[0]
	want := map[string]any{
		"provider": "agy", "model": "agy/ultra-20x", "adc_config": "", "api_key": "", "region": "",
		"aws_region": "", "aws_project_id": "", "aws_auth_type": "arn", "account_id": "agy@example.test",
		"proxy_type": "", "proxy_region": "", "account_type": float64(2), "remark": "updated",
		"cpa_plan": "agy/ultra-20x", "cpa_plan_start_time": "2026-11-11", "cpa_plan_end_time": "2026-12-10",
		"cpa_register_location": "US", "cpa_register_time": "2026-11-03", "cpa_auth_json": "",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("platform update=%+v want %+v", got, want)
	}
	if got := queryString(t, a, `SELECT metadata_json FROM accounts WHERE id=?`, id); got != `{"payment_method":"legacy","remark":"updated"}` {
		t.Fatalf("local metadata=%s", got)
	}
}

func TestPlatformProfileAdminCanEditOtherOwners(t *testing.T) {
	a, stub, admin := routesFixture(t)
	res := admin.do(http.MethodPost, "/api/v1/roles", `{"name":"Platform editors","permissions":["accounts.view","accounts.platform_edit"]}`)
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("create role: %d", res.StatusCode)
	}
	var role struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = jsonDecode(res, &role)
	for _, username := range []string{"plan-owner", "plan-other"} {
		body, _ := json.Marshal(map[string]any{"username": username, "password": "platform-test-password", "role_ids": []string{role.Data.ID}})
		if res := admin.do(http.MethodPost, "/api/v1/users", string(body)); res.StatusCode != http.StatusCreated {
			t.Fatalf("create user %s: %d", username, res.StatusCode)
		}
	}
	id := queryString(t, a, `SELECT id FROM accounts WHERE account='one@example.test'`)
	ownerID := queryString(t, a, `SELECT id FROM users WHERE username='plan-owner'`)
	if _, err := a.DB.Exec(`UPDATE accounts SET created_by_user_id=? WHERE id=?`, ownerID, id); err != nil {
		t.Fatal(err)
	}
	body := profileRequest(t, map[string]string{"plan": "claude/cc-Team Premium"}, map[string]string{"plan": "claude/cc-max-20x"})
	other := newTestClient(t, a)
	other.loginAs("plan-other", "platform-test-password")
	assertEnvelope(t, other.do(http.MethodPost, "/api/v1/accounts/"+id+"/platform-profile", body), http.StatusNotFound, "NOT_FOUND")
	if len(stub.updates) != 0 {
		t.Fatal("cross-owner non-admin update reached the supplier")
	}
	res, out := postProfile(t, admin, id, body)
	if res.StatusCode != http.StatusOK || !out.Data.Verified {
		t.Fatalf("administrator cross-owner edit: status=%d verified=%v", res.StatusCode, out.Data.Verified)
	}
	if got := queryString(t, a, `SELECT plan FROM accounts WHERE id=?`, id); got != "claude/cc-Team Premium" {
		t.Fatalf("saved plan=%q", got)
	}
	if got := queryString(t, a, `SELECT created_by_user_id FROM accounts WHERE id=?`, id); got != ownerID {
		t.Fatal("editing a plan changed account ownership")
	}
	assertEnvelope(t, admin.do(http.MethodPatch, "/api/v1/accounts/"+id, `{"plan":"claude/cc-max-5x","expected_version":2}`), http.StatusForbidden, "PERMISSION_DENIED")
	owner := newTestClient(t, a)
	owner.loginAs("plan-owner", "platform-test-password")
	res, out = postProfile(t, owner, id, profileRequest(t, map[string]string{"plan": "claude/cc-max-5x"}, map[string]string{"plan": "claude/cc-Team Premium"}))
	if res.StatusCode != http.StatusOK || !out.Data.Verified {
		t.Fatalf("owner edit: status=%d verified=%v", res.StatusCode, out.Data.Verified)
	}
}

func TestPlatformProfilePlanMismatchIsNotVerified(t *testing.T) {
	for _, field := range []string{"plan", "model"} {
		t.Run(field, func(t *testing.T) {
			a, stub, admin := routesFixture(t)
			id := queryString(t, a, `SELECT id FROM accounts WHERE account='one@example.test'`)
			stub.updateResponse = func(w http.ResponseWriter) {
				stub.mu.Lock()
				for _, acc := range stub.accounts {
					if acc["project_id"] != "one@example.test" {
						continue
					}
					if field == "model" {
						acc["model"] = "claude/cc-max-20x"
					} else {
						var cfg map[string]any
						_ = json.Unmarshal([]byte(acc["auth_config"].(string)), &cfg)
						cfg["plan"] = "claude/cc-max-20x"
						encoded, _ := json.Marshal(cfg)
						acc["auth_config"] = string(encoded)
					}
				}
				stub.mu.Unlock()
				w.Write([]byte(`{"msg":"修改成功"}`))
			}
			res, out := postProfile(t, admin, id, profileRequest(t, map[string]string{"plan": "claude/cc-Team Premium"}, map[string]string{"plan": "claude/cc-max-20x"}))
			if res.StatusCode != http.StatusOK || out.Data.Verified || out.Data.Hint == "" {
				t.Fatalf("status=%d result=%+v", res.StatusCode, out.Data)
			}
			local := queryString(t, a, `SELECT plan FROM accounts WHERE id=?`, id)
			remote := queryString(t, a, `SELECT plan FROM platform_remote_accounts WHERE account_id=?`, id)
			if local != remote {
				t.Fatalf("local plan=%q remote plan=%q", local, remote)
			}
		})
	}
}

func TestPlatformProfileUpdatesPlatformAndLocal(t *testing.T) {
	a, stub, admin := routesFixture(t)
	id := queryString(t, a, `SELECT id FROM accounts WHERE account='one@example.test'`)
	res, out := postProfile(t, admin, id, profileRequest(t, map[string]string{"remark": "1 cc-manager", "plan_end_time": "2026-12-31"}, profileBase(nil)))
	if res.StatusCode != 200 || !out.Data.Verified || out.Data.Hint != "" {
		t.Fatalf("status=%d verified=%v hint=%q", res.StatusCode, out.Data.Verified, out.Data.Hint)
	}
	sort.Strings(out.Data.Changed)
	if len(out.Data.Changed) != 2 || out.Data.Changed[0] != "plan_end_time" || out.Data.Changed[1] != "remark" {
		t.Fatalf("changed=%v", out.Data.Changed)
	}
	if len(stub.updates) != 1 {
		t.Fatalf("stub updates=%d", len(stub.updates))
	}
	got := stub.updates[0]
	for k, v := range map[string]any{"account_id": "one@example.test", "provider": "claude", "model": "claude/cc-max-20x", "remark": "1 cc-manager", "cpa_plan": "claude/cc-max-20x", "cpa_register_time": "2026-11-03", "cpa_plan_start_time": "2026-11-11", "cpa_plan_end_time": "2026-12-31", "cpa_register_location": "US", "cpa_balance": "100", "cpa_payment_method": "google_pay", "cpa_register_device": "Mac", "cpa_recharge_time": "", "cpa_warranty_period": "", "account_type": float64(2)} {
		if got[k] != v {
			t.Errorf("payload %s=%#v want %#v", k, got[k], v)
		}
	}
	if enc, _ := got["enc_adc_config"].(string); stub.decrypt(enc) != "" {
		t.Errorf("enc_adc_config must encrypt an empty password")
	}
	if v := queryString(t, a, `SELECT plan_end_time FROM platform_remote_accounts WHERE upstream_id='428802'`); v != "2026-12-31" {
		t.Fatalf("snapshot plan_end_time=%q", v)
	}
	if v := queryString(t, a, `SELECT remark FROM platform_remote_accounts WHERE upstream_id='428802'`); v != "1 cc-manager" {
		t.Fatalf("snapshot remark=%q", v)
	}
	if v := queryString(t, a, `SELECT plan_end_time FROM accounts WHERE id=?`, id); v != "2026-12-31" {
		t.Fatalf("local plan_end_time=%q", v)
	}
	var meta map[string]any
	_ = json.Unmarshal([]byte(queryString(t, a, `SELECT metadata_json FROM accounts WHERE id=?`, id)), &meta)
	if meta["remark"] != "1 cc-manager" || meta["balance"] != "100" {
		t.Fatalf("local metadata=%v", meta)
	}
	if n := queryInt(t, a, `SELECT version FROM accounts WHERE id=?`, id); n != 2 {
		t.Fatalf("local version=%d", n)
	}
	block := decodePlatform(t, out.Data.Platform)
	if block == nil || block["remark"] != "1 cc-manager" {
		t.Fatalf("response platform=%v", block)
	}
	web, _ := block["web_channel"].(map[string]any)
	if web == nil || web["configured"] != true || web["suspended"] != false {
		t.Fatalf("web_channel=%v", web)
	}
	// Local and platform agree again, so nothing is flagged as a difference.
	items, counts, err := a.attentionItems(context.Background(), time.Date(2026, 11, 12, 10, 0, 0, 0, time.UTC), ownershipScope{Admin: true})
	if err != nil || counts["profile_diff"] != 0 {
		t.Fatalf("attention items=%v counts=%v err=%v", items, counts, err)
	}
	if n := queryInt(t, a, `SELECT COUNT(*) FROM audit_events WHERE action='account.platform_profile_update' AND resource_id=? AND detail='plan_end_time,remark'`, id); n != 1 {
		t.Fatalf("audit rows=%d", n)
	}
	// The account list carries the new fields too.
	var list platformEnvelope
	_ = jsonDecode(admin.do(http.MethodGet, "/api/v1/accounts?page=1&page_size=20&q=one@example.test", ""), &list)
	if len(list.Data.Items) != 1 {
		t.Fatalf("items=%d", len(list.Data.Items))
	}
	if p := decodePlatform(t, list.Data.Items[0].Platform); p["remark"] != "1 cc-manager" || p["web_channel"] == nil {
		t.Fatalf("list platform=%v", p)
	}
}

func TestPlatformProfileRejectsStaleBase(t *testing.T) {
	a, stub, admin := routesFixture(t)
	id := queryString(t, a, `SELECT id FROM accounts WHERE account='one@example.test'`)
	res, _ := postProfile(t, admin, id, profileRequest(t, map[string]string{"remark": "x"}, profileBase(map[string]string{"remark": "old"})))
	assertEnvelope(t, res, http.StatusConflict, "VERSION_CONFLICT")
	// A base that omits the field being changed proves nothing either.
	res, _ = postProfile(t, admin, id, profileRequest(t, map[string]string{"remark": "x"}, map[string]string{}))
	assertEnvelope(t, res, http.StatusConflict, "VERSION_CONFLICT")
	if len(stub.updates) != 0 {
		t.Fatalf("stub received %d updates", len(stub.updates))
	}
}

func TestPlatformProfileValidation(t *testing.T) {
	a, stub, admin := routesFixture(t)
	id := queryString(t, a, `SELECT id FROM accounts WHERE account='one@example.test'`)
	res, _ := postProfile(t, admin, id, profileRequest(t, map[string]string{"foo": "x", "plan": "", "balance": "150", "plan_end_time": "2026-13-01"}, profileBase(nil)))
	env := assertEnvelope(t, res, http.StatusUnprocessableEntity, "VALIDATION_FAILED")
	fields := map[string]bool{}
	for _, f := range env.Error.Fields {
		fields[f.Field] = true
	}
	for _, want := range []string{"foo", "plan", "balance", "plan_end_time"} {
		if !fields[want] {
			t.Errorf("missing field error for %s: %+v", want, env.Error.Fields)
		}
	}
	res, _ = postProfile(t, admin, id, profileRequest(t, map[string]string{}, profileBase(nil)))
	assertEnvelope(t, res, http.StatusUnprocessableEntity, "VALIDATION_FAILED")
	res, _ = postProfile(t, admin, id, profileRequest(t, map[string]string{"remark": ""}, profileBase(nil)))
	assertEnvelope(t, res, http.StatusUnprocessableEntity, "VALIDATION_FAILED")
	if len(stub.updates) != 0 {
		t.Fatalf("stub received %d updates", len(stub.updates))
	}
}

func TestPlatformProfileUnverifiedWhenRefreshFails(t *testing.T) {
	a, stub, admin := routesFixture(t)
	id := queryString(t, a, `SELECT id FROM accounts WHERE account='one@example.test'`)
	stub.mu.Lock()
	stub.listStatus = 500
	stub.mu.Unlock()
	res, out := postProfile(t, admin, id, profileRequest(t, map[string]string{"plan_end_time": "2026-12-31"}, profileBase(nil)))
	if res.StatusCode != 200 || out.Data.Verified || out.Data.Hint == "" {
		t.Fatalf("status=%d verified=%v hint=%q", res.StatusCode, out.Data.Verified, out.Data.Hint)
	}
	if len(stub.updates) != 1 {
		t.Fatalf("stub updates=%d", len(stub.updates))
	}
	if v := queryString(t, a, `SELECT plan_end_time FROM platform_remote_accounts WHERE upstream_id='428802'`); v != "2026-12-31" {
		t.Fatalf("snapshot plan_end_time=%q", v)
	}
	if v := queryString(t, a, `SELECT plan_end_time FROM accounts WHERE id=?`, id); v != "2026-12-31" {
		t.Fatalf("local plan_end_time=%q", v)
	}
	if n := queryInt(t, a, `SELECT COUNT(*) FROM audit_events WHERE action='account.platform_profile_update' AND resource_id=?`, id); n != 1 {
		t.Fatalf("audit rows=%d", n)
	}
}

func TestPlatformProfileKeepsEmptyUntouchedFields(t *testing.T) {
	a, stub, admin := routesFixture(t)
	id := queryString(t, a, `SELECT id FROM accounts WHERE account='one@example.test'`)
	res, out := postProfile(t, admin, id, profileRequest(t, map[string]string{"remark": "only remark"}, map[string]string{"remark": ""}))
	if res.StatusCode != 200 || !out.Data.Verified || len(out.Data.Changed) != 1 {
		t.Fatalf("status=%d verified=%v changed=%v", res.StatusCode, out.Data.Verified, out.Data.Changed)
	}
	got := stub.updates[0]
	if got["cpa_recharge_time"] != "" || got["cpa_warranty_period"] != "" || got["cpa_auth_json"] != "" || got["remark"] != "only remark" {
		t.Fatalf("payload=%v", got)
	}
	if _, ok := got["cpa_tags"]; ok {
		t.Fatal("payload carries cpa_tags")
	}
}

func TestPlatformProfileBlockedStates(t *testing.T) {
	a, stub, admin := routesFixture(t)
	id := queryString(t, a, `SELECT id FROM accounts WHERE account='one@example.test'`)
	body := profileRequest(t, map[string]string{"remark": "x"}, profileBase(nil))

	// A user without accounts.platform_edit is refused before anything else.
	if res := admin.do(http.MethodPost, "/api/v1/users", `{"username":"ops","password":"operator-password","role_ids":["`+roleOperatorID+`"]}`); res.StatusCode != http.StatusCreated {
		t.Fatalf("create operator=%d", res.StatusCode)
	}
	operator := newTestClient(t, a)
	operator.loginAs("ops", "operator-password")
	assertEnvelope(t, operator.do(http.MethodPost, "/api/v1/accounts/"+id+"/platform-profile", body), http.StatusForbidden, "PERMISSION_DENIED")

	// An account the platform no longer lists cannot be edited.
	if _, err := a.DB.Exec(`UPDATE platform_remote_accounts SET missing_since='2026-11-12T00:00:00Z' WHERE upstream_id='428802'`); err != nil {
		t.Fatal(err)
	}
	res, _ := postProfile(t, admin, id, body)
	assertEnvelope(t, res, http.StatusConflict, "VERSION_CONFLICT")
	if _, err := a.DB.Exec(`UPDATE platform_remote_accounts SET missing_since='' WHERE upstream_id='428802'`); err != nil {
		t.Fatal(err)
	}

	// An account without a platform record at all.
	insertLocalAccount(t, a, "acc-local", "local@example.test")
	res, _ = postProfile(t, admin, "acc-local", body)
	assertEnvelope(t, res, http.StatusConflict, "VERSION_CONFLICT")

	// Without console credentials the channel is not configured.
	if _, err := a.DB.Exec(`UPDATE platform_connections SET web_username='',web_password_secret='' WHERE id='conn'`); err != nil {
		t.Fatal(err)
	}
	a.dropWebClient("conn")
	res, _ = postProfile(t, admin, id, body)
	assertEnvelope(t, res, http.StatusUnprocessableEntity, "WEB_NOT_CONFIGURED")
	if len(stub.updates) != 0 {
		t.Fatalf("stub received %d updates", len(stub.updates))
	}
}

func TestPermissionCatalogueIncludesPlatformEdit(t *testing.T) {
	found := false
	for _, mod := range permissionCatalogue {
		for _, def := range mod.Permissions {
			if def.Key == PermAccountsPlatformEdit {
				found = mod.Key == "accounts"
			}
		}
	}
	if !found {
		t.Fatal("accounts.platform_edit is not in the 账号管理 module")
	}
	for _, role := range builtinRoles() {
		if role.id == roleAdminID {
			continue // the administrator holds every catalogue entry
		}
		for _, p := range role.permissions {
			if p == string(PermAccountsPlatformEdit) {
				t.Fatalf("built-in role %s grants accounts.platform_edit", role.name)
			}
		}
	}
}

// Two edits opened against the same snapshot: the second must see the
// first one's change and be refused, which only works when the base check
// runs under the connection lock.
func TestPlatformProfileChecksBaseUnderLock(t *testing.T) {
	a, stub, admin := routesFixture(t)
	id := queryString(t, a, `SELECT id FROM accounts WHERE account='one@example.test'`)
	lock := a.webSyncLock("conn")
	lock.Lock()
	type reply struct {
		status int
		body   string
	}
	done := make(chan reply, 1)
	go func() {
		res := admin.do(http.MethodPost, "/api/v1/accounts/"+id+"/platform-profile", profileRequest(t, map[string]string{"balance": "90"}, profileBase(nil)))
		var env errorEnvelope
		_ = jsonDecode(res, &env)
		done <- reply{res.StatusCode, env.Error.Code}
	}()
	time.Sleep(300 * time.Millisecond)
	select {
	case r := <-done:
		t.Fatalf("request finished without waiting for the lock: %+v", r)
	default:
	}
	// Someone else's edit lands while the request waits.
	if _, err := a.DB.Exec(`UPDATE platform_remote_accounts SET remark='edited elsewhere' WHERE upstream_id='428802'`); err != nil {
		t.Fatal(err)
	}
	lock.Unlock()
	r := <-done
	if r.status != http.StatusConflict || r.body != "VERSION_CONFLICT" {
		t.Fatalf("got %d %s, want 409 VERSION_CONFLICT", r.status, r.body)
	}
	if len(stub.updates) != 0 {
		t.Fatalf("stub received %d updates after a stale base", len(stub.updates))
	}
}

// Once the platform accepted the change, the snapshot refresh, local
// write-back and audit must not be lost because the client went away.
func TestPlatformProfileFinishesAfterClientCancel(t *testing.T) {
	a, stub, _ := routesFixture(t)
	id := queryString(t, a, `SELECT id FROM accounts WHERE account='one@example.test'`)
	snapshot, err := a.linkedSnapshot(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	client, _, err := a.webClientFor(context.Background(), "conn")
	if err != nil {
		t.Fatal(err)
	}
	update := buildProfileUpdate(snapshot, map[string]string{"plan_end_time": "2026-12-31"})
	if err = client.UpdateAccountProfile(context.Background(), 428802, update); err != nil {
		t.Fatal(err)
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	verified, hint, err := a.completeProfileUpdate(cancelled, client, snapshot, update, id, "admin", []string{"plan_end_time"}, false)
	if err != nil || !verified || hint != "" {
		t.Fatalf("verified=%v hint=%q err=%v", verified, hint, err)
	}
	if v := queryString(t, a, `SELECT plan_end_time FROM accounts WHERE id=?`, id); v != "2026-12-31" {
		t.Fatalf("local plan_end_time=%q", v)
	}
	if v := queryString(t, a, `SELECT plan_end_time FROM platform_remote_accounts WHERE upstream_id='428802'`); v != "2026-12-31" {
		t.Fatalf("snapshot plan_end_time=%q", v)
	}
	if n := queryInt(t, a, `SELECT COUNT(*) FROM audit_events WHERE action='account.platform_profile_update' AND resource_id=? AND actor='admin'`, id); n != 1 {
		t.Fatalf("audit rows=%d", n)
	}
	if len(stub.updates) != 1 {
		t.Fatalf("updates=%d", len(stub.updates))
	}
}

func TestPlatformProfileAllowsOfflineAuthJSONUpdate(t *testing.T) {
	a, stub, admin := routesFixture(t)
	id := queryString(t, a, `SELECT id FROM accounts WHERE account='one@example.test'`)

	// Switch to Copilot so the 4-field auth_json fixture is compact and explicit.
	if _, err := a.DB.Exec(`UPDATE accounts SET vendor='copilot', plan='copilot/pro' WHERE id=?`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := a.DB.Exec(`UPDATE platform_remote_accounts SET provider='copilot', model='copilot/pro', plan='copilot/pro' WHERE upstream_id='428802'`); err != nil {
		t.Fatal(err)
	}
	copilotBase := map[string]string{
		"plan":              "copilot/pro",
		"register_time":     "2026-11-03",
		"plan_start_time":   "2026-11-11",
		"plan_end_time":     "2026-12-10",
		"register_location": "US",
		"remark":            "",
	}
	newAuth := map[string]any{
		"type":           "github_oauth",
		"oauth_token":    "gho_offline_updated_token",
		"expected_login": "octocat",
		"expected_plan":  "pro",
		"proxy_url":      "http://should-strip:8080",
	}
	payload, _ := json.Marshal(map[string]any{
		"changes":   map[string]string{"remark": "re-activated"},
		"base":      copilotBase,
		"auth_json": newAuth,
	})

	// Non-offline account (status=using) must reject auth_json updates.
	res := admin.do(http.MethodPost, "/api/v1/accounts/"+id+"/platform-profile", string(payload))
	if res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("non-offline auth_json status=%d want 422", res.StatusCode)
	}
	if len(stub.updates) != 0 {
		t.Fatalf("non-offline request should not hit platform, got %d updates", len(stub.updates))
	}

	// Mark remote account offline and retry: should push cpa_auth_json and seal locally.
	if _, err := a.DB.Exec(`UPDATE platform_remote_accounts SET ext_status='offline', a1_status='offline' WHERE upstream_id='428802'`); err != nil {
		t.Fatal(err)
	}
	res = admin.do(http.MethodPost, "/api/v1/accounts/"+id+"/platform-profile", string(payload))
	if res.StatusCode != http.StatusOK {
		t.Fatalf("offline auth_json status=%d", res.StatusCode)
	}
	var env struct {
		Data struct {
			Changed []string `json:"changed"`
		}
	}
	_ = jsonDecode(res, &env)
	if !slices.Contains(env.Data.Changed, "auth_json") || !slices.Contains(env.Data.Changed, "remark") {
		t.Fatalf("changed=%v want auth_json and remark", env.Data.Changed)
	}
	if len(stub.updates) != 1 {
		t.Fatalf("updates=%d want 1", len(stub.updates))
	}
	pushedAuth, _ := stub.updates[0]["cpa_auth_json"].(string)
	if !strings.Contains(pushedAuth, "gho_offline_updated_token") || strings.Contains(pushedAuth, "proxy_url") {
		t.Fatalf("pushed cpa_auth_json=%q", pushedAuth)
	}
	saved, err := a.loadCredential(id)
	if err != nil || saved["oauth_token"] != "gho_offline_updated_token" {
		t.Fatalf("local credential=%v err=%v", saved, err)
	}

	// Auth-only update (empty changes map) on offline account also succeeds.
	// Re-mark offline because the test stub's ListAccounts fixture resets ext_status to using.
	if _, err := a.DB.Exec(`UPDATE platform_remote_accounts SET ext_status='offline', a1_status='offline' WHERE upstream_id='428802'`); err != nil {
		t.Fatal(err)
	}
	authOnly, _ := json.Marshal(map[string]any{
		"changes": map[string]string{},
		"base": map[string]string{
			"plan":              "copilot/pro",
			"register_time":     "2026-11-03",
			"plan_start_time":   "2026-11-11",
			"plan_end_time":     "2026-12-10",
			"register_location": "US",
			"remark":            "re-activated",
		},
		"auth_json": map[string]any{
			"type":           "github_oauth",
			"oauth_token":    "gho_offline_second_token",
			"expected_login": "octocat",
			"expected_plan":  "pro",
		},
	})
	res = admin.do(http.MethodPost, "/api/v1/accounts/"+id+"/platform-profile", string(authOnly))
	if res.StatusCode != http.StatusOK {
		t.Fatalf("offline auth-only status=%d", res.StatusCode)
	}
	saved, err = a.loadCredential(id)
	if err != nil || saved["oauth_token"] != "gho_offline_second_token" {
		t.Fatalf("second local credential=%v err=%v", saved, err)
	}
}
