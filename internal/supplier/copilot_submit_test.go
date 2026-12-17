package supplier

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSubmitCopilotAccountPayloadShape(t *testing.T) {
	var got map[string]any
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/supplier-account/api/openapi/copilot/accounts" {
			t.Fatalf("path=%s", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": 108, "alias": "copilot-demo", "msg": "ok"})
	}))
	defer srv.Close()
	t.Setenv("CC_MANAGER_SUPPLIER_INSECURE_TLS", "1")
	t.Setenv("CC_MANAGER_SUPPLIER_TLS_PINS", "")
	c, err := New(srv.URL, "token")
	if err != nil {
		t.Fatal(err)
	}
	c.http = srv.Client()

	auth := map[string]any{
		"type":           "github_oauth",
		"oauth_token":    "ghu_EXAMPLE",
		"expected_login": "demo-hash",
		"expected_plan":  "individual_max",
	}
	payload := map[string]any{
		"plan":              "copilot/individual_max",
		"account":           "demo-hash",
		"password":          "secret-pass",
		"auth_json":         auth,
		"register_location": "US",
		"register_time":     "2026-01-01",
		"plan_start_time":   "2026-01-01",
		"plan_end_time":     "2026-02-01",
		"proxy_url":         "socks5://user:pass@1.2.3.4:1080",
	}
	res, err := c.SubmitCopilotAccount(context.Background(), payload)
	if err != nil {
		t.Fatalf("SubmitCopilotAccount: %v", err)
	}
	if res.ID != 108 {
		t.Fatalf("id=%d", res.ID)
	}
	if got["password"] != "secret-pass" {
		t.Fatalf("password=%v", got["password"])
	}
	if got["proxy_url"] != "socks5://user:pass@1.2.3.4:1080" {
		t.Fatalf("proxy_url=%v", got["proxy_url"])
	}
	aj, _ := got["auth_json"].(map[string]any)
	if _, ok := aj["proxy_url"]; ok {
		t.Fatal("auth_json must not contain proxy_url")
	}
	if aj["type"] != "github_oauth" || aj["expected_login"] != "demo-hash" || aj["expected_plan"] != "individual_max" {
		t.Fatalf("auth_json=%v", aj)
	}
}
