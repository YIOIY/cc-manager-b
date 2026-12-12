// Package agyoauth implements the Google OAuth PKCE flow used by the
// Antigravity / AGY CLI. Endpoints mirror the official CLI (redirect
// https://antigravity.google/oauth-callback). The client secret is never
// hardcoded; operators must set CC_MANAGER_AGY_OAUTH_CLIENT_SECRET.
package agyoauth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	DefaultClientID = "1071006060591-tmhssin2h21lcre235vtolojh4g403ep.apps.googleusercontent.com"
	RedirectURL     = "https://antigravity.google/oauth-callback"
)

// Endpoint URLs are package vars so tests can point them at local fixtures.
var (
	authorizeURL = "https://accounts.google.com/o/oauth2/v2/auth"
	tokenURL     = "https://oauth2.googleapis.com/token"
	userInfoURL  = "https://www.googleapis.com/oauth2/v1/userinfo"
)

// Scopes match the official AGY CLI consumer login.
var Scopes = []string{
	"openid",
	"https://www.googleapis.com/auth/userinfo.email",
	"https://www.googleapis.com/auth/userinfo.profile",
	"https://www.googleapis.com/auth/cloud-platform",
	"https://www.googleapis.com/auth/cclog",
	"https://www.googleapis.com/auth/experimentsandconfigs",
	"https://www.googleapis.com/auth/aicode",
}

type Pending struct {
	State, Verifier, URL string
}

func ClientID() string {
	for _, key := range []string{"CC_MANAGER_AGY_OAUTH_CLIENT_ID", "ANTIGRAVITY_OAUTH_CLIENT_ID", "AGY_AUTH_CLIENT_ID"} {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			return v
		}
	}
	return DefaultClientID
}

func ClientSecret() string {
	for _, key := range []string{"CC_MANAGER_AGY_OAUTH_CLIENT_SECRET", "ANTIGRAVITY_OAUTH_CLIENT_SECRET", "AGY_AUTH_CLIENT_SECRET"} {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			return v
		}
	}
	return ""
}

func NewPending() (Pending, error) {
	random := func() (string, error) {
		b := make([]byte, 32)
		_, err := rand.Read(b)
		return base64.RawURLEncoding.EncodeToString(b), err
	}
	state, err := random()
	if err != nil {
		return Pending{}, err
	}
	verifier, err := random()
	if err != nil {
		return Pending{}, err
	}
	hash := sha256.Sum256([]byte(verifier))
	q := url.Values{
		"client_id":             {ClientID()},
		"redirect_uri":          {RedirectURL},
		"response_type":         {"code"},
		"scope":                 {strings.Join(Scopes, " ")},
		"state":                 {state},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(hash[:])},
		"code_challenge_method": {"S256"},
		"access_type":           {"offline"},
		"prompt":                {"consent"},
	}
	return Pending{State: state, Verifier: verifier, URL: authorizeURL + "?" + q.Encode()}, nil
}

// ParseResult accepts a bare authorization code or the full callback URL
// shown by https://antigravity.google/oauth-callback. Pasted URLs are parsed
// locally and never fetched.
func ParseResult(raw, expectedState string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("请粘贴 AGY 授权码或完整回调地址")
	}
	code, state := raw, ""
	if strings.Contains(raw, "://") || strings.HasPrefix(raw, "?") {
		u, err := parseCallback(raw)
		if err != nil {
			return "", err
		}
		if errParam := u.Query().Get("error"); errParam != "" {
			return "", errors.New("授权未完成，请重新打开链接并允许授权")
		}
		if len(u.Query()["code"]) != 1 {
			return "", errors.New("回调地址缺少授权码")
		}
		code = u.Query().Get("code")
		state = u.Query().Get("state")
	} else if strings.Contains(raw, "#") {
		parts := strings.SplitN(raw, "#", 2)
		if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
			return "", errors.New("授权结果格式不正确")
		}
		code, state = parts[0], parts[1]
	}
	if state != "" && subtle.ConstantTimeCompare([]byte(state), []byte(expectedState)) != 1 {
		return "", errors.New("授权结果与当前链接不匹配，请使用本次生成的链接")
	}
	if code == "" || len(code) > 4096 || strings.ContainsAny(code, " \t\r\n") {
		return "", errors.New("授权码为空或格式不正确")
	}
	return code, nil
}

