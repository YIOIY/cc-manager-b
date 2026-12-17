// Package copilotoauth implements the GitHub OAuth Device Flow used to onboard
// GitHub Copilot accounts. It mirrors the upstream copilot_auth.py script using
// the public GitHub OAuth client ID and verifies both the GitHub login and
// Copilot entitlement plan before returning the 4-field auth_json payload.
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
	"regexp"
	"strconv"
	"strings"
	"time"

	"cc-manager/internal/upstreamlog"
)

const (
	DefaultClientID = "Iv1.b507a08c87ecfe98"
	UserAgent       = "copilot-account-onboarding"
)

// Endpoint URLs are package vars so tests can point them at local fixtures.
var (
	deviceCodeURL           = "https://github.com/login/device/code"
	accessTokenURL          = "https://github.com/login/oauth/access_token"
	userURL                 = "https://api.github.com/user"
	copilotUserURL          = "https://api.github.com/copilot_internal/user"
	expectedVerificationURI = "https://github.com/login/device"
)

var githubUsernamePattern = regexp.MustCompile(`^[A-Za-z0-9-]{1,39}$`)

// ValidGitHubUsername reports whether account matches GitHub's login constraint
// used by copilot_auth.py (no spaces, no @ email address).
func ValidGitHubUsername(account string) bool {
	return githubUsernamePattern.MatchString(strings.TrimSpace(account))
}

func ClientID() string {
	for _, key := range []string{"CC_MANAGER_COPILOT_OAUTH_CLIENT_ID", "COPILOT_OAUTH_CLIENT_ID"} {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			return v
		}
	}
	return DefaultClientID
}

// Pending represents an active GitHub Device Flow authorization challenge.
type Pending struct {
	Account         string    `json:"account"`
	DeviceCode      string    `json:"-"`
	UserCode        string    `json:"user_code"`
	VerificationURI string    `json:"verification_uri"`
	Interval        int       `json:"interval"`
	ExpiresAt       time.Time `json:"expires_at"`
}

// Result holds the verified 4-field Copilot OAuth credential and summary metadata.
type Result struct {
	Auth          map[string]any `json:"auth_json"`
	Account       string         `json:"account"`
	ExpectedPlan  string         `json:"expected_plan"`
	SuggestedPlan string         `json:"suggested_plan"`
	Warnings      []string       `json:"warnings"`
}

// PollOutcome is the result of a single non-blocking poll against GitHub.
type PollOutcome struct {
	Status   string  // "pending" or "ready"
	Interval int     // updated poll interval in seconds
	Result   *Result // non-nil when Status == "ready"
}

var (
	ErrDeviceCodeExpired = errors.New("GitHub 设备授权码已过期，请重新获取")
	ErrAccessDenied      = errors.New("GitHub 授权已取消或被拒绝，请重新获取设备码")
	ErrAccountMismatch   = errors.New("授权的 GitHub 账号与填写的用户名不一致，请核对后重新授权")
	ErrExpiringToken     = errors.New("GitHub 返回了短期刷新令牌，当前通道不支持，未保存凭据")
	ErrPlanUnavailable   = errors.New("无法校验 Copilot 套餐，请核对账号订阅状态后重试")
	ErrFreePlan          = errors.New("当前 GitHub 账号显示为 free，请核对登录账号，等订阅或组织席位生效后重新授权，不要手改套餐值")
)

type StatusError struct {
	Op          string
	Status      int
	RetryAfter  time.Duration
	Intercepted bool
}

func (e *StatusError) Error() string {
	switch e.Status {
	case http.StatusUnauthorized, http.StatusForbidden:
		if e.Intercepted {
			return fmt.Sprintf("GitHub 授权请求被网络出口拦截（HTTP %d）", e.Status)
		}
		return fmt.Sprintf("GitHub 拒绝访问（HTTP %d）", e.Status)
	case http.StatusTooManyRequests:
		return fmt.Sprintf("GitHub 请求过于频繁（HTTP %d），请稍后重试", e.Status)
	default:
		return fmt.Sprintf("GitHub 授权服务返回 HTTP %d", e.Status)
	}
}

func AsStatusError(err error) (*StatusError, bool) {
	var se *StatusError
	if errors.As(err, &se) {
		return se, true
	}
	return nil, false
}

