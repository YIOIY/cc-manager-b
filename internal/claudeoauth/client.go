// Package claudeoauth implements the manual-code PKCE flow observed in the
// Claude Code client. These provider endpoints are not a stable public API.
package claudeoauth

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	ClientID    = "9d1c250a-e61b-44d9-88ed-5944d1962f5e"
	RedirectURL = "https://platform.claude.com/oauth/code/callback"
	tokenURL    = "https://platform.claude.com/v1/oauth/token"
	profileURL  = "https://api.anthropic.com/api/oauth/profile"
	rolesURL    = "https://api.anthropic.com/api/oauth/claude_cli/roles"
)

type Pending struct{ State, Verifier, URL string }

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
	q := url.Values{"code": {"true"}, "client_id": {ClientID}, "response_type": {"code"}, "redirect_uri": {RedirectURL},
		"scope": {"user:profile user:inference user:sessions:claude_code"}, "state": {state},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(hash[:])}, "code_challenge_method": {"S256"}}
	return Pending{state, verifier, "https://claude.com/cai/oauth/authorize?" + q.Encode()}, nil
}

// Pasted URLs are parsed locally, never fetched. Bare codes are bound by PKCE
// and the application's authenticated session; supplied state must match.
func ParseResult(raw, expectedState string) (string, error) {
	raw = strings.TrimSpace(raw)
	code, state := raw, ""
	if strings.Contains(raw, "://") {
		u, err := url.Parse(raw)
		if err != nil || u.Scheme != "https" || u.Host != "platform.claude.com" || u.Path != "/oauth/code/callback" || u.User != nil || u.Fragment != "" {
			return "", errors.New("请粘贴 Claude 授权页给出的授权码或完整回调地址")
		}
		q := u.Query()
		if q.Get("error") != "" {
			return "", errors.New("授权未完成，请重新打开链接并允许授权")
		}
		if len(q["code"]) != 1 || len(q["state"]) != 1 {
			return "", errors.New("回调地址缺少授权码或 state")
		}
		code, state = q.Get("code"), q.Get("state")
		if state == "" {
			return "", errors.New("回调地址缺少 state")
		}
	} else if strings.Contains(raw, "#") {
		parts := strings.Split(raw, "#")
		if len(parts) != 2 || parts[1] == "" {
			return "", errors.New("授权结果格式不正确")
		}
		code, state = parts[0], parts[1]
	}
	if state != "" && subtle.ConstantTimeCompare([]byte(state), []byte(expectedState)) != 1 {
		return "", errors.New("授权结果与当前链接不匹配，请使用本次生成的链接")
	}
	if code == "" || len(code) > 4096 || strings.ContainsAny(code, " \t\r\n?#&") {
		return "", errors.New("授权码为空或格式不正确")
	}
	return code, nil
}

type Result struct {
	Auth         map[string]any `json:"auth_json"`
	Plan         string         `json:"plan,omitempty"`
	RegisterTime string         `json:"register_time,omitempty"`
	Warnings     []string       `json:"warnings"`
	// ProfileLoaded is internal recovery state; never accepted from HTTP input.
	ProfileLoaded bool `json:"-"`
}

// StatusError is a non-200 Claude OAuth HTTP response. The message never
// includes the upstream body (tokens and codes can appear there).
//
// Intercepted marks a token-stage 401/403 whose body was present but not JSON:
// the OAuth server always answers in JSON, so such a page came from a proxy,
// WAF or captive portal in front of it and the one-time code never reached
// the provider. Callers keep the session for a retry instead of retiring it as
// a rejected identity. An empty body stays unclassified and is treated as the
// provider's own rejection.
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
			return fmt.Sprintf("Claude 授权请求被网络出口拦截（HTTP %d）", e.Status)
		}
		return fmt.Sprintf("Claude 授权服务拒绝访问（HTTP %d）", e.Status)
	case http.StatusTooManyRequests:
		return fmt.Sprintf("Claude 授权服务暂时限流（HTTP %d）", e.Status)
	default:
		return fmt.Sprintf("Claude 授权服务返回 HTTP %d", e.Status)
	}
}

func AsStatusError(err error) (*StatusError, bool) {
	var se *StatusError
	if errors.As(err, &se) {
		return se, true
	}
	return nil, false
}

// ResponseError identifies unusable response data without retaining any
// upstream body. At the token stage the authorization code may be consumed.
// At the profile stage it also identifies expired or invalid cached tokens.
type ResponseError struct{ Op string }

func (e *ResponseError) Error() string {
	return "Claude 授权数据无效或已过期，请重新授权"
}

