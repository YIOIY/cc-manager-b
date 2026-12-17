package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"cc-manager/internal/copilotoauth"
	"cc-manager/internal/errs"
)

var (
	copilotStartDeviceFlow = copilotoauth.StartDeviceFlow
	copilotPollDeviceToken = copilotoauth.PollDeviceToken
)

func (a *App) copilotOAuthStart(w http.ResponseWriter, r *http.Request) {
	if a.keys == nil {
		fail(w, 503, "ENCRYPTION_KEY_REQUIRED", "请先配置凭证加密密钥")
		return
	}
	var in struct {
		ProxyID   string `json:"proxy_id"`
		AccountID string `json:"account_id"`
		Account   string `json:"account"`
		Refresh   bool   `json:"refresh"`
	}
	if !decodeJSON(w, r, &in, 8192) {
		return
	}
	proxyID := strings.TrimSpace(in.ProxyID)
	if proxyID == "" {
		fail(w, 422, "VALIDATION_FAILED", "Copilot 代理一键授权必须选择代理池条目；美区若无需代理请改用手动填写 auth_json")
		return
	}
	accountID := strings.TrimSpace(in.AccountID)
	account := strings.TrimSpace(in.Account)

	owner := oauthOwner(r)
	ctx, cancel := context.WithTimeout(r.Context(), oauthGateWait+oauthReachTimeout)
	defer cancel()
	unlockOwner, err := a.oauth.starts.lock(ctx, fmt.Sprintf("%x", owner))
	if err != nil {
		a.writeOAuthBusy(w, r, oauthQueueBusy(ctx, oauthBusyOwnerLock))
		return
	}
	defer unlockOwner()

	if accountID != "" {
		if !a.requireMutable(w, r, "accounts", accountID, "账号不存在") {
			return
		}
		var storedAccount, vendor string
		if err = a.DB.QueryRowContext(ctx, `SELECT account,COALESCE(vendor,'claude') FROM accounts WHERE id=?`, accountID).Scan(&storedAccount, &vendor); err != nil {
			writeError(w, r, storageError(err, "账号读取失败"))
			return
		}
		if oauthProviderKey(vendor) != "copilot" {
			fail(w, 409, "OAUTH_SESSION_CONFLICT", "该账号不是 Copilot 厂商账号")
			return
		}
		// The delivery account may be an email or differ from the GitHub login.
		account = strings.TrimSpace(storedAccount)
		if saved, err := a.loadCredential(accountID); err == nil {
			if login := str(saved, "expected_login"); copilotoauth.ValidGitHubUsername(login) {
				account = login
			}
		}
	}
	if !copilotoauth.ValidGitHubUsername(account) {
		fail(w, 422, "VALIDATION_FAILED", "请填写正确的 GitHub 用户名（仅支持字母、数字和连字符，不填邮箱或昵称）")
		return
	}

	a.oauth.sweep(time.Now())
	a.oauth.mu.Lock()
	previousID, previous := selectPreviousPending(a.oauth.items, owner, "copilot", proxyID, accountID, account)
	a.oauth.mu.Unlock()
	if previousID != "" && !in.Refresh {
		if !oauthSameBinding(previous, proxyID, accountID, account) {
			writeError(w, r, errs.New(errs.CodeOauthSessionConflict).
				WithMessage("当前浏览器已有另一账号或出口的 Copilot 授权任务，请先取消或重新获取").
				WithDetail("oauth_session_id", previousID).WithDetail("proxy_id", previous.proxyID).
				WithDetail("account_id", previous.accountID).WithDetail("stage", oauthPendingStage(previous)))
			return
		}
		body := oauthPendingResponse(previousID, previous)
		if wait := a.oauthRemaining(previous); wait > 0 {
			secs := int(oauthRetryAfterSeconds(wait) / time.Second)
			body["retry_after_seconds"] = secs
			w.Header().Set("Retry-After", fmt.Sprint(secs))
		}
		write(w, 200, body)
		return
	}
	if previousID != "" && (previous.exchanging || previous.submitting) {
		a.writeOAuthBusy(w, r, oauthBusySessionInFlight)
		return
	}

	p := oauthPending{
		owner:     owner,
		expires:   time.Now().Add(15 * time.Minute),
		provider:  "copilot",
		proxyID:   proxyID,
		accountID: accountID,
		email:     strings.ToLower(account),
	}
	if wait := a.oauthRemaining(p); wait > 0 {
		a.writeOAuthRateLimited(w, r, wait)
		return
	}
	if previousID != "" {
		if wait := a.oauthRemaining(previous); wait > 0 {
			a.writeOAuthRateLimited(w, r, wait)
			return
		}
	}
	if !a.requireProxyBindable(w, r, p.proxyID) {
		return
	}
	if !a.enforceOAuthProxyBinding(w, r, p) {
		return
	}

	a.oauth.configMu.Lock()
	var unlock func()
	sameLease := previousID != "" && previous.accountID == p.accountID && previous.lease != nil
	if sameLease {
		p.lease = previous.lease
	} else if p.accountID != "" {
		var ok bool
		unlock, ok = a.accountLocks.tryLock(p.accountID)
		if !ok {
			a.oauth.configMu.Unlock()
			fail(w, 409, "ACCOUNT_IN_PROGRESS", "账号正在授权或写入，请等待完成")
			return
		}
		p.lease = &oauthLease{unlock: unlock}
	}
	cleanup := func() {
		if p.network != nil {
			p.network.close()
		}
		if !sameLease && p.lease != nil {
			p.lease.release()
		}
	}
	p.network, err = a.captureOAuthNetwork(p.proxyID, "")
	if err != nil {
		a.oauth.configMu.Unlock()
		cleanup()
		fail(w, 422, "OAUTH_PROXY_INVALID", "代理配置无效，请检查后重试")
		return
	}

	id := randomString()
	p.exchanging = true
	a.oauth.mu.Lock()
	if a.oauth.items == nil {
		a.oauth.items = map[string]oauthPending{}
	}
	if len(a.oauth.items) >= 512 {
		a.oauth.mu.Unlock()
		a.oauth.configMu.Unlock()
		cleanup()
		a.writeOAuthBusy(w, r, oauthBusyStoreFull)
		return
	}
	if previousID != "" {
		if sameLease && !a.oauth.adoptLeaseLocked(previousID, previous.lease) {
			sameLease = false
			p.lease = nil
			var ok bool
			unlock, ok = a.accountLocks.tryLock(p.accountID)
			if !ok {
				a.oauth.mu.Unlock()
				a.oauth.configMu.Unlock()
				cleanup()
				fail(w, 409, "ACCOUNT_IN_PROGRESS", "账号正在授权或写入，请等待完成")
				return
			}
			p.lease = &oauthLease{unlock: unlock}
		}
		a.oauth.dropLocked(previousID)
	}
	a.oauth.items[id] = p
	a.oauth.mu.Unlock()
	a.oauth.configMu.Unlock()
	defer a.releaseOAuthPending(id)

	flowCtx, stop := context.WithTimeout(ctx, 25*time.Second)
	defer stop()
	flow, err := copilotStartDeviceFlow(flowCtx, p.network.client, account)
	if err != nil {
		a.copilotOAuthFailure(w, r, p, id, err, false)
		a.dropOAuthPending(id)
		return
	}

	a.oauth.mu.Lock()
	current, ok := a.oauth.items[id]
	if ok {
		current.copilotFlow = flow
		current.expires = flow.ExpiresAt
		current.exchanging = false
		a.oauth.items[id] = current
	}
	a.oauth.mu.Unlock()
	if !ok || current.cancelled {
		fail(w, 404, "OAUTH_SESSION_EXPIRED", "授权已取消")
		return
	}
	if p.accountID != "" {
		a.auditFor(r, "account.copilot_oauth.start", "account", p.accountID, "session="+id)
	}
	write(w, 201, oauthPendingResponse(id, current))
}