type TransportError struct {
	Op string
}

func (e *TransportError) Error() string {
	return "连接 GitHub 授权服务失败，请检查代理或网络后重试"
}

func AsTransportError(err error) (*TransportError, bool) {
	var te *TransportError
	if errors.As(err, &te) {
		return te, true
	}
	return nil, false
}

type ResponseError struct {
	Op      string
	Message string
}

func (e *ResponseError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return "GitHub 授权响应格式异常，请稍后重试"
}

func AsResponseError(err error) (*ResponseError, bool) {
	var re *ResponseError
	if errors.As(err, &re) {
		return re, true
	}
	return nil, false
}

// SuggestedCatalogPlan maps a GitHub copilot_plan string to the supplier
// catalog plan name (e.g. individual_max -> copilot/individual_max,
// business -> copilot/business, enterprise -> copilot/enterprise,
// individual/pro -> copilot/pro).
func SuggestedCatalogPlan(expectedPlan string) string {
	p := strings.TrimSpace(expectedPlan)
	if p == "" || strings.EqualFold(p, "free") {
		return ""
	}
	lower := strings.ToLower(p)
	if strings.HasPrefix(lower, "copilot/") {
		return p
	}
	switch lower {
	case "individual", "individual_pro", "pro":
		return "copilot/pro"
	default:
		return "copilot/" + p
	}
}

// StartDeviceFlow initiates a GitHub OAuth Device Flow for the given username.
func StartDeviceFlow(ctx context.Context, client *http.Client, account string) (Pending, error) {
	account = strings.TrimSpace(account)
	if !ValidGitHubUsername(account) {
		return Pending{}, errors.New("请填写正确的 GitHub 用户名（仅支持字母、数字和连字符，不填邮箱或昵称）")
	}
	var challenge struct {
		DeviceCode      string `json:"device_code"`
		UserCode        string `json:"user_code"`
		VerificationURI string `json:"verification_uri"`
		ExpiresIn       int    `json:"expires_in"`
		Interval        int    `json:"interval"`
	}
	fields := url.Values{
		"client_id": {ClientID()},
		"scope":     {"read:user"},
	}
	if err := doJSON(ctx, client, http.MethodPost, deviceCodeURL, "device_code", fields, "", &challenge); err != nil {
		return Pending{}, err
	}
	if challenge.DeviceCode == "" || challenge.UserCode == "" {
		return Pending{}, &ResponseError{Op: "device_code", Message: "GitHub 未返回有效的设备授权码"}
	}
	if expectedVerificationURI != "" && challenge.VerificationURI != expectedVerificationURI {
		return Pending{}, &ResponseError{Op: "device_code", Message: "GitHub 返回了异常的设备授权地址"}
	}
	ttl := challenge.ExpiresIn
	if ttl <= 0 {
		ttl = 900
	}
	if ttl > 900 {
		ttl = 900
	}
	interval := challenge.Interval
	if interval < 5 {
		interval = 5
	}
	return Pending{
		Account:         account,
		DeviceCode:      challenge.DeviceCode,
		UserCode:        challenge.UserCode,
		VerificationURI: challenge.VerificationURI,
		Interval:        interval,
		ExpiresAt:       time.Now().UTC().Add(time.Duration(ttl) * time.Second),
	}, nil
}