func AsResponseError(err error) (*ResponseError, bool) {
	var re *ResponseError
	if errors.As(err, &re) {
		return re, true
	}
	return nil, false
}

// ErrTokenExpired reports that the tokens cached from an earlier exchange can
// no longer be used to finish the profile stage: they are incomplete or their
// validity has run out while the session waited. Retrying the same session
// cannot succeed; only a fresh authorization can.
var ErrTokenExpired = errors.New("已获取的令牌已过期，请重新授权")

func parseRetryAfter(h http.Header, now time.Time) time.Duration {
	raw := strings.TrimSpace(h.Get("Retry-After"))
	if raw == "" {
		return 0
	}
	numeric := true
	for _, ch := range raw {
		if ch < '0' || ch > '9' {
			numeric = false
			break
		}
	}
	if numeric {
		secs, err := strconv.ParseUint(raw, 10, 64)
		if err != nil || secs > uint64(math.MaxInt64/int64(time.Second)) {
			// Saturate the representation, never wrap a long wait into zero or
			// a negative duration. This is not a business-policy cooldown cap.
			return time.Duration(math.MaxInt64)
		}
		return time.Duration(secs) * time.Second
	}
	if at, err := http.ParseTime(raw); err == nil {
		if d := at.Sub(now); d > 0 {
			return d
		}
	}
	return 0
}

type identity struct {
	UUID         string `json:"uuid"`
	Email        string `json:"email"`
	EmailAddress string `json:"email_address"`
	CreatedAt    string `json:"created_at"`
}
type organization struct {
	UUID             string `json:"uuid"`
	Name             string `json:"name"`
	OrganizationType string `json:"organization_type"`
	RateLimitTier    string `json:"rate_limit_tier"`
	SeatTier         string `json:"seat_tier"`
}

// planFromOrganization maps Claude profile org fields onto supplier plan ids.
// organization_type is the subscription family; rate_limit_tier is only a
// multiplier inside Max. Team shares Max tiers, so type must win first.
// Team Standard vs Premium is distinguished by seat_tier.
func planFromOrganization(org organization) (plan string, warning string) {
	switch org.OrganizationType {
	case "claude_max":
		switch org.RateLimitTier {
		case "default_claude_max_20x":
			return "claude/cc-max-20x", ""
		case "default_claude_max_5x":
			return "claude/cc-max-5x", ""
		default:
			return "", "已识别为 Max，但额度档未知，请手动选择套餐。"
		}
	case "claude_pro":
		return "claude/cc-Pro", ""
	case "claude_team":
		return planFromTeamSeat(org.SeatTier)
	case "claude_enterprise":
		return "", "已识别为 Enterprise，请手动选择套餐。"
	}
	// Older responses may omit organization_type; fall back to known tiers.
	switch org.RateLimitTier {
	case "default_claude_max_20x":
		return "claude/cc-max-20x", ""
	case "default_claude_max_5x":
		return "claude/cc-max-5x", ""
	case "default_claude_pro":
		return "claude/cc-Pro", ""
	default:
		return "", ""
	}
}

func planFromTeamSeat(seatTier string) (plan string, warning string) {
	seat := strings.ToLower(strings.TrimSpace(seatTier))
	switch {
	case seat == "unassigned":
		return "", "Team 席位未分配，请手动选择套餐。"
	case strings.Contains(seat, "premium") || seat == "team_tier_1":
		return "claude/cc-Team Premium", ""
	case seat == "" || strings.Contains(seat, "standard"):
		// Missing seat_tier is treated as Standard: safer than Premium when
		// the catalog has both, and matches observed personal-less Team orgs.
		return "claude/cc-Team Standard", ""
	default:
		return "", "已识别为 Team，但席位档未知，请手动选择套餐。"
	}
}

func logPlanMapping(org organization, plan, warning string) {
	if org.OrganizationType == "" && org.RateLimitTier == "" && org.SeatTier == "" {
		return
	}
	attrs := []any{
		"organization_type", org.OrganizationType,
		"rate_limit_tier", org.RateLimitTier,
		"seat_tier", org.SeatTier,
		"plan", plan,
	}
	if warning != "" {
		attrs = append(attrs, "warning", warning)
	}
	if plan == "" {
		slog.Warn("oauth profile plan unmapped", attrs...)
		return
	}
	slog.Info("oauth profile plan mapped", attrs...)
}

type tokenResponse struct {
	Access       string       `json:"access_token"`
	Refresh      string       `json:"refresh_token"`
	ID           string       `json:"id_token"`
	Expires      int64        `json:"expires_in"`
	Account      identity     `json:"account"`
	Organization organization `json:"organization"`
}

