package app

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"log/slog"

	"cc-manager/internal/agyoauth"
	"cc-manager/internal/claudeoauth"
	"cc-manager/internal/errs"
)

func (a *App) agyOAuthStart(w http.ResponseWriter, r *http.Request) {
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
		fail(w, 422, "VALIDATION_FAILED", "AGY 授权必须选择代理池条目")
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
	previousID, previous := selectPreviousPending(a.oauth.items, owner, "agy", in.ProxyID, in.AccountID, in.Email)
	a.oauth.mu.Unlock()
	if previousID != "" && !in.Refresh {
		if !oauthSameBinding(previous, in.ProxyID, in.AccountID, in.Email) {
			writeError(w, r, errs.New(errs.CodeOauthSessionConflict).
				WithMessage("当前浏览器已有另一账号或出口的 AGY 授权链接，请先作废或显式刷新").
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
		owner: owner, expires: time.Now().Add(oauthSessionTTL), provider: "agy",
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
		if oauthProviderKey(vendor) != "agy" {
			fail(w, 409, "OAUTH_SESSION_CONFLICT", "该账号不是 AGY 厂商账号")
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
	p.agyFlow, err = agyoauth.NewPending()
	if err != nil {
		a.oauth.configMu.Unlock()
		cleanup()
		fail(w, 500, "OAUTH_START_FAILED", "无法生成授权链接")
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
	probeCtx, stop := context.WithTimeout(ctx, oauthReachTimeout)
	defer stop()
	probeCtx = a.observeOAuthContext(probeCtx, r, p, id)
	if a.probeOAuthReach != nil {
		at := time.Now()
		err = a.probeOAuthReach(probeCtx, p.network.client)
		a.oauth.stats.observe("reach", 0, time.Since(at), err == nil)
	} else {
		err = agyoauth.Reachable(probeCtx, p.network.client)
	}
	if err != nil {
		if !agyTypedProbeError(err) {
			err = &agyoauth.TransportError{Op: "reach"}
		}
		a.agyOAuthFailure(w, r, p, id, err)
		a.dropOAuthPending(id)
		return
	}
	a.oauth.mu.Lock()
	current, ok := a.oauth.items[id]
	if ok {
		current.exchanging = false
		a.oauth.items[id] = current
	}
	a.oauth.mu.Unlock()
	if !ok || current.cancelled {
		fail(w, 404, "OAUTH_SESSION_EXPIRED", "授权已取消")
		return
	}
	if p.accountID != "" {
		a.auditFor(r, "account.agy_oauth.start", "account", p.accountID, "session="+id)
	}
	write(w, 201, oauthPendingResponse(id, p))
}

func agyTypedProbeError(err error) bool {
	if _, ok := agyoauth.AsStatusError(err); ok {
		return true
	}
	if _, ok := agyoauth.AsResponseError(err); ok {
		return true
	}
	_, ok := agyoauth.AsTransportError(err)
	return ok
}

func (a *App) agyOAuthCancel(w http.ResponseWriter, r *http.Request) {
	a.oauth.mu.Lock()
	id := r.PathValue("id")
	if p, ok := a.oauth.items[id]; ok && p.owner == oauthOwner(r) && oauthProviderKey(p.provider) == "agy" {
		a.oauth.dropLocked(id)
	}
	a.oauth.mu.Unlock()
	write(w, 200, map[string]bool{"cancelled": true})
}

func (a *App) cacheAgyOAuthResult(id string, result agyoauth.Result, codeHash [32]byte, ready bool) {
	a.oauth.mu.Lock()
	defer a.oauth.mu.Unlock()
	if p, ok := a.oauth.items[id]; ok && !p.cancelled {
		p.agyTokens = &result
		p.codeHash = codeHash
		p.ready = ready
		if strings.TrimSpace(result.Email) != "" {
			p.email = strings.ToLower(strings.TrimSpace(result.Email))
		}
		a.oauth.items[id] = p
	}
}

func (a *App) agyOAuthExchange(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Result string `json:"result"`
	}
	if !decodeJSON(w, r, &in, 16384) {
		return
	}
	id := r.PathValue("id")
	a.oauth.sweep(time.Now())
	a.oauth.mu.Lock()
	p, ok := a.oauth.items[id]
	if !ok || p.cancelled || p.owner != oauthOwner(r) || !time.Now().Before(p.expires) || oauthProviderKey(p.provider) != "agy" {
		a.oauth.mu.Unlock()
		fail(w, 404, "OAUTH_SESSION_EXPIRED", "授权会话已失效")
		return
	}
	if p.exchanging || p.submitting {
		a.oauth.mu.Unlock()
		a.writeOAuthBusy(w, r, oauthBusySessionInFlight)
		return
	}
	var code string
	var err error
	hash := p.codeHash
	if p.agyTokens == nil || strings.TrimSpace(in.Result) != "" {
		code, err = agyoauth.ParseResult(in.Result, p.agyFlow.State)
		if err != nil {
			a.oauth.mu.Unlock()
			fail(w, 422, "OAUTH_RESULT_INVALID", err.Error())
			return
		}
		hash = sha256.Sum256([]byte(code))
		if p.agyTokens != nil && p.codeHash != hash {
			a.oauth.mu.Unlock()
			fail(w, 422, "OAUTH_RESULT_INVALID", "请使用本次授权结果")
			return
		}
	}
	if p.ready && p.agyTokens != nil {
		result := *p.agyTokens
		a.oauth.mu.Unlock()
		a.writeAgyOAuthSummary(w, id, result)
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
	ctx, cancel := context.WithTimeout(r.Context(), oauthGateWait)
	defer cancel()
	at := time.Now()
	release, err := a.oauthGate.Load().acquire(ctx, oauthGateWait)
	a.oauth.stats.observe("queue", 0, time.Since(at), err == nil)
	if err != nil {
		a.writeOAuthBusy(w, r, oauthQueueBusy(ctx, oauthBusyQueueTimeout))
		return
	}
	defer release()
	exitKey := "direct"
	if p.network != nil && p.network.raw != "" {
		exitKey = p.network.raw
	}
	if gate := a.oauthExitGate.Load(); gate != nil {
		releaseExit, err := gate.acquire(ctx, exitKey)
		if err != nil {
			a.writeOAuthBusy(w, r, oauthQueueBusy(ctx, oauthBusyExitTimeout))
			return
		}
		defer releaseExit()
	}
	if s, e := a.loadOAuthDispatchSettings(); e == nil {
		releasePacing, err := oauthExitPacing.wait(ctx, exitKey, time.Duration(s.ExchangeIntervalSeconds)*time.Second)
		if err != nil {
			a.writeOAuthBusy(w, r, oauthQueueBusy(ctx, oauthBusyPacingTimeout))
			return
		}
		defer releasePacing()
	}
	a.oauth.mu.Lock()
	cur, exists := a.oauth.items[id]
	valid := exists && !cur.cancelled && time.Now().Before(cur.expires) && oauthProviderKey(cur.provider) == "agy"
	a.oauth.mu.Unlock()
	if !valid {
		fail(w, 404, "OAUTH_SESSION_EXPIRED", "授权会话已失效")
		return
	}
	if !a.oauthNetworkMatches(p) {
		fail(w, 409, "OAUTH_PROXY_CHANGED", "授权出口配置已变化，请显式作废并重新授权")
		return
	}
	if p.network == nil {
		p.network, err = a.captureOAuthNetwork(p.proxyID, "")
		if err != nil {
			fail(w, 422, "OAUTH_PROXY_INVALID", "代理不可用")
			return
		}
		a.oauth.mu.Lock()
		cur = a.oauth.items[id]
		cur.network = p.network
		a.oauth.items[id] = cur
		a.oauth.mu.Unlock()
	}
	exchangeCtx, stop := context.WithTimeout(context.WithoutCancel(r.Context()), oauthExchangeTimeout)
	defer stop()
	exchangeCtx = a.observeOAuthContext(exchangeCtx, r, p, id)
	var result agyoauth.Result
	if p.agyTokens != nil && p.ready && strings.TrimSpace(p.agyTokens.Email) != "" {
		result = *p.agyTokens
	} else if p.agyTokens != nil && strings.TrimSpace(p.agyTokens.Email) == "" {
		// Code already spent; finish the profile step only.
		result, err = agyoauth.CompleteUserInfo(exchangeCtx, p.network.client, *p.agyTokens)
		if err == nil {
			a.cacheAgyOAuthResult(id, result, p.codeHash, true)
		}
	} else {
		result, err = agyoauth.Exchange(exchangeCtx, p.network.client, code, p.agyFlow.Verifier)
		// Only reconnect-retry the token POST. IncompleteUserInfo means the code
		// was already spent; retrying Exchange would burn the cached tokens with invalid_grant.
		if _, incomplete := agyoauth.AsIncompleteUserInfo(err); !incomplete {
			if te, ok := agyoauth.AsTransportError(err); ok && te.BeforeWrite {
				if transport, ok := p.network.client.Transport.(*http.Transport); ok {
					clone := transport.Clone()
					retryClient := *p.network.client
					retryClient.Transport = clone
					p.network.close()
					p.network.client = &retryClient
					p.network.close = clone.CloseIdleConnections
					result, err = agyoauth.Exchange(exchangeCtx, p.network.client, code, p.agyFlow.Verifier)
				}
			}
		}
		if err == nil {
			a.cacheAgyOAuthResult(id, result, hash, true)
		} else if inc, ok := agyoauth.AsIncompleteUserInfo(err); ok {
			// Keep tokens so an empty exchange can retry userinfo without a new code.
			a.cacheAgyOAuthResult(id, inc.Partial, hash, false)
			a.agyOAuthFailure(w, r, p, id, err)
			return
		}
	}
	if err != nil {
		if se, ok := agyoauth.AsStatusError(err); ok && (se.Status == http.StatusBadRequest || se.Status == http.StatusUnauthorized || se.Status == http.StatusForbidden) && !se.Intercepted {
			a.dropOAuthPending(id)
		}
		a.agyOAuthFailure(w, r, p, id, err)
		return
	}
	for _, key := range oauthIdentityKeys(p) {
		a.oauthCooldown.extend(key, time.Now(), oauthCooldownDefault)
	}
	if err := a.bindAccountProxy(p.accountID, p.proxyID); err != nil {
		slog.Warn("agy oauth proxy binding write-back failed", "account", p.accountID, "err", err)
	}
	a.auditFor(r, "account.agy_oauth", "account", p.accountID, "session="+id+" ready")
	a.writeAgyOAuthSummary(w, id, result)
}

func (a *App) writeAgyOAuthSummary(w http.ResponseWriter, id string, result agyoauth.Result) {
	write(w, 200, map[string]any{
		"oauth_session_id":   id,
		"vendor":             "agy",
		"account":            result.Email,
		"credential_status":  "verified",
		"expires_at":         result.Expiry,
		"warnings":           result.Warnings,
		// Intentionally omit auth_json / tokens — onboard loads them from the session.
	})
}

func (a *App) agyOAuthFailure(w http.ResponseWriter, r *http.Request, p oauthPending, id string, err error) {
	if _, ok := agyoauth.AsIncompleteUserInfo(err); ok {
		writeError(w, r, errs.New(errs.CodeOauthRetryable).
			WithMessage("授权码已兑换，但用户信息暂不可用；请稍后再次提交同一会话（无需重新打开链接）").
			WithDetail("oauth_stage", "userinfo").
			WithDetail("oauth_session_id", id))
		return
	}
	if se, ok := agyoauth.AsStatusError(err); ok {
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
				WithMessage("用户信息暂不可用；请稍后再次提交同一会话（无需重新打开链接）").
				WithDetail("oauth_stage", "userinfo").
				WithDetail("oauth_session_id", id))
			return
		}
		writeError(w, r, errs.New(errs.CodeOauthExchangeFailed).WithDetail("oauth_stage", se.Op).WithMessage(se.Error()))
		return
	}
	if te, ok := agyoauth.AsTransportError(err); ok {
		stage := te.Op
		if stage == "" {
			stage = "transport"
		}
		if stage == "userinfo" {
			writeError(w, r, errs.New(errs.CodeOauthRetryable).
				WithMessage("用户信息暂不可用；请稍后再次提交同一会话（无需重新打开链接）").
				WithDetail("oauth_stage", "userinfo").
				WithDetail("oauth_session_id", id))
			return
		}
		writeError(w, r, errs.New(errs.CodeOauthProxyUnreachable).WithDetail("oauth_stage", stage))
		return
	}
	if re, ok := agyoauth.AsResponseError(err); ok {
		if re.Op == "userinfo" {
			writeError(w, r, errs.New(errs.CodeOauthRetryable).
				WithMessage("用户信息暂不可用；请稍后再次提交同一会话（无需重新打开链接）").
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
	msg := "AGY 授权失败"
	if err != nil && !errors.Is(err, context.Canceled) {
		msg = err.Error()
	}
	writeError(w, r, errs.New(errs.CodeOauthExchangeFailed).WithMessage(msg))
	_ = id
}

// agyAuthFromSession returns the sealed-ready auth map for an AGY oauth session.
func (a *App) agyAuthFromSession(sessionID string, owner [32]byte) (map[string]any, oauthPending, bool) {
	a.oauth.mu.Lock()
	defer a.oauth.mu.Unlock()
	p, ok := a.oauth.items[sessionID]
	if !ok || p.cancelled || p.owner != owner || oauthProviderKey(p.provider) != "agy" || !p.ready || p.agyTokens == nil {
		return nil, p, false
	}
	raw, _ := json.Marshal(p.agyTokens.Auth)
	var auth map[string]any
	_ = json.Unmarshal(raw, &auth)
	return auth, p, true
}
