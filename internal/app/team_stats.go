package app

import (
	"context"
	"database/sql"
)

// Limit both role and business queries to the users on this page.
func (a *App) teamRows(ctx context.Context, users []userRecord, kind, agentID string) ([]any, error) {
	out := make([]any, 0, len(users))
	if len(users) == 0 {
		return out, nil
	}
	ids := make([]any, 0, len(users))
	for _, u := range users {
		ids = append(ids, u.ID)
	}
	roles, err := a.teamRoles(ctx, ids)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]map[string]any, len(users))
	for _, u := range users {
		item := publicUser(u, *roles[u.ID])
		item["account_count"] = 0
		if kind == kindAgent {
			item["subaccount_count"] = 0
		} else {
			item["linked_count"] = 0
			item["active_count"] = 0
			item["bill_usd"] = nil
		}
		byID[u.ID] = item
		out = append(out, item)
	}
	if kind == kindAgent {
		err = a.agentCounts(ctx, ids, byID)
	} else {
		err = a.memberCounts(ctx, agentID, ids, byID)
	}
	return out, err
}

func (a *App) teamRoles(ctx context.Context, ids []any) (map[string]*access, error) {
	result := make(map[string]*access, len(ids))
	for _, id := range ids {
		result[id.(string)] = &access{Roles: []roleRef{}, Permissions: map[Permission]bool{}}
	}
	rows, err := a.DB.QueryContext(ctx, `SELECT ur.user_id,r.id,r.name,r.builtin,r.permissions_json
 FROM user_roles ur JOIN roles r ON r.id=ur.role_id WHERE ur.user_id IN (`+marks(len(ids))+`)
 ORDER BY ur.user_id,r.builtin DESC,r.name`, ids...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, perms string
		var ref roleRef
		var builtin int
		if err = rows.Scan(&id, &ref.ID, &ref.Name, &builtin, &perms); err != nil {
			return nil, err
		}
		result[id].addRole(ref, builtin, perms)
	}
	return result, rows.Err()
}

func (a *App) agentCounts(ctx context.Context, ids []any, byID map[string]map[string]any) error {
	rows, err := a.DB.QueryContext(ctx, `SELECT id,
 (SELECT COUNT(*) FROM users s WHERE s.kind='subaccount' AND s.agent_id=u.id),
 (SELECT COUNT(*) FROM accounts a WHERE a.agent_id=u.id)
 FROM users u WHERE u.id IN (`+marks(len(ids))+`)`, ids...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var members, accounts int
		if err = rows.Scan(&id, &members, &accounts); err != nil {
			return err
		}
		byID[id]["subaccount_count"] = members
		byID[id]["account_count"] = accounts
	}
	return rows.Err()
}

// Aggregate bills separately per account to avoid counting an account once per model/day.
func (a *App) memberCounts(ctx context.Context, agentID string, ids []any, byID map[string]map[string]any) error {
	rate := "COALESCE(c.usd_cny_rate,?)"
	query := `SELECT t.created_by_user_id,COUNT(*),SUM(t.onboarding_state='linked'),
 SUM(t.archived=0 AND t.onboarding_state='linked' AND lower(t.platform_status)='using' AND NOT (` + accountAbnormalPredicate() + `)),
 SUM((SELECT SUM(` + usdCentsSQL("b.cost_fen", rate) + `) FROM platform_bill_models b
 LEFT JOIN platform_connections c ON c.id=b.connection_id WHERE b.account_id=t.id))
 FROM (` + accountListBase + ` WHERE a.agent_id=? AND a.created_by_user_id IN (` + marks(len(ids)) + `)) t
 GROUP BY t.created_by_user_id`
	args := append([]any{defaultUSDCNYRate, defaultUSDCNYRate, agentID}, ids...)
	rows, err := a.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var total, linked, active int
		var cents sql.NullInt64
		if err = rows.Scan(&id, &total, &linked, &active, &cents); err != nil {
			return err
		}
		item := byID[id]
		item["account_count"], item["linked_count"], item["active_count"] = total, linked, active
		if cents.Valid {
			item["bill_usd"] = usdText(cents.Int64)
		}
	}
	return rows.Err()
}
