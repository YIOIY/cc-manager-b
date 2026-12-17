package app

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"cc-manager/internal/copilotoauth"
)

func TestCopilotOAuthStartRequiresProxyEvenForUS(t *testing.T) {
	_, _, admin := routesFixture(t)
	res := admin.do(http.MethodPost, "/api/v1/copilot-oauth/sessions", `{"proxy_id":"","account":"demo-hash"}`)
	defer res.Body.Close()
	if res.StatusCode != 422 {
		body, _ := io.ReadAll(res.Body)
		t.Fatalf("status=%d body=%s", res.StatusCode, body)
	}
}

func TestCopilotOAuthDeviceFlowOnboardAndWorkerSubmit(t *testing.T) {
	a, _, admin := routesFixture(t)

	oldStart, oldPoll := copilotStartDeviceFlow, copilotPollDeviceToken
	t.Cleanup(func() {
		copilotStartDeviceFlow = oldStart
		copilotPollDeviceToken = oldPoll
	})
	copilotStartDeviceFlow = func(_ context.Context, _ *http.Client, account string) (copilotoauth.Pending, error) {
		return copilotoauth.Pending{
			Account:         account,
			DeviceCode:      "dev-code",
			UserCode:        "WXYZ-5678",
			VerificationURI: "https://github.com/login/device",
			Interval:        5,
			ExpiresAt:       time.Now().UTC().Add(10 * time.Minute),
		}, nil
	}
	pollStep := 0
	copilotPollDeviceToken = func(_ context.Context, _ *http.Client, pending copilotoauth.Pending) (copilotoauth.PollOutcome, error) {
		pollStep++
		if pollStep == 1 {
			return copilotoauth.PollOutcome{Status: "pending", Interval: 5}, nil
		}
		return copilotoauth.PollOutcome{
			Status:   "ready",
			Interval: 5,
			Result: &copilotoauth.Result{
				Account:       pending.Account,
				ExpectedPlan:  "individual_max",
				SuggestedPlan: "copilot/individual_max",
				Warnings:      []string{},
				Auth: map[string]any{
					"type":           "github_oauth",
					"oauth_token":    "ghu_secret_token",
					"expected_login": pending.Account,
					"expected_plan":  "individual_max",
				},
			},
		}, nil
	}

	var gotPayload map[string]any
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/supplier-account/api/openapi/copilot/accounts" {
			t.Errorf("unexpected upstream request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		if err := json.NewDecoder(r.Body).Decode(&gotPayload); err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":54321,"alias":"copilot-fixture","msg":"ok"}`)
	}))
	defer upstream.Close()
	t.Setenv("CC_MANAGER_SUPPLIER_INSECURE_TLS", "1")
	t.Setenv("CC_MANAGER_SUPPLIER_TLS_PINS", "")

	connID := "copilot-conn"
	sealedToken, err := a.keys.Seal([]byte("supplier-token"), []byte(connID))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.DB.Exec(`INSERT INTO platform_connections(id,name,base_url,token_secret,timezone,enabled,version,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?)`,
		connID, "copilot-test", upstream.URL, sealedToken, "Asia/Shanghai", 1, 1, now(), now()); err != nil {
		t.Fatal(err)
	}
	proxyID := "copilot-px"
	if _, err := a.DB.Exec(`INSERT INTO proxies(id,name,scheme,host,port,enabled,version,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?)`,
		proxyID, "copilot", "socks5", "127.0.0.1", 1088, 1, 1, now(), now()); err != nil {
		t.Fatal(err)
	}

	startRes := admin.do(http.MethodPost, "/api/v1/copilot-oauth/sessions", `{"proxy_id":"`+proxyID+`","account":"demo-hash"}`)
	startBody, _ := io.ReadAll(startRes.Body)
	startRes.Body.Close()
	if startRes.StatusCode != 201 {
		t.Fatalf("start status=%d body=%s", startRes.StatusCode, startBody)
	}
	var started struct {
		Data struct {
			ID       string `json:"id"`
			UserCode string `json:"user_code"`
			Vendor   string `json:"vendor"`
		} `json:"data"`
	}
	if err := json.Unmarshal(startBody, &started); err != nil {
		t.Fatal(err)
	}
	if started.Data.Vendor != "copilot" || started.Data.UserCode != "WXYZ-5678" {
		t.Fatalf("started=%+v", started.Data)
	}

	poll1 := admin.do(http.MethodPost, "/api/v1/copilot-oauth/sessions/"+started.Data.ID+"/poll", `{}`)
	p1Body, _ := io.ReadAll(poll1.Body)
	poll1.Body.Close()
	if poll1.StatusCode != 200 || !strings.Contains(string(p1Body), `"status":"pending"`) {
		t.Fatalf("poll1 status=%d body=%s", poll1.StatusCode, p1Body)
	}

	poll2 := admin.do(http.MethodPost, "/api/v1/copilot-oauth/sessions/"+started.Data.ID+"/poll", `{}`)
	p2Body, _ := io.ReadAll(poll2.Body)
	poll2.Body.Close()
	if poll2.StatusCode != 200 || !strings.Contains(string(p2Body), `"status":"ready"`) {
		t.Fatalf("poll2 status=%d body=%s", poll2.StatusCode, p2Body)
	}
	if strings.Contains(string(p2Body), "ghu_secret_token") {
		t.Fatalf("oauth_token leaked to browser: %s", p2Body)
	}

	onboardPayload, _ := json.Marshal(map[string]any{
		"vendor":                 "copilot",
		"account":                "demo-hash",
		"password":               "gh-pass-123",
		"plan":                   "copilot/individual_max",
		"register_location":      "US",
		"register_time":          "2026-01-01",
		"plan_start_time":        "2026-01-01",
		"plan_end_time":          "2026-02-01",
		"platform_connection_id": connID,
		"proxy_id":               proxyID,
		"oauth_session_id":       started.Data.ID,
	})
	onRes := admin.do(http.MethodPost, "/api/v1/accounts/onboard", string(onboardPayload))
	onBody, _ := io.ReadAll(onRes.Body)
	onRes.Body.Close()
	if onRes.StatusCode != 202 {
		t.Fatalf("onboard status=%d body=%s", onRes.StatusCode, onBody)
	}

	a.runOne(context.Background())
	if gotPayload == nil {
		t.Fatal("worker did not post to upstream copilot endpoint")
	}
	if gotPayload["password"] != "gh-pass-123" {
		t.Fatalf("password=%v", gotPayload["password"])
	}
	if gotPayload["proxy_url"] != "socks5://127.0.0.1:1088" {
		t.Fatalf("proxy_url=%v", gotPayload["proxy_url"])
	}
	aj, _ := gotPayload["auth_json"].(map[string]any)
	if aj["oauth_token"] != "ghu_secret_token" || aj["expected_login"] != "demo-hash" || aj["expected_plan"] != "individual_max" {
		t.Fatalf("auth_json=%v", aj)
	}
	if _, leaked := aj["proxy_url"]; leaked {
		t.Fatalf("proxy_url must not be inside auth_json: %v", aj)
	}
}

func TestCopilotManualAuthUSWithoutProxyAndNonUSRequiresProxy(t *testing.T) {
	a, _, admin := routesFixture(t)

	var gotPayload map[string]any
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotPayload)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":54322,"alias":"copilot-us-auto","msg":"ok"}`)
	}))
	defer upstream.Close()
	t.Setenv("CC_MANAGER_SUPPLIER_INSECURE_TLS", "1")
	t.Setenv("CC_MANAGER_SUPPLIER_TLS_PINS", "")

	connID := "copilot-manual-conn"
	sealedToken, _ := a.keys.Seal([]byte("supplier-token"), []byte(connID))
	_, _ = a.DB.Exec(`INSERT INTO platform_connections(id,name,base_url,token_secret,timezone,enabled,version,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?)`,
		connID, "copilot-manual", upstream.URL, sealedToken, "Asia/Shanghai", 1, 1, now(), now())

	validAuth := map[string]any{
		"type":           "github_oauth",
		"oauth_token":    "ghu_manual_token",
		"expected_login": "manual-user",
		"expected_plan":  "business",
	}

	// Non-US without proxy must fail.
	jpPayload, _ := json.Marshal(map[string]any{
		"vendor":                 "copilot",
		"account":                "manual-user",
		"password":               "pass-1",
		"plan":                   "copilot/business",
		"register_location":      "JP",
		"register_time":          "2026-01-01",
		"plan_start_time":        "2026-01-01",
		"plan_end_time":          "2026-02-01",
		"platform_connection_id": connID,
		"auth_json":              validAuth,
	})
	jpRes := admin.do(http.MethodPost, "/api/v1/accounts/onboard", string(jpPayload))
	jpBody, _ := io.ReadAll(jpRes.Body)
	jpRes.Body.Close()
	if jpRes.StatusCode != 422 || !strings.Contains(string(jpBody), "proxy_id") {
		t.Fatalf("JP without proxy should fail 422 proxy_id, got %d %s", jpRes.StatusCode, jpBody)
	}

	// Free plan must fail.
	freeAuth := map[string]any{
		"type":           "github_oauth",
		"oauth_token":    "ghu_free",
		"expected_login": "manual-user",
		"expected_plan":  "free",
	}
	freePayload, _ := json.Marshal(map[string]any{
		"vendor":                 "copilot",
		"account":                "manual-user",
		"password":               "pass-1",
		"plan":                   "copilot/business",
		"register_location":      "US",
		"register_time":          "2026-01-01",
		"plan_start_time":        "2026-01-01",
		"plan_end_time":          "2026-02-01",
		"platform_connection_id": connID,
		"auth_json":              freeAuth,
	})
	freeRes := admin.do(http.MethodPost, "/api/v1/accounts/onboard", string(freePayload))
	freeRes.Body.Close()
	if freeRes.StatusCode != 422 {
		t.Fatalf("free plan should fail 422, got %d", freeRes.StatusCode)
	}

	// US manual auth_json without proxy succeeds with email account != expected_login, omits proxy_url, and forwards only remark (no balance/tags/payment).
	validAuthWithExtra := map[string]any{
		"type":           "github_oauth",
		"oauth_token":    "ghu_manual",
		"expected_login": "manual-user",
		"expected_plan":  "business",
		"extra_meta":     "passthrough-value",
	}
	usPayload, _ := json.Marshal(map[string]any{
		"vendor":                 "copilot",
		"account":                "user@example.com",
		"password":               "pass-1",
		"plan":                   "copilot/enterprise",
		"register_location":      "US",
		"register_time":          "2026-01-01",
		"plan_start_time":        "2026-01-01",
		"plan_end_time":          "2026-02-01",
		"platform_connection_id": connID,
		"auth_json":              validAuthWithExtra,
		"balance":                50,
		"tags":                   []string{"coding"},
		"payment_method":         "paypal",
		"remark":                 "copilot-note",
	})
	usRes := admin.do(http.MethodPost, "/api/v1/accounts/onboard", string(usPayload))
	usBody, _ := io.ReadAll(usRes.Body)
	usRes.Body.Close()
	if usRes.StatusCode != 202 {
		t.Fatalf("US manual onboard status=%d body=%s", usRes.StatusCode, usBody)
	}
	a.runOne(context.Background())
	if gotPayload == nil {
		t.Fatal("worker did not submit US manual copilot account")
	}
	if gotPayload["account"] != "user@example.com" || gotPayload["plan"] != "copilot/enterprise" {
		t.Fatalf("unexpected account/plan: %v / %v", gotPayload["account"], gotPayload["plan"])
	}
	if aj, _ := gotPayload["auth_json"].(map[string]any); aj == nil || aj["extra_meta"] != "passthrough-value" {
		t.Fatalf("expected extra auth_json keys passed through, got %v", gotPayload["auth_json"])
	}
	if _, hasProxy := gotPayload["proxy_url"]; hasProxy {
		t.Fatalf("US auto-assigned proxy must omit proxy_url, got %v", gotPayload["proxy_url"])
	}
	if gotPayload["remark"] != "copilot-note" {
		t.Fatalf("expected remark forwarded, got %v", gotPayload["remark"])
	}
	for _, forbidden := range []string{"balance", "tags", "payment_method", "register_device", "recharge_time", "warranty_period"} {
		if _, exists := gotPayload[forbidden]; exists {
			t.Fatalf("copilot submit must omit %s, got %v", forbidden, gotPayload[forbidden])
		}
	}
	var accountID string
	if err := a.DB.QueryRow("SELECT id FROM accounts WHERE account=?", "user@example.com").Scan(&accountID); err != nil {
		t.Fatal(err)
	}
	if _, err := a.DB.Exec(`INSERT INTO proxies(id,name,scheme,host,port,enabled,version,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?)`,
		"reauth-px", "reauth", "socks5", "127.0.0.1", 1088, 1, 1, now(), now()); err != nil {
		t.Fatal(err)
	}
	oldStart := copilotStartDeviceFlow
	t.Cleanup(func() { copilotStartDeviceFlow = oldStart })
	copilotStartDeviceFlow = func(_ context.Context, _ *http.Client, login string) (copilotoauth.Pending, error) {
		if login != "manual-user" {
			t.Errorf("unexpected GitHub login %q", login)
		}
		return copilotoauth.Pending{Account: login, ExpiresAt: time.Now().Add(time.Minute)}, nil
	}
	res := admin.do(http.MethodPost, "/api/v1/copilot-oauth/sessions", `{"account_id":"`+accountID+`","account":"different","proxy_id":"reauth-px"}`)
	defer res.Body.Close()
	if res.StatusCode != 201 {
		body, _ := io.ReadAll(res.Body)
		t.Fatalf("reauthorize email account: %d %s", res.StatusCode, body)
	}
}

