// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/rbac"
	"github.com/xmarthost/x-panel/internal/store"
	"github.com/xmarthost/x-panel/internal/validate"
)

// PostgreSQL Databases: databases, logins and who may use what, in the form
// the MySQL page has. The work is in internal/agent/pg.go.

type PGCreateReq struct {
	Name     string `json:"name"`
	Password string `json:"password,omitempty"` // also create a login with the same name
}

type PGUserReq struct {
	Name     string `json:"name"`
	Password string `json:"password"`
}

type PGPasswordReq struct {
	Password string `json:"password"`
}

type PGGrantReq struct {
	DBID   int64 `json:"db_id"`
	UserID int64 `json:"user_id"`
}

type PGWizardReq struct {
	Name     string `json:"name"`
	User     string `json:"user"`
	Password string `json:"password"`
}

type pgRow struct {
	ID        int64  `db:"id" json:"id"`
	Name      string `db:"name" json:"name"`
	Users     string `db:"users" json:"users"`
	SizeBytes int64  `db:"size_bytes" json:"size_bytes"`
	CreatedAt int64  `db:"created_at" json:"created_at"`
}

type pgUserRow struct {
	ID        int64  `db:"id" json:"id"`
	Name      string `db:"name" json:"name"`
	DBs       string `db:"dbs" json:"dbs"`
	CreatedAt int64  `db:"created_at" json:"created_at"`
}

func (s *Server) mountPG(r chi.Router) {
	op := func(method, path, text string, body any, h func(http.ResponseWriter, *http.Request) (any, error)) {
		s.op(r, method, "/user/postgresql"+path, "databases", "PostgreSQL: "+text, body, s.h(h))
	}
	op("GET", "", "status, own databases and logins", nil, s.listPG)
	op("POST", "", "create a database", PGCreateReq{}, s.createPG)
	op("DELETE", "/{id}", "delete a database", nil, s.deletePG)
	op("PUT", "/{id}/name", "rename a database", NameReq{}, s.renamePG)
	op("POST", "/users", "create a login", PGUserReq{}, s.createPGUser)
	op("DELETE", "/users/{id}", "delete a login", nil, s.deletePGUser)
	op("PUT", "/users/{id}/password", "change the password of a login", PGPasswordReq{}, s.passwordPG)
	op("PUT", "/users/{id}/name", "rename a login", NameReq{}, s.renamePGUser)
	op("POST", "/grants", "let a login use a database", PGGrantReq{}, s.grantPG)
	op("DELETE", "/grants/{db}/{user}", "take a database away from a login", nil, s.revokePG)
	op("POST", "/sync", "Synchronize Grants: set the rights of every login again", nil, s.syncPG)
	op("POST", "/wizard", "database, login and grant in one step; all or nothing", PGWizardReq{}, s.wizardPG)
}

func (s *Server) mountPGAdmin(r chi.Router) {
	s.opPermReauth(r, rbac.RootAccess, "POST", "/admin/postgresql", "databases", "Configure PostgreSQL: install it, repair the access rules, set the password of postgres, or create the logins again (op: install, access, password, users)", rpc.PGServer{}, s.h(s.configurePG))
}

func (s *Server) pgStatus(r *http.Request) rpc.PGStatus {
	var st rpc.PGStatus
	if err := s.agentCall(r, rpc.MPGStatus, rpc.Empty{}, &st); err != nil {
		return rpc.PGStatus{Status: "unreachable", Reason: "agent"}
	}
	return st
}

func (s *Server) requirePG(r *http.Request) error {
	switch st := s.pgStatus(r); st.Status {
	case "ok":
		return nil
	case "not_installed":
		return &apiError{Status: 422, Code: "pg_not_installed", Message: st.Reason}
	default:
		return &apiError{Status: 503, Code: "pg_unreachable"}
	}
}

