package copilotoauth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func withEndpoints(t *testing.T, baseURL string) {
	t.Helper()
	oldDevice, oldToken, oldUser, oldCopilot, oldURI := deviceCodeURL, accessTokenURL, userURL, copilotUserURL, expectedVerificationURI
	deviceCodeURL = baseURL + "/login/device/code"
	accessTokenURL = baseURL + "/login/oauth/access_token"
	userURL = baseURL + "/user"
	copilotUserURL = baseURL + "/copilot_internal/user"
	expectedVerificationURI = "https://github.com/login/device"
	t.Cleanup(func() {
		deviceCodeURL = oldDevice
		accessTokenURL = oldToken
		userURL = oldUser
		copilotUserURL = oldCopilot
		expectedVerificationURI = oldURI
	})
}

func TestStartAndPollDeviceFlowSuccess(t *testing.T) {
	pollCount := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/login/device/code":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"device_code":      "dev-code-1",
				"user_code":        "ABCD-1234",
				"verification_uri": "https://github.com/login/device",
				"expires_in":       1200,
				"interval":         3,
			})
		case "/login/oauth/access_token":
			pollCount++
			switch pollCount {
			case 1:
				_ = json.NewEncoder(w).Encode(map[string]any{"error": "authorization_pending"})
			case 2:
				_ = json.NewEncoder(w).Encode(map[string]any{"error": "slow_down", "interval": 12})
			default:
				_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "ghu_example_token", "token_type": "bearer"})
			}
		case "/user":
			if r.Header.Get("Authorization") != "Bearer ghu_example_token" {
				t.Fatalf("unexpected auth header: %q", r.Header.Get("Authorization"))
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"login": "Demo-Hash"})
		case "/copilot_internal/user":
			_ = json.NewEncoder(w).Encode(map[string]any{"copilot_plan": "individual_max"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	withEndpoints(t, srv.URL)

	pending, err := StartDeviceFlow(context.Background(), srv.Client(), "demo-hash")
	if err != nil {
		t.Fatalf("StartDeviceFlow: %v", err)
	}
	if pending.UserCode != "ABCD-1234" || pending.Interval != 5 {
		t.Fatalf("pending=%+v", pending)
	}
	if ttl := time.Until(pending.ExpiresAt); ttl > 905*time.Second || ttl < 890*time.Second {
		t.Fatalf("unexpected clamped ttl: %v", ttl)
	}

	out1, err := PollDeviceToken(context.Background(), srv.Client(), pending)
	if err != nil || out1.Status != "pending" || out1.Interval != 5 {
		t.Fatalf("poll1=%+v err=%v", out1, err)
	}
	out2, err := PollDeviceToken(context.Background(), srv.Client(), pending)
	if err != nil || out2.Status != "pending" || out2.Interval != 12 {
		t.Fatalf("poll2=%+v err=%v", out2, err)
	}
	out3, err := PollDeviceToken(context.Background(), srv.Client(), pending)
	if err != nil || out3.Status != "ready" || out3.Result == nil {
		t.Fatalf("poll3=%+v err=%v", out3, err)
	}
	if out3.Result.Account != "Demo-Hash" || out3.Result.ExpectedPlan != "individual_max" || out3.Result.SuggestedPlan != "copilot/individual_max" {
		t.Fatalf("result=%+v", out3.Result)
	}
	if out3.Result.Auth["type"] != "github_oauth" || out3.Result.Auth["oauth_token"] != "ghu_example_token" ||
		out3.Result.Auth["expected_login"] != "Demo-Hash" || out3.Result.Auth["expected_plan"] != "individual_max" {
		t.Fatalf("auth=%+v", out3.Result.Auth)
	}
}

func TestPollRejectsFreePlanAndMismatch(t *testing.T) {
	mode := "free"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/login/oauth/access_token":
			if mode == "expiring" {
				_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "ghu_1", "expires_in": 3600})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "ghu_1"})
		case "/user":
			if mode == "mismatch" {
				_ = json.NewEncoder(w).Encode(map[string]any{"login": "other-user"})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"login": "demo-hash"})
		case "/copilot_internal/user":
			_ = json.NewEncoder(w).Encode(map[string]any{"copilot_plan": "free"})
		}
	}))
	defer srv.Close()
	withEndpoints(t, srv.URL)

	pending := Pending{Account: "demo-hash", DeviceCode: "dc", Interval: 5, ExpiresAt: time.Now().Add(time.Minute)}

	if _, err := PollDeviceToken(context.Background(), srv.Client(), pending); !errors.Is(err, ErrFreePlan) {
		t.Fatalf("want ErrFreePlan, got %v", err)
	}
	mode = "mismatch"
	if _, err := PollDeviceToken(context.Background(), srv.Client(), pending); !errors.Is(err, ErrAccountMismatch) {
		t.Fatalf("want ErrAccountMismatch, got %v", err)
	}
	mode = "expiring"
	if _, err := PollDeviceToken(context.Background(), srv.Client(), pending); !errors.Is(err, ErrExpiringToken) {
		t.Fatalf("want ErrExpiringToken, got %v", err)
	}
}

func TestValidGitHubUsername(t *testing.T) {
	if !ValidGitHubUsername("demo-hash") || !ValidGitHubUsername("octocat123") {
		t.Fatal("valid usernames rejected")
	}
	if ValidGitHubUsername("a@b.com") || ValidGitHubUsername("bad user") || ValidGitHubUsername("") {
		t.Fatal("invalid usernames accepted")
	}
}
