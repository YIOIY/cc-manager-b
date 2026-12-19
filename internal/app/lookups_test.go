package app

import (
	"net/http"
	"testing"
)

func TestLookupProxiesOmitsBound(t *testing.T) {
	t.Setenv("CC_MANAGER_ADMIN_PASSWORD", "correct-horse-battery")
	t.Setenv("CC_MANAGER_ENCRYPTION_KEY", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=")
	a, err := newApp(t.TempDir()+"/lookup-proxies.db", false)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	admin := newTestClient(t, a)
	admin.login("correct-horse-battery")

	free := createOwnedProxy(t, admin, "free")
	bound := createOwnedProxy(t, admin, "bound")
	acc := createOwnedAccount(t, admin, "bound@example.test", bound)

	assertListIDs(t, admin.do(http.MethodGet, "/api/v1/lookups/proxies", ""), []string{free})
	assertListIDs(t, admin.do(http.MethodGet, "/api/v1/lookups/proxies?account_id="+acc, ""), []string{free, bound})

	if _, err := a.DB.Exec(`UPDATE accounts SET archived=1 WHERE id=?`, acc); err != nil {
		t.Fatal(err)
	}
	assertListIDs(t, admin.do(http.MethodGet, "/api/v1/lookups/proxies", ""), []string{free, bound})
}

func TestLookupProxiesListsCopilotSharedExits(t *testing.T) {
	t.Setenv("CC_MANAGER_ADMIN_PASSWORD", "correct-horse-battery")
	t.Setenv("CC_MANAGER_ENCRYPTION_KEY", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=")
	a, err := newApp(t.TempDir()+"/lookup-copilot.db", false)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	admin := newTestClient(t, a)
	admin.login("correct-horse-battery")

	shared := createOwnedProxy(t, admin, "shared")
	claudeOnly := createOwnedProxy(t, admin, "claude-only")
	mixed := createOwnedProxy(t, admin, "mixed")
	stamp := now()
	for _, row := range []struct{ id, vendor, proxy string }{
		{"cop-1", "copilot", shared},
		{"cop-2", "copilot", shared},
		{"cla-1", "claude", claudeOnly},
		{"cop-3", "copilot", mixed},
		{"agy-1", "agy", mixed},
	} {
		if _, err := a.DB.Exec(`INSERT INTO accounts(id,account,vendor,plan,proxy_id,created_at,updated_at) VALUES(?,?,?,?,?,?,?)`,
			row.id, row.id+"@example.test", row.vendor, "x", row.proxy, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}

	var res struct {
		Data []struct {
			ID     string `json:"id"`
			Shared int    `json:"copilot_shared_count"`
		} `json:"data"`
	}
	_ = jsonDecode(admin.do(http.MethodGet, "/api/v1/lookups/proxies", ""), &res)
	if len(res.Data) != 1 || res.Data[0].ID != shared || res.Data[0].Shared != 2 {
		t.Fatalf("only the Copilot-only exit is listed, with its share count: %+v", res.Data)
	}
	// Editing the Claude account still sees its own exit, which is not Copilot-shared.
	_ = jsonDecode(admin.do(http.MethodGet, "/api/v1/lookups/proxies?account_id=cla-1", ""), &res)
	got := map[string]int{}
	for _, p := range res.Data {
		got[p.ID] = p.Shared
	}
	if n, ok := got[claudeOnly]; !ok || n != 0 || len(got) != 2 {
		t.Fatalf("keep account_id: %+v", res.Data)
	}
}
