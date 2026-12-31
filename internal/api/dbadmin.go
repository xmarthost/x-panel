// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/jobs"
	"github.com/xmarthost/x-panel/internal/rbac"
	"github.com/xmarthost/x-panel/internal/store"
	"github.com/xmarthost/x-panel/internal/validate"
)

// Database Services of the administrator. Changes to databases and logins of
// an account go through /admin/as/{id}/user/..., as everywhere.

const jobDBHosts = "db.hosts"

type DBRootPasswordReq struct {
	Password string `json:"password"`
}

type DBAdoptReq struct {
	AccountID int64  `json:"account_id"`
	User      bool   `json:"user"`
	Name      string `json:"name"`
	NewName   string `json:"new_name"`
}

type DBHostsReq struct {
	Hosts []string `json:"hosts"`
}

type dbAdminRow struct {
	ID        int64    `json:"id"` // 0 = not known to the panel
	Name      string   `json:"name"`
	AccountID int64    `json:"account_id"`
	Account   string   `json:"account"`
	Size      int64    `json:"size"`
	Tables    int      `json:"tables"`
	Hosts     []string `json:"hosts,omitempty"`
}

func (s *Server) dbAdminRoutes(r chi.Router) {
	s.opPerm(r, rbac.ServerRead, "GET", "/admin/databases", "databases", "Every database and login of the database server with its account", nil, s.h(s.adminDatabases))
	s.opPerm(r, rbac.ServerWrite, "POST", "/admin/databases/adopt", "databases", "Give a database or login nobody owns to an account", DBAdoptReq{}, s.h(s.adoptDatabase))
	s.opPerm(r, rbac.ServerRead, "GET", "/admin/db-processes", "databases", "Running processes of the database server", nil, s.h(s.adminDBProcesses))
	s.opPermReauth(r, rbac.ServerWrite, "PUT", "/admin/db-root-password", "databases", "Set the password of the database user root (the login over the local socket stays)", DBRootPasswordReq{}, s.h(s.putDBRootPassword))
	s.opPerm(r, rbac.ServerRead, "GET", "/admin/db-hosts", "databases", "Hosts every account's database users may connect from", nil, s.h(s.getDBHosts))
	s.opPerm(r, rbac.ServerWrite, "PUT", "/admin/db-hosts", "databases", "Change them (background job)", DBHostsReq{}, s.h(s.putDBHosts))
	s.opPerm(r, rbac.ServerRead, "GET", "/admin/db-config", "databases", "Settings of the database server", nil, s.h(s.getDBConfig))
	s.opPerm(r, rbac.ServerWrite, "PUT", "/admin/db-config", "databases", "Change settings and restart the database server; a refused setting is taken back", rpc.DBSConfSet{}, s.h(s.putDBConfig))
	s.opPerm(r, rbac.ServerRead, "GET", "/admin/db-upgrade", "databases", "Release of the database server, possible upgrades and a running one", nil, s.h(s.getDBUpgrade))
	s.opPermReauth(r, rbac.ServerWrite, "POST", "/admin/db-upgrade", "databases", "Upgrade the database server", rpc.DBSUpgradeReq{}, s.h(s.postDBUpgrade))
	s.opPerm(r, rbac.ServerWrite, "POST", "/admin/phpmyadmin", "databases", "Single-sign-on phpMyAdmin URL with access to every database", nil, s.h(s.adminPhpMyAdmin))
	s.dbProfileRoutes(r)
	s.Jobs().Register(jobDBHosts, s.runDBHosts)
}

