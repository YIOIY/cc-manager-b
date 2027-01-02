package app

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
)

const (
	kindPlatform   = "platform"
	kindAgent      = "agent"
	kindSubaccount = "subaccount"
)

// ownershipScope is the row-level view/mutate rule for accounts and proxies:
// admins see everything; agents see every row under their agent_id; everyone
// else only sees rows they own (created_by_user_id). Empty created_by is
// admin-only. Mutations require ownership, except admins may mutate unowned
// rows. Admins reassign ownership via /assign without needing canMutate.
type ownershipScope struct {
	Admin         bool
	Agent         bool
	UserID        string
	AgentID       string
	FilterOwnerID string
}

func ownershipFrom(r *http.Request) ownershipScope {
	u := sessionUser(r)
	return ownershipScope{
		Admin:   u.Access.Super,
		Agent:   u.Kind == kindAgent,
		UserID:  u.ID,
		AgentID: u.AgentID,
	}
}

// readScope only narrows list and summary queries. It never changes the actor.
func readScope(r *http.Request) ownershipScope {
	s := ownershipFrom(r)
	if s.Admin || s.Agent {
		s.FilterOwnerID = strings.TrimSpace(r.URL.Query().Get("owner_user_id"))
	}
	return s
}

func (s ownershipScope) canView(createdBy, agentID string) bool {
	if s.Admin {
		return true
	}
	if s.Agent {
		return agentID != "" && agentID == s.AgentID
	}
	return createdBy != "" && createdBy == s.UserID
}

func (s ownershipScope) canMutate(createdBy string) bool {
	if createdBy != "" && createdBy == s.UserID {
		return true
	}
	return createdBy == "" && s.Admin
}

func agentColumn(createdByCol string) string {
	return strings.Replace(createdByCol, "created_by_user_id", "agent_id", 1)
}

// filterOwner appends a listFilter constraint for non-admins.
func (s ownershipScope) filterOwner(f *listFilter, createdByCol string) {
	if s.Admin {
		return
	}
	if s.Agent {
		f.where = append(f.where, agentColumn(createdByCol)+"=?")
		f.args = append(f.args, s.AgentID)
		return
	}
	f.where = append(f.where, createdByCol+"=?")
	f.args = append(f.args, s.UserID)
}

func (s ownershipScope) sqlAnd(column string) (string, []any) {
	var clause string
	var args []any
	if !s.Admin {
		if !s.Agent {
			return " AND " + column + "=?", []any{s.UserID}
		}
		clause = " AND " + agentColumn(column) + "=?"
		args = append(args, s.AgentID)
	}
	if s.FilterOwnerID != "" {
		clause += " AND " + column + "=?"
		args = append(args, s.FilterOwnerID)
	}
	return clause, args
}

func (s ownershipScope) accountOwnerSQL(accountColumn string) (string, []any) {
	clause, args := s.sqlAnd("created_by_user_id")
	if clause == "" {
		return "", nil
	}
	return " AND " + accountColumn + " IN (SELECT id FROM accounts WHERE 1=1" + clause + ")", args
}

func (a *App) resourceOwner(ctx context.Context, table, id string) (createdBy, agentID string, err error) {
	err = a.DB.QueryRowContext(ctx, `SELECT COALESCE(created_by_user_id,''),COALESCE(agent_id,'') FROM `+table+` WHERE id=?`, id).Scan(&createdBy, &agentID)
	return createdBy, agentID, err
}

func (a *App) creatorOf(ctx context.Context, table, id string) (string, error) {
	createdBy, _, err := a.resourceOwner(ctx, table, id)
	return createdBy, err
}

// requireVisible ensures the caller may see the row. Invisible rows look like
// missing ones so existence is not leaked across owners.
func (a *App) requireVisible(w http.ResponseWriter, r *http.Request, table, id, notFoundMsg string) (createdBy string, ok bool) {
	createdBy, agentID, err := a.resourceOwner(r.Context(), table, id)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, http.StatusNotFound, "NOT_FOUND", notFoundMsg)
		return "", false
	}
	if err != nil {
		writeError(w, r, storageError(err, "读取失败"))
		return "", false
	}
	if !ownershipFrom(r).canView(createdBy, agentID) {
		fail(w, http.StatusNotFound, "NOT_FOUND", notFoundMsg)
		return "", false
	}
	return createdBy, true
}

// requireMutable ensures the caller may change the row. Cross-owner access is
// view-only even for admins and agents; only the creator (or admin on unowned
// rows) may write.
func (a *App) requireMutable(w http.ResponseWriter, r *http.Request, table, id, notFoundMsg string) bool {
	createdBy, ok := a.requireVisible(w, r, table, id, notFoundMsg)
	if !ok {
		return false
	}
	if !ownershipFrom(r).canMutate(createdBy) {
		fail(w, http.StatusForbidden, "PERMISSION_DENIED", "只能查看他人创建的资源，不能修改")
		return false
	}
	return true
}

// requireProxyBindable checks that proxyID may be attached to an account by
// the caller: own proxies, or (admin only) unowned proxies.
func (a *App) requireProxyBindable(w http.ResponseWriter, r *http.Request, proxyID string) bool {
	if proxyID == "" {
		return true
	}
	createdBy, err := a.creatorOf(r.Context(), "proxies", proxyID)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, http.StatusUnprocessableEntity, "PROXY_INVALID", "代理不存在")
		return false
	}
	if err != nil {
		writeError(w, r, storageError(err, "代理读取失败"))
		return false
	}
	scope := ownershipFrom(r)
	if createdBy == scope.UserID {
		return true
	}
	if scope.Admin && createdBy == "" {
		return true
	}
	fail(w, http.StatusUnprocessableEntity, "PROXY_INVALID", "只能绑定自己创建的代理")
	return false
}

// jobsOwnershipSQL limits jobs to those whose account the caller can see.
// Jobs without an account_id are admin-only.
func (s ownershipScope) jobsOwnershipSQL(accountColumn string) (string, []any) {
	return s.accountOwnerSQL(accountColumn)
}