func (a *App) copilotOAuthPoll(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	a.oauth.sweep(time.Now())
	a.oauth.mu.Lock()
	p, ok := a.oauth.items[id]
	if !ok || p.cancelled || p.owner != oauthOwner(r) || !time.Now().Before(p.expires) || oauthProviderKey(p.provider) != "copilot" {
		a.oauth.mu.Unlock()
		fail(w, 404, "OAUTH_SESSION_EXPIRED", "Copilot 设备授权已失效，请重新获取设备码")
		return
	}
	if p.ready && p.copilotTokens != nil {
		result := *p.copilotTokens
		a.oauth.mu.Unlock()
		a.writeCopilotOAuthSummary(w, id, result)
		return
	}
	if p.exchanging || p.submitting {
		a.oauth.mu.Unlock()
		a.writeOAuthBusy(w, r, oauthBusySessionInFlight)
		return
	}
	p.exchanging = true
	a.oauth.items[id] = p
	a.oauth.mu.Unlock()
	defer a.releaseOAuthPending(id)

	if !a.oauthNetworkMatches(p) {
		a.dropOAuthPending(id)
		fail(w, 409, "OAUTH_PROXY_CHANGED", "授权出口配置已变化，请重新获取设备码")
		return
	}
	if p.network == nil {
		var err error
		p.network, err = a.captureOAuthNetwork(p.proxyID, "")
		if err != nil {
			fail(w, 422, "OAUTH_PROXY_INVALID", "代理不可用")
			return
		}
		a.oauth.mu.Lock()
		if cur, exists := a.oauth.items[id]; exists {
			cur.network = p.network
			a.oauth.items[id] = cur
		}
		a.oauth.mu.Unlock()
	}

	pollCtx, stop := context.WithTimeout(r.Context(), 25*time.Second)
	defer stop()
	outcome, err := copilotPollDeviceToken(pollCtx, p.network.client, p.copilotFlow)
	if err != nil {
		terminal := copilotTerminalError(err)
		if terminal {
			a.dropOAuthPending(id)
		}
		a.copilotOAuthFailure(w, r, p, id, err, terminal)
		return
	}
	a.oauth.mu.Lock()
	cur, exists := a.oauth.items[id]
	if !exists || cur.cancelled || !time.Now().Before(cur.expires) {
		a.oauth.mu.Unlock()
		fail(w, 404, "OAUTH_SESSION_EXPIRED", "Copilot 设备授权已失效，请重新获取设备码")
		return
	}
	if outcome.Status == "pending" {
		cur.copilotFlow.Interval = outcome.Interval
		a.oauth.items[id] = cur
		a.oauth.mu.Unlock()
		write(w, 200, map[string]any{
			"status":           "pending",
			"oauth_session_id": id,
			"vendor":           "copilot",
			"interval":         outcome.Interval,
			"expires_at":       p.expires.UTC().Format(time.RFC3339),
		})
		return
	}

	result := *outcome.Result
	cur.copilotTokens = &result
	cur.ready = true
	cur.email = strings.ToLower(strings.TrimSpace(result.Account))
	// Extend session TTL so the user has ample time to fill step 2 & submit.
	if nextExpiry := time.Now().Add(oauthSessionTTL); nextExpiry.After(cur.expires) {
		cur.expires = nextExpiry
	}
	a.oauth.items[id] = cur
	a.oauth.mu.Unlock()

	if err := a.bindAccountProxy(p.accountID, p.proxyID); err != nil {
		slog.Warn("copilot oauth proxy binding write-back failed", "account", p.accountID, "err", err)
	}
	a.auditFor(r, "account.copilot_oauth", "account", p.accountID, "session="+id+" ready")
	a.writeCopilotOAuthSummary(w, id, result)
}

