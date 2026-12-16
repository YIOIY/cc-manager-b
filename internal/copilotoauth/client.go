// Package copilotoauth implements the GitHub OAuth Device Flow used to obtain
// Copilot credentials (type=github_oauth, oauth_token, expected_login,
// expected_plan). All requests travel through the session's proxy client.
package copilotoauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultClientID = "Iv1.b507a08c87ecfe98"
	DefaultScope    = "read:user"
	minPollInterval = 5
)

// Endpoint URLs are package vars so unit tests can point them at local fixtures.
var (
	deviceCodeURL  = "https://github.com/login/device/code"
	accessTokenURL = "https://github.com/login/oauth/access_token"
	userURL        = "https://api.github.com/user"
	copilotUserURL = "https://api.github.com/copilot_internal/user"
)

func ClientID() string {
	for _, key := range []string{"CC_MANAGER_COPILOT_OAUTH_CLIENT_ID", "COPILOT_OAUTH_CLIENT_ID"} {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			return v
		}
	}
	return DefaultClientID
}

func Scope() string {
	if v := strings.TrimSpace(os.Getenv("CC_MANAGER_COPILOT_OAUTH_SCOPE")); v != "" {
		return v
	}
	return DefaultScope
}

// Pending describes an active GitHub Device Flow authorization session.
type Pending struct {
	DeviceCode              string
	UserCode                string
	VerificationURI         string
	VerificationURIComplete string
	Interval                int
	ExpiresAt               time.Time
}

// Result is the server-side Copilot authorization outcome.
type Result struct {
	Login    string
	Email    string
	Plan     string
	Auth     map[string]any
	Warnings []string
}

// PollOutcome reports a single poll against GitHub's device token endpoint.
type PollOutcome struct {
	Status   string // "pending" or "authorized"
	Interval int
	Result   *Result
}

type StatusError struct {
	Op          string
	Status      int
	RetryAfter  time.Duration
	Intercepted bool
}

func (e *StatusError) Error() string {
	if e.Status == http.StatusUnauthorized || e.Status == http.StatusForbidden {
		if e.Intercepted {
			return fmt.Sprintf("Copilot 授权请求被网络出口拦截（HTTP %d）", e.Status)
		}
		return fmt.Sprintf("Copilot 授权服务拒绝访问（HTTP %d）", e.Status)
	}
	if e.Status == http.StatusTooManyRequests {
		return fmt.Sprintf("Copilot 授权服务暂时限流（HTTP %d）", e.Status)
	}
	return fmt.Sprintf("Copilot 授权服务返回 HTTP %d", e.Status)
}

func AsStatusError(err error) (*StatusError, bool) {
	if _, incomplete := AsIncompleteUserInfo(err); incomplete {
		return nil, false
	}
	var se *StatusError
	if errors.As(err, &se) {
		return se, true
	}
	return nil, false
}

type ResponseError struct{ Op string }

func (e *ResponseError) Error() string {
	return "Copilot 授权返回数据无效，请重新发起授权"
}

func AsResponseError(err error) (*ResponseError, bool) {
	if _, incomplete := AsIncompleteUserInfo(err); incomplete {
		return nil, false
	}
	var re *ResponseError
	if errors.As(err, &re) {
		return re, true
	}
	return nil, false
}

// DeviceFlowError captures terminal OAuth Device Flow errors returned by GitHub.
type DeviceFlowError struct {
	Code        string
	Description string
}

func (e *DeviceFlowError) Error() string {
	switch e.Code {
	case "expired_token":
		return "设备授权码已过期，请重新生成授权码"
	case "access_denied":
		return "已在 GitHub 取消授权，请重新发起授权"
	case "incorrect_device_code":
		return "设备授权会话无效，请重新发起授权"
	default:
		if strings.TrimSpace(e.Description) != "" {
			return e.Description
		}
		return "Copilot 设备授权失败（" + e.Code + "）"
	}
}

func AsDeviceFlowError(err error) (*DeviceFlowError, bool) {
	var de *DeviceFlowError
	if errors.As(err, &de) {
		return de, true
	}
	return nil, false
}

// IncompleteUserInfoError means the GitHub OAuth token was already issued
// (spending the device code), but fetching the GitHub profile failed. Callers
// must cache Partial and retry CompleteUserInfo instead of re-polling token.
type IncompleteUserInfoError struct {
	Partial Result
	Cause   error
}

func (e *IncompleteUserInfoError) Error() string {
	if e.Cause != nil {
		return e.Cause.Error()
	}
	return "GitHub 用户信息获取失败，请稍后重试（无需重新授权）"
}

