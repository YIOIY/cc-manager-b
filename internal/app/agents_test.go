package app

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"testing"
)

func agentTree(t *testing.T) (a *App, admin, agentA, agentB, subA, subB *testClient) {
	t.Helper()
	t.Setenv("CC_MANAGER_ENCRYPTION_KEY", base64.StdEncoding.EncodeToString(make([]byte, 32)))
	a, admin = rbacApp(t)
	for _, body := range []string{
		`{"username":"agent-a","password":"agent-password-aa","nickname":"代理A"}`,
		`{"username":"agent-b","password":"agent-password-bb","nickname":"代理B"}`,
	} {
		if res := admin.do(http.MethodPost, "/api/v1/agents", body); res.StatusCode != http.StatusCreated {
			t.Fatalf("create agent=%d", res.StatusCode)
		}
	}
	agentA, agentB = newTestClient(t, a), newTestClient(t, a)
	agentA.loginAs("agent-a", "agent-password-aa")
	agentB.loginAs("agent-b", "agent-password-bb")
	if res := agentA.do(http.MethodPost, "/api/v1/subaccounts", `{"username":"sub-a","password":"sub-password-aaa"}`); res.StatusCode != http.StatusCreated {
		t.Fatalf("create sub-a=%d", res.StatusCode)
	}
	if res := agentB.do(http.MethodPost, "/api/v1/subaccounts", `{"username":"sub-b","password":"sub-password-bbb"}`); res.StatusCode != http.StatusCreated {
		t.Fatalf("create sub-b=%d", res.StatusCode)
	}
	subA, subB = newTestClient(t, a), newTestClient(t, a)
	subA.loginAs("sub-a", "sub-password-aaa")
	subB.loginAs("sub-b", "sub-password-bbb")
	return a, admin, agentA, agentB, subA, subB
}

func sessionUserID(t *testing.T, c *testClient) string {
	t.Helper()
	var me struct {
		Data struct {
			User struct {
				ID string `json:"id"`
			} `json:"user"`
		} `json:"data"`
	}
	_ = jsonDecode(c.do(http.MethodGet, "/api/v1/auth/session", ""), &me)
	return me.Data.User.ID
}

func TestAgentHierarchyIsolationAndReadonly(t *testing.T) {
	_, admin, agentA, agentB, subA, subB := agentTree(t)
	accA := createOwnedAccount(t, subA, "sub-a@example.test", "")
	accB := createOwnedAccount(t, subB, "sub-b@example.test", "")
	accAgent := createOwnedAccount(t, agentA, "agent-a@example.test", "")

	assertListIDs(t, agentA.do(http.MethodGet, "/api/v1/accounts?page=1&page_size=20", ""), []string{accA, accAgent})
	assertListIDs(t, subA.do(http.MethodGet, "/api/v1/accounts?page=1&page_size=20", ""), []string{accA})
	assertListIDs(t, agentB.do(http.MethodGet, "/api/v1/accounts?page=1&page_size=20", ""), []string{accB})
	assertEnvelope(t, agentA.do(http.MethodGet, "/api/v1/accounts/"+accB, ""), http.StatusNotFound, "NOT_FOUND")
	assertEnvelope(t, subA.do(http.MethodGet, "/api/v1/accounts/"+accB, ""), http.StatusNotFound, "NOT_FOUND")
	if res := agentA.do(http.MethodGet, "/api/v1/accounts/"+accA, ""); res.StatusCode != http.StatusOK {
		t.Fatalf("agent view sub account=%d", res.StatusCode)
	}
	assertEnvelope(t, agentA.do(http.MethodPatch, "/api/v1/accounts/"+accA, `{"plan":"claude/cc-max-5x","expected_version":1}`), http.StatusForbidden, "PERMISSION_DENIED")
	proxySub := createOwnedProxy(t, subA, "sub-a-proxy")
	assertEnvelope(t, agentA.do(http.MethodPost, "/api/v1/proxies/"+proxySub+"/test", ""), http.StatusForbidden, "PERMISSION_DENIED")
	if res := subA.do(http.MethodGet, "/api/v1/proxies/"+proxySub+"/checks", ""); res.StatusCode != http.StatusOK {
		t.Fatalf("owner proxy checks=%d", res.StatusCode)
	}
	if res := agentA.do(http.MethodPatch, "/api/v1/accounts/"+accAgent, `{"plan":"claude/cc-max-5x","expected_version":1}`); res.StatusCode != http.StatusOK {
		t.Fatalf("agent patch own=%d", res.StatusCode)
	}

	var dash struct {
		Data struct {
			Accounts struct {
				Total int `json:"total"`
			} `json:"accounts"`
		} `json:"data"`
	}
	_ = jsonDecode(agentA.do(http.MethodGet, "/api/v1/dashboard", ""), &dash)
	if dash.Data.Accounts.Total != 2 {
		t.Fatalf("agent dashboard=%d", dash.Data.Accounts.Total)
	}

	assertEnvelope(t, agentA.do(http.MethodGet, "/api/v1/users", ""), http.StatusForbidden, "PERMISSION_DENIED")
	assertEnvelope(t, subA.do(http.MethodGet, "/api/v1/subaccounts", ""), http.StatusForbidden, "PERMISSION_DENIED")
	assertEnvelope(t, agentA.do(http.MethodGet, "/api/v1/agents", ""), http.StatusForbidden, "PERMISSION_DENIED")

	var users struct {
		Data []map[string]any `json:"data"`
	}
	_ = jsonDecode(admin.do(http.MethodGet, "/api/v1/users", ""), &users)
	for _, u := range users.Data {
		if u["kind"] != "platform" {
			t.Fatalf("users list leaked %v", u)
		}
	}
}

