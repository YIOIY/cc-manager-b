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
		if pw, _ := got["password"].(string); pw == "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": 108, "alias": "copilot-x", "msg": "ok"})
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
		"oauth_token":    "gho_secret_token",
		"expected_login": "octocat",
		"expected_plan":  "individual_max",
		"custom_extra":   "keep-me",
	}
	payload := map[string]any{
		"plan":              "copilot/business",
		"account":           "octocat",
		"password":          "gh pass word 123",
		"auth_json":         auth,
		"register_location": "TR",
		"register_time":     "2026-01-01",
		"plan_start_time":   "2026-01-01",
		"plan_end_time":     "2026-02-01",
		"proxy_url":         "socks5h://user:pass@1.2.3.4:1080",
		"remark":            "copilot remark",
	}
	res, err := c.SubmitCopilotAccount(context.Background(), payload)
	if err != nil {
		t.Fatal(err)
	}
	if res.ID != 108 {
		t.Fatalf("id=%d", res.ID)
	}
	if got["password"] != "gh pass word 123" {
		t.Fatalf("password=%q want %q", got["password"], "gh pass word 123")
	}
	if _, ok := got["tags"]; ok {
		t.Fatalf("copilot payload must not include tags: %v", got["tags"])
	}
	if got["proxy_url"] != payload["proxy_url"] {
		t.Fatalf("proxy_url=%v", got["proxy_url"])
	}
	if got["remark"] != "copilot remark" {
		t.Fatalf("remark=%v", got["remark"])
	}
	aj, _ := got["auth_json"].(map[string]any)
	if _, ok := aj["proxy_url"]; ok {
		t.Fatal("auth_json must not contain proxy_url")
	}
	if aj["type"] != "github_oauth" || aj["oauth_token"] != "gho_secret_token" || aj["expected_login"] != "octocat" || aj["expected_plan"] != "individual_max" || aj["custom_extra"] != "keep-me" {
		t.Fatalf("auth_json=%v", aj)
	}
}
