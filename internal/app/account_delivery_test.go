package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func deliveryFixture(t *testing.T, validators ...func(map[string]any)) (*App, *atomic.Int64, *atomic.Int64, *atomic.Int32) {
	t.Helper()
	t.Setenv("CC_MANAGER_ADMIN_PASSWORD", "workflow-test-password")
	t.Setenv("CC_MANAGER_ENCRYPTION_KEY", base64.StdEncoding.EncodeToString(make([]byte, 32)))
	t.Setenv("CC_MANAGER_SUPPLIER_TLS_PINS", "")
	t.Setenv("CC_MANAGER_SUPPLIER_INSECURE_TLS", "1")
	calls, reads, mode := &atomic.Int64{}, &atomic.Int64{}, &atomic.Int32{}
	remote := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/supplier-account/api/openapi/claude/accounts" {
			reads.Add(1)
			http.Error(w, "metrics unavailable", 404)
			return
		}
		calls.Add(1)
		if r.Header.Get("Authorization") != "Bearer fixture-openapi-token" {
			t.Error("incorrect platform credential")
		}
		var body map[string]any
		if json.NewDecoder(r.Body).Decode(&body) != nil || body["password"] != "fixture-password" {
			t.Error("missing decrypted account credentials")
		}
		for _, validate := range validators {
			validate(body)
		}
		switch mode.Load() {
		case 1:
			http.Error(w, `{"detail":"rejected"}`, 422)
		case 2:
			w.Write([]byte(`{"message":"incomplete upstream response"}`))
		default:
			w.Write([]byte(`{"id":12345,"alias":"fixture-alias"}`))
		}
	}))
	t.Cleanup(remote.Close)
	a, e := newApp(t.TempDir()+"/workflow.db", false)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { a.DB.Close() })
	// The production defaults make every first delivery wait 1–3 s (manual)
	// or 5–15 s (batch). Worker tests run deliveries synchronously, so the
	// fixture switches the preheat off; tests about the preheat itself
	// re-enable it explicitly (see worker_preheat_test.go).
	if _, e = a.DB.Exec(`UPDATE oauth_dispatch_settings SET manual_preheat_seconds_min=0,manual_preheat_seconds_max=0,batch_preheat_seconds_min=0,batch_preheat_seconds_max=0 WHERE id=1`); e != nil {
		t.Fatal(e)
	}
	sealed, e := a.keys.Seal([]byte("fixture-openapi-token"), []byte("conn"))
	if e != nil {
		t.Fatal(e)
	}
	_, e = a.DB.Exec(`INSERT INTO platform_connections(id,name,base_url,token_secret,timezone,enabled,version) VALUES('conn','Fixture',?,?,'Asia/Shanghai',1,1)`, remote.URL, sealed)
	if e != nil {
		t.Fatal(e)
	}
	return a, calls, reads, mode
}

func deliveryBody() map[string]any {
	now := time.Now().UTC()
	day := now.Format("2006-01-02")
	end := now.AddDate(0, 0, 30).Format("2006-01-02")
	return map[string]any{
		"account": "workflow@example.test", "password": "fixture-password", "plan": "claude/cc-max-20x",
		"register_location": "US", "register_time": day, "plan_start_time": day, "plan_end_time": end,
		"platform_connection_id": "conn",
		"auth_json": map[string]any{
			"id_token": "", "access_token": "fixture-access", "refresh_token": "fixture-refresh",
			"last_refresh": now.Add(-time.Hour).Format(time.RFC3339), "email": "workflow@example.test",
			"account_uuid": "account-uuid", "organization_uuid": "org-uuid", "organization_name": "Fixture",
			"claude_device_ids": []any{"device-id"}, "type": "claude",
			"expired":   now.Add(30 * 24 * time.Hour).Format(time.RFC3339),
			"proxy_url": "http://127.0.0.1:9090", "verification_status": "verified",
		},
	}
}

// withAdminSession attaches a synthetic admin identity so handlers that
// enforce row ownership still work when called outside the HTTP middleware.
func withAdminSession(r *http.Request) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), sessionUserKey, sessionUserInfo{
		ID: "test-admin", Username: "test-admin", Access: access{Super: true},
	}))
}

