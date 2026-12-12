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
}

func TestOauthProviderKey(t *testing.T) {
	if oauthProviderKey("agy") != "agy" || oauthProviderKey("") != "claude" {
		t.Fatal("provider key")
	}
}