func (s *Server) adminDatabases(w http.ResponseWriter, r *http.Request) (any, error) {
	ctx := r.Context()
	var l rpc.DBSList
	if err := s.agentCall(r, rpc.MDBSList, rpc.Empty{}, &l); err != nil {
		return nil, err
	}
	type own struct {
		ID       int64  `db:"id"`
		UserID   int64  `db:"user_id"`
		Name     string `db:"name"`
		Username string `db:"username"`
	}
	owners := func(table string) (map[string]own, error) {
		rows, err := store.Select[own](ctx, s.Store.DB, `SELECT d.id, d.user_id, d.name, u.username FROM `+table+` d JOIN users u ON u.id=d.user_id`)
		m := map[string]own{}
		for _, x := range rows {
			m[x.Name] = x
		}
		return m, err
	}
	dbo, err := owners("databases")
	if err != nil {
		return nil, err
	}
	uso, err := owners("db_users")
	if err != nil {
		return nil, err
	}
	dbs, users := []dbAdminRow{}, []dbAdminRow{}
	for _, d := range l.Databases {
		o := dbo[d.Name]
		dbs = append(dbs, dbAdminRow{ID: o.ID, Name: d.Name, AccountID: o.UserID, Account: o.Username, Size: d.Size, Tables: d.Tables})
	}
	for _, u := range l.Users {
		if strings.HasSuffix(u.Name, "_pma") || strings.HasSuffix(u.Name, "_"+rpc.DBLoaderSuffix) {
			continue // logins of the panel
		}
		o := uso[u.Name]
		users = append(users, dbAdminRow{ID: o.ID, Name: u.Name, AccountID: o.UserID, Account: o.Username, Hosts: u.Hosts})
	}
	return map[string]any{"engine": l.Engine, "version": l.Version, "databases": dbs, "users": users}, nil
}

func (s *Server) adoptDatabase(w http.ResponseWriter, r *http.Request) (any, error) {
	var in DBAdoptReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	u, err := s.userByID(r.Context(), in.AccountID)
	if err != nil || !u.SystemUser || u.Status == "terminating" {
		return nil, badField("account_not_found", "account_id")
	}
	name, table, most, check := s.prefixed(&u, in.NewName), "databases", 64, validate.DBName
	if in.User {
		table, most, check = "db_users", 32, validate.DBUser
	}
	if len(name) > most {
		return nil, tooLong("new_name", most-len(u.Username)-1)
	}
	if err := check(u.Username, name); err != nil {
		return nil, badField(err.Error(), "new_name")
	}
	if in.User && panelDBUser(u.Username, name) {
		return nil, bad("reserved_db_user")
	}
	if s.count(`SELECT COUNT(*) FROM `+table+` WHERE name=?`, in.Name) > 0 {
		return nil, conflict("owned_by_another_account")
	}
	res, err := s.Store.DB.ExecContext(r.Context(), `INSERT INTO `+table+`(user_id,name,created_at) VALUES(?,?,?) ON CONFLICT(name) DO NOTHING`, u.ID, name, s.Now().Unix())
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, conflict("already_exists")
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	if err := s.agentCall(r, rpc.MDBSAdopt, rpc.DBSAdopt{Owner: u.Username, User: in.User, Name: in.Name, NewName: name}, nil); err != nil {
		ctx, cancel := undoCtx(r.Context())
		defer cancel()
		s.deleteRow(ctx, table, id)
		return nil, err
	}
	s.audit(r, "db.adopt", in.Name, name, true)
	return map[string]any{"id": id, "name": name}, nil
}

