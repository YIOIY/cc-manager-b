package app

import (
	"cc-manager/internal/errs"
	"database/sql"
	"errors"
	"net/http"
	"strings"
)

func (a *App) agentPublic(u userRecord) map[string]any {
	out := a.userPublic(u)
	var subaccounts, accounts int
	_ = a.DB.QueryRow(`SELECT COUNT(*) FROM users WHERE kind=? AND agent_id=?`, kindSubaccount, u.ID).Scan(&subaccounts)
	_ = a.DB.QueryRow(`SELECT COUNT(*) FROM accounts WHERE agent_id=?`, u.ID).Scan(&accounts)
	out["subaccount_count"] = subaccounts
	out["account_count"] = accounts
	return out
}

func (a *App) listUsersByKind(w http.ResponseWriter, r *http.Request, kind, agentID string) {
	query := `SELECT ` + userColumns + ` FROM users WHERE kind=?`
	args := []any{kind}
	if agentID != "" {
		query += ` AND agent_id=?`
		args = append(args, agentID)
	}
	page, size, paged, ok := pageParams(w, r)
	if !ok {
		return
	}
	total := 0
	if paged {
		if err := a.DB.QueryRowContext(r.Context(), "SELECT COUNT(*) FROM ("+query+")", args...).Scan(&total); err != nil {
			writeError(w, r, storageError(err, "读取用户数量失败"))
			return
		}
		query += ` ORDER BY created_at DESC,rowid DESC LIMIT ? OFFSET ?`
		args = append(args, size, (page-1)*size)
	} else {
		query += ` ORDER BY created_at,rowid`
	}
	rows, err := a.DB.QueryContext(r.Context(), query, args...)
	if err != nil {
		writeError(w, r, storageError(err, "读取用户失败"))
		return
	}
	users := []userRecord{}
	for rows.Next() {
		u, _, err := scanUser(rows)
		if err != nil {
			rows.Close()
			writeError(w, r, storageError(err, "读取用户失败"))
			return
		}
		users = append(users, u)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		writeError(w, r, storageError(err, "读取用户失败"))
		return
	}
	out, err := a.teamRows(r.Context(), users, kind, agentID)
	if err != nil {
		writeError(w, r, storageError(err, "读取团队统计失败"))
		return
	}
	if paged {
		write(w, http.StatusOK, pagedEnvelope(out, page, size, total))
		return
	}
	write(w, http.StatusOK, out)
}

func (a *App) listAgents(w http.ResponseWriter, r *http.Request) {
	a.listUsersByKind(w, r, kindAgent, "")
}

func (a *App) listSubaccounts(w http.ResponseWriter, r *http.Request) {
	agentID, ok := a.subaccountScope(w, r, "")
	if !ok {
		return
	}
	a.listUsersByKind(w, r, kindSubaccount, agentID)
}

