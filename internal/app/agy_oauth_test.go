package app

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"cc-manager/internal/agyoauth"
)

func TestAgyOAuthStartRequiresProxy(t *testing.T) {
	_, _, admin := routesFixture(t)
	res := admin.do(http.MethodPost, "/api/v1/agy-oauth/sessions", `{"proxy_id":""}`)
	defer res.Body.Close()
	if res.StatusCode != 422 {
		body, _ := io.ReadAll(res.Body)
		t.Fatalf("status=%d body=%s", res.StatusCode, body)
	}
}

func TestAgyOAuthStartAndExchangeSummary(t *testing.T) {
	a, _, admin := routesFixture(t)
	a.probeOAuthReach = func(context.Context, *http.Client) error { return nil }

	proxyID := "agy-px"
	if _, err := a.DB.Exec(`INSERT INTO proxies(id,name,scheme,host,port,enabled,version,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?)`,
		proxyID, "agy", "socks5h", "127.0.0.1", 1080, 1, 1, now(), now()); err != nil {
		t.Fatal(err)
	}

	res := admin.do(http.MethodPost, "/api/v1/agy-oauth/sessions", `{"proxy_id":"`+proxyID+`"}`)
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 201 {
		t.Fatalf("start status=%d body=%s", res.StatusCode, body)
	}
	var started struct {
		Data struct {
			ID               string `json:"id"`
			AuthorizationURL string `json:"authorization_url"`
			Vendor           string `json:"vendor"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &started); err != nil {
		t.Fatal(err)
	}
	if started.Data.Vendor != "agy" || started.Data.ID == "" || !strings.Contains(started.Data.AuthorizationURL, "accounts.google.com") {
		t.Fatalf("start=%+v", started.Data)
	}

	a.oauth.mu.Lock()
	p := a.oauth.items[started.Data.ID]
	p.agyTokens = &agyoauth.Result{
		Email:  "agy@example.test",
		Expiry: "2026-12-12T12:00:00Z",
		Auth: map[string]any{
			"auth_method": "consumer", "unified": true, "id_token_email": "agy@example.test",
			"token": map[string]any{"access_token": "at-secret", "refresh_token": "rt-secret", "expiry": "2026-12-12T12:00:00Z", "token_type": "Bearer"},
		},
	}
	p.ready = true
	a.oauth.items[started.Data.ID] = p
	a.oauth.mu.Unlock()

	ex := admin.do(http.MethodPost, "/api/v1/agy-oauth/sessions/"+started.Data.ID+"/exchange", `{"result":""}`)
	exBody, _ := io.ReadAll(ex.Body)
	ex.Body.Close()
	if ex.StatusCode != 200 {
		t.Fatalf("exchange status=%d body=%s", ex.StatusCode, exBody)
	}
	text := string(exBody)
	if strings.Contains(text, "at-secret") || strings.Contains(text, "rt-secret") || strings.Contains(text, "auth_json") {
		t.Fatalf("tokens leaked to client: %s", text)
	}
	if !strings.Contains(text, `"account":"agy@example.test"`) || !strings.Contains(text, `"vendor":"agy"`) {
		t.Fatalf("summary missing: %s", text)
	}
}

func TestAgyPendingURLHasPKCE(t *testing.T) {
	pending, err := agyoauth.NewPending()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(pending.URL, "code_challenge") || !strings.Contains(pending.URL, "offline") {
		t.Fatalf("url=%s", pending.URL)
	}
}

func TestAgyExchangeRejectsClaudeSession(t *testing.T) {
	a, _, admin := routesFixture(t)
	a.probeOAuthReach = func(context.Context, *http.Client) error { return nil }
	proxyID := "agy-cross-px"
	if _, err := a.DB.Exec(`INSERT INTO proxies(id,name,scheme,host,port,enabled,version,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?)`,
		proxyID, "agy", "socks5h", "127.0.0.1", 1081, 1, 1, now(), now()); err != nil {
		t.Fatal(err)
	}
	res := admin.do(http.MethodPost, "/api/v1/agy-oauth/sessions", `{"proxy_id":"`+proxyID+`"}`)
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 201 {
		t.Fatalf("start status=%d body=%s", res.StatusCode, body)
	}
	var started struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &started); err != nil {
		t.Fatal(err)
	}
	a.oauth.mu.Lock()
	p := a.oauth.items[started.Data.ID]
	p.provider = "claude"
	a.oauth.items[started.Data.ID] = p
	a.oauth.mu.Unlock()
	ex := admin.do(http.MethodPost, "/api/v1/agy-oauth/sessions/"+started.Data.ID+"/exchange", `{"result":"code"}`)
	defer ex.Body.Close()
	if ex.StatusCode == 200 {
		t.Fatal("claude-marked session must not exchange on agy route")
	}
}

func TestAgyOnboardWriteGuardAcceptsAgyTokens(t *testing.T) {
	a, _, admin := routesFixture(t)
	a.probeOAuthReach = func(context.Context, *http.Client) error { return nil }
	proxyID := "agy-guard-px"
	if _, err := a.DB.Exec(`INSERT INTO proxies(id,name,scheme,host,port,enabled,version,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?)`,
		proxyID, "agy", "socks5h", "127.0.0.1", 1083, 1, 1, now(), now()); err != nil {
		t.Fatal(err)
	}
	res := admin.do(http.MethodPost, "/api/v1/agy-oauth/sessions", `{"proxy_id":"`+proxyID+`"}`)
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 201 {
		t.Fatalf("start status=%d body=%s", res.StatusCode, body)
	}
	var started struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &started); err != nil {
		t.Fatal(err)
	}
	a.oauth.mu.Lock()
	p := a.oauth.items[started.Data.ID]
	p.ready = true
	expiry := "2099-01-01T00:00:00Z"
	p.agyTokens = &agyoauth.Result{
		Email:  "agy-guard@example.test",
		Expiry: expiry,
		Auth: map[string]any{
			"auth_method": "consumer", "unified": true, "id_token_email": "agy-guard@example.test",
			"token": map[string]any{
				"access_token": "at", "refresh_token": "rt", "token_type": "Bearer",
				"expiry": expiry,
			},
		},
	}
	a.oauth.items[started.Data.ID] = p
	a.oauth.mu.Unlock()

	connID := queryString(t, a, `SELECT id FROM platform_connections LIMIT 1`)
	payload := map[string]any{
		"vendor":                 "agy",
		"account":                "agy-guard@example.test",
		"plan":                   "agy/pro",
		"register_location":      "US",
		"register_time":          "2026-01-01",
		"plan_start_time":        "2026-01-01",
		"plan_end_time":          "2026-02-01",
		"platform_connection_id": connID,
		"proxy_id":               proxyID,
		"oauth_session_id":       started.Data.ID,
	}
	raw, _ := json.Marshal(payload)
	on := admin.do(http.MethodPost, "/api/v1/accounts/onboard", string(raw))
	onBody, _ := io.ReadAll(on.Body)
	on.Body.Close()
	if on.StatusCode == 409 && strings.Contains(string(onBody), "OAUTH_SESSION_CONFLICT") {
		t.Fatalf("agyTokens must satisfy write guard: %s", onBody)
	}
	if on.StatusCode != 202 {
		t.Fatalf("onboard status=%d body=%s", on.StatusCode, onBody)
	}
}

func TestClaudeExchangeRejectsAgySession(t *testing.T) {
	a, _, admin := routesFixture(t)
	a.probeOAuthReach = func(context.Context, *http.Client) error { return nil }
	proxyID := "claude-cross-px"
	if _, err := a.DB.Exec(`INSERT INTO proxies(id,name,scheme,host,port,enabled,version,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?)`,
		proxyID, "agy", "socks5h", "127.0.0.1", 1082, 1, 1, now(), now()); err != nil {
		t.Fatal(err)
	}
	res := admin.do(http.MethodPost, "/api/v1/agy-oauth/sessions", `{"proxy_id":"`+proxyID+`"}`)
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 201 {
		t.Fatalf("start status=%d body=%s", res.StatusCode, body)
	}
	var started struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &started); err != nil {
		t.Fatal(err)
	}
	a.oauth.mu.Lock()
	p := a.oauth.items[started.Data.ID]
	p.ready = true
	p.agyTokens = &agyoauth.Result{Email: "agy@example.test", Auth: map[string]any{"id_token_email": "agy@example.test"}}
	a.oauth.items[started.Data.ID] = p
	a.oauth.mu.Unlock()

	ex := admin.do(http.MethodPost, "/api/v1/claude-oauth/sessions/"+started.Data.ID+"/exchange", `{"result":"bare-code"}`)
	exBody, _ := io.ReadAll(ex.Body)
	ex.Body.Close()
	if ex.StatusCode == 200 {
		t.Fatalf("agy session must not exchange on claude route: %s", exBody)
	}

	// oauth.mu must still be usable after the rejected cross-provider call.
	again := admin.do(http.MethodPost, "/api/v1/agy-oauth/sessions", `{"proxy_id":"`+proxyID+`"}`)
	again.Body.Close()
	if again.StatusCode != 200 && again.StatusCode != 201 {
		t.Fatalf("oauth store stuck after cross-provider reject: %d", again.StatusCode)
	}
}
