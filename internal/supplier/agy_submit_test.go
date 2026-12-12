package supplier

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSubmitAgyAccountPayloadShape(t *testing.T) {
	var got map[string]any
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/supplier-account/api/openapi/agy/accounts" {
			t.Fatalf("path=%s", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": 99, "alias": "agy-x", "msg": "ok"})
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
		"auth_method": "consumer", "unified": true, "id_token_email": "u@example.test",
		"token": map[string]any{
			"access_token": "at", "refresh_token": "rt", "token_type": "Bearer",
			"expiry": "2026-12-12T12:00:00Z",
		},
	}
	payload := map[string]any{
		"plan": "agy/pro", "account": "u@example.test", "auth_json": auth,
		"register_location": "US", "register_time": "2026-01-01",
		"plan_start_time": "2026-01-01", "plan_end_time": "2026-02-01",
		"proxy_url": "socks5h://user:pass@1.2.3.4:1080",
	}
	res, err := c.SubmitAgyAccount(context.Background(), payload)
	if err != nil {
		t.Fatal(err)
	}
	if res.ID != 99 {
		t.Fatalf("id=%d", res.ID)
	}
	if _, ok := got["password"]; ok {
		t.Fatal("agy payload must not include password")
	}
	if got["proxy_url"] != payload["proxy_url"] {
		t.Fatalf("proxy_url=%v", got["proxy_url"])
	}
	aj, _ := got["auth_json"].(map[string]any)
	if _, ok := aj["proxy_url"]; ok {
		t.Fatal("auth_json must not contain proxy_url")
	}
	if aj["unified"] != true || aj["auth_method"] != "consumer" {
		t.Fatalf("auth_json=%v", aj)
	}
}
