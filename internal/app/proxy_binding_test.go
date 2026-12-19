package app

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"sync"
	"testing"
)

func TestOnboardProxySharing(t *testing.T) {
	a, _, _, _ := deliveryFixture(t)
	for i, id := range []string{"share", "exclusive", "race"} {
		if _, err := a.DB.Exec(`INSERT INTO proxies(id,scheme,host,port) VALUES(?,'http','127.0.0.1',?)`, id, 9100+i); err != nil {
			t.Fatal(err)
		}
	}
	base := deliveryBody()
	body := func(vendor, account, proxy string) map[string]any {
		b := maps.Clone(base)
		b["vendor"], b["account"], b["proxy_id"] = vendor, account, proxy
		switch vendor {
		case "copilot":
			b["plan"] = "copilot/business"
			b["auth_json"] = map[string]any{"type": "github_oauth", "oauth_token": "fixture-token", "expected_login": account, "expected_plan": "business"}
		case "agy":
			b["plan"] = "agy/pro"
			b["auth_json"] = map[string]any{"refresh_token": "1//fixture"}
		default:
			auth := maps.Clone(base["auth_json"].(map[string]any))
			auth["email"] = account
			b["auth_json"] = auth
		}
		return b
	}
	submit := func(vendor, account, proxy string, want int) {
		t.Helper()
		res := onboardRequest(a, body(vendor, account, proxy), account)
		if res.Code != want {
			t.Fatalf("%s on %s: status=%d body=%s", vendor, proxy, res.Code, res.Body.String())
		}
		if want == http.StatusConflict {
			var envelope struct {
				Error struct{ Code string }
			}
			if err := json.Unmarshal(res.Body.Bytes(), &envelope); err != nil || envelope.Error.Code != "PROXY_IN_USE" {
				t.Fatalf("proxy conflict response: %s", res.Body.String())
			}
		}
	}
	submit("copilot", "cop-one", "share", http.StatusAccepted)
	submit("copilot", "cop-two", "share", http.StatusAccepted)
	submit("claude", "claude@example.test", "share", http.StatusConflict)
	submit("agy", "agy@example.test", "share", http.StatusConflict)
	submit("claude", "exclusive@example.test", "exclusive", http.StatusAccepted)
	submit("copilot", "cop-three", "exclusive", http.StatusConflict)
	submit("agy", "agy-exclusive@example.test", "exclusive", http.StatusConflict)
	submit("claude", "other@example.test", "exclusive", http.StatusConflict)
	// Idempotent replay still returns the previously accepted response.
	submit("claude", "exclusive@example.test", "exclusive", http.StatusAccepted)

	// Two independent submissions with stale availability must not both bind.
	var wg sync.WaitGroup
	results := make(chan int, 2)
	start := make(chan struct{})
	for _, b := range []map[string]any{
		body("claude", "race@example.test", "race"),
		body("copilot", "cop-race", "race"),
	} {
		wg.Add(1)
		go func(b map[string]any) {
			defer wg.Done()
			<-start
			results <- onboardRequest(a, b, "").Code
		}(b)
	}
	close(start)
	wg.Wait()
	close(results)
	counts := map[int]int{}
	for status := range results {
		counts[status]++
	}
	if counts[http.StatusAccepted] != 1 || counts[http.StatusConflict] != 1 {
		t.Fatalf("concurrent results: %+v", counts)
	}
	if got := queryInt(t, a, `SELECT COUNT(*) FROM accounts WHERE proxy_id='race'`); got != 1 {
		t.Fatalf("race proxy has %d bindings", got)
	}
}

func TestProxySharingRebindRestoreAndOAuth(t *testing.T) {
	t.Setenv("CC_MANAGER_ENCRYPTION_KEY", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=")
	a, admin := rbacApp(t)
	proxy := createOwnedProxy(t, admin, "shared")
	first := createOwnedAccount(t, admin, "first@example.test", proxy)
	second := createOwnedAccount(t, admin, "second@example.test", "")
	patch := fmt.Sprintf(`{"proxy_id":%q}`, proxy)
	assertEnvelope(t, admin.do(http.MethodPatch, "/api/v1/accounts/"+second, patch), http.StatusConflict, "PROXY_IN_USE")
	assertEnvelope(t, admin.do(http.MethodPost, "/api/v1/agy-oauth/sessions", patch), http.StatusConflict, "PROXY_IN_USE")
	assertEnvelope(t, admin.do(http.MethodPost, "/api/v1/copilot-oauth/sessions", fmt.Sprintf(`{"proxy_id":%q,"account":"copilot-user"}`, proxy)), http.StatusConflict, "PROXY_IN_USE")
	if res := admin.do(http.MethodPost, "/api/v1/accounts/"+first+"/archive", ""); res.StatusCode != http.StatusOK {
		t.Fatalf("archive status=%d", res.StatusCode)
	} else {
		res.Body.Close()
	}
	if res := admin.do(http.MethodPatch, "/api/v1/accounts/"+second, patch); res.StatusCode != http.StatusOK {
		t.Fatalf("bind freed proxy status=%d", res.StatusCode)
	} else {
		res.Body.Close()
	}
	assertEnvelope(t, admin.do(http.MethodPost, "/api/v1/accounts/"+first+"/restore", ""), http.StatusConflict, "PROXY_IN_USE")
	if e := a.bindAccountProxy(first, proxy); e != nil {
		t.Fatalf("archived account does not occupy a proxy: %v", e)
	}
}