// request deliberately never includes a response body, URL or transport error
// in its error: upstreams and proxies can echo tokens, codes and passwords.
func request(ctx context.Context, client *http.Client, method, endpoint, token, op string, body any, out any) error {
	var data []byte
	if body != nil {
		data, _ = json.Marshal(body)
	}
	r, err := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(data))
	if err != nil {
		return errors.New("授权请求无法创建")
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept", "application/json")
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	return observeResponse(ctx, client, r, op, func(res *http.Response) error {
		if res.StatusCode != http.StatusOK {
			se := &StatusError{Op: op, Status: res.StatusCode, RetryAfter: parseRetryAfter(res.Header, time.Now().UTC())}
			if op == "token" && (res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden) {
				// Same rule as Reachable: a JSON body reached the OAuth server,
				// anything else is an interception page. Bounded read, never kept.
				page, readErr := io.ReadAll(io.LimitReader(res.Body, (64<<10)+1))
				se.Intercepted = readErr == nil && len(page) > 0 && len(page) <= 64<<10 && !json.Valid(page)
			}
			return se
		}
		data, err = io.ReadAll(io.LimitReader(res.Body, (1<<20)+1))
		if err != nil || len(data) > 1<<20 || json.Unmarshal(data, out) != nil {
			return &ResponseError{Op: op}
		}
		if tokens, ok := out.(*tokenResponse); ok && (tokens.Access == "" || tokens.Refresh == "" || tokens.Expires <= 0 || tokens.Expires > 366*24*3600) {
			return &ResponseError{Op: op}
		}
		return nil
	})
}

// Exchange is the convenience entry point. Stateful callers should save Token's
// successful result before calling CompleteProfile, so a later error cannot
// force the one-time authorization code to be exchanged again.
func Exchange(ctx context.Context, client *http.Client, code, state, verifier string) (Result, error) {
	result, err := Token(ctx, client, code, state, verifier)
	if err != nil {
		return Result{}, err
	}
	return CompleteProfile(ctx, client, result)
}

// Token exchanges only the one-time code. The returned tokens are a resumable
// stage and must remain server-side until profile completion and final submit.
func Token(ctx context.Context, client *http.Client, code, state, verifier string) (Result, error) {
	client = withoutRedirects(client)
	var tokens tokenResponse
	err := request(ctx, client, "POST", tokenURL, "", "token", map[string]string{"grant_type": "authorization_code", "code": code, "state": state, "code_verifier": verifier, "client_id": ClientID, "redirect_uri": RedirectURL}, &tokens)
	if err != nil {
		return Result{}, err
	}
	now := time.Now().UTC()
	result := Result{Auth: map[string]any{"id_token": tokens.ID, "access_token": tokens.Access, "refresh_token": tokens.Refresh, "last_refresh": now.Format(time.RFC3339), "expired": now.Add(time.Duration(tokens.Expires) * time.Second).Format(time.RFC3339), "type": "claude", "verification_status": "not_required"}, Warnings: []string{}}
	set := func(key, value string) {
		if strings.TrimSpace(value) != "" {
			result.Auth[key] = value
		}
	}
	set("email", tokens.Account.EmailAddress)
	set("account_uuid", tokens.Account.UUID)
	set("organization_uuid", tokens.Organization.UUID)
	set("organization_name", tokens.Organization.Name)
	return result, nil
}

