package app

import (
	"testing"
	"time"
)

func TestValidateAgyAuthFields(t *testing.T) {
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	auth := map[string]any{
		"auth_method": "consumer", "unified": true, "id_token_email": "u@example.test",
		"token": map[string]any{
			"access_token": "at", "refresh_token": "rt", "token_type": "Bearer",
			"expiry": now.Add(time.Hour).Format(time.RFC3339Nano),
		},
	}
	if problems := validateAgyAuthFieldsAt(auth, now); len(problems) != 0 {
		t.Fatalf("unexpected: %v", problems)
	}
	delete(auth, "auth_method")
	if problems := validateAgyAuthFieldsAt(auth, now); len(problems) == 0 {
		t.Fatal("expected auth_method required")
	}

	// RT shorthand: {"refresh_token":"..."}
	rtAuth := map[string]any{"refresh_token": "1//example-rt"}
	if problems := validateAgyAuthFieldsAt(rtAuth, now); len(problems) != 0 {
		t.Fatalf("unexpected RT shorthand error: %v", problems)
	}
	if problems := validateAgyAuthFieldsAt(map[string]any{"refresh_token": "   "}, now); len(problems) == 0 {
		t.Fatal("expected empty refresh_token to fail")
	}

	// Full CLI JSON with past expiry RFC3339 is accepted because upstream refreshes via refresh_token.
	cliAuth := map[string]any{
		"auth_method":    "consumer",
		"id_token_email": "demo@example.com",
		"token": map[string]any{
			"access_token":  "at",
			"token_type":    "Bearer",
			"refresh_token": "rt",
			"expiry":        now.Add(-24 * time.Hour).Format(time.RFC3339),
		},
	}
	if problems := validateAgyAuthFieldsAt(cliAuth, now); len(problems) != 0 {
		t.Fatalf("unexpected CLI JSON error: %v", problems)
	}
}

func TestOauthProviderKey(t *testing.T) {
	if oauthProviderKey("agy") != "agy" || oauthProviderKey("") != "claude" {
		t.Fatal("provider key")
	}
}
