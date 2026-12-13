package upstreamlog

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
)

type testTransport func(*http.Request) (*http.Response, error)

func (f testTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buffer bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buffer, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return &buffer
}

func TestDoLogsCredentialFieldsWithoutSecrets(t *testing.T) {
	logs := captureLogs(t)
	credential := `{"auth_method":"consumer","unified":true,"id_token_email":"private@example.test","token":{"access_token":"access-secret","refresh_token":"refresh-secret","token_type":"Bearer","expiry":"2099-01-01T00:00:00Z"}}`
	body, err := json.Marshal(map[string]any{
		"provider": "agy", "auth_json": json.RawMessage(credential), "cpa_auth_json": credential,
		"proxy_url": "http://proxy-user:proxy-secret@example.test:8080", "remark": "private-note",
		"password": "password-secret", "enc_adc_config": `{"encrypted":"encrypted-secret"}`,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := WithJobID(WithRequestID(context.Background(), "incoming-request"), "submit-job")
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, "https://supplier.test/accounts/123?token=query-secret", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("Authorization", "Bearer header-secret")
	req.Header.Set("Cookie", "session=cookie-secret")
	client := &http.Client{Transport: testTransport(func(req *http.Request) (*http.Response, error) {
		defer req.Body.Close()
		got, err := io.ReadAll(req.Body)
		if err != nil || !bytes.Equal(body, got) {
			t.Fatalf("request body was modified: %s, %v", got, err)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("response-secret"))}, nil
	})}
	resp, err := Do(client, req, "supplier_web")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	var event struct {
		Message   string                     `json:"msg"`
		Status    int                        `json:"status"`
		Path      string                     `json:"path"`
		RequestID string                     `json:"request_id"`
		JobID     string                     `json:"job_id"`
		Body      map[string]json.RawMessage `json:"request_body"`
		Query     map[string]string          `json:"query"`
	}
	if err := json.Unmarshal(logs.Bytes(), &event); err != nil {
		t.Fatal(err)
	}
	if event.Message != "upstream_http" || event.Status != 200 || event.Path != "/accounts/123" ||
		event.RequestID != "incoming-request" || event.JobID != "submit-job" || event.Query["token"] != masked {
		t.Fatalf("unexpected event: %s", logs)
	}
	want := `{"auth_method":"consumer","id_token_email":"***","token":{"access_token":"***","expiry":"2099-01-01T00:00:00Z","refresh_token":"***","token_type":"Bearer"},"unified":true}`
	for _, key := range []string{"auth_json", "cpa_auth_json"} {
		if got := string(event.Body[key]); got != want {
			t.Errorf("%s = %s, want %s", key, got, want)
		}
	}
	for _, secret := range []string{"private@example.test", "access-secret", "refresh-secret", "proxy-user", "proxy-secret",
		"private-note", "password-secret", "encrypted-secret", "query-secret", "header-secret", "cookie-secret", "response-secret"} {
		if strings.Contains(logs.String(), secret) {
			t.Errorf("log leaked %q", secret)
		}
	}
}

func TestDoLogsOAuthFormAndTransportFailure(t *testing.T) {
	logs := captureLogs(t)
	req, err := http.NewRequest(http.MethodPost, "https://oauth.test/token", strings.NewReader("grant_type=authorization_code&code=code-secret&client_secret=client-secret"))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	transportErr := errors.New("upstream error with error-secret")
	client := &http.Client{Transport: testTransport(func(req *http.Request) (*http.Response, error) {
		req.Body.Close()
		return nil, transportErr
	})}
	if _, err := Do(client, req, "agy_oauth"); !errors.Is(err, transportErr) {
		t.Fatalf("error=%v", err)
	}
	for _, part := range []string{`"status":0`, `"error_kind":"transport_error"`, `"code":"***"`, `"client_secret":"***"`, `"grant_type":"***"`} {
		if !strings.Contains(logs.String(), part) {
			t.Errorf("missing %s in %s", part, logs)
		}
	}
	if strings.Contains(logs.String(), "-secret") {
		t.Fatalf("log leaked a value: %s", logs)
	}
}

func TestDoLogsRedirectWithoutChallengeURL(t *testing.T) {
	logs := captureLogs(t)
	client := &http.Client{Transport: testTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.Path == "/start" {
			return &http.Response{
				StatusCode: http.StatusFound,
				Header:     http.Header{"Location": []string{"https://login.test/challenge-secret?query-secret"}},
				Body:       http.NoBody,
			}, nil
		}
		return &http.Response{StatusCode: http.StatusForbidden, Body: http.NoBody}, nil
	})}
	req, err := http.NewRequest(http.MethodGet, "https://supplier.test/start", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := Do(client, req, "supplier_web")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 403 || !strings.Contains(logs.String(), `"status":302`) ||
		!strings.Contains(logs.String(), `"host":"login.test","path":"***","status":403`) ||
		strings.Contains(logs.String(), "-secret") {
		t.Fatalf("unexpected redirect events: %s", logs)
	}
}