func (a *App) listAgentSubaccounts(w http.ResponseWriter, r *http.Request) {
	agentID, ok := a.subaccountScope(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	a.listUsersByKind(w, r, kindSubaccount, agentID)
}

// subaccountScope resolves which agent tree the caller may manage.
// Agents always see their own tree; platform admins must name the agent.
func (a *App) subaccountScope(w http.ResponseWriter, r *http.Request, agentID string) (string, bool) {
	me := sessionUser(r)
	if me.Kind == kindAgent {
		if agentID != "" && agentID != me.ID {
			fail(w, http.StatusNotFound, "NOT_FOUND", "代理商不存在")
			return "", false
		}
		return me.ID, true
	}
	if !me.Access.Super {
		fail(w, http.StatusForbidden, "PERMISSION_DENIED", "没有权限")
		return "", false
	}
	agentID = strings.TrimSpace(agentID)
	if agentID == "" {
		fail(w, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "请指定代理商")
		return "", false
	}
	agent, err := a.userByID(agentID)
	if err != nil || agent.Kind != kindAgent {
		fail(w, http.StatusNotFound, "NOT_FOUND", "代理商不存在")
		return "", false
	}
	return agent.ID, true
}

type hierarchyUserInput struct {
	Username          string `json:"username"`
	Nickname          string `json:"nickname"`
	Remark            string `json:"remark"`
	Password          string `json:"password"`
	CanOnboard        *bool  `json:"can_onboard"`
	DailyOnboardLimit *int   `json:"daily_onboard_limit"`
}

func (a *App) createAgent(w http.ResponseWriter, r *http.Request) {
	a.createHierarchyUser(w, r, kindAgent, "")
}

func (a *App) createSubaccount(w http.ResponseWriter, r *http.Request) {
	agentID, ok := a.subaccountScope(w, r, "")
	if !ok {
		return
	}
	a.createHierarchyUser(w, r, kindSubaccount, agentID)
}

func (a *App) createAgentSubaccount(w http.ResponseWriter, r *http.Request) {
	agentID, ok := a.subaccountScope(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	a.createHierarchyUser(w, r, kindSubaccount, agentID)
}

func (a *App) createHierarchyUser(w http.ResponseWriter, r *http.Request, kind, agentID string) {
	var in hierarchyUserInput
	if !decodeJSON(w, r, &in, 16<<10) {
		return
	}
	in.Username = strings.TrimSpace(in.Username)
	var problems errs.Fields
	if !usernamePattern.MatchString(in.Username) {
		problems.Invalid("username", "账号需为 2–64 位字母、数字或 . _ @ -")
	}
	nickname, nickProblem := normalizeNickname(in.Nickname)
	if nickProblem != "" {
		problems.Add("nickname", errs.FieldOutOfRange, nickProblem)
	}
	remark, remarkProblem := normalizeRemark(in.Remark)
	if remarkProblem != "" {
		problems.Add("remark", errs.FieldOutOfRange, remarkProblem)
	}
	hash, err := HashPassword(in.Password)
	if err != nil {
		problems.Add("password", errs.FieldOutOfRange, "密码至少 12 位")
	}
	daily := 0
	if in.DailyOnboardLimit != nil {
		if *in.DailyOnboardLimit < 0 || *in.DailyOnboardLimit > 100000 {
			problems.Add("daily_onboard_limit", errs.FieldOutOfRange, "须为 0–100000（0 表示不限制）")
		} else {
			daily = *in.DailyOnboardLimit
		}
	}
	if e := problems.Err(); e != nil {
		writeError(w, r, e)
		return
	}
	if kind == kindSubaccount {
		agent, err := a.userByID(agentID)
		if err != nil || agent.Kind != kindAgent {
			fail(w, http.StatusNotFound, "NOT_FOUND", "代理商不存在")
			return
		}
		if !agent.Enabled {
			fail(w, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "代理商已停用，不能新建子账号")
			return
		}
	}
	canOnboard := 1
	if in.CanOnboard != nil && !*in.CanOnboard {
		canOnboard = 0
	}
	tx, err := a.DB.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, r, storageError(err, "用户保存失败"))
		return
	}
	defer tx.Rollback()
	id, stamp := newID(), now()
	storedAgentID := agentID
	roleID := roleSubaccountID
	if kind == kindAgent {
		storedAgentID = id
		roleID = roleAgentID
	}
	if _, err = tx.Exec(`INSERT INTO users(id,username,nickname,remark,password_hash,enabled,can_onboard,daily_onboard_limit,version,created_at,updated_at,kind,agent_id) VALUES(?,?,?,?,?,1,?,?,1,?,?,?,?)`,
		id, in.Username, nickname, remark, hash, canOnboard, daily, stamp, stamp, kind, storedAgentID); err != nil {
		dbError(w, r, err, "USER_EXISTS", "账号已存在", "用户保存失败")
		return
	}
	if err = replaceUserRoles(tx, id, []string{roleID}); err != nil {
		writeError(w, r, storageError(err, "用户角色保存失败"))
		return
	}
	if err = tx.Commit(); err != nil {
		writeError(w, r, storageError(err, "用户保存失败"))
		return
	}
	action := "agent.create"
	if kind == kindSubaccount {
		action = "subaccount.create"
	}
	a.auditFor(r, action, "user", id, in.Username)
	u, _ := a.userByID(id)
	if kind == kindAgent {
		write(w, http.StatusCreated, a.agentPublic(u))
		return
	}
	write(w, http.StatusCreated, a.userPublic(u))
}

func (a *App) updateAgent(w http.ResponseWriter, r *http.Request) {
	a.updateHierarchyUser(w, r, r.PathValue("id"), kindAgent, "")
}

func (a *App) updateSubaccount(w http.ResponseWriter, r *http.Request) {
	agentID, ok := a.subaccountScope(w, r, "")
	if !ok {
		return
	}
	a.updateHierarchyUser(w, r, r.PathValue("id"), kindSubaccount, agentID)
}