// PollDeviceToken runs one non-blocking token poll. When GitHub issues a token,
// it verifies the GitHub login and Copilot plan before returning Status="ready".
func PollDeviceToken(ctx context.Context, client *http.Client, pending Pending) (PollOutcome, error) {
	if !pending.ExpiresAt.IsZero() && !time.Now().UTC().Before(pending.ExpiresAt) {
		return PollOutcome{}, ErrDeviceCodeExpired
	}
	interval := pending.Interval
	if interval < 5 {
		interval = 5
	}
	var reply struct {
		AccessToken  string `json:"access_token"`
		TokenType    string `json:"token_type"`
		ExpiresIn    int    `json:"expires_in"`
		RefreshToken string `json:"refresh_token"`
		Error        string `json:"error"`
		ErrorDesc    string `json:"error_description"`
		Interval     int    `json:"interval"`
	}
	fields := url.Values{
		"client_id":   {ClientID()},
		"device_code": {pending.DeviceCode},
		"grant_type":  {"urn:ietf:params:oauth:grant-type:device_code"},
	}
	if err := doJSON(ctx, client, http.MethodPost, accessTokenURL, "token", fields, "", &reply); err != nil {
		return PollOutcome{}, err
	}
	switch reply.Error {
	case "authorization_pending":
		return PollOutcome{Status: "pending", Interval: interval}, nil
	case "slow_down":
		next := interval + 5
		if reply.Interval > next {
			next = reply.Interval
		}
		return PollOutcome{Status: "pending", Interval: next}, nil
	case "expired_token":
		return PollOutcome{}, ErrDeviceCodeExpired
	case "access_denied":
		return PollOutcome{}, ErrAccessDenied
	case "":
		// Continue to verify token.
	default:
		msg := strings.TrimSpace(reply.ErrorDesc)
		if msg == "" {
			msg = reply.Error
		}
		return PollOutcome{}, &ResponseError{Op: "token", Message: "GitHub 授权失败：" + msg}
	}
	token := strings.TrimSpace(reply.AccessToken)
	if token == "" {
		return PollOutcome{}, &ResponseError{Op: "token", Message: "GitHub 授权结束但未返回访问令牌"}
	}
	if reply.ExpiresIn > 0 || strings.TrimSpace(reply.RefreshToken) != "" {
		return PollOutcome{}, ErrExpiringToken
	}

	var identity struct {
		Login string `json:"login"`
	}
	if err := doJSON(ctx, client, http.MethodGet, userURL, "user", nil, token, &identity); err != nil {
		return PollOutcome{}, err
	}
	login := strings.TrimSpace(identity.Login)
	if login == "" || !strings.EqualFold(login, strings.TrimSpace(pending.Account)) {
		return PollOutcome{}, ErrAccountMismatch
	}

	var entitlement struct {
		CopilotPlan string `json:"copilot_plan"`
	}
	if err := doJSON(ctx, client, http.MethodGet, copilotUserURL, "entitlement", nil, token, &entitlement); err != nil {
		return PollOutcome{}, err
	}
	plan := strings.TrimSpace(entitlement.CopilotPlan)
	if plan == "" {
		return PollOutcome{}, ErrPlanUnavailable
	}
	if strings.EqualFold(plan, "free") {
		return PollOutcome{}, ErrFreePlan
	}

	auth := map[string]any{
		"type":           "github_oauth",
		"oauth_token":    token,
		"expected_login": login,
		"expected_plan":  plan,
	}
	return PollOutcome{
		Status:   "ready",
		Interval: interval,
		Result: &Result{
			Auth:          auth,
			Account:       login,
			ExpectedPlan:  plan,
			SuggestedPlan: SuggestedCatalogPlan(plan),
			Warnings:      []string{},
		},
	}, nil
}

func noRedirectClient(base *http.Client) *http.Client {
	if base == nil {
		base = &http.Client{Timeout: 20 * time.Second}
	}
	clone := *base
	clone.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	return &clone
}

func doJSON(ctx context.Context, client *http.Client, method, endpoint, op string, fields url.Values, token string, out any) error {
	var body io.Reader
	if fields != nil {
		body = strings.NewReader(fields.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return &TransportError{Op: op}
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", UserAgent)
	if fields != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := upstreamlog.Do(noRedirectClient(client), req, "copilot_oauth")
	if err != nil {
		return &TransportError{Op: op}
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return &TransportError{Op: op}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		se := &StatusError{
			Op:          op,
			Status:      resp.StatusCode,
			RetryAfter:  parseRetryAfter(resp.Header.Get("Retry-After")),
			Intercepted: !looksLikeJSON(resp.Header.Get("Content-Type"), data),
		}
		return se
	}
	if err := json.Unmarshal(data, out); err != nil {
		return &ResponseError{Op: op}
	}
	return nil
}

func looksLikeJSON(contentType string, body []byte) bool {
	if strings.Contains(strings.ToLower(contentType), "json") {
		return true
	}
	trimmed := strings.TrimSpace(string(body))
	return strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[")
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