func onboardRequest(a *App, body map[string]any, key string, existing ...string) *httptest.ResponseRecorder {
	encoded, _ := json.Marshal(body)
	r := withAdminSession(httptest.NewRequest("POST", "/api/v1/accounts/onboard", bytes.NewReader(encoded)))
	r.Header.Set("Idempotency-Key", key)
	w := httptest.NewRecorder()
	a.onboardAccount(w, r, existing...)
	return w
}
func responseData(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var envelope struct {
		Data map[string]any `json:"data"`
	}
	if e := json.Unmarshal(w.Body.Bytes(), &envelope); e != nil {
		t.Fatal(e)
	}
	return envelope.Data
}
func deliveryAccount(t *testing.T, a *App) map[string]any {
	t.Helper()
	w := httptest.NewRecorder()
	a.accounts(w, withAdminSession(httptest.NewRequest("GET", "/accounts", nil)))
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	var envelope struct {
		Data []map[string]any `json:"data"`
	}
	if e := json.Unmarshal(w.Body.Bytes(), &envelope); e != nil {
		t.Fatal(e)
	}
	if len(envelope.Data) != 1 {
		t.Fatalf("accounts: %s", w.Body.String())
	}
	return envelope.Data[0]
}
func submitRequest(a *App, id, key string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r := withAdminSession(httptest.NewRequest("POST", "/accounts/"+id+"/submit", strings.NewReader(`{"platform_connection_id":"conn"}`)))
	r.Header.Set("Idempotency-Key", key)
	a.submitExistingAccount(w, r, id)
	return w
}

func TestCreateAutomaticallyQueuesOnceAndAcceptedAccountSurvivesUnavailableUsage(t *testing.T) {
	a, calls, reads, _ := deliveryFixture(t)
	body := deliveryBody()
	w := onboardRequest(a, body, "create-once")
	if w.Code != 202 {
		t.Fatal(w.Body.String())
	}
	id := responseData(t, w)["account_id"].(string)
	replay := onboardRequest(a, body, "create-once")
	if replay.Code != 202 || responseData(t, replay)["account_id"] != id {
		t.Fatal(replay.Body.String())
	}
	if calls.Load() != 0 || deliveryAccount(t, a)["onboarding_state"] != "submitting" {
		t.Fatal("create did not atomically queue delivery")
	}
	var credentials string
	if e := a.DB.QueryRow(`SELECT credentials_json FROM accounts WHERE id=?`, id).Scan(&credentials); e != nil {
		t.Fatal(e)
	}
	if strings.Contains(credentials, "fixture-access") {
		t.Fatal("plaintext credential stored")
	}
	a.runOne(context.Background())
	account := deliveryAccount(t, a)
	if calls.Load() != 1 || reads.Load() != 0 || account["onboarding_state"] != "linked" || account["platform_alias"] != "fixture-alias" {
		t.Fatalf("acceptance improperly depends on usage: %+v calls=%d reads=%d", account, calls.Load(), reads.Load())
	}
	if strings.Contains(w.Body.String(), "fixture-password") {
		t.Fatal("credential leaked in response")
	}
	blocked := submitRequest(a, id, "duplicate")
	if blocked.Code != 409 || !strings.Contains(blocked.Body.String(), "ALREADY_LINKED") {
		t.Fatal(blocked.Body.String())
	}
	if calls.Load() != 1 {
		t.Fatal("linked account uploaded again")
	}
}

func TestQueuedDeliveryRejectsCredentialExpiredDuringWait(t *testing.T) {
	a, calls, _, _ := deliveryFixture(t)
	body := deliveryBody()
	w := onboardRequest(a, body, "expire-while-queued")
	if w.Code != 202 {
		t.Fatal(w.Body.String())
	}
	id := responseData(t, w)["account_id"].(string)
	auth, ok := body["auth_json"].(map[string]any)
	if !ok {
		t.Fatal("auth_json missing")
	}
	auth["expired"] = time.Now().UTC().Add(-time.Minute).Format(time.RFC3339)
	sealAccountAuth(t, a, id, auth)
	a.runOne(context.Background())
	if calls.Load() != 0 {
		t.Fatal("expired credential was pushed to supplier")
	}
	account := deliveryAccount(t, a)
	if account["onboarding_state"] != "failed" {
		t.Fatalf("state=%v", account["onboarding_state"])
	}
	job, _ := account["submission_job"].(map[string]any)
	if job["code"] != "CREDENTIAL_EXPIRED" {
		t.Fatalf("job=%+v", job)
	}
	if job["message"] != "访问令牌已过期" || job["action"] != "reauthorize" || job["retryable"] != false {
		t.Fatalf("expired semantics lost: %+v", job)
	}
	if hint, _ := job["hint"].(string); !strings.Contains(hint, "重新授权") {
		t.Fatalf("hint=%v", job["hint"])
	}
	var result string
	if e := a.DB.QueryRow(`SELECT result_json FROM jobs WHERE account_id=?`, id).Scan(&result); e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(result, `"code":"CREDENTIAL_EXPIRED"`) || !strings.Contains(result, `"action":"reauthorize"`) {
		t.Fatalf("result=%s", result)
	}
}