func parseCallback(raw string) (*url.URL, error) {
	if strings.HasPrefix(raw, "?") {
		return url.Parse(RedirectURL + raw)
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, errors.New("请粘贴 AGY 授权码或完整回调地址")
	}
	host := strings.ToLower(u.Hostname())
	if u.Scheme != "https" || host != "antigravity.google" || u.Path != "/oauth-callback" || u.User != nil {
		return nil, errors.New("请粘贴 antigravity.google 授权回调地址或授权码")
	}
	return u, nil
}

type Result struct {
	Auth     map[string]any `json:"auth_json"`
	Email    string         `json:"email,omitempty"`
	Expiry   string         `json:"expiry,omitempty"`
	Warnings []string       `json:"warnings"`
}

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
			return fmt.Sprintf("AGY 授权请求被网络出口拦截（HTTP %d）", e.Status)
		}
		return fmt.Sprintf("AGY 授权服务拒绝访问（HTTP %d）", e.Status)
	case http.StatusTooManyRequests:
		return fmt.Sprintf("AGY 授权服务暂时限流（HTTP %d）", e.Status)
	default:
		return fmt.Sprintf("AGY 授权服务返回 HTTP %d", e.Status)
	}
}

func AsStatusError(err error) (*StatusError, bool) {
	// IncompleteUserInfo is the primary outcome after a spent code; do not
	// pierce it to the userinfo Cause (would mis-classify retries).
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
	return "AGY 授权数据无效或已过期，请重新授权"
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

type tokenResponse struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
	Type    string `json:"token_type"`
	Expires int64  `json:"expires_in"`
	IDToken string `json:"id_token"`
}

type userInfo struct {
	Email string `json:"email"`
}

// IncompleteUserInfoError means the authorization code was already spent and
// tokens were obtained, but the email/profile step failed. Callers must cache
// Partial and retry CompleteUserInfo instead of asking the user for a new code.
type IncompleteUserInfoError struct {
	Partial Result
	Cause   error
}

func (e *IncompleteUserInfoError) Error() string {
	if e.Cause != nil {
		return e.Cause.Error()
	}
	return "AGY 用户信息获取失败，请稍后重试（无需重新授权）"
}

func (e *IncompleteUserInfoError) Unwrap() error { return e.Cause }

func AsIncompleteUserInfo(err error) (*IncompleteUserInfoError, bool) {
	var ie *IncompleteUserInfoError
	if errors.As(err, &ie) {
		return ie, true
	}
	return nil, false
}

// Exchange trades the authorization code for tokens and builds the supplier
// auth_json. Client secret must be configured via environment.
func Exchange(ctx context.Context, client *http.Client, code, verifier string) (Result, error) {
	secret := ClientSecret()
	if secret == "" {
		return Result{}, errors.New("未配置 AGY OAuth Client Secret（CC_MANAGER_AGY_OAUTH_CLIENT_SECRET）")
	}
	form := url.Values{
		"client_id":     {ClientID()},
		"client_secret": {secret},
		"code":          {code},
		"code_verifier": {verifier},
		"grant_type":    {"authorization_code"},
		"redirect_uri":  {RedirectURL},
	}
	var tokens tokenResponse
	if err := formRequest(ctx, client, tokenURL, "token", form, &tokens); err != nil {
		return Result{}, err
	}
	if tokens.Access == "" || tokens.Refresh == "" || tokens.Expires <= 0 {
		return Result{}, &ResponseError{Op: "token"}
	}
	partial := buildTokenResult(tokens)
	result, err := attachUserEmail(ctx, client, partial, tokens.Access)
	if err != nil {
		return Result{}, &IncompleteUserInfoError{Partial: partial, Cause: err}
	}
	return result, nil
}

// CompleteUserInfo finishes a Partial result left by IncompleteUserInfoError.
func CompleteUserInfo(ctx context.Context, client *http.Client, partial Result) (Result, error) {
	token, _ := partial.Auth["token"].(map[string]any)
	access, _ := token["access_token"].(string)
	if access == "" {
		return Result{}, &ResponseError{Op: "token"}
	}
	return attachUserEmail(ctx, client, partial, access)
}