// CompleteProfile resumes after a successful token exchange. All remote errors
// preserve the successful token stage, even an access refusal. The caller can
// decide whether to wait, retry a later stage or explicitly reauthorize.
// Result maps and slices are copied so callers can retain an untouched cache.
//
// Optional opts configure inter-stage pacing; production callers rely on the
// default DefaultProductionPause so profile and roles calls do not arrive
// back-to-back. Passing WithStagePause(nil) restores the unpaced behaviour
// used by focused unit tests.
func CompleteProfile(ctx context.Context, client *http.Client, result Result, opts ...ProfileOption) (Result, error) {
	pause := DefaultProductionPause
	for _, opt := range opts {
		if opt != nil {
			opt(&pause)
		}
	}
	access, _ := result.Auth["access_token"].(string)
	refresh, _ := result.Auth["refresh_token"].(string)
	expired, _ := result.Auth["expired"].(string)
	expiresAt, err := time.Parse(time.RFC3339, expired)
	if access == "" || refresh == "" || err != nil || !expiresAt.After(time.Now()) {
		return Result{}, ErrTokenExpired
	}
	client = withoutRedirects(client)
	auth := make(map[string]any, len(result.Auth))
	for key, value := range result.Auth {
		auth[key] = value
	}
	result.Auth = auth
	warnings := make([]string, len(result.Warnings))
	copy(warnings, result.Warnings)
	result.Warnings = warnings
	set := func(key, value string) {
		if strings.TrimSpace(value) != "" {
			result.Auth[key] = value
		}
	}
	if pauseErr := sleepStage(ctx, pause, "profile"); pauseErr != nil {
		return result, pauseErr
	}
	if !result.ProfileLoaded {
		accountUUID, _ := result.Auth["account_uuid"].(string)
		organizationUUID, _ := result.Auth["organization_uuid"].(string)
		var profile struct {
			Account      identity     `json:"account"`
			Organization organization `json:"organization"`
		}
		profileErr := request(ctx, client, "GET", profileURL, access, "profile", nil, &profile)
		if profileErr != nil {
			return result, profileErr
		}
		profileOK := profile.Account.UUID != "" && profile.Organization.UUID != "" &&
			(accountUUID == "" || profile.Account.UUID == accountUUID) &&
			(organizationUUID == "" || profile.Organization.UUID == organizationUUID)
		if !profileOK {
			result.Warnings = append(result.Warnings, "账号资料不完整或与授权身份不一致，未自动填充资料。")
			// Do not merge metadata from an untrusted identity or query its roles.
			return result, nil
		}
		set("email", profile.Account.Email)
		set("account_uuid", profile.Account.UUID)
		set("organization_uuid", profile.Organization.UUID)
		set("organization_name", profile.Organization.Name)
		if created, e := time.Parse(time.RFC3339, profile.Account.CreatedAt); e == nil {
			result.RegisterTime = created.UTC().Format("2006-01-02")
		}
		org := profile.Organization
		plan, warning := planFromOrganization(org)
		logPlanMapping(org, plan, warning)
		if plan != "" {
			result.Plan = plan
		} else if warning != "" {
			result.Warnings = append(result.Warnings, warning)
		}
		result.ProfileLoaded = true
	}
	// Persist ProfileLoaded before a fallible roles call. A resumed request
	// can now fetch roles without repeating the profile or token stages.
	if result.Auth["organization_name"] == nil {
		if pauseErr := sleepStage(ctx, pause, "roles"); pauseErr != nil {
			return result, pauseErr
		}
		var roles struct {
			Name string `json:"organization_name"`
		}
		if err := request(ctx, client, "GET", rolesURL, access, "roles", nil, &roles); err != nil {
			return result, err
		}
		set("organization_name", roles.Name)
	}
	return result, nil
}

// ReachBusy is a reachability probe that got a 429. The exit works; Claude is
// just throttling, so the caller should wait rather than swap proxies.
type ReachBusy struct{ RetryAfter time.Duration }

func (e *ReachBusy) Error() string { return "Claude 授权服务暂时限流" }

func AsReachBusy(err error) (*ReachBusy, bool) {
	var re *ReachBusy
	if errors.As(err, &re) {
		return re, true
	}
	return nil, false
}

// Reachable probes the real token endpoint without consuming a code. The
// endpoint answers a bare GET with a JSON 403 ({"error":{"type":"forbidden"}})
// from the API itself, so a 401/403/405 carrying a JSON body proves the exit
// reaches Claude; a 401/403 without JSON is an intermediary (captive portal,
// CDN block) answering in Claude's place. Rate limit, upstream failure and
// invalid response remain distinct from a connection failure.
func Reachable(ctx context.Context, client *http.Client) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, tokenURL, nil)
	if err != nil {
		return &ResponseError{Op: "reach"}
	}
	return observeResponse(ctx, withoutRedirects(client), req, "reach", func(res *http.Response) error {
		switch res.StatusCode {
		case http.StatusTooManyRequests:
			return &ReachBusy{RetryAfter: parseRetryAfter(res.Header, time.Now().UTC())}
		case http.StatusMethodNotAllowed:
			return nil
		case http.StatusOK, http.StatusUnauthorized, http.StatusForbidden:
			data, err := io.ReadAll(io.LimitReader(res.Body, (64<<10)+1))
			if err != nil || len(data) > 64<<10 || !json.Valid(data) {
				if res.StatusCode == http.StatusOK {
					return &ResponseError{Op: "reach"}
				}
				return &StatusError{Op: "reach", Status: res.StatusCode, RetryAfter: parseRetryAfter(res.Header, time.Now().UTC())}
			}
			return nil
		default:
			return &StatusError{Op: "reach", Status: res.StatusCode, RetryAfter: parseRetryAfter(res.Header, time.Now().UTC())}
		}
	})
}