func (e *IncompleteUserInfoError) Unwrap() error { return e.Cause }

func AsIncompleteUserInfo(err error) (*IncompleteUserInfoError, bool) {
	var ie *IncompleteUserInfoError
	if errors.As(err, &ie) {
		return ie, true
	}
	return nil, false
}

type deviceCodeResponse struct {
	DeviceCode              string `json:"device_code"`
	UserCode                string `json:"user_code"`
	VerificationURI         string `json:"verification_uri"`
	VerificationURIComplete string `json:"verification_uri_complete"`
	ExpiresIn               int    `json:"expires_in"`
	Interval                int    `json:"interval"`
	Error                   string `json:"error"`
	ErrorDescription        string `json:"error_description"`
}

type deviceTokenResponse struct {
	AccessToken      string `json:"access_token"`
	TokenType        string `json:"token_type"`
	Scope            string `json:"scope"`
	Interval         int    `json:"interval"`
	Error            string `json:"error"`
	ErrorDescription string `json:"error_description"`
}

type githubUser struct {
	Login string `json:"login"`
	Email string `json:"email"`
}

type copilotUser struct {
	CopilotPlan   string `json:"copilot_plan"`
	SKU           string `json:"sku"`
	AccessTypeSKU string `json:"access_type_sku"`
}

// StartDeviceFlow asks GitHub for a new device_code and user_code pair.
func StartDeviceFlow(ctx context.Context, client *http.Client) (Pending, error) {
	form := url.Values{
		"client_id": {ClientID()},
		"scope":     {Scope()},
	}
	var resp deviceCodeResponse
	if err := formRequest(ctx, client, deviceCodeURL, "device_code", form, &resp); err != nil {
		return Pending{}, err
	}
	if resp.Error != "" {
		return Pending{}, &DeviceFlowError{Code: resp.Error, Description: resp.ErrorDescription}
	}
	if strings.TrimSpace(resp.DeviceCode) == "" || strings.TrimSpace(resp.UserCode) == "" || strings.TrimSpace(resp.VerificationURI) == "" {
		return Pending{}, &ResponseError{Op: "device_code"}
	}
	interval := resp.Interval
	if interval < minPollInterval {
		interval = minPollInterval
	}
	expiresIn := resp.ExpiresIn
	if expiresIn <= 0 {
		expiresIn = 900
	}
	return Pending{
		DeviceCode:              strings.TrimSpace(resp.DeviceCode),
		UserCode:                strings.TrimSpace(resp.UserCode),
		VerificationURI:         strings.TrimSpace(resp.VerificationURI),
		VerificationURIComplete: strings.TrimSpace(resp.VerificationURIComplete),
		Interval:                interval,
		ExpiresAt:               time.Now().UTC().Add(time.Duration(expiresIn) * time.Second),
	}, nil
}

// PollToken checks whether the user finished authorizing the device code.
// Pending and slow_down responses return Status="pending" without error.
func PollToken(ctx context.Context, client *http.Client, pending Pending) (PollOutcome, error) {
	interval := pending.Interval
	if interval < minPollInterval {
		interval = minPollInterval
	}
	form := url.Values{
		"client_id":   {ClientID()},
		"device_code": {pending.DeviceCode},
		"grant_type":  {"urn:ietf:params:oauth:grant-type:device_code"},
	}
	var resp deviceTokenResponse
	if err := formRequest(ctx, client, accessTokenURL, "token", form, &resp); err != nil {
		return PollOutcome{}, err
	}
	switch resp.Error {
	case "":
		// fall through to access_token check
	case "authorization_pending":
		return PollOutcome{Status: "pending", Interval: interval}, nil
	case "slow_down":
		next := resp.Interval
		if next <= interval {
			next = interval + 5
		}
		return PollOutcome{Status: "pending", Interval: next}, nil
	default:
		return PollOutcome{}, &DeviceFlowError{Code: resp.Error, Description: resp.ErrorDescription}
	}
	token := strings.TrimSpace(resp.AccessToken)
	if token == "" {
		return PollOutcome{}, &ResponseError{Op: "token"}
	}
	partial := Result{
		Auth: map[string]any{
			"type":        "github_oauth",
			"oauth_token": token,
		},
	}
	result, err := FetchIdentity(ctx, client, partial)
	if err != nil {
		return PollOutcome{}, &IncompleteUserInfoError{Partial: partial, Cause: err}
	}
	return PollOutcome{Status: "authorized", Interval: interval, Result: &result}, nil
}