func TestRejectedAccountRetainsCredentialsAndCanRetryWithoutReentry(t *testing.T) {
	a, calls, _, mode := deliveryFixture(t)
	mode.Store(1)
	w := onboardRequest(a, deliveryBody(), "rejected")
	if w.Code != 202 {
		t.Fatal(w.Body.String())
	}
	id := responseData(t, w)["account_id"].(string)
	a.runOne(context.Background())
	account := deliveryAccount(t, a)
	if account["onboarding_state"] != "failed" || account["password_configured"] != true || account["credentials_configured"] != true {
		t.Fatalf("failed delivery lost local data: %+v", account)
	}
	mode.Store(0)
	retry := submitRequest(a, id, "retry")
	if retry.Code != 202 {
		t.Fatal(retry.Body.String())
	}
	a.runOne(context.Background())
	if deliveryAccount(t, a)["onboarding_state"] != "linked" || calls.Load() != 2 {
		t.Fatal("retry failed")
	}
}

func TestUncertainSubmissionIsNeverAutomaticallyResent(t *testing.T) {
	a, calls, _, mode := deliveryFixture(t)
	mode.Store(2)
	w := onboardRequest(a, deliveryBody(), "uncertain")
	if w.Code != 202 {
		t.Fatal(w.Body.String())
	}
	id := responseData(t, w)["account_id"].(string)
	a.runOne(context.Background())
	if deliveryAccount(t, a)["onboarding_state"] != "unknown" {
		t.Fatal("uncertain outcome not visible")
	}
	blocked := submitRequest(a, id, "uncertain-retry")
	if blocked.Code != 409 || !strings.Contains(blocked.Body.String(), "SUBMIT_OUTCOME_UNKNOWN") {
		t.Fatal(blocked.Body.String())
	}
	blocked = onboardRequest(a, deliveryBody(), "uncertain-edit", id)
	if blocked.Code != 409 {
		t.Fatal(blocked.Body.String())
	}
	if calls.Load() != 1 {
		t.Fatal("uncertain outcome was resent")
	}
}

func TestUnknownOutcomeAccountCanBeDeleted(t *testing.T) {
	a, _, _, mode := deliveryFixture(t)
	mode.Store(2)
	w := onboardRequest(a, deliveryBody(), "uncertain-delete")
	if w.Code != 202 {
		t.Fatal(w.Body.String())
	}
	id := responseData(t, w)["account_id"].(string)
	a.runOne(context.Background())
	if deliveryAccount(t, a)["onboarding_state"] != "unknown" {
		t.Fatal("uncertain outcome not visible")
	}
	if res := deleteRequest(a, id); res.Code != 200 {
		t.Fatalf("unknown-account delete=%d %s", res.Code, res.Body.String())
	}
	for _, table := range []string{"accounts", "account_secrets", "jobs", "deliveries"} {
		var n int
		col := "account_id"
		if table == "accounts" {
			col = "id"
		}
		if e := a.DB.QueryRow(`SELECT COUNT(*) FROM `+table+` WHERE `+col+`=?`, id).Scan(&n); e != nil || n != 0 {
			t.Fatalf("%s still has %d rows (err %v)", table, n, e)
		}
	}
}

func TestUnknownDeliveryWithUpstreamIDCannotBeDeleted(t *testing.T) {
	a, _, _, mode := deliveryFixture(t)
	mode.Store(2)
	w := onboardRequest(a, deliveryBody(), "link-save-failed-delete")
	if w.Code != 202 {
		t.Fatal(w.Body.String())
	}
	id := responseData(t, w)["account_id"].(string)
	a.runOne(context.Background())
	if deliveryAccount(t, a)["onboarding_state"] != "unknown" {
		t.Fatal("uncertain outcome not visible")
	}
	// LOCAL_LINK_SAVE_FAILED leaves ingestion_state=unknown but keeps the
	// platform id; that must still block hard delete.
	if _, err := a.DB.Exec(`UPDATE deliveries SET upstream_id='12345',ingestion_state='unknown',updated_at=? WHERE account_id=?`, now(), id); err != nil {
		t.Fatal(err)
	}
	if res := deleteRequest(a, id); res.Code != 409 || !strings.Contains(res.Body.String(), "ACCOUNT_DELIVERED") {
		t.Fatalf("unknown-with-upstream delete=%d %s", res.Code, res.Body.String())
	}
	var n int
	if e := a.DB.QueryRow(`SELECT COUNT(*) FROM accounts WHERE id=?`, id).Scan(&n); e != nil || n != 1 {
		t.Fatal("account with known upstream id was removed")
	}
}