func TestConnectionModelsFiltersVendorStrictly(t *testing.T) {
	a, stub, admin := routesFixture(t)
	_ = a
	stub.mu.Lock()
	stub.modelsBody = `{"list":[{"model_name":"claude/cc-max-20x","provider":"claude"},{"model_name":"agy/pro","provider":"agy"},{"model_name":"agy/leaked","provider":"copilot"},{"model_name":"copilot/individual_max","provider":"copilot"},{"model_name":"copilot/business","provider":"github_copilot"}]}`
	stub.mu.Unlock()

	var out struct {
		Data []struct{ Label, Value string }
	}
	res := admin.do(http.MethodGet, "/api/v1/platform-connections/conn/models?vendor=copilot", "")
	_ = jsonDecode(res, &out)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status=%d", res.StatusCode)
	}
	if len(out.Data) != 2 || out.Data[0].Value != "copilot/individual_max" || out.Data[1].Value != "copilot/business" {
		t.Fatalf("copilot models=%+v, want only copilot/* plans", out.Data)
	}
}

func TestCopilotPollCancelledDuringExchange(t *testing.T) {
	a, _, _ := routesFixture(t)
	oldPoll := copilotPollDeviceToken
	t.Cleanup(func() { copilotPollDeviceToken = oldPoll })
	for _, status := range []string{"pending", "ready"} {
		t.Run(status, func(t *testing.T) {
			a.oauth.items = map[string]oauthPending{
				"test": {provider: "copilot", expires: time.Now().Add(time.Minute)},
			}
			copilotPollDeviceToken = func(context.Context, *http.Client, copilotoauth.Pending) (copilotoauth.PollOutcome, error) {
				a.dropOAuthPending("test")
				return copilotoauth.PollOutcome{Status: status, Interval: 5, Result: &copilotoauth.Result{Account: "demo"}}, nil
			}
			req := httptest.NewRequest(http.MethodPost, "/", nil)
			req.SetPathValue("id", "test")
			rec := httptest.NewRecorder()
			a.copilotOAuthPoll(rec, req)
			if rec.Code != 404 || !strings.Contains(rec.Body.String(), "OAUTH_SESSION_EXPIRED") {
				t.Fatalf("cancelled poll: %d %s", rec.Code, rec.Body.String())
			}
		})
	}
}
