package agyoauth

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParseResultAcceptsCallbackAndCode(t *testing.T) {
	state := "abcSTATE"
	code, err := ParseResult("https://antigravity.google/oauth-callback?state="+state+"&code=authcode1", state)
	if err != nil || code != "authcode1" {
		t.Fatalf("callback: code=%q err=%v", code, err)
	}
	code, err = ParseResult("authcode2#"+state, state)
	if err != nil || code != "authcode2" {
		t.Fatalf("hash form: code=%q err=%v", code, err)
	}
	code, err = ParseResult("bare-code-only", state)
	if err != nil || code != "bare-code-only" {
		t.Fatalf("bare: code=%q err=%v", code, err)
	}
	if _, err = ParseResult("https://antigravity.google/oauth-callback?state=other&code=x", state); err == nil {
		t.Fatal("expected state mismatch")
	}
	if _, err = ParseResult("https://evil.example/oauth-callback?code=x&state="+state, state); err == nil {
		t.Fatal("expected host rejection")
	}
}

func TestExchangeBuildsLockedAuthJSON(t *testing.T) {
	t.Setenv("CC_MANAGER_AGY_OAUTH_CLIENT_SECRET", "test-secret")
	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.Form.Get("client_secret") != "test-secret" || r.Form.Get("code_verifier") == "" {
			http.Error(w, "bad", 400)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "at", "refresh_token": "rt", "token_type": "Bearer", "expires_in": 3600,
		})
	})
	mux.HandleFunc("/userinfo", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"email": "user@example.test"})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	oldToken, oldInfo := tokenURL, userInfoURL
	tokenURL, userInfoURL = srv.URL+"/token", srv.URL+"/userinfo"
	defer func() { tokenURL, userInfoURL = oldToken, oldInfo }()

	pending, err := NewPending()
	if err != nil {
		t.Fatal(err)
	}
	result, err := Exchange(t.Context(), srv.Client(), "auth-code", pending.Verifier)
	if err != nil {
		t.Fatal(err)
	}
	if result.Email != "user@example.test" {
		t.Fatalf("email=%q", result.Email)
	}
	if result.Auth["auth_method"] != "consumer" || result.Auth["unified"] != true {
		t.Fatalf("auth=%v", result.Auth)
	}
	token, _ := result.Auth["token"].(map[string]any)
	if token["access_token"] != "at" || token["refresh_token"] != "rt" || token["token_type"] != "Bearer" {
		t.Fatalf("token=%v", token)
	}
	raw, _ := json.Marshal(result.Auth)
	if !strings.Contains(string(raw), `"unified":true`) {
		t.Fatalf("missing unified: %s", raw)
	}
}

func TestClientSecretNotHardcoded(t *testing.T) {
	t.Setenv("CC_MANAGER_AGY_OAUTH_CLIENT_SECRET", "")
	t.Setenv("ANTIGRAVITY_OAUTH_CLIENT_SECRET", "")
	t.Setenv("AGY_AUTH_CLIENT_SECRET", "")
	if ClientSecret() != "" {
		t.Fatal("secret must come from environment only")
	}
}

func TestTransportErrorDoesNotPierceIncompleteUserInfo(t *testing.T) {
	wrapped := &IncompleteUserInfoError{
		Partial: Result{Email: ""},
		Cause:   &TransportError{Op: "userinfo", BeforeWrite: true},
	}
	if te, ok := AsTransportError(wrapped); ok {
		t.Fatalf("IncompleteUserInfo must not look like TransportError: %+v", te)
	}
	if se, ok := AsStatusError(wrapped); ok {
		t.Fatalf("IncompleteUserInfo must not look like StatusError: %+v", se)
	}
	inc, ok := AsIncompleteUserInfo(wrapped)
	if !ok || inc.Cause == nil {
		t.Fatalf("want IncompleteUserInfo with cause, got ok=%v err=%v", ok, wrapped)
	}
	if te, ok := AsTransportError(inc.Cause); !ok || !te.BeforeWrite || te.Op != "userinfo" {
		t.Fatalf("cause should still be TransportError: ok=%v te=%+v", ok, te)
	}
}

func TestExchangeKeepsTokensWhenUserInfoFails(t *testing.T) {
	t.Setenv("CC_MANAGER_AGY_OAUTH_CLIENT_SECRET", "test-secret")
	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "at-keep", "refresh_token": "rt-keep", "token_type": "Bearer", "expires_in": 3600,
		})
	})
	mux.HandleFunc("/userinfo", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "upstream", http.StatusBadGateway)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	oldToken, oldInfo := tokenURL, userInfoURL
	tokenURL, userInfoURL = srv.URL+"/token", srv.URL+"/userinfo"
	defer func() { tokenURL, userInfoURL = oldToken, oldInfo }()

	pending, err := NewPending()
	if err != nil {
		t.Fatal(err)
	}
	_, err = Exchange(t.Context(), srv.Client(), "auth-code", pending.Verifier)
	inc, ok := AsIncompleteUserInfo(err)
	if !ok {
		t.Fatalf("want IncompleteUserInfoError, got %v", err)
	}
	token, _ := inc.Partial.Auth["token"].(map[string]any)
	if token["access_token"] != "at-keep" || token["refresh_token"] != "rt-keep" {
		t.Fatalf("tokens not preserved: %v", token)
	}

	// Retry profile after userinfo recovers.
	mux.HandleFunc("/userinfo-ok", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"email": "recovered@example.test"})
	})
	userInfoURL = srv.URL + "/userinfo-ok"
	// Replace the failing handler by pointing CompleteUserInfo at a good URL.
	got, err := CompleteUserInfo(t.Context(), srv.Client(), inc.Partial)
	if err != nil {
		t.Fatal(err)
	}
	if got.Email != "recovered@example.test" {
		t.Fatalf("email=%q", got.Email)
	}
}

func TestEmailFromIDTokenFallback(t *testing.T) {
	payload := base64.RawURLEncoding.EncodeToString([]byte(`{"email":"jwt@example.test"}`))
	idToken := "hdr." + payload + ".sig"
	if got := emailFromIDToken(idToken); got != "jwt@example.test" {
		t.Fatalf("got %q", got)
	}
}