func (a *App) copilotOAuthCancel(w http.ResponseWriter, r *http.Request) {
	a.oauth.mu.Lock()
	id := r.PathValue("id")
	if p, ok := a.oauth.items[id]; ok && p.owner == oauthOwner(r) && oauthProviderKey(p.provider) == "copilot" {
		a.oauth.dropLocked(id)
	}
	a.oauth.mu.Unlock()
	write(w, 200, map[string]bool{"cancelled": true})
}

func (a *App) writeCopilotOAuthSummary(w http.ResponseWriter, id string, result copilotoauth.Result) {
	write(w, 200, map[string]any{
		"status":            "ready",
		"oauth_session_id":  id,
		"vendor":            "copilot",
		"account":           result.Account,
		"expected_plan":     result.ExpectedPlan,
		"suggested_plan":    result.SuggestedPlan,
		"credential_status": "verified",
		"warnings":          result.Warnings,
		// Omit raw oauth_token; onboard injects auth_json server-side via write guard.
	})
}

func copilotTerminalError(err error) bool {
	return errors.Is(err, copilotoauth.ErrDeviceCodeExpired) ||
		errors.Is(err, copilotoauth.ErrAccessDenied) ||
		errors.Is(err, copilotoauth.ErrAccountMismatch) ||
		errors.Is(err, copilotoauth.ErrExpiringToken) ||
		errors.Is(err, copilotoauth.ErrPlanUnavailable) ||
		errors.Is(err, copilotoauth.ErrFreePlan)
}