func (a *App) updateAgentSubaccount(w http.ResponseWriter, r *http.Request) {
	agentID, ok := a.subaccountScope(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	a.updateHierarchyUser(w, r, r.PathValue("userId"), kindSubaccount, agentID)
}

func (a *App) updateHierarchyUser(w http.ResponseWriter, r *http.Request, id, kind, agentID string) {
	var in struct {
		Enabled           *bool   `json:"enabled"`
		CanOnboard        *bool   `json:"can_onboard"`
		DailyOnboardLimit *int    `json:"daily_onboard_limit"`
		Password          string  `json:"password"`
		Nickname          *string `json:"nickname"`
		Remark            *string `json:"remark"`
		Kind              *string `json:"kind"`
		AgentID           *string `json:"agent_id"`
		ExpectedVersion   int     `json:"expected_version"`
	}
	if !decodeJSON(w, r, &in, 16<<10) {
		return
	}
	if in.Kind != nil || in.AgentID != nil {
		fail(w, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "不能修改用户类型或所属代理商")
		return
	}
	target, err := a.userByID(id)
	if err != nil || target.Kind != kind || (kind == kindSubaccount && target.AgentID != agentID) {
		fail(w, http.StatusNotFound, "NOT_FOUND", "用户不存在")
		return
	}
	if in.ExpectedVersion != 0 && in.ExpectedVersion != target.Version {
		fail(w, http.StatusConflict, "VERSION_CONFLICT", "用户资料已更新，请刷新后重试")
		return
	}
	me := sessionUser(r)
	resetPerm := PermAgentsResetPassword
	if kind == kindSubaccount {
		resetPerm = PermSubaccountsResetPassword
	}
	if in.Password != "" && !me.Access.allows(resetPerm) {
		fail(w, http.StatusForbidden, "PERMISSION_DENIED", "没有重置密码的权限")
		return
	}
	if in.Enabled != nil && !*in.Enabled && target.ID == me.ID {
		fail(w, http.StatusUnprocessableEntity, "SELF_DISABLE", "不能停用自己")
		return
	}
	if kind == kindSubaccount && in.Enabled != nil && *in.Enabled {
		agent, err := a.userByID(target.AgentID)
		if err != nil || !agent.Enabled {
			fail(w, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "代理商已停用，不能启用子账号")
			return
		}
	}
	sets, args, detail := []string{}, []any{}, []string{}
	if in.Enabled != nil {
		sets, args = append(sets, "enabled=?"), append(args, boolInt(*in.Enabled))
		detail = append(detail, map[bool]string{true: "enabled", false: "disabled"}[*in.Enabled])
	}
	if in.CanOnboard != nil {
		sets, args = append(sets, "can_onboard=?"), append(args, boolInt(*in.CanOnboard))
		detail = append(detail, map[bool]string{true: "can_onboard", false: "can_onboard_off"}[*in.CanOnboard])
	}
	if in.DailyOnboardLimit != nil {
		if *in.DailyOnboardLimit < 0 || *in.DailyOnboardLimit > 100000 {
			writeError(w, r, fieldErr("daily_onboard_limit", errs.FieldOutOfRange, "须为 0–100000（0 表示不限制）"))
			return
		}
		sets, args = append(sets, "daily_onboard_limit=?"), append(args, *in.DailyOnboardLimit)
		detail = append(detail, "daily_onboard_limit")
	}
	if in.Password != "" {
		hash, err := HashPassword(in.Password)
		if err != nil {
			writeError(w, r, fieldErr("password", errs.FieldOutOfRange, "密码至少 12 位"))
			return
		}
		sets, args = append(sets, "password_hash=?"), append(args, hash)
		detail = append(detail, "password")
	}
	if in.Nickname != nil {
		nickname, nickProblem := normalizeNickname(*in.Nickname)
		if nickProblem != "" {
			writeError(w, r, fieldErr("nickname", errs.FieldOutOfRange, nickProblem))
			return
		}
		sets, args = append(sets, "nickname=?"), append(args, nickname)
		detail = append(detail, "nickname")
	}
	if in.Remark != nil {
		remark, remarkProblem := normalizeRemark(*in.Remark)
		if remarkProblem != "" {
			writeError(w, r, fieldErr("remark", errs.FieldOutOfRange, remarkProblem))
			return
		}
		sets, args = append(sets, "remark=?"), append(args, remark)
		detail = append(detail, "remark")
	}
	if len(sets) == 0 {
		fail(w, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "没有可更新字段")
		return
	}
	tx, err := a.DB.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, r, storageError(err, "用户更新失败"))
		return
	}
	defer tx.Rollback()
	sets = append(sets, "version=version+1", "updated_at=?")
	args = append(args, now(), id, target.Version)
	if _, err = tx.Exec(`UPDATE users SET `+strings.Join(sets, ",")+` WHERE id=? AND version=?`, args...); err != nil {
		writeError(w, r, storageError(err, "用户更新失败"))
		return
	}
	cascadeIDs := []string{}
	if kind == kindAgent && in.Enabled != nil && !*in.Enabled {
		rows, err := tx.Query(`SELECT id FROM users WHERE kind=? AND agent_id=?`, kindSubaccount, target.ID)
		if err != nil {
			writeError(w, r, storageError(err, "用户更新失败"))
			return
		}
		for rows.Next() {
			var subID string
			if err = rows.Scan(&subID); err != nil {
				rows.Close()
				writeError(w, r, storageError(err, "用户更新失败"))
				return
			}
			cascadeIDs = append(cascadeIDs, subID)
		}
		rows.Close()
		if _, err = tx.Exec(`UPDATE users SET enabled=0,version=version+1,updated_at=? WHERE kind=? AND agent_id=?`, now(), kindSubaccount, target.ID); err != nil {
			writeError(w, r, storageError(err, "用户更新失败"))
			return
		}
		detail = append(detail, "cascade_subaccounts")
	}
	if err = tx.Commit(); err != nil {
		writeError(w, r, storageError(err, "用户更新失败"))
		return
	}
	if (in.Enabled != nil && !*in.Enabled) || in.Password != "" {
		a.sessions.revokeUser(target.ID)
		for _, subID := range cascadeIDs {
			a.sessions.revokeUser(subID)
		}
	}
	action := "agent.update"
	if kind == kindSubaccount {
		action = "subaccount.update"
	}
	a.auditFor(r, action, "user", id, target.Username+" "+strings.Join(detail, ","))
	u, _ := a.userByID(id)
	if kind == kindAgent {
		write(w, http.StatusOK, a.agentPublic(u))
		return
	}
	write(w, http.StatusOK, a.userPublic(u))
}

