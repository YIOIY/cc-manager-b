package app

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"cc-manager/internal/copilotoauth"
)

func TestCopilotOAuthStartRequiresProxy(t *testing.T) {
	_, _, admin := routesFixture(t)
	res := admin.do(http.MethodPost, "/api/v1/copilot-oauth/sessions", `{"proxy_id":""}`)
	defer res.Body.Close()
	if res.StatusCode != http.StatusUnprocessableEntity {
		body, _ := io.ReadAll(res.Body)
		t.Fatalf("status=%d body=%s", res.StatusCode, body)
	}
}

func TestCopilotOAuthStartPollAndSummary(t *testing.T) {
	a, _, admin := routesFixture(t)
	a.copilotStartFlow = func(context.Context, *http.Client) (copilotoauth.Pending, error) {
		return copilotoauth.Pending{
			DeviceCode:      "dev-secret-code",
			UserCode:        "ABCD-1234",
			VerificationURI: "https://github.com/login/device",
			ExpiresAt:       time.Now().Add(15 * time.Minute),
			Interval:        5,
		}, nil
	}
	pollCalls := 0
	a.copilotPollFlow = func(context.Context, *http.Client, copilotoauth.Pending) (copilotoauth.PollOutcome, error) {
		pollCalls++
		if pollCalls == 1 {
			return copilotoauth.PollOutcome{Status: "pending", Interval: 5}, nil
		}
		if pollCalls == 2 {
			return copilotoauth.PollOutcome{Status: "pending", Interval: 10}, nil
		}
		return copilotoauth.PollOutcome{
			Status: "authorized",
			Result: &copilotoauth.Result{
				Login: "octocat",
				Plan:  "individual_max",
				Auth: map[string]any{
					"type":           "github_oauth",
					"oauth_token":    "gho_super_secret",
					"expected_login": "octocat",
					"expected_plan":  "individual_max",
				},
			},
		}, nil
	}

	proxyID := "copilot-px"
	if _, err := a.DB.Exec(`INSERT INTO proxies(id,name,scheme,host,port,enabled,version,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?)`,
		proxyID, "copilot", "socks5h", "127.0.0.1", 1080, 1, 1, now(), now()); err != nil {
		t.Fatal(err)
	}

	res := admin.do(http.MethodPost, "/api/v1/copilot-oauth/sessions", `{"proxy_id":"`+proxyID+`"}`)
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("start status=%d body=%s", res.StatusCode, body)
	}
	if strings.Contains(string(body), "dev-secret-code") {
		t.Fatalf("device_code leaked: %s", body)
	}
	var started struct {
		Data struct {
			ID              string `json:"id"`
			UserCode        string `json:"user_code"`
			VerificationURI string `json:"verification_uri"`
			Interval        int    `json:"interval"`
			Vendor          string `json:"vendor"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &started); err != nil {
		t.Fatal(err)
	}
	if started.Data.Vendor != "copilot" || started.Data.ID == "" || started.Data.UserCode != "ABCD-1234" || started.Data.Interval != 5 {
		t.Fatalf("start=%+v", started.Data)
	}

	// First poll: pending
	p1 := admin.do(http.MethodPost, "/api/v1/copilot-oauth/sessions/"+started.Data.ID+"/poll", `{}`)
	p1Body, _ := io.ReadAll(p1.Body)
	p1.Body.Close()
	if p1.StatusCode != http.StatusOK || !strings.Contains(string(p1Body), `"status":"pending"`) {
		t.Fatalf("poll1 status=%d body=%s", p1.StatusCode, p1Body)
	}

	// Second poll: slow_down increases interval to 10
	p2 := admin.do(http.MethodPost, "/api/v1/copilot-oauth/sessions/"+started.Data.ID+"/poll", `{}`)
	p2Body, _ := io.ReadAll(p2.Body)
	p2.Body.Close()
	if p2.StatusCode != http.StatusOK || !strings.Contains(string(p2Body), `"status":"pending"`) || !strings.Contains(string(p2Body), `"interval":10`) {
		t.Fatalf("poll2 status=%d body=%s", p2.StatusCode, p2Body)
	}

	// Third poll: authorized; must never leak oauth_token
	p3 := admin.do(http.MethodPost, "/api/v1/copilot-oauth/sessions/"+started.Data.ID+"/poll", `{}`)
	p3Body, _ := io.ReadAll(p3.Body)
	p3.Body.Close()
	if p3.StatusCode != http.StatusOK {
		t.Fatalf("poll3 status=%d body=%s", p3.StatusCode, p3Body)
	}
	text := string(p3Body)
	if strings.Contains(text, "gho_super_secret") || strings.Contains(text, "auth_json") {
		t.Fatalf("tokens leaked to client: %s", text)
	}
	if !strings.Contains(text, `"account":"octocat"`) || !strings.Contains(text, `"vendor":"copilot"`) || !strings.Contains(text, `"plan":"individual_max"`) {
		t.Fatalf("summary missing: %s", text)
	}
}

func TestCopilotPollRejectsClaudeSession(t *testing.T) {
	a, _, admin := routesFixture(t)
	a.copilotStartFlow = func(context.Context, *http.Client) (copilotoauth.Pending, error) {
		return copilotoauth.Pending{
			DeviceCode:      "dev-cross",
			UserCode:        "WXYZ-5678",
			VerificationURI: "https://github.com/login/device",
			ExpiresAt:       time.Now().Add(15 * time.Minute),
			Interval:        5,
		}, nil
	}
	proxyID := "copilot-cross-px"
	if _, err := a.DB.Exec(`INSERT INTO proxies(id,name,scheme,host,port,enabled,version,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?)`,
		proxyID, "copilot", "socks5h", "127.0.0.1", 1081, 1, 1, now(), now()); err != nil {
		t.Fatal(err)
	}
	res := admin.do(http.MethodPost, "/api/v1/copilot-oauth/sessions", `{"proxy_id":"`+proxyID+`"}`)
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("start status=%d body=%s", res.StatusCode, body)
	}
	var started struct {
		Data struct{ ID string } `json:"data"`
	}
	if err := json.Unmarshal(body, &started); err != nil {
		t.Fatal(err)
	}
	a.oauth.mu.Lock()
	p := a.oauth.items[started.Data.ID]
	p.provider = "claude"
	a.oauth.items[started.Data.ID] = p
	a.oauth.mu.Unlock()

	ex := admin.do(http.MethodPost, "/api/v1/copilot-oauth/sessions/"+started.Data.ID+"/poll", `{}`)
	defer ex.Body.Close()
	if ex.StatusCode == http.StatusOK {
		t.Fatal("claude-marked session must not poll on copilot route")
	}
}

func TestCopilotOnboardUsesServerTokensAndSubmitsSupplierPayload(t *testing.T) {
	for _, tc := range []struct {
		name             string
		outerPlan        string
		detectedPlan     string
		explicitExpected string
		wantExpectedPlan string
		registerLocation string
		bindProxy        bool
	}{
		{
			name:             "independent outer business and inner individual_max with proxy",
			outerPlan:        "copilot/business",
			detectedPlan:     "individual_max",
			wantExpectedPlan: "individual_max",
			registerLocation: "TR",
			bindProxy:        true,
		},
		{
			name:             "strip copilot prefix fallback when github omits plan",
			outerPlan:        "copilot/enterprise",
			detectedPlan:     "",
			wantExpectedPlan: "enterprise",
			registerLocation: "AT",
			bindProxy:        true,
		},
		{
			name:             "delivery without proxy_url and explicit expected_plan override",
			outerPlan:        "copilot/business",
			detectedPlan:     "business",
			explicitExpected: "individual_max",
			wantExpectedPlan: "individual_max",
			registerLocation: "US",
			bindProxy:        false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkCopilotOnboardSupplierPayload(t, tc.outerPlan, tc.detectedPlan, tc.explicitExpected, tc.wantExpectedPlan, tc.registerLocation, tc.bindProxy)
		})
	}
}

func checkCopilotOnboardSupplierPayload(t *testing.T, outerPlan, detectedPlan, explicitExpected, wantExpectedPlan, registerLocation string, bindProxy bool) {
	t.Helper()
	a, _, admin := routesFixture(t)
	requests := make(chan map[string]any, 1)
	remote := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/supplier-account/api/openapi/copilot/accounts" {
			http.NotFound(w, r)
			return
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		// Mirror real supplier contract: password is required, tags is rejected.
		if pw, _ := body["password"].(string); pw == "" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"msg":"password required"}`)
			return
		}
		if _, hasTags := body["tags"]; hasTags {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"msg":"tags not supported"}`)
			return
		}
		requests <- body
		_, _ = io.WriteString(w, `{"id":54321,"alias":"copilot-fixture","msg":"ok"}`)
	}))
	t.Cleanup(remote.Close)
	if _, err := a.DB.Exec(`UPDATE platform_connections SET base_url=? WHERE id='conn'`, remote.URL); err != nil {
		t.Fatal(err)
	}
	a.copilotStartFlow = func(context.Context, *http.Client) (copilotoauth.Pending, error) {
		return copilotoauth.Pending{
			DeviceCode:      "dev-guard",
			UserCode:        "GUA-1234",
			VerificationURI: "https://github.com/login/device",
			ExpiresAt:       time.Now().Add(15 * time.Minute),
			Interval:        5,
		}, nil
	}
	proxyID := "copilot-guard-px"
	if _, err := a.DB.Exec(`INSERT INTO proxies(id,name,scheme,host,port,enabled,version,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?)`,
		proxyID, "copilot", "socks5h", "127.0.0.1", 1084, 1, 1, now(), now()); err != nil {
		t.Fatal(err)
	}
	res := admin.do(http.MethodPost, "/api/v1/copilot-oauth/sessions", `{"proxy_id":"`+proxyID+`"}`)
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("start status=%d body=%s", res.StatusCode, body)
	}
	var started struct {
		Data struct{ ID string } `json:"data"`
	}
	if err := json.Unmarshal(body, &started); err != nil {
		t.Fatal(err)
	}
	auth := map[string]any{
		"type":           "github_oauth",
		"oauth_token":    "gho_fixture_token",
		"expected_login": "octocat-guard",
		"extra_field":    "passthrough",
	}
	if detectedPlan != "" {
		auth["expected_plan"] = detectedPlan
	}
	a.cacheCopilotOAuthResult(started.Data.ID, copilotoauth.Result{
		Login: "octocat-guard",
		Plan:  detectedPlan,
		Auth:  auth,
	}, true)

	// Cross-vendor cancel on Claude route must not drop Copilot session.
	cancel := admin.do(http.MethodDelete, "/api/v1/claude-oauth/sessions/"+started.Data.ID, "")
	cancel.Body.Close()
	if cancel.StatusCode != http.StatusOK {
		t.Fatalf("cancel status=%d", cancel.StatusCode)
	}

	// Missing password must be rejected with 422 before consuming the OAuth session.
	missingPwPayload := map[string]any{
		"vendor":                 "copilot",
		"account":                "octocat-guard",
		"plan":                   outerPlan,
		"register_location":      registerLocation,
		"register_time":          "2026-01-01",
		"plan_start_time":        "2026-01-01",
		"plan_end_time":          "2026-02-01",
		"platform_connection_id": "conn",
		"oauth_session_id":       started.Data.ID,
	}
	if bindProxy {
		missingPwPayload["proxy_id"] = proxyID
	}
	rawMissing, _ := json.Marshal(missingPwPayload)
	badOn := admin.do(http.MethodPost, "/api/v1/accounts/onboard", string(rawMissing))
	badBody, _ := io.ReadAll(badOn.Body)
	badOn.Body.Close()
	if badOn.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(string(badBody), `"password"`) {
		t.Fatalf("expected 422 missing password, got status=%d body=%s", badOn.StatusCode, badBody)
	}

	const passwordWithSpaces = "gh secret pass 42"
	payload := map[string]any{
		"vendor":                 "copilot",
		"account":                "octocat-guard",
		"password":               passwordWithSpaces,
		"plan":                   outerPlan,
		"register_location":      registerLocation,
		"register_time":          "2026-01-01",
		"plan_start_time":        "2026-01-01",
		"plan_end_time":          "2026-02-01",
		"platform_connection_id": "conn",
		"oauth_session_id":       started.Data.ID,
		"remark":                 "copilot remark",
		"tags":                   []string{"速刷coding"},
		"balance":                42,
	}
	if bindProxy {
		payload["proxy_id"] = proxyID
	}
	if explicitExpected != "" {
		payload["expected_plan"] = explicitExpected
	}
	raw, _ := json.Marshal(payload)
	on := admin.do(http.MethodPost, "/api/v1/accounts/onboard", string(raw))
	onBody, _ := io.ReadAll(on.Body)
	on.Body.Close()
	if on.StatusCode != http.StatusAccepted {
		t.Fatalf("onboard status=%d body=%s", on.StatusCode, onBody)
	}
	var accepted struct {
		Data struct {
			AccountID string `json:"account_id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(onBody, &accepted); err != nil {
		t.Fatal(err)
	}
	// Preflight must not complain about proxy/password/region (only the queued job is active).
	pf := a.preflight(accepted.Data.AccountID, "conn")
	if checks, ok := pf["checks"].([]map[string]any); ok {
		for _, ch := range checks {
			if ch["code"] != "SUBMIT_IN_PROGRESS" {
				t.Fatalf("copilot preflight reported unexpected check: %+v", ch)
			}
		}
	}

	a.runOne(context.Background())

	wantAuth := map[string]any{
		"type":           "github_oauth",
		"oauth_token":    "gho_fixture_token",
		"expected_login": "octocat-guard",
		"expected_plan":  wantExpectedPlan,
		"extra_field":    "passthrough",
	}
	want := map[string]any{
		"account":           payload["account"],
		"password":          passwordWithSpaces,
		"plan":              outerPlan,
		"auth_json":         wantAuth,
		"register_location": registerLocation,
		"register_time":     payload["register_time"],
		"plan_start_time":   payload["plan_start_time"],
		"plan_end_time":     payload["plan_end_time"],
		"remark":            "copilot remark",
	}
	if bindProxy {
		want["proxy_url"] = "socks5h://127.0.0.1:1084"
	}
	select {
	case got := <-requests:
		if !reflect.DeepEqual(got, want) {
			t.Errorf("supplier payload=%v want %v", got, want)
		}
	default:
		t.Fatal("Copilot supplier request was not sent")
	}
}

