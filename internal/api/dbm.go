// SPDX-License-Identifier: Apache-2.0

package api

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/store"
	"github.com/xmarthost/x-panel/internal/validate"
)

func (s *Server) dbmRoutes(r chi.Router) {
	s.op(r, "POST", "/user/databases/{id}/check", "databases", "Check every table of a database", nil, s.h(s.checkDatabase(false)))
	s.op(r, "POST", "/user/databases/{id}/repair", "databases", "Repair the tables of a database", nil, s.h(s.checkDatabase(true)))
	s.op(r, "PUT", "/user/databases/{id}/name", "databases", "Rename a database; its users keep their privileges", NameReq{}, s.h(s.renameDatabase))
	s.op(r, "PUT", "/user/db-users/{id}/name", "databases", "Rename a database user; password and privileges stay", NameReq{}, s.h(s.renameDBUser))
	s.op(r, "GET", "/user/db-grants/{db}/{user}", "databases", "Privileges of a user on a database", nil, s.h(s.getGrant))
}

func (s *Server) ownDatabase(r *http.Request, key string) (store.Database, error) {
	d, err := store.One[store.Database](r.Context(), s.Store.DB, `SELECT *, '' AS users FROM databases WHERE id=? AND user_id=?`, idParam(r, key), userOf(r).ID)
	if err != nil {
		return d, notFound()
	}
	return d, nil
}

func (s *Server) checkDatabase(repair bool) func(http.ResponseWriter, *http.Request) (any, error) {
	return func(w http.ResponseWriter, r *http.Request) (any, error) {
		d, err := s.ownDatabase(r, "id")
		if err != nil {
			return nil, err
		}
		var out rpc.DBCheckResult
		if err := s.agentCall(r, rpc.MDBCheck, rpc.DBCheckReq{Owner: userOf(r).Username, Name: d.Name, Repair: repair}, &out); err != nil {
			return nil, err
		}
		if repair {
			s.audit(r, "db.repair", d.Name, "", true)
		}
		return map[string]any{"name": d.Name, "tables": out.Tables}, nil
	}
}

func (s *Server) getGrant(w http.ResponseWriter, r *http.Request) (any, error) {
	d, err := s.ownDatabase(r, "db")
	if err != nil {
		return nil, err
	}
	du, err := s.ownDBUser(r, idParam(r, "user"))
	if err != nil {
		return nil, err
	}
	privs := []string{}
	var p string
	if err := s.Store.DB.QueryRowContext(r.Context(), `SELECT privileges FROM db_grants WHERE db_id=? AND dbuser_id=?`, d.ID, du.ID).Scan(&p); err == nil && p != "" {
		privs = strings.Split(p, ",")
	}
	return map[string]any{"privileges": privs}, nil
}

func (s *Server) renameDatabase(w http.ResponseWriter, r *http.Request) (any, error) {
	var in NameReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	u := userOf(r)
	d, err := s.ownDatabase(r, "id")
	if err != nil {
		return nil, err
	}
	name := s.prefixed(u, in.Name)
	if len(name) > 64 {
		return nil, tooLong("name", 64-len(u.Username)-1)
	}
	if err := validate.DBName(u.Username, name); err != nil {
		return nil, badField(err.Error(), "name")
	}
	if name == d.Name {
		return map[string]any{"name": name}, nil
	}
	var n int
	if err := s.Store.DB.QueryRowContext(r.Context(), `SELECT COUNT(*) FROM databases WHERE name=?`, name).Scan(&n); err != nil {
		return nil, err
	}
	if n > 0 {
		return nil, conflict("already_exists")
	}
	if err := s.agentCall(r, rpc.MDBRename, rpc.DBRenameReq{Owner: u.Username, Name: d.Name, NewName: name}, nil); err != nil {
		return nil, err
	}
	// the tables have moved: from here on a closed browser must not stop it
	ctx, cancel := undoCtx(r.Context())
	defer cancel()
	if _, err := s.Store.DB.ExecContext(ctx, `UPDATE databases SET name=? WHERE id=?`, name, d.ID); err != nil {
		return nil, err
	}
	if _, err := s.Store.DB.ExecContext(ctx, `UPDATE appx_installs SET db_name=? WHERE user_id=? AND db_name=?`, name, u.ID, d.Name); err != nil {
		return nil, err
	}
	type grant struct{ user, privs string }
	var grants []grant
	rows, err := s.Store.DB.QueryContext(ctx, `SELECT du.name, g.privileges FROM db_grants g JOIN db_users du ON du.id=g.dbuser_id WHERE g.db_id=?`, d.ID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var g grant
		if err := rows.Scan(&g.user, &g.privs); err != nil {
			rows.Close()
			return nil, err
		}
		grants = append(grants, g)
	}
	rows.Close()
	var first error
	for _, g := range grants {
		err := s.agentCallCtx(ctx, rpc.MDBGrant, rpc.DBGrant{Owner: u.Username, DB: name, User: g.user, Privileges: strings.Split(g.privs, ",")}, nil)
		if err == nil {
			err = s.agentCallCtx(ctx, rpc.MDBRevoke, rpc.DBGrant{Owner: u.Username, DB: d.Name, User: g.user}, nil)
		}
		if err != nil && first == nil {
			first = err
		}
	}
	s.audit(r, "db.rename", d.Name, name, first == nil)
	if first != nil {
		return nil, first
	}
	return map[string]any{"name": name}, nil
}

func (s *Server) renameDBUser(w http.ResponseWriter, r *http.Request) (any, error) {
	var in NameReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	u := userOf(r)
	du, err := s.ownDBUser(r, idParam(r, "id"))
	if err != nil {
		return nil, err
	}
	name := s.prefixed(u, in.Name)
	if len(name) > 32 {
		return nil, tooLong("name", 32-len(u.Username)-1)
	}
	if err := validate.DBUser(u.Username, name); err != nil {
		return nil, badField(err.Error(), "name")
	}
	if name == pmaUserName(u.Username) {
		return nil, bad("reserved_db_user")
	}
	if name == du.Name {
		return map[string]any{"name": name}, nil
	}
	if err := s.agentCall(r, rpc.MDBUserRename, rpc.DBRenameReq{Owner: u.Username, Name: du.Name, NewName: name}, nil); err != nil {
		return nil, err
	}
	ctx, cancel := undoCtx(r.Context())
	defer cancel()
	if _, err := s.Store.DB.ExecContext(ctx, `UPDATE db_users SET name=? WHERE id=?`, name, du.ID); err != nil {
		// keep both sides alike
		_ = s.agentCallCtx(ctx, rpc.MDBUserRename, rpc.DBRenameReq{Owner: u.Username, Name: name, NewName: du.Name}, nil)
		return nil, err
	}
	if _, err := s.Store.DB.ExecContext(ctx, `UPDATE appx_installs SET db_user=? WHERE user_id=? AND db_user=?`, name, u.ID, du.Name); err != nil {
		return nil, err
	}
	s.audit(r, "db.user_rename", du.Name, name, true)
	return map[string]any{"name": name}, nil
}