func (a *App) copilotOAuthFailure(w http.ResponseWriter, r *http.Request, p oauthPending, id string, err error, terminal bool) {
	if errors.Is(err, copilotoauth.ErrDeviceCodeExpired) {
		writeError(w, r, errs.New(errs.CodeOauthSessionExpired).
			WithMessage(err.Error()).
			WithDetail("oauth_session_expired", true))
		return
	}
	if terminal {
		writeError(w, r, errs.New(errs.CodeOauthExchangeFailed).
			WithMessage(err.Error()).
			WithDetail("oauth_session_expired", true))
		return
	}
	if se, ok := copilotoauth.AsStatusError(err); ok {
		if se.Status == http.StatusTooManyRequests {
			wait := se.RetryAfter
			if wait < oauthCooldownMin {
				wait = oauthCooldownMin
			}
			a.extendOAuthCooldown(p, wait)
			a.writeOAuthRateLimited(w, r, wait)
			return
		}
		if se.Intercepted {
			writeError(w, r, errs.New(errs.CodeOauthProxyUnreachable).WithDetail("oauth_stage", se.Op))
			return
		}
		if se.Status == http.StatusUnauthorized || se.Status == http.StatusForbidden {
			writeError(w, r, errs.New(errs.CodeOauthIdentityRejected).WithDetail("oauth_stage", se.Op).WithMessage(se.Error()))
			return
		}
		writeError(w, r, errs.New(errs.CodeOauthRetryable).WithDetail("oauth_stage", se.Op).WithMessage(se.Error()))
		return
	}
	if te, ok := copilotoauth.AsTransportError(err); ok {
		writeError(w, r, errs.New(errs.CodeOauthProxyUnreachable).WithDetail("oauth_stage", te.Op).WithMessage(te.Error()))
		return
	}
	if re, ok := copilotoauth.AsResponseError(err); ok {
		writeError(w, r, errs.New(errs.CodeOauthExchangeFailed).WithDetail("oauth_stage", re.Op).WithMessage(re.Error()))
		return
	}
	msg := "Copilot 授权失败"
	if err != nil && !errors.Is(err, context.Canceled) {
		msg = err.Error()
	}
	writeError(w, r, errs.New(errs.CodeOauthExchangeFailed).WithMessage(msg))
	_ = id
}