func (s *Server) listPG(_ http.ResponseWriter, r *http.Request) (any, error) {
	u := userOf(r)
	st := s.pgStatus(r)
	dbs, err := store.Select[pgRow](r.Context(), s.Store.DB, `SELECT d.id, d.name, d.created_at, 0 AS size_bytes, COALESCE((SELECT group_concat(u.name, ',') FROM pg_grants g JOIN pg_users u ON u.id=g.pguser_id WHERE g.db_id=d.id),'') AS users
		FROM pg_databases d WHERE d.user_id=? ORDER BY d.name`, u.ID)
	if err != nil {
		return nil, err
	}
	users, err := store.Select[pgUserRow](r.Context(), s.Store.DB, `SELECT u.id, u.name, u.created_at, COALESCE((SELECT group_concat(d.name, ',') FROM pg_grants g JOIN pg_databases d ON d.id=g.db_id WHERE g.pguser_id=u.id),'') AS dbs
		FROM pg_users u WHERE u.user_id=? ORDER BY u.name`, u.ID)
	if err != nil {
		return nil, err
	}
	if st.Status == "ok" && len(dbs) > 0 {
		var sz rpc.DBSizes
		if err := s.agentCall(r, rpc.MPGSizes, rpc.PGSizesReq{Owner: u.Username}, &sz); err == nil {
			for i := range dbs {
				dbs[i].SizeBytes = sz.Sizes[dbs[i].Name]
			}
		}
	}
	return map[string]any{"status": st, "databases": dbs, "users": users, "prefix": u.Username + "_", "port": 5432}, nil
}

// ownPG reads one row (table pg_databases or pg_users) of the signed-in account.
func (s *Server) ownPG(r *http.Request, table string, id int64) (string, error) {
	var name string
	if err := s.Store.DB.QueryRowContext(r.Context(), `SELECT name FROM `+table+` WHERE id=? AND user_id=?`, id, userOf(r).ID).Scan(&name); err != nil {
		return "", notFound()
	}
	return name, nil
}

func (s *Server) pgNewName(r *http.Request, short, field string) (string, error) {
	u := userOf(r)
	name := s.prefixed(u, short)
	if len(name) > 63 {
		return "", tooLong(field, 63-len(u.Username)-1)
	}
	if err := validate.DBName(u.Username, name); err != nil {
		return "", badField(err.Error(), field)
	}
	return name, nil
}

func (s *Server) newPG(r *http.Request, short string) (int64, string, error) {
	u := userOf(r)
	name, err := s.pgNewName(r, short, "name")
	if err != nil {
		return 0, "", err
	}
	id, err := s.insertLimited(r.Context(), s.packageOf(r.Context(), u).MaxDB, "databases", `SELECT COUNT(*) FROM pg_databases WHERE user_id=?`, []any{u.ID},
		`SELECT COUNT(*) FROM pg_databases WHERE name=?`, []any{name},
		`INSERT INTO pg_databases(user_id,name,created_at) VALUES(?,?,?)`, u.ID, name, s.Now().Unix())
	if err != nil {
		return 0, "", err
	}
	if err := s.agentCall(r, rpc.MPGCreate, rpc.PGDB{Owner: u.Username, Name: name}, nil); err != nil {
		s.deleteRow(r.Context(), "pg_databases", id)
		return 0, "", err
	}
	s.audit(r, "pg.create", name, "", true)
	return id, name, nil
}

func (s *Server) newPGUser(r *http.Request, short, password, field string) (int64, string, error) {
	u := userOf(r)
	name, err := s.pgNewName(r, short, field)
	if err != nil {
		return 0, "", err
	}
	id, err := s.insertLimited(r.Context(), Unlimited, "databases", `SELECT COUNT(*) FROM pg_users WHERE user_id=?`, []any{u.ID},
		`SELECT COUNT(*) FROM pg_users WHERE name=?`, []any{name},
		`INSERT INTO pg_users(user_id,name,created_at) VALUES(?,?,?)`, u.ID, name, s.Now().Unix())
	if err != nil {
		return 0, "", err
	}
	if err := s.agentCall(r, rpc.MPGUser, rpc.PGDB{Owner: u.Username, Name: name, Password: password, MaxConn: s.dbxMaxConn(r.Context(), u.ID)}, nil); err != nil {
		s.deleteRow(r.Context(), "pg_users", id)
		return 0, "", err
	}
	s.audit(r, "pg.user_create", name, "", true)
	return id, name, nil
}

