package app

import (
	"net/http"
	"strings"
)

// lookupProxies lists proxies as picker options: no check history, no
// credentials. Claude and AGY need a dedicated exit, so a proxy bound to any
// Claude/AGY account (non-archived) is omitted. Copilot accounts may share an
// exit: proxies bound only to Copilot accounts are listed with
// copilot_shared_count, and the client offers them to Copilot only. Pass
// account_id to ignore that account's own binding (edit / reauth).
func (a *App) lookupProxies(w http.ResponseWriter, r *http.Request) {
	scope := ownershipFrom(r)
	keepAccount := strings.TrimSpace(r.URL.Query().Get("account_id"))
	bound := `SELECT proxy_id,
		SUM(CASE WHEN lower(trim(vendor))='copilot' THEN 1 ELSE 0 END) AS shared,
		SUM(CASE WHEN lower(trim(vendor))='copilot' THEN 0 ELSE 1 END) AS exclusive
		FROM accounts WHERE archived=0 AND proxy_id<>''`
	args := []any{}
	if keepAccount != "" {
		bound += ` AND id<>?`
		args = append(args, keepAccount)
	}
	query := `SELECT p.id,p.name,p.scheme,p.host,p.port,p.enabled,COALESCE(b.shared,0)
		FROM proxies p LEFT JOIN (` + bound + ` GROUP BY proxy_id) b ON b.proxy_id=p.id
		WHERE COALESCE(b.exclusive,0)=0`
	if frag, ownerArgs := scope.sqlAnd("p.created_by_user_id"); frag != "" {
		query += frag
		args = append(args, ownerArgs...)
	}
	query += ` ORDER BY p.enabled DESC,p.name,p.host,p.rowid`
	rows, err := a.DB.QueryContext(r.Context(), query, args...)
	if err != nil {
		writeError(w, r, storageError(err, "代理读取失败"))
		return
	}
	defer rows.Close()
	out := []any{}
	for rows.Next() {
		var id, name, scheme, host string
		var port, enabled, shared int
		if err = rows.Scan(&id, &name, &scheme, &host, &port, &enabled, &shared); err != nil {
			writeError(w, r, storageError(err, "代理读取失败"))
			return
		}
		out = append(out, map[string]any{"id": id, "name": name, "scheme": scheme, "host": host, "port": port, "enabled": enabled == 1, "copilot_shared_count": shared})
	}
	if err = rows.Err(); err != nil {
		writeError(w, r, storageError(err, "代理读取失败"))
		return
	}
	write(w, http.StatusOK, out)
}

// lookupConnections lists platform connections as picker options. The token
// is never part of the list; base_url is only a display fallback.
func (a *App) lookupConnections(w http.ResponseWriter, r *http.Request) {
	rows, err := a.DB.QueryContext(r.Context(), `SELECT id,name,base_url,timezone,enabled,web_username<>'' AND web_password_secret<>'' FROM platform_connections ORDER BY created_at,rowid`)
	if err != nil {
		writeError(w, r, storageError(err, "平台连接读取失败"))
		return
	}
	defer rows.Close()
	out := []any{}
	for rows.Next() {
		var id, name, base, zone string
		var enabled, webConfigured int
		if err = rows.Scan(&id, &name, &base, &zone, &enabled, &webConfigured); err != nil {
			writeError(w, r, storageError(err, "平台连接读取失败"))
			return
		}
		out = append(out, map[string]any{"id": id, "name": name, "base_url": base, "timezone": zone, "enabled": enabled == 1, "web_configured": webConfigured == 1})
	}
	if err = rows.Err(); err != nil {
		writeError(w, r, storageError(err, "平台连接读取失败"))
		return
	}
	write(w, http.StatusOK, out)
}
