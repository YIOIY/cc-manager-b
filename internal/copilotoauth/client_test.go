package copilotoauth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func withEndpoints(t *testing.T, dc, tok, usr, cop string) {
	t.Helper()
	oldDC, oldTok, oldUsr, oldCop := deviceCodeURL, accessTokenURL, userURL, copilotUserURL
	deviceCodeURL, accessTokenURL, userURL, copilotUserURL = dc, tok, usr, cop
	t.Cleanup(func() {
		deviceCodeURL, accessTokenURL, userURL, copilotUserURL = oldDC, oldTok, oldUsr, oldCop
	})
}

func TestDeviceFlowStartAndPoll(t *testing.T) {
	var polls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login/device/code":
			_ = r.ParseForm()
			if r.Form.Get("client_id") != DefaultClientID {
				t.Errorf("client_id=%q", r.Form.Get("client_id"))
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"device_code":      "dev-123",
				"user_code":        "ABCD-1234",
				"verification_uri": "https://github.com/login/device",
				"expires_in":       900,
				"interval":         5,
			})
		case "/login/oauth/access_token":
			n := polls.Add(1)
			switch n {
			case 1:
				_ = json.NewEncoder(w).Encode(map[string]any{"error": "authorization_pending"})
			case 2:
				_ = json.NewEncoder(w).Encode(map[string]any{"error": "slow_down", "interval": 10})
			default:
				_ = json.NewEncoder(w).Encode(map[string]any{
					"access_token": "gho_fixture_token",
					"token_type":   "bearer",
					"scope":        "read:user",
				})
			}
		case "/user":
			if r.Header.Get("Authorization") != "Bearer gho_fixture_token" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"login": "octocat", "email": "octo@example.test"})
		case "/copilot_internal/user":
			_ = json.NewEncoder(w).Encode(map[string]any{"copilot_plan": "individual_pro"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	withEndpoints(t, srv.URL+"/login/device/code", srv.URL+"/login/oauth/access_token", srv.URL+"/user", srv.URL+"/copilot_internal/user")

	pending, err := StartDeviceFlow(context.Background(), srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	if pending.DeviceCode != "dev-123" || pending.UserCode != "ABCD-1234" || pending.Interval != 5 {
		t.Fatalf("pending=%+v", pending)
	}

	out1, err := PollToken(context.Background(), srv.Client(), pending)
	if err != nil || out1.Status != "pending" || out1.Interval != 5 {
		t.Fatalf("poll1=%+v err=%v", out1, err)
	}
	out2, err := PollToken(context.Background(), srv.Client(), pending)
	if err != nil || out2.Status != "pending" || out2.Interval != 10 {
		t.Fatalf("poll2=%+v err=%v", out2, err)
	}
	pending.Interval = out2.Interval
	out3, err := PollToken(context.Background(), srv.Client(), pending)
	if err != nil || out3.Status != "authorized" || out3.Result == nil {
		t.Fatalf("poll3=%+v err=%v", out3, err)
	}
	if out3.Result.Login != "octocat" || out3.Result.Plan != "individual_pro" {
		t.Fatalf("result=%+v", out3.Result)
	}
	if out3.Result.Auth["type"] != "github_oauth" || out3.Result.Auth["oauth_token"] != "gho_fixture_token" ||
		out3.Result.Auth["expected_login"] != "octocat" || out3.Result.Auth["expected_plan"] != "individual_pro" {
		t.Fatalf("auth=%v", out3.Result.Auth)
	}
}

func TestDeviceFlowExpiredAndIncompleteUserInfo(t *testing.T) {
	t.Run("expired_token", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_ = json.NewEncoder(w).Encode(map[string]any{"error": "expired_token"})
		}))
		defer srv.Close()
		withEndpoints(t, srv.URL, srv.URL, srv.URL, srv.URL)
		_, err := PollToken(context.Background(), srv.Client(), Pending{DeviceCode: "d", Interval: 5})
		de, ok := AsDeviceFlowError(err)
		if !ok || de.Code != "expired_token" {
			t.Fatalf("err=%v", err)
		}
	})

	t.Run("incomplete_userinfo_retries_without_repolling_token", func(t *testing.T) {
		var userCalls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/token":
				_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "gho_once"})
			case "/user":
				if userCalls.Add(1) == 1 {
					w.WriteHeader(http.StatusBadGateway)
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"login": "retry-user"})
			case "/copilot":
				w.WriteHeader(http.StatusForbidden)
			}
		}))
		defer srv.Close()
		withEndpoints(t, srv.URL, srv.URL+"/token", srv.URL+"/user", srv.URL+"/copilot")
		_, err := PollToken(context.Background(), srv.Client(), Pending{DeviceCode: "d", Interval: 5})
		inc, ok := AsIncompleteUserInfo(err)
		if !ok || inc.Partial.Auth["oauth_token"] != "gho_once" {
			t.Fatalf("expected incomplete userinfo, got %v", err)
		}
		res, err := CompleteUserInfo(context.Background(), srv.Client(), inc.Partial)
		if err != nil {
			t.Fatal(err)
		}
		if res.Login != "retry-user" || res.Plan != "" || res.Auth["expected_login"] != "retry-user" {
			t.Fatalf("completed=%+v", res)
		}
	})
}
