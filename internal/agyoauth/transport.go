package agyoauth

import (
	"context"
	"crypto/tls"
	"errors"
	"net/http"
	"net/http/httptrace"
	"sync/atomic"
	"time"

	"cc-manager/internal/upstreamlog"
)

type HeaderProfile struct {
	UserAgent      string
	AcceptLanguage string
}

const defaultUserAgent = "antigravity/1.11.5 (external, cli)"
const defaultAcceptLanguage = "en-US,en;q=0.9"

type headerProfileKey struct{}
type observerKey struct{}

type Observation struct {
	Stage    string
	Status   int
	Duration time.Duration
	Kind     string
}

func WithHeaderProfile(ctx context.Context, profile HeaderProfile) context.Context {
	return context.WithValue(ctx, headerProfileKey{}, profile)
}

func HeaderProfileFrom(ctx context.Context) HeaderProfile {
	profile, _ := ctx.Value(headerProfileKey{}).(HeaderProfile)
	if profile.UserAgent == "" {
		profile.UserAgent = defaultUserAgent
	}
	if profile.AcceptLanguage == "" {
		profile.AcceptLanguage = defaultAcceptLanguage
	}
	return profile
}

func WithObserver(ctx context.Context, observer func(Observation)) context.Context {
	return context.WithValue(ctx, observerKey{}, observer)
}

type TransportError struct {
	Op          string
	BeforeWrite bool
}

func (e *TransportError) Error() string {
	return "连接 AGY 授权服务中断，请检查网络或代理"
}

func AsTransportError(err error) (*TransportError, bool) {
	// Token succeeded but userinfo failed: callers must cache Partial and retry
	// CompleteUserInfo. Piercing to the cause would re-run the spent-code exchange.
	if _, incomplete := AsIncompleteUserInfo(err); incomplete {
		return nil, false
	}
	var te *TransportError
	if errors.As(err, &te) {
		return te, true
	}
	return nil, false
}

func applicationHeaders(ctx context.Context, r *http.Request) {
	profile := HeaderProfileFrom(ctx)
	r.Header.Set("User-Agent", profile.UserAgent)
	r.Header.Set("Accept-Language", profile.AcceptLanguage)
	if r.Header.Get("Accept") == "" {
		r.Header.Set("Accept", "application/json")
	}
}

func observeResponse(ctx context.Context, client *http.Client, r *http.Request, op string, consume func(*http.Response) error) (err error) {
	started := time.Now()
	status := 0
	defer func() {
		observer, _ := ctx.Value(observerKey{}).(func(Observation))
		if observer == nil {
			return
		}
		kind := "success"
		if err != nil {
			kind = "status"
			if _, ok := AsTransportError(err); ok {
				kind = "transport"
			} else if _, ok := AsResponseError(err); ok {
				kind = "response"
			}
		}
		observer(Observation{Stage: op, Status: status, Duration: time.Since(started), Kind: kind})
	}()
	var connected, wrote, establishmentFailed atomic.Bool
	trace := &httptrace.ClientTrace{
		GotConn:      func(httptrace.GotConnInfo) { connected.Store(true) },
		WroteHeaders: func() { wrote.Store(true) },
		WroteRequest: func(httptrace.WroteRequestInfo) { wrote.Store(true) },
		DNSDone: func(info httptrace.DNSDoneInfo) {
			if info.Err != nil {
				establishmentFailed.Store(true)
			}
		},
		ConnectDone: func(_, _ string, e error) {
			if e != nil {
				establishmentFailed.Store(true)
			}
		},
		TLSHandshakeDone: func(_ tls.ConnectionState, e error) {
			if e != nil {
				establishmentFailed.Store(true)
			}
		},
	}
	r = r.WithContext(httptrace.WithClientTrace(r.Context(), trace))
	applicationHeaders(ctx, r)
	res, e := upstreamlog.Do(client, r, "agy_oauth")
	if e != nil {
		return &TransportError{Op: op, BeforeWrite: establishmentFailed.Load() && !connected.Load() && !wrote.Load()}
	}
	defer res.Body.Close()
	status = res.StatusCode
	return consume(res)
}