func (s *Server) adminDBProcesses(w http.ResponseWriter, r *http.Request) (any, error) {
	var out rpc.DBXProcList
	if err := s.agentCall(r, rpc.MDBSProcesses, rpc.Empty{}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Server) putDBRootPassword(w http.ResponseWriter, r *http.Request) (any, error) {
	var in DBRootPasswordReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if err := s.passwordErr("mysql", in.Password, "password"); err != nil {
		return nil, err
	}
	if err := s.agentCall(r, rpc.MDBSRootPassword, rpc.DBSPassword{Password: in.Password}, nil); err != nil {
		return nil, err
	}
	s.audit(r, "db.root_password", "root", "", true)
	return nil, nil
}

// ---- access hosts --------------------------------------------------------------------

func (s *Server) serverDBHosts() []string {
	return strings.Fields(s.Store.Get("dbx_server_hosts", ""))
}

func (s *Server) getDBHosts(w http.ResponseWriter, r *http.Request) (any, error) {
	return map[string]any{"hosts": append([]string{}, s.serverDBHosts()...), "remote_enabled": s.remoteEnabled()}, nil
}

func (s *Server) putDBHosts(w http.ResponseWriter, r *http.Request) (any, error) {
	var in DBHostsReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	hosts := []string{}
	for _, h := range in.Hosts {
		h = strings.ToLower(strings.TrimSpace(h))
		if h == "" || slices.Contains(hosts, h) {
			continue
		}
		if _, err := validate.RemoteDBHost(h); err != nil {
			return nil, &apiError{Status: 400, Code: "invalid_remote_host", Field: "hosts", Message: h}
		}
		hosts = append(hosts, h)
	}
	if len(hosts) > 50 {
		return nil, badField("too_many", "hosts")
	}
	if err := s.Store.Set("dbx_server_hosts", strings.Join(hosts, "\n")); err != nil {
		return nil, err
	}
	s.audit(r, "db.server_hosts", strings.Join(hosts, " "), "", true)
	id, err := s.Jobs().Enqueue(r.Context(), jobs.Spec{Kind: jobDBHosts, ActorID: userOf(r).ID, Payload: struct{}{}})
	if err != nil {
		return nil, err
	}
	return map[string]any{"job": id, "hosts": hosts}, nil
}

// runDBHosts brings the logins of every account in line with the list.
func (s *Server) runDBHosts(ctx context.Context, _ *jobs.Job) (any, error) {
	users, err := store.Select[store.User](ctx, s.Store.DB, userSelect+` WHERE u.system_user=1 AND u.status IN ('active','suspended') AND u.id IN (SELECT user_id FROM db_users)`)
	if err != nil {
		return nil, err
	}
	failed := []string{}
	for i := range users {
		if err := s.dbxSyncCtx(ctx, &users[i]); err != nil {
			s.Log.Warn("database hosts", "user", users[i].Username, "err", err)
			failed = append(failed, users[i].Username)
		}
	}
	return map[string]any{"accounts": len(users), "failed": failed}, nil
}

// ---- settings, upgrade, phpMyAdmin ---------------------------------------------------

func (s *Server) getDBConfig(w http.ResponseWriter, r *http.Request) (any, error) {
	var out rpc.DBSConf
	if err := s.agentCall(r, rpc.MDBSConfGet, rpc.Empty{}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Server) putDBConfig(w http.ResponseWriter, r *http.Request) (any, error) {
	var in rpc.DBSConfSet
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	var out rpc.DBSConf
	if err := s.agentCall(r, rpc.MDBSConfSet, in, &out); err != nil {
		return nil, err
	}
	names := make([]string, 0, len(in.Values))
	for k := range in.Values {
		names = append(names, k)
	}
	slices.Sort(names)
	s.audit(r, "db.config", strings.Join(names, " "), "", true)
	return out, nil
}

func (s *Server) getDBUpgrade(w http.ResponseWriter, r *http.Request) (any, error) {
	var out rpc.DBSUpgradeState
	if err := s.agentCall(r, rpc.MDBSUpgradeState, rpc.Empty{}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Server) postDBUpgrade(w http.ResponseWriter, r *http.Request) (any, error) {
	var in rpc.DBSUpgradeReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if err := s.agentCall(r, rpc.MDBSUpgrade, in, nil); err != nil {
		return nil, err
	}
	s.audit(r, "db.upgrade", in.To, "", true)
	return nil, nil
}

func (s *Server) adminPhpMyAdmin(w http.ResponseWriter, r *http.Request) (any, error) {
	l := s.pmaLoginOf(0, rpc.DBSAdminUser)
	defer l.mu.Unlock()
	if l.fresh(r, s.Now(), nil) {
		return s.pmaOpened(r, l)
	}
	l.keep(nil)
	if err := s.agentCall(r, rpc.MDBSAdminUser, rpc.DBSPassword{Password: l.pw}, nil); err != nil {
		return nil, err
	}
	if _, err := s.Store.DB.ExecContext(r.Context(), `INSERT INTO pma_users(db_user,owner_id,created_at) VALUES(?,?,?)
		ON CONFLICT(db_user) DO UPDATE SET owner_id=excluded.owner_id, created_at=excluded.created_at`, rpc.DBSAdminUser, userOf(r).ID, s.Now().Unix()); err != nil {
		return nil, err
	}
	l.made = s.Now()
	if r.Context().Value(pmaInner{}) == nil {
		s.audit(r, "db.phpmyadmin", "root", "", true)
	}
	return s.pmaOpened(r, l)
}
