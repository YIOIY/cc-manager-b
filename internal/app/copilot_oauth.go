package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"cc-manager/internal/claudeoauth"
	"cc-manager/internal/copilotoauth"
	"cc-manager/internal/errs"
)

func (a *App) copilotOAuthStart(w http.ResponseWriter, r *http.Request) {
	if a.keys == nil {
		fail(w, 503, "ENCRYPTION_KEY_REQUIRED", "请先配置凭证加密密钥")
		return
	}
	var in struct {
		ProxyID   string `json:"proxy_id"`
		AccountID string `json:"account_id"`
		Email     string `json:"email"`
		Refresh   bool   `json:"refresh"`
	}
	if !decodeJSON(w, r, &in, 8192) {
		return
	}
	if strings.TrimSpace(in.ProxyID) == "" {
		fail(w, 422, "VALIDATION_FAILED", "Copilot 授权必须选择代理池条目")
		return
	}
	owner := oauthOwner(r)
	ctx, cancel := context.WithTimeout(r.Context(), oauthGateWait+oauthReachTimeout)
	defer cancel()
	unlockOwner, err := a.oauth.starts.lock(ctx, fmt.Sprintf("%x", owner))
	if err != nil {
		a.writeOAuthBusy(w, r, oauthQueueBusy(ctx, oauthBusyOwnerLock))
		return
	}
	defer unlockOwner()
	a.oauth.sweep(time.Now())
	a.oauth.mu.Lock()
	previousID, previous := selectPreviousPending(a.oauth.items, owner, "copilot", in.ProxyID, in.AccountID, in.Email)
	a.oauth.mu.Unlock()
	if previousID != "" && !in.Refresh {
		if !oauthSameBinding(previous, in.ProxyID, in.AccountID, in.Email) {
			writeError(w, r, errs.New(errs.CodeOauthSessionConflict).
				WithMessage("当前浏览器已有另一账号或出口的 Copilot 授权会话，请先作废或显式刷新").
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
		owner: owner, expires: time.Now().Add(oauthSessionTTL), provider: "copilot",
		proxyID: strings.TrimSpace(in.ProxyID), accountID: strings.TrimSpace(in.AccountID),
		email: strings.ToLower(strings.TrimSpace(in.Email)),
	}
	if p.accountID != "" {
		if !a.requireMutable(w, r, "accounts", p.accountID, "账号不存在") {
			return
		}
		var vendor string
		if err = a.DB.QueryRowContext(ctx, `SELECT account,COALESCE(vendor,'claude') FROM accounts WHERE id=?`, p.accountID).Scan(&p.email, &vendor); err != nil {
			writeError(w, r, storageError(err, "账号读取失败"))
			return
		}
		if oauthProviderKey(vendor) != "copilot" {
			fail(w, 409, "OAUTH_SESSION_CONFLICT", "该账号不是 Copilot 厂商账号")
			return
		}
		p.email = strings.ToLower(strings.TrimSpace(p.email))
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
	_, profileErr := a.ensureOAuthProfile(ctx, &p)
	if profileErr != nil {
		a.oauth.configMu.Unlock()
		cleanup()
		writeError(w, r, storageError(profileErr, "授权指纹读取失败"))
		return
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

	queueStart := time.Now()
	release, err := a.oauthGate.Load().acquire(ctx, oauthGateWait)
	a.oauth.stats.observe("queue", 0, time.Since(queueStart), err == nil)
	if err != nil {
		a.dropOAuthPending(id)
		a.writeOAuthBusy(w, r, oauthQueueBusy(ctx, oauthBusyQueueTimeout))
		return
	}
	defer release()
	if wait := a.oauthRemaining(p); wait > 0 {
		a.dropOAuthPending(id)
		a.writeOAuthRateLimited(w, r, wait)
		return
	}

	startCtx, stop := context.WithTimeout(ctx, oauthReachTimeout)
	defer stop()
	startCtx = a.observeOAuthContext(startCtx, r, p, id)
	var flow copilotoauth.Pending
	if a.copilotStartFlow != nil {
		flow, err = a.copilotStartFlow(startCtx, p.network.client)
	} else {
		flow, err = copilotoauth.StartDeviceFlow(startCtx, p.network.client)
	}
	if err != nil {
		a.copilotOAuthFailure(w, r, p, id, err)
		a.dropOAuthPending(id)
		return
	}

	a.oauth.mu.Lock()
	current, ok := a.oauth.items[id]
	if ok {
		current.copilotFlow = flow
		if !flow.ExpiresAt.IsZero() && flow.ExpiresAt.Before(current.expires) {
			current.expires = flow.ExpiresAt
		}
		current.exchanging = false
		a.oauth.items[id] = current
		p = current
	}
	a.oauth.mu.Unlock()
	if !ok || current.cancelled {
		fail(w, 404, "OAUTH_SESSION_EXPIRED", "授权已取消")
		return
	}
	if p.accountID != "" {
		a.auditFor(r, "account.copilot_oauth.start", "account", p.accountID, "session="+id)
	}
	write(w, 201, oauthPendingResponse(id, p))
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

func (a *App) cacheCopilotOAuthResult(id string, result copilotoauth.Result, ready bool) {
	a.oauth.mu.Lock()
	defer a.oauth.mu.Unlock()
	if p, ok := a.oauth.items[id]; ok && !p.cancelled {
		p.copilotTokens = &result
		p.ready = ready
		if strings.TrimSpace(result.Login) != "" && p.email == "" {
			p.email = strings.ToLower(strings.TrimSpace(result.Login))
		}
		a.oauth.items[id] = p
	}
}

func (a *App) copilotOAuthPoll(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	a.oauth.sweep(time.Now())
	a.oauth.mu.Lock()
	p, ok := a.oauth.items[id]
	if !ok || p.cancelled || p.owner != oauthOwner(r) || !time.Now().Before(p.expires) || oauthProviderKey(p.provider) != "copilot" {
		a.oauth.mu.Unlock()
		fail(w, 404, "OAUTH_SESSION_EXPIRED", "授权会话已失效")
		return
	}
	if p.exchanging || p.submitting {
		a.oauth.mu.Unlock()
		a.writeOAuthBusy(w, r, oauthBusySessionInFlight)
		return
	}
	if p.ready && p.copilotTokens != nil {
		result := *p.copilotTokens
		a.oauth.mu.Unlock()
		a.writeCopilotOAuthSummary(w, id, result)
		return
	}
	p.exchanging = true
	a.oauth.items[id] = p
	a.oauth.mu.Unlock()
	defer a.releaseOAuthPending(id)

	if wait := a.oauthRemaining(p); wait > 0 {
		a.writeOAuthRateLimited(w, r, wait)
		return
	}
	if !a.oauthNetworkMatches(p) {
		fail(w, 409, "OAUTH_PROXY_CHANGED", "授权出口配置已变化，请显式作废并重新授权")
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
		cur := a.oauth.items[id]
		cur.network = p.network
		a.oauth.items[id] = cur
		a.oauth.mu.Unlock()
	}

	pollCtx, stop := context.WithTimeout(context.WithoutCancel(r.Context()), oauthExchangeTimeout)
	defer stop()
	pollCtx = a.observeOAuthContext(pollCtx, r, p, id)

	var (
		result copilotoauth.Result
		err    error
	)
	if p.copilotTokens != nil && strings.TrimSpace(p.copilotTokens.Login) == "" {
		// Token already issued; retry identity lookup without re-polling device_code.
		if a.copilotCompleteUser != nil {
			result, err = a.copilotCompleteUser(pollCtx, p.network.client, *p.copilotTokens)
		} else {
			result, err = copilotoauth.CompleteUserInfo(pollCtx, p.network.client, *p.copilotTokens)
		}
		if err == nil {
			a.cacheCopilotOAuthResult(id, result, true)
		}
	} else {
		var outcome copilotoauth.PollOutcome
		if a.copilotPollFlow != nil {
			outcome, err = a.copilotPollFlow(pollCtx, p.network.client, p.copilotFlow)
		} else {
			outcome, err = copilotoauth.PollToken(pollCtx, p.network.client, p.copilotFlow)
		}
		if err == nil && outcome.Status == "pending" {
			a.oauth.mu.Lock()
			if cur, exists := a.oauth.items[id]; exists && !cur.cancelled {
				if outcome.Interval > 0 {
					cur.copilotFlow.Interval = outcome.Interval
				}
				a.oauth.items[id] = cur
				p = cur
			}
			a.oauth.mu.Unlock()
			write(w, 200, map[string]any{
				"status":     "pending",
				"interval":   p.copilotFlow.Interval,
				"expires_at": p.expires.UTC().Format(time.RFC3339),
			})
			return
		}
		if err == nil && outcome.Result != nil {
			result = *outcome.Result
			a.cacheCopilotOAuthResult(id, result, true)
		} else if inc, ok := copilotoauth.AsIncompleteUserInfo(err); ok {
			a.cacheCopilotOAuthResult(id, inc.Partial, false)
			a.copilotOAuthFailure(w, r, p, id, err)
			return
		} else if err == nil {
			err = &copilotoauth.ResponseError{Op: "token"}
		}
	}
	if err != nil {
		if _, ok := copilotoauth.AsDeviceFlowError(err); ok {
			a.dropOAuthPending(id)
		} else if se, ok := copilotoauth.AsStatusError(err); ok && (se.Status == http.StatusBadRequest || se.Status == http.StatusUnauthorized || se.Status == http.StatusForbidden) && !se.Intercepted {
			a.dropOAuthPending(id)
		}
		a.copilotOAuthFailure(w, r, p, id, err)
		return
	}
	for _, key := range oauthIdentityKeys(p) {
		a.oauthCooldown.extend(key, time.Now(), oauthCooldownDefault)
	}
	if err := a.bindAccountProxy(p.accountID, p.proxyID); err != nil {
		slog.Warn("copilot oauth proxy binding write-back failed", "account", p.accountID, "err", err)
	}
	a.auditFor(r, "account.copilot_oauth", "account", p.accountID, "session="+id+" ready")
	a.writeCopilotOAuthSummary(w, id, result)
}

func (a *App) writeCopilotOAuthSummary(w http.ResponseWriter, id string, result copilotoauth.Result) {
	account := strings.TrimSpace(result.Login)
	if account == "" {
		account = strings.TrimSpace(result.Email)
	}
	write(w, 200, map[string]any{
		"status":            "authorized",
		"oauth_session_id":  id,
		"vendor":            "copilot",
		"account":           account,
		"login":             result.Login,
		"email":             result.Email,
		"plan":              result.Plan,
		"credential_status": "verified",
		"warnings":          result.Warnings,
		// Intentionally omit auth_json / oauth_token — onboard injects them from the session.
	})
}

func (a *App) copilotOAuthFailure(w http.ResponseWriter, r *http.Request, p oauthPending, id string, err error) {
	if _, ok := copilotoauth.AsIncompleteUserInfo(err); ok {
		writeError(w, r, errs.New(errs.CodeOauthRetryable).
			WithMessage("授权令牌已获取，但 GitHub 用户信息暂不可用；请稍后重新检查（无需重新输入授权码）").
			WithDetail("oauth_stage", "userinfo").
			WithDetail("oauth_session_id", id))
		return
	}
	if de, ok := copilotoauth.AsDeviceFlowError(err); ok {
		writeError(w, r, errs.New(errs.CodeOauthExchangeFailed).WithMessage(de.Error()).WithDetail("oauth_stage", "device_flow"))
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
			writeError(w, r, errs.New(errs.CodeOauthIdentityRejected).WithDetail("oauth_stage", se.Op))
			return
		}
		if se.Op == "userinfo" {
			writeError(w, r, errs.New(errs.CodeOauthRetryable).
				WithMessage("GitHub 用户信息暂不可用；请稍后重试（无需重新授权）").
				WithDetail("oauth_stage", "userinfo").
				WithDetail("oauth_session_id", id))
			return
		}
		writeError(w, r, errs.New(errs.CodeOauthExchangeFailed).WithDetail("oauth_stage", se.Op).WithMessage(se.Error()))
		return
	}
	if te, ok := copilotoauth.AsTransportError(err); ok {
		stage := te.Op
		if stage == "" {
			stage = "transport"
		}
		if stage == "userinfo" {
			writeError(w, r, errs.New(errs.CodeOauthRetryable).
				WithMessage("GitHub 用户信息暂不可用；请稍后重试（无需重新授权）").
				WithDetail("oauth_stage", "userinfo").
				WithDetail("oauth_session_id", id))
			return
		}
		writeError(w, r, errs.New(errs.CodeOauthProxyUnreachable).WithDetail("oauth_stage", stage))
		return
	}
	if re, ok := copilotoauth.AsResponseError(err); ok {
		if re.Op == "userinfo" {
			writeError(w, r, errs.New(errs.CodeOauthRetryable).
				WithMessage("GitHub 用户信息暂不可用；请稍后重试（无需重新授权）").
				WithDetail("oauth_stage", "userinfo").
				WithDetail("oauth_session_id", id))
			return
		}
		writeError(w, r, errs.New(errs.CodeOauthExchangeFailed).WithMessage(err.Error()))
		return
	}
	if _, ok := claudeoauth.AsTransportError(err); ok {
		writeError(w, r, errs.New(errs.CodeOauthProxyUnreachable).WithDetail("oauth_stage", "transport"))
		return
	}
	msg := "Copilot 授权失败"
	if err != nil && !errors.Is(err, context.Canceled) {
		msg = err.Error()
	}
	writeError(w, r, errs.New(errs.CodeOauthExchangeFailed).WithMessage(msg))
}

func cloneAuthMap(src map[string]any) map[string]any {
	raw, _ := json.Marshal(src)
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return out
}