func TestAgentDisableCascadesAndDoesNotRestoreSubaccounts(t *testing.T) {
	a, admin, agentA, _, subA, _ := agentTree(t)
	agentID := sessionUserID(t, agentA)
	subID := sessionUserID(t, subA)
	acc := createOwnedAccount(t, subA, "keep@example.test", "")

	if res := admin.do(http.MethodPatch, "/api/v1/agents/"+agentID, `{"enabled":false}`); res.StatusCode != http.StatusOK {
		t.Fatalf("disable agent=%d", res.StatusCode)
	}
	if res := newTestClient(t, a).loginAs("agent-a", "agent-password-aa"); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("disabled agent login=%d", res.StatusCode)
	}
	if res := newTestClient(t, a).loginAs("sub-a", "sub-password-aaa"); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("cascaded sub login=%d", res.StatusCode)
	}
	var enabled int
	if err := a.DB.QueryRow(`SELECT enabled FROM users WHERE id=?`, subID).Scan(&enabled); err != nil || enabled != 0 {
		t.Fatalf("sub enabled=%d err=%v", enabled, err)
	}
	var owner string
	if err := a.DB.QueryRow(`SELECT created_by_user_id FROM accounts WHERE id=?`, acc).Scan(&owner); err != nil || owner != subID {
		t.Fatalf("account owner=%q err=%v", owner, err)
	}

	if res := admin.do(http.MethodPatch, "/api/v1/agents/"+agentID, `{"enabled":true}`); res.StatusCode != http.StatusOK {
		t.Fatalf("enable agent=%d", res.StatusCode)
	}
	agentAgain := newTestClient(t, a)
	if res := agentAgain.loginAs("agent-a", "agent-password-aa"); res.StatusCode != http.StatusOK {
		t.Fatalf("reenabled agent login=%d", res.StatusCode)
	}
	if res := newTestClient(t, a).loginAs("sub-a", "sub-password-aaa"); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("sub should stay disabled, login=%d", res.StatusCode)
	}
	if res := admin.do(http.MethodPatch, "/api/v1/agents/"+agentID+"/subaccounts/"+subID, `{"enabled":true}`); res.StatusCode != http.StatusOK {
		t.Fatalf("enable sub=%d", res.StatusCode)
	}
	if res := newTestClient(t, a).loginAs("sub-a", "sub-password-aaa"); res.StatusCode != http.StatusOK {
		t.Fatalf("enabled sub login=%d", res.StatusCode)
	}
}

func TestAssignRejectsAgentResourcesAndUsers(t *testing.T) {
	_, admin, agentA, _, subA, _ := agentTree(t)
	acc := createOwnedAccount(t, subA, "agent-owned@example.test", "")
	ops := ""
	if res := admin.do(http.MethodPost, "/api/v1/users", `{"username":"ops-assign","password":"operator-password-z","role_ids":["`+roleOperatorID+`"]}`); res.StatusCode != http.StatusCreated {
		t.Fatalf("create ops=%d", res.StatusCode)
	} else {
		var created struct {
			Data struct {
				ID string `json:"id"`
			} `json:"data"`
		}
		_ = json.NewDecoder(res.Body).Decode(&created)
		res.Body.Close()
		ops = created.Data.ID
	}
	assertEnvelope(t, admin.do(http.MethodPost, "/api/v1/accounts/"+acc+"/assign", `{"user_id":"`+ops+`"}`), http.StatusUnprocessableEntity, "VALIDATION_FAILED")
	orphan := ""
	if res := admin.do(http.MethodPost, "/api/v1/accounts", `{"account":"platform@example.test","plan":"claude/cc-Pro"}`); res.StatusCode != http.StatusCreated {
		t.Fatalf("admin create=%d", res.StatusCode)
	} else {
		var created struct {
			Data struct {
				ID string `json:"id"`
			} `json:"data"`
		}
		_ = json.NewDecoder(res.Body).Decode(&created)
		res.Body.Close()
		orphan = created.Data.ID
	}
	agentID := sessionUserID(t, agentA)
	assertEnvelope(t, admin.do(http.MethodPost, "/api/v1/accounts/"+orphan+"/assign", `{"user_id":"`+agentID+`"}`), http.StatusUnprocessableEntity, "USER_INVALID")
	assertEnvelope(t, admin.do(http.MethodPatch, "/api/v1/users/"+agentID, `{"nickname":"x"}`), http.StatusNotFound, "NOT_FOUND")
	assertEnvelope(t, admin.do(http.MethodDelete, "/api/v1/users/"+agentID, ""), http.StatusUnprocessableEntity, "VALIDATION_FAILED")
	assertEnvelope(t, admin.do(http.MethodPost, "/api/v1/users", `{"username":"ops-agent-role","password":"operator-password-z","role_ids":["`+roleAgentID+`"]}`), http.StatusUnprocessableEntity, "VALIDATION_FAILED")
}

func TestCannotEnableSubaccountWhileAgentDisabled(t *testing.T) {
	_, admin, agentA, _, subA, _ := agentTree(t)
	agentID := sessionUserID(t, agentA)
	subID := sessionUserID(t, subA)
	if res := admin.do(http.MethodPatch, "/api/v1/agents/"+agentID, `{"enabled":false}`); res.StatusCode != http.StatusOK {
		t.Fatalf("disable=%d", res.StatusCode)
	}
	assertEnvelope(t, admin.do(http.MethodPatch, "/api/v1/agents/"+agentID+"/subaccounts/"+subID, `{"enabled":true}`), http.StatusUnprocessableEntity, "VALIDATION_FAILED")
}