func (s *Server) newPGGrant(r *http.Request, dbID, userID int64, db, name string) error {
	if err := s.agentCall(r, rpc.MPGGrant, rpc.PGGrant{Owner: userOf(r).Username, User: name, DBs: []string{db}}, nil); err != nil {
		return err
	}
	if _, err := s.Store.DB.ExecContext(r.Context(), `INSERT OR IGNORE INTO pg_grants(db_id,pguser_id) VALUES(?,?)`, dbID, userID); err != nil {
		return err
	}
	s.audit(r, "pg.grant", name, db, true)
	return nil
}

func (s *Server) createPG(w http.ResponseWriter, r *http.Request) (any, error) {
	var in PGCreateReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if in.Password != "" { // one request for both, as before v1.6
		if _, err := s.pgAll(r, PGWizardReq{Name: in.Name, User: in.Name, Password: in.Password}); err != nil {
			return nil, err
		}
		name := s.prefixed(userOf(r), in.Name)
		return map[string]any{"name": name, "role": name}, nil
	}
	if err := s.requirePG(r); err != nil {
		return nil, err
	}
	id, name, err := s.newPG(r, in.Name)
	if err != nil {
		return nil, err
	}
	return map[string]any{"id": id, "name": name}, nil
}

func (s *Server) deletePG(_ http.ResponseWriter, r *http.Request) (any, error) {
	id := idParam(r, "id")
	name, err := s.ownPG(r, "pg_databases", id)
	if err != nil {
		return nil, err
	}
	if err := s.requirePG(r); err != nil {
		return nil, err
	}
	if err := s.agentCall(r, rpc.MPGDrop, rpc.PGDB{Owner: userOf(r).Username, Name: name}, nil); err != nil {
		return nil, err
	}
	s.deleteRow(r.Context(), "pg_databases", id)
	s.audit(r, "pg.delete", name, "", true)
	return nil, nil
}

func (s *Server) createPGUser(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in PGUserReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if err := s.passwordErr("postgres", in.Password, "password"); err != nil {
		return nil, err
	}
	if err := s.requirePG(r); err != nil {
		return nil, err
	}
	id, name, err := s.newPGUser(r, in.Name, in.Password, "name")
	if err != nil {
		return nil, err
	}
	return map[string]any{"id": id, "name": name}, nil
}