func buildTokenResult(tokens tokenResponse) Result {
	expiry := time.Now().UTC().Add(time.Duration(tokens.Expires) * time.Second).Format(time.RFC3339Nano)
	tokenType := tokens.Type
	if tokenType == "" {
		tokenType = "Bearer"
	}
	tokenObj := map[string]any{
		"access_token":  tokens.Access,
		"token_type":    tokenType,
		"refresh_token": tokens.Refresh,
		"expiry":        expiry,
		"expires_in":    tokens.Expires,
	}
	auth := map[string]any{
		"auth_method": "consumer",
		"unified":     true,
		"token":       tokenObj,
	}
	if tokens.IDToken != "" {
		auth["id_token"] = tokens.IDToken
	}
	return Result{Auth: auth, Expiry: expiry}
}

func attachUserEmail(ctx context.Context, client *http.Client, partial Result, accessToken string) (Result, error) {
	email := ""
	var info userInfo
	userErr := getJSON(ctx, client, userInfoURL+"?alt=json", accessToken, "userinfo", &info)
	if userErr == nil {
		email = strings.TrimSpace(info.Email)
	}
	if email == "" {
		if idToken, _ := partial.Auth["id_token"].(string); idToken != "" {
			email = emailFromIDToken(idToken)
		}
	}
	if email == "" {
		if userErr != nil {
			return Result{}, userErr
		}
		return Result{}, &ResponseError{Op: "userinfo"}
	}
	out := cloneResult(partial)
	out.Email = email
	out.Auth["id_token_email"] = email
	if userErr != nil {
		out.Warnings = append(out.Warnings, "userinfo 暂不可用，已从 id_token 解析邮箱")
	}
	return out, nil
}

func cloneResult(in Result) Result {
	raw, _ := json.Marshal(in.Auth)
	auth := map[string]any{}
	_ = json.Unmarshal(raw, &auth)
	return Result{Auth: auth, Email: in.Email, Expiry: in.Expiry, Warnings: append([]string{}, in.Warnings...)}
}

// emailFromIDToken reads the unverified JWT payload email claim. The token was
// just issued by Google's token endpoint over the task proxy; we only need the
// mailbox identity when userinfo is temporarily unavailable.
func emailFromIDToken(idToken string) string {
	parts := strings.Split(idToken, ".")
	if len(parts) < 2 {
		return ""
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ""
	}
	var claims struct {
		Email string `json:"email"`
	}
	if json.Unmarshal(payload, &claims) != nil {
		return ""
	}
	return strings.TrimSpace(claims.Email)
}

func formRequest(ctx context.Context, client *http.Client, endpoint, op string, form url.Values, out any) error {
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return errors.New("授权请求无法创建")
	}
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return observeResponse(ctx, client, r, op, func(res *http.Response) error {
		return decodeJSONBody(res, op, out)
	})
}

func getJSON(ctx context.Context, client *http.Client, endpoint, token, op string, out any) error {
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return errors.New("授权请求无法创建")
	}
	r.Header.Set("Authorization", "Bearer "+token)
	return observeResponse(ctx, client, r, op, func(res *http.Response) error {
		return decodeJSONBody(res, op, out)
	})
}

func decodeJSONBody(res *http.Response, op string, out any) error {
	if res.StatusCode != http.StatusOK {
		se := &StatusError{Op: op, Status: res.StatusCode}
		if op == "token" && (res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden) {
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

// Reachable probes the token endpoint through the session's HTTP client.
func Reachable(ctx context.Context, client *http.Client) error {
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader("grant_type=authorization_code"))
	if err != nil {
		return errors.New("授权探测请求无法创建")
	}
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return observeResponse(ctx, client, r, "reach", func(res *http.Response) error {
		// Google answers token errors as JSON; non-JSON is interception.
		page, readErr := io.ReadAll(io.LimitReader(res.Body, (64<<10)+1))
		if readErr != nil || len(page) == 0 || len(page) > 64<<10 {
			return &StatusError{Op: "reach", Status: res.StatusCode, Intercepted: true}
		}
		if !json.Valid(page) && res.StatusCode != http.StatusOK {
			return &StatusError{Op: "reach", Status: res.StatusCode, Intercepted: true}
		}
		if res.StatusCode == http.StatusTooManyRequests {
			return &StatusError{Op: "reach", Status: res.StatusCode}
		}
		// 400 invalid_request / invalid_client still proves reachability.
		if res.StatusCode >= 500 {
			return &StatusError{Op: "reach", Status: res.StatusCode}
		}
		return nil
	})
}