func TestDraftCanBeCompletedAndSubmittedInOneOperation(t *testing.T) {
	a, _, _, _ := deliveryFixture(t)
	w := httptest.NewRecorder()
	a.accounts(w, withAdminSession(httptest.NewRequest("POST", "/accounts", strings.NewReader(`{"account":"workflow@example.test","plan":"claude/cc-max-20x"}`))))
	if w.Code != 201 {
		t.Fatal(w.Body.String())
	}
	id := responseData(t, w)["id"].(string)
	if deliveryAccount(t, a)["onboarding_state"] != "pending" {
		t.Fatal("draft not marked as requiring delivery")
	}
	w = onboardRequest(a, deliveryBody(), "complete-draft", id)
	if w.Code != 202 {
		t.Fatal(w.Body.String())
	}
	if responseData(t, w)["account_id"] != id {
		t.Fatal("draft completion created a duplicate")
	}
	a.runOne(context.Background())
	if deliveryAccount(t, a)["onboarding_state"] != "linked" {
		t.Fatal("completed draft was not delivered")
	}
}

func TestParallelSubmitCreatesOnlyOneJob(t *testing.T) {
	a, _, _, _ := deliveryFixture(t)
	w := onboardRequest(a, deliveryBody(), "parallel-create")
	if w.Code != 202 {
		t.Fatal(w.Body.String())
	}
	id := responseData(t, w)["account_id"].(string)
	_, e := a.DB.Exec(`UPDATE jobs SET state='failed'; UPDATE deliveries SET ingestion_state='rejected'`)
	if e != nil {
		t.Fatal(e)
	}
	var wg sync.WaitGroup
	codes := make(chan int, 2)
	for _, key := range []string{"parallel-a", "parallel-b"} {
		wg.Add(1)
		go func(k string) { defer wg.Done(); codes <- submitRequest(a, id, k).Code }(key)
	}
	wg.Wait()
	close(codes)
	accepted := 0
	for code := range codes {
		if code == 202 {
			accepted++
		} else if code != 409 {
			t.Fatalf("unexpected code %d", code)
		}
	}
	var queued int
	a.DB.QueryRow(`SELECT COUNT(*) FROM jobs WHERE state='queued'`).Scan(&queued)
	if accepted != 1 || queued != 1 {
		t.Fatalf("duplicate queue: accepted %d queued %d", accepted, queued)
	}
}

func TestCreateIdempotencyRejectsDifferentAccountWithoutWritingIt(t *testing.T) {
	a, _, _, _ := deliveryFixture(t)
	w := onboardRequest(a, deliveryBody(), "same-key")
	if w.Code != 202 {
		t.Fatal(w.Body.String())
	}
	other := deliveryBody()
	other["account"] = "other@example.test"
	w = onboardRequest(a, other, "same-key")
	if w.Code != 409 || !strings.Contains(w.Body.String(), "IDEMPOTENCY_CONFLICT") {
		t.Fatal(w.Body.String())
	}
	deliveryAccount(t, a)
}

func TestCompleteRejectedAccountReusesStoredCredentialsAndKeepsIdentity(t *testing.T) {
	a, calls, _, mode := deliveryFixture(t)
	mode.Store(1)
	w := onboardRequest(a, deliveryBody(), "create-to-complete")
	if w.Code != 202 {
		t.Fatal(w.Body.String())
	}
	id := responseData(t, w)["account_id"].(string)
	a.runOne(context.Background())
	mode.Store(0)
	body := map[string]any{"platform_connection_id": "conn", "remark": "updated before retry"}
	w = onboardRequest(a, body, "complete-with-saved-secrets", id)
	if w.Code != 202 || responseData(t, w)["account_id"] != id {
		t.Fatal(w.Body.String())
	}
	replay := onboardRequest(a, body, "complete-with-saved-secrets", id)
	if replay.Code != 202 || responseData(t, replay)["job_id"] != responseData(t, w)["job_id"] {
		t.Fatal(replay.Body.String())
	}
	a.runOne(context.Background())
	account := deliveryAccount(t, a)
	if calls.Load() != 2 || account["onboarding_state"] != "linked" || account["remark"] != "updated before retry" {
		t.Fatalf("completion failed: %+v", account)
	}
}