// pgDBsOf names the databases a login may use.
func (s *Server) pgDBsOf(ctx context.Context, userID int64) ([]string, error) {
	rows, err := s.Store.DB.QueryContext(ctx, `SELECT d.name FROM pg_grants g JOIN pg_databases d ON d.id=g.db_id WHERE g.pguser_id=? ORDER BY d.name`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (s *Server) deletePGUser(_ http.ResponseWriter, r *http.Request) (any, error) {
	id := idParam(r, "id")
	name, err := s.ownPG(r, "pg_users", id)
	if err != nil {
		return nil, err
	}
	if err := s.requirePG(r); err != nil {
		return nil, err
	}
	dbs, err := s.pgDBsOf(r.Context(), id)
	if err != nil {
		return nil, err
	}
	if err := s.agentCall(r, rpc.MPGUserDrop, rpc.PGGrant{Owner: userOf(r).Username, User: name, DBs: dbs}, nil); err != nil {
		return nil, err
	}
	s.deleteRow(r.Context(), "pg_users", id)
	s.audit(r, "pg.user_delete", name, "", true)
	return nil, nil
}

func (s *Server) passwordPG(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in PGPasswordReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	name, err := s.ownPG(r, "pg_users", idParam(r, "id"))
	if err != nil {
		return nil, err
	}
	if err := s.passwordErr("postgres", in.Password, "password"); err != nil {
		return nil, err
	}
	if err := s.requirePG(r); err != nil {
		return nil, err
	}
	if err := s.agentCall(r, rpc.MPGPassword, rpc.PGDB{Owner: userOf(r).Username, Name: name, Password: in.Password}, nil); err != nil {
		return nil, err
	}
	s.audit(r, "pg.password", name, "", true)
	return nil, nil
}

func (s *Server) renamePG(_ http.ResponseWriter, r *http.Request) (any, error) {
	return s.renamePGRow(r, "pg_databases")
}

func (s *Server) renamePGUser(_ http.ResponseWriter, r *http.Request) (any, error) {
	return s.renamePGRow(r, "pg_users")
}

func (s *Server) renamePGRow(r *http.Request, table string) (any, error) {
	var in NameReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	id := idParam(r, "id")
	old, err := s.ownPG(r, table, id)
	if err != nil {
		return nil, err
	}
	name, err := s.pgNewName(r, in.Name, "name")
	if err != nil {
		return nil, err
	}
	if name == old {
		return map[string]any{"name": name}, nil
	}
	if err := s.requirePG(r); err != nil {
		return nil, err
	}
	var n int
	if err := s.Store.DB.QueryRowContext(r.Context(), `SELECT COUNT(*) FROM `+table+` WHERE name=?`, name).Scan(&n); err != nil {
		return nil, err
	}
	if n > 0 {
		return nil, conflict("already_exists")
	}
	if err := s.agentCall(r, rpc.MPGRename, rpc.PGRename{Owner: userOf(r).Username, Name: old, To: name, IsUser: table == "pg_users"}, nil); err != nil {
		return nil, err
	}
	if _, err := s.Store.DB.ExecContext(r.Context(), `UPDATE `+table+` SET name=? WHERE id=?`, name, id); err != nil {
		return nil, err
	}
	s.audit(r, "pg.rename", old, name, true)
	return map[string]any{"name": name}, nil
}

func (s *Server) grantPG(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in PGGrantReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	db, err := s.ownPG(r, "pg_databases", in.DBID)
	if err != nil {
		return nil, err
	}
	name, err := s.ownPG(r, "pg_users", in.UserID)
	if err != nil {
		return nil, err
	}
	if err := s.requirePG(r); err != nil {
		return nil, err
	}
	return nil, s.newPGGrant(r, in.DBID, in.UserID, db, name)
}

func (s *Server) revokePG(_ http.ResponseWriter, r *http.Request) (any, error) {
	dbID, userID := idParam(r, "db"), idParam(r, "user")
	db, err := s.ownPG(r, "pg_databases", dbID)
	if err != nil {
		return nil, err
	}
	name, err := s.ownPG(r, "pg_users", userID)
	if err != nil {
		return nil, err
	}
	if err := s.requirePG(r); err != nil {
		return nil, err
	}
	if err := s.agentCall(r, rpc.MPGGrant, rpc.PGGrant{Owner: userOf(r).Username, User: name, DBs: []string{db}, Revoke: true}, nil); err != nil {
		return nil, err
	}
	if _, err := s.Store.DB.ExecContext(r.Context(), `DELETE FROM pg_grants WHERE db_id=? AND pguser_id=?`, dbID, userID); err != nil {
		return nil, err
	}
	s.audit(r, "pg.revoke", name, db, true)
	return nil, nil
}

func (s *Server) syncPG(_ http.ResponseWriter, r *http.Request) (any, error) {
	if err := s.requirePG(r); err != nil {
		return nil, err
	}
	n, err := s.pgSyncGrants(r.Context(), userOf(r))
	if err != nil {
		return nil, err
	}
	s.audit(r, "pg.sync", userOf(r).Username, "", true)
	return map[string]any{"grants": n}, nil
}

func (s *Server) pgSyncGrants(ctx context.Context, u *store.User) (int, error) {
	users, err := store.Select[pgUserRow](ctx, s.Store.DB, `SELECT id, name, created_at, '' AS dbs FROM pg_users WHERE user_id=?`, u.ID)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, x := range users {
		dbs, err := s.pgDBsOf(ctx, x.ID)
		if err != nil {
			return n, err
		}
		if len(dbs) == 0 {
			continue
		}
		if err := s.agentCallCtx(ctx, rpc.MPGGrant, rpc.PGGrant{Owner: u.Username, User: x.Name, DBs: dbs}, nil); err != nil {
			return n, err
		}
		n += len(dbs)
	}
	return n, nil
}

func (s *Server) wizardPG(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in PGWizardReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return s.pgAll(r, in)
}

// pgAll creates a database, a login and the grant; a failure takes the earlier steps back.
func (s *Server) pgAll(r *http.Request, in PGWizardReq) (any, error) {
	if _, err := s.pgNewName(r, in.Name, "name"); err != nil {
		return nil, err
	}
	if _, err := s.pgNewName(r, in.User, "user"); err != nil {
		return nil, err
	}
	if err := s.passwordErr("postgres", in.Password, "password"); err != nil {
		return nil, err
	}
	if err := s.requirePG(r); err != nil {
		return nil, err
	}
	owner := userOf(r).Username
	dbID, db, err := s.newPG(r, in.Name)
	if err != nil {
		return nil, err
	}
	undo := func(cause error, uid int64, login string) error {
		ctx := context.WithoutCancel(r.Context())
		var errs []error
		if uid != 0 {
			errs = append(errs, s.agentCallCtx(ctx, rpc.MPGUserDrop, rpc.PGGrant{Owner: owner, User: login, DBs: []string{}}, nil))
			s.deleteRow(ctx, "pg_users", uid)
		}
		errs = append(errs, s.agentCallCtx(ctx, rpc.MPGDrop, rpc.PGDB{Owner: owner, Name: db}, nil))
		s.deleteRow(ctx, "pg_databases", dbID)
		if err := errors.Join(errs...); err != nil {
			s.Log.Warn("postgresql wizard: undo", "db", db, "err", err)
		}
		return cause
	}
	uid, login, err := s.newPGUser(r, in.User, in.Password, "user")
	if err != nil {
		return nil, undo(err, 0, "")
	}
	if err := s.newPGGrant(r, dbID, uid, db, login); err != nil {
		return nil, undo(err, uid, login)
	}
	return map[string]any{"db": map[string]any{"id": dbID, "name": db}, "user": map[string]any{"id": uid, "name": login}}, nil
}

// ---- administrator -------------------------------------------------------------

func (s *Server) configurePG(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in rpc.PGServer
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	switch in.Op {
	case "install", "access":
		in.Password = ""
	case "password":
		if err := s.passwordErr("postgres", in.Password, "password"); err != nil {
			return nil, err
		}
	case "users":
		if err := s.requirePG(r); err != nil {
			return nil, err
		}
		us, err := store.Select[store.User](r.Context(), s.Store.DB, userSelect+` WHERE u.id IN (SELECT user_id FROM pg_users)`)
		if err != nil {
			return nil, err
		}
		n, bad := 0, []string{}
		for i := range us {
			k, err := s.pgSyncGrants(r.Context(), &us[i])
			n += k
			if err != nil {
				s.Log.Warn("postgresql grants", "user", us[i].Username, "err", err)
				bad = append(bad, us[i].Username)
			}
		}
		s.audit(r, "pg.sync", "server", strings.Join(bad, " "), len(bad) == 0)
		return map[string]any{"grants": n, "failed": bad}, nil
	default:
		return nil, badField("invalid_value", "op")
	}
	var st rpc.PGStatus
	err := s.agentCall(r, rpc.MPGServer, in, &st)
	s.audit(r, "pg."+in.Op, "server", agentCode(err), err == nil)
	if err != nil {
		return nil, err
	}
	return st, nil
}