func TestFallbackCopilotPlansMatchDocumentedCatalog(t *testing.T) {
	want := []string{"copilot/business", "copilot/enterprise", "copilot/individual_max"}
	if !reflect.DeepEqual(fallbackCopilotPlans, want) {
		t.Fatalf("fallbackCopilotPlans=%v want %v", fallbackCopilotPlans, want)
	}
}

func TestCopilotModelsAndPlanEnforcement(t *testing.T) {
	a, stub, admin := routesFixture(t)
	stub.modelsBody = `{"list":[` +
		`{"provider":"copilot","model_name":"copilot/pro","value":"copilot/pro-copilot"},` +
		`{"provider":"copilot","model_name":"copilot/pro-plus","value":"copilot/pro-plus-copilot"},` +
		`{"provider":"copilot","model_name":"copilot/business","value":"copilot/business-copilot"},` +
		`{"provider":"copilot","model_name":"copilot/enterprise","value":"copilot/enterprise-copilot"},` +
		`{"provider":"claude","model_name":"claude/cc-Pro","value":"claude/cc-Pro-claude"}` +
		`]}`

	res := admin.do(http.MethodGet, "/api/v1/platform-connections/conn/models?vendor=copilot", "")
	body := readBody(res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("models status=%d body=%s", res.StatusCode, body)
	}
	var out struct {
		Data []struct {
			Value string `json:"value"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, item := range out.Data {
		got = append(got, item.Value)
	}
	want := []string{"copilot/business", "copilot/enterprise"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("filtered copilot models=%v want %v", got, want)
	}

	// Onboard must reject undocumented Copilot plans (copilot/pro, copilot/pro-plus).
	a.copilotStartFlow = func(context.Context, *http.Client) (copilotoauth.Pending, error) {
		return copilotoauth.Pending{
			DeviceCode:      "dev-plan-reject",
			UserCode:        "PLAN-0001",
			VerificationURI: "https://github.com/login/device",
			ExpiresAt:       time.Now().Add(15 * time.Minute),
			Interval:        5,
		}, nil
	}
	proxyID := "copilot-plan-px"
	if _, err := a.DB.Exec(`INSERT INTO proxies(id,name,scheme,host,port,enabled,version,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?)`,
		proxyID, "copilot-plan", "socks5h", "127.0.0.1", 1085, 1, 1, now(), now()); err != nil {
		t.Fatal(err)
	}
	start := admin.do(http.MethodPost, "/api/v1/copilot-oauth/sessions", `{"proxy_id":"`+proxyID+`"}`)
	startBody := readBody(start)
	var started struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(startBody), &started); err != nil || started.Data.ID == "" {
		t.Fatalf("start status=%d body=%s err=%v", start.StatusCode, startBody, err)
	}
	a.cacheCopilotOAuthResult(started.Data.ID, copilotoauth.Result{
		Login: "octocat-plan",
		Plan:  "business",
		Auth: map[string]any{
			"type":           "github_oauth",
			"oauth_token":    "gho_plan_check",
			"expected_login": "octocat-plan",
			"expected_plan":  "business",
		},
	}, true)

	for _, badPlan := range []string{"copilot/pro", "copilot/pro-plus"} {
		badReq, _ := json.Marshal(map[string]any{
			"vendor":                 "copilot",
			"account":                "octocat-plan",
			"password":               "valid-pass",
			"plan":                   badPlan,
			"register_location":      "ET",
			"register_time":          "2026-01-01",
			"plan_start_time":        "2026-01-01",
			"plan_end_time":          "2026-02-01",
			"platform_connection_id": "conn",
			"oauth_session_id":       started.Data.ID,
		})
		r := admin.do(http.MethodPost, "/api/v1/accounts/onboard", string(badReq))
		env := assertEnvelope(t, r, http.StatusUnprocessableEntity, "VALIDATION_FAILED")
		if len(env.Error.Fields) == 0 || env.Error.Fields[0].Field != "plan" {
			t.Fatalf("plan %q expected plan field error, got %+v", badPlan, env.Error.Fields)
		}
	}

	// PATCH /api/v1/accounts/{id} must also reject undocumented Copilot plans.
	remote := remoteAccount(897277, "octocat-patch", "using", "2026-11-11 19:36", nil, map[string]any{"plan": "copilot/business"})
	remote["provider"], remote["model"] = "copilot", "copilot/business"
	stub.setAccounts(remote)
	if err := a.syncWebAccounts(context.Background(), "conn"); err != nil {
		t.Fatal(err)
	}
	id := queryString(t, a, `SELECT id FROM accounts WHERE account='octocat-patch' AND vendor='copilot'`)
	patchRes := admin.do(http.MethodPatch, "/api/v1/accounts/"+id, `{"plan":"copilot/pro"}`)
	assertEnvelope(t, patchRes, http.StatusUnprocessableEntity, "VALIDATION_FAILED")
}

func TestValidateCopilotAuthFields(t *testing.T) {
	if probs := validateCopilotAuthFields(map[string]any{
		"type":           "github_oauth",
		"oauth_token":    "gho_123",
		"expected_login": "octocat",
		"expected_plan":  "individual_max",
	}); len(probs) != 0 {
		t.Fatalf("expected valid, got %+v", probs)
	}
	if probs := validateCopilotAuthFields(map[string]any{
		"type":           "claude",
		"oauth_token":    "",
		"expected_login": "",
		"expected_plan":  "",
	}); len(probs) != 4 {
		t.Fatalf("expected 4 problems, got %+v", probs)
	}
	if got := expectedCopilotPlan("copilot/individual_max"); got != "individual_max" {
		t.Fatalf("expectedCopilotPlan=%q want individual_max", got)
	}
}