func deleteRequest(a *App, id string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r := withAdminSession(httptest.NewRequest("DELETE", "/accounts/"+id, nil))
	r.SetPathValue("id", id)
	a.accountDelete(w, r)
	return w
}

func TestUndeliveredAccountCanBeDeletedButDeliveredCannot(t *testing.T) {
	a, _, _, mode := deliveryFixture(t)
	mode.Store(1)
	w := onboardRequest(a, deliveryBody(), "to-delete")
	if w.Code != 202 {
		t.Fatal(w.Body.String())
	}
	id := responseData(t, w)["account_id"].(string)
	// Still queued: the outcome is unknown, so deletion must wait.
	if res := deleteRequest(a, id); res.Code != 409 || !strings.Contains(res.Body.String(), "ACCOUNT_IN_PROGRESS") {
		t.Fatalf("queued delete=%d %s", res.Code, res.Body.String())
	}
	a.runOne(context.Background())
	if deliveryAccount(t, a)["onboarding_state"] != "failed" {
		t.Fatal("fixture did not fail")
	}
	if res := deleteRequest(a, id); res.Code != 200 {
		t.Fatalf("failed-account delete=%d %s", res.Code, res.Body.String())
	}
	for _, table := range []string{"accounts", "account_secrets", "jobs", "deliveries"} {
		var n int
		col := "account_id"
		if table == "accounts" {
			col = "id"
		}
		if e := a.DB.QueryRow(`SELECT COUNT(*) FROM `+table+` WHERE `+col+`=?`, id).Scan(&n); e != nil || n != 0 {
			t.Fatalf("%s still has %d rows (err %v)", table, n, e)
		}
	}
	if res := deleteRequest(a, id); res.Code != 404 {
		t.Fatalf("second delete=%d", res.Code)
	}

	mode.Store(0)
	body := deliveryBody()
	body["account"] = "linked@example.test"
	body["auth_json"].(map[string]any)["email"] = "linked@example.test"
	w = onboardRequest(a, body, "to-keep")
	if w.Code != 202 {
		t.Fatal(w.Body.String())
	}
	linked := responseData(t, w)["account_id"].(string)
	a.runOne(context.Background())
	if deliveryAccount(t, a)["onboarding_state"] != "linked" {
		t.Fatal("fixture did not link")
	}
	if res := deleteRequest(a, linked); res.Code != 409 || !strings.Contains(res.Body.String(), "ACCOUNT_DELIVERED") {
		t.Fatalf("linked delete=%d %s", res.Code, res.Body.String())
	}
	var n int
	if e := a.DB.QueryRow(`SELECT COUNT(*) FROM accounts WHERE id=?`, linked).Scan(&n); e != nil || n != 1 {
		t.Fatal("linked account was removed")
	}
}