// CompleteUserInfo retries GitHub profile/plan lookup for an already-issued token.
func CompleteUserInfo(ctx context.Context, client *http.Client, partial Result) (Result, error) {
	return FetchIdentity(ctx, client, partial)
}

// FetchIdentity populates expected_login (required) and expected_plan (best-effort)
// from GitHub APIs using the already-obtained oauth_token.
func FetchIdentity(ctx context.Context, client *http.Client, partial Result) (Result, error) {
	token, _ := partial.Auth["oauth_token"].(string)
	token = strings.TrimSpace(token)
	if token == "" {
		return Result{}, &ResponseError{Op: "token"}
	}
	var user githubUser
	if err := getJSON(ctx, client, userURL, "Bearer "+token, "userinfo", &user); err != nil {
		return Result{}, err
	}
	login := strings.TrimSpace(user.Login)
	if login == "" {
		return Result{}, &ResponseError{Op: "userinfo"}
	}
	out := cloneResult(partial)
	out.Login = login
	out.Email = strings.TrimSpace(user.Email)
	out.Auth["type"] = "github_oauth"
	out.Auth["oauth_token"] = token
	out.Auth["expected_login"] = login

	// Best-effort Copilot plan detection: failure must not block onboarding,
	// because the operator also selects the supplier plan in step 2.
	var cuser copilotUser
	if err := getCopilotJSON(ctx, client, copilotUserURL, token, "copilot_user", &cuser); err == nil {
		if detected := detectPlan(cuser); detected != "" {
			out.Plan = detected
			out.Auth["expected_plan"] = detected
		}
	}
	return out, nil
}

func detectPlan(c copilotUser) string {
	for _, candidate := range []string{c.CopilotPlan, c.SKU, c.AccessTypeSKU} {
		if v := strings.TrimSpace(candidate); v != "" {
			return v
		}
	}
	return ""
}

func cloneResult(in Result) Result {
	raw, _ := json.Marshal(in.Auth)
	auth := map[string]any{}
	_ = json.Unmarshal(raw, &auth)
	return Result{
		Login:    in.Login,
		Email:    in.Email,
		Plan:     in.Plan,
		Auth:     auth,
		Warnings: append([]string{}, in.Warnings...),
	}
}

func formRequest(ctx context.Context, client *http.Client, endpoint, op string, form url.Values, out any) error {
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return errors.New("授权请求无法创建")
	}
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Accept", "application/json")
	return observeResponse(ctx, client, r, op, func(res *http.Response) error {
		return decodeJSONBody(res, op, out)
	})
}

func getJSON(ctx context.Context, client *http.Client, endpoint, authHeader, op string, out any) error {
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return errors.New("授权请求无法创建")
	}
	r.Header.Set("Authorization", authHeader)
	r.Header.Set("Accept", "application/vnd.github+json")
	r.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	return observeResponse(ctx, client, r, op, func(res *http.Response) error {
		return decodeJSONBody(res, op, out)
	})
}

func getCopilotJSON(ctx context.Context, client *http.Client, endpoint, token, op string, out any) error {
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return errors.New("授权请求无法创建")
	}
	r.Header.Set("Authorization", "token "+token)
	r.Header.Set("Accept", "application/json")
	r.Header.Set("Editor-Version", "vscode/1.96.0")
	r.Header.Set("Editor-Plugin-Version", "copilot-chat/0.24.0")
	return observeResponse(ctx, client, r, op, func(res *http.Response) error {
		return decodeJSONBody(res, op, out)
	})
}

func decodeJSONBody(res *http.Response, op string, out any) error {
	if res.StatusCode != http.StatusOK {
		se := &StatusError{Op: op, Status: res.StatusCode, RetryAfter: parseRetryAfter(res.Header.Get("Retry-After"))}
		if (op == "device_code" || op == "token") && (res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden) {
			page, readErr := io.ReadAll(io.LimitReader(res.Body, (64<<10)+1))
			se.Intercepted = readErr == nil && len(page) > 0 && len(page) <= 64<<10 && !json.Valid(page)
		}
		return se
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, (1<<20)+1))
	if err != nil || len(data) > 1<<20 || json.Unmarshal(data, out) != nil {
		return &ResponseError{Op: op}
	}
	return nil
}

func parseRetryAfter(raw string) time.Duration {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	if secs, err := strconv.Atoi(raw); err == nil && secs > 0 {
		return time.Duration(secs) * time.Second
	}
	if at, err := http.ParseTime(raw); err == nil {
		if d := time.Until(at); d > 0 {
			return d
		}
	}
	return 0
}
