package app

import (
	"context"
	"database/sql"
	"sort"

	"cc-manager/internal/errs"
)

// All new pool bindings are checked in the transaction that writes them.
// Copilot may share only with Copilot; archived accounts do not occupy a proxy.
func checkProxySharing(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, proxyID, accountID, vendor string) *apiError {
	if proxyID == "" {
		return nil
	}
	var occupied bool
	err := q.QueryRowContext(ctx, `SELECT EXISTS(
		SELECT 1 FROM accounts WHERE proxy_id=? AND archived=0 AND id<>?
		AND (?<>'copilot' OR lower(trim(vendor))<>'copilot')
	)`, proxyID, accountID, oauthProviderKey(vendor)).Scan(&occupied)
	if err != nil {
		return storageError(err, "代理绑定读取失败")
	}
	if occupied {
		message := "该代理已被其他厂商或独占账号使用，请更换代理"
		return errs.New(errs.CodeProxyInUse).WithMessage(message).WithHint("请选择空闲代理或仅被 Copilot 账号使用的适用代理").
			WithFields(errs.FieldError{Field: "proxy_id", Code: errs.FieldUnsupportedValue, Message: message})
	}
	return nil
}

// A reauthorization can change the supplier's binding before its local
// write. Serialize claims on the same target proxy across that remote call,
// always acquiring locks before opening a database transaction.
func (a *App) lockProxyBindings(ctx context.Context, proxyIDs ...string) (func(), error) {
	sort.Strings(proxyIDs)
	var releases []func()
	release := func() {
		for i := len(releases) - 1; i >= 0; i-- {
			releases[i]()
		}
	}
	previous := ""
	for _, id := range proxyIDs {
		if id == "" || id == previous {
			continue
		}
		unlock, err := a.proxyBindingLocks.lock(ctx, id)
		if err != nil {
			release()
			return nil, err
		}
		releases = append(releases, unlock)
		previous = id
	}
	return release, nil
}