func TestOnboardReportsEveryProblemAtOnce(t *testing.T) {
	a, _, _, _ := deliveryFixture(t)
	body := deliveryBody()
	delete(body, "password")
	body["plan_end_time"] = "2026-10-01"
	body["auth_json"].(map[string]any)["refresh_token"] = ""
	w := onboardRequest(a, body, "all-at-once")
	var env struct {
		Error struct {
			Code   string `json:"code"`
			Fields []struct {
				Field, Code, Message string
			} `json:"fields"`
		} `json:"error"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &env)
	if w.Code != 422 || env.Error.Code != "VALIDATION_FAILED" || len(env.Error.Fields) != 3 {
		t.Fatal(w.Body.String())
	}
	want := map[string]string{"password": "REQUIRED", "plan_end_time": "OUT_OF_RANGE", "auth_json.refresh_token": "REQUIRED"}
	for _, f := range env.Error.Fields {
		if want[f.Field] != f.Code || f.Message == "" {
			t.Fatalf("%+v", f)
		}
	}
}

func TestPreflightChecksCarryMessagesAndFields(t *testing.T) {
	a, _, _, _ := deliveryFixture(t)
	w := httptest.NewRecorder()
	a.accounts(w, withAdminSession(httptest.NewRequest("POST", "/accounts", strings.NewReader(`{"account":"draft@example.test","plan":"claude/cc-max-20x"}`))))
	if w.Code != 201 {
		t.Fatal(w.Body.String())
	}
	id := responseData(t, w)["id"].(string)
	checks := a.preflight(id, "conn")["checks"].([]map[string]any)
	if len(checks) == 0 {
		t.Fatal("expected failing checks for a draft")
	}
	seenPassword := false
	for _, c := range checks {
		if c["message"] == nil || c["message"] == "" {
			t.Fatalf("check without message: %+v", c)
		}
		if c["code"] == "PASSWORD_REQUIRED" {
			seenPassword = true
			if c["field"] != "password" {
				t.Fatalf("password check lacks field: %+v", c)
			}
		}
	}
	if !seenPassword {
		t.Fatalf("no PASSWORD_REQUIRED among %+v", checks)
	}
}

func TestPreflightSkipsPasswordForAgy(t *testing.T) {
	a, _, _, _ := deliveryFixture(t)
	stamp := now()
	id := "agy-draft"
	if _, err := a.DB.Exec(`INSERT INTO accounts(id,account,vendor,plan,register_location,register_time,plan_start_time,plan_end_time,proxy_id,credentials_json,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,'{}',?,?)`,
		id, "agy@example.test", "agy", "agy/pro", "US", "2026-01-01", "2026-01-01", "2026-02-01", "px", stamp, stamp); err != nil {
		t.Fatal(err)
	}
	checks := a.preflight(id, "conn")["checks"].([]map[string]any)
	for _, c := range checks {
		if c["code"] == "PASSWORD_REQUIRED" {
			t.Fatalf("agy preflight must not require password: %+v", checks)
		}
	}
}

func TestPreflightReportsCredentialExpiredForReauthorize(t *testing.T) {
	a, _, _, _ := deliveryFixture(t)
	body := deliveryBody()
	w := onboardRequest(a, body, "preflight-expired")
	if w.Code != 202 {
		t.Fatal(w.Body.String())
	}
	id := responseData(t, w)["account_id"].(string)
	auth, ok := body["auth_json"].(map[string]any)
	if !ok {
		t.Fatal("auth_json missing")
	}
	auth["expired"] = time.Now().UTC().Add(-time.Minute).Format(time.RFC3339)
	sealAccountAuth(t, a, id, auth)
	checks := a.preflight(id, "conn")["checks"].([]map[string]any)
	found := false
	for _, c := range checks {
		if c["code"] == "CREDENTIAL_EXPIRED" {
			found = true
			if c["field"] != "auth_json.expired" || c["message"] == "" {
				t.Fatalf("expired check=%+v", c)
			}
		}
	}
	if !found {
		t.Fatalf("expected CREDENTIAL_EXPIRED among %+v", checks)
	}
}

// Re-onboarding rewrites the supplier's optional fields but must not wipe the
// internal metadata other paths persisted under the account lock: the OAuth
// presentation anchor, the reserved device IDs and the batch-import marker.
func TestReonboardKeepsInternalMetadata(t *testing.T) {
	a, _, _, _ := deliveryFixture(t)
	w := httptest.NewRecorder()
	a.accounts(w, withAdminSession(httptest.NewRequest("POST", "/accounts", strings.NewReader(`{"account":"workflow@example.test","plan":"claude/cc-max-20x","remark":"old remark","balance":"50"}`))))
	if w.Code != 201 {
		t.Fatal(w.Body.String())
	}
	id := responseData(t, w)["id"].(string)
	if _, err := a.DB.Exec(`UPDATE accounts SET metadata_json=json_set(metadata_json,'$._oauth_fp',json('{"email":"workflow@example.test","user_agent":"ua"}'),'$._credential_devices',json('{"email":"workflow@example.test","ids":["dev-1"]}'),'$.source','batch_import') WHERE id=?`, id); err != nil {
		t.Fatal(err)
	}
	body := deliveryBody()
	body["remark"] = "new remark"
	delete(body, "balance")
	if w = onboardRequest(a, body, "reonboard-metadata", id); w.Code != 202 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	var raw string
	if err := a.DB.QueryRow(`SELECT metadata_json FROM accounts WHERE id=?`, id).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var meta map[string]any
	if err := json.Unmarshal([]byte(raw), &meta); err != nil {
		t.Fatal(err)
	}
	if meta["remark"] != "new remark" {
		t.Fatalf("submitted optional field not applied: %s", raw)
	}
	if _, kept := meta["balance"]; kept {
		t.Fatalf("omitted optional field survived: %s", raw)
	}
	if meta["source"] != "batch_import" || meta["_oauth_fp"] == nil || meta["_credential_devices"] == nil {
		t.Fatalf("internal metadata lost on re-onboard: %s", raw)
	}
}