func (a *App) lookupOwners(w http.ResponseWriter, r *http.Request) {
	scope := ownershipFrom(r)
	query := `SELECT id,username,COALESCE(nickname,''),kind,COALESCE(agent_id,''),enabled FROM users WHERE 1=1`
	args := []any{}
	switch {
	case scope.Admin:
	case scope.Agent:
		query += ` AND agent_id=?`
		args = append(args, scope.AgentID)
	default:
		query += ` AND id=?`
		args = append(args, scope.UserID)
	}
	query += ` ORDER BY username`
	rows, err := a.DB.QueryContext(r.Context(), query, args...)
	if err != nil {
		writeError(w, r, storageError(err, "读取用户失败"))
		return
	}
	defer rows.Close()
	out := []any{}
	for rows.Next() {
		var id, username, nickname, kind, agentID string
		var enabled bool
		if err = rows.Scan(&id, &username, &nickname, &kind, &agentID, &enabled); err != nil {
			writeError(w, r, storageError(err, "读取用户失败"))
			return
		}
		out = append(out, map[string]any{"id": id, "username": username, "nickname": nickname, "kind": kind, "agent_id": agentID, "enabled": enabled})
	}
	if err = rows.Err(); err != nil {
		writeError(w, r, storageError(err, "读取所属用户失败"))
		return
	}
	write(w, http.StatusOK, out)
}

func (a *App) resourceAgentID(table, id string) (string, error) {
	var agentID string
	err := a.DB.QueryRow(`SELECT COALESCE(agent_id,'') FROM `+table+` WHERE id=?`, id).Scan(&agentID)
	return agentID, err
}

func (a *App) userKind(id string) (kind, agentID string, err error) {
	err = a.DB.QueryRow(`SELECT COALESCE(kind,'platform'),COALESCE(agent_id,'') FROM users WHERE id=?`, id).Scan(&kind, &agentID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", err
	}
	return kind, agentID, err
}
