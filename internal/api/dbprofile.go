// SPDX-License-Identifier: Apache-2.0

package api

// Database profiles: the MySQL or MariaDB server the accounts get their
// databases on, this one or another.

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/rbac"
)

func (s *Server) dbProfileRoutes(r chi.Router) {
	const p = "/admin/database-profiles"
	s.opPerm(r, rbac.ServerRead, "GET", p, "databases", "The database servers the panel can use", nil, agentGet[rpc.DBProfiles](s, rpc.MDBPList))
	s.opPermReauth(r, rbac.ServerWrite, "POST", p, "databases", "Add the login of another database server (it is tried first)", rpc.DBProfileSave{}, s.h(s.addDBProfile))
	s.opPerm(r, rbac.ServerWrite, "POST", p+"/{name}/validate", "databases", "Try the login of a profile", nil, s.h(s.dbProfileDo(rpc.MDBPValidate, "")))
	s.opPermReauth(r, rbac.ServerWrite, "POST", p+"/{name}/activate", "databases", "Use this server for all databases from now on; existing databases are not moved", nil, s.h(s.dbProfileDo(rpc.MDBPActivate, "dbprofile.activate")))
	s.opPerm(r, rbac.ServerWrite, "DELETE", p+"/{name}", "databases", "Remove a profile that is not active", nil, s.h(s.dbProfileDo(rpc.MDBPDelete, "dbprofile.delete")))
}

func (s *Server) addDBProfile(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in rpc.DBProfileSave
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	var out rpc.DBProfile
	if err := s.agentCall(r, rpc.MDBPSave, in, &out); err != nil {
		var re *rpc.Error
		if errors.As(err, &re) && re.Code == "ssh_fingerprint" {
			return map[string]any{"fingerprint": re.Message}, nil // a question, not a failure
		}
		return nil, err
	}
	s.audit(r, "dbprofile.create", out.Name, out.Host, true)
	return map[string]any{"profile": out}, nil
}

func (s *Server) dbProfileDo(method, action string) func(http.ResponseWriter, *http.Request) (any, error) {
	return func(_ http.ResponseWriter, r *http.Request) (any, error) {
		name, err := url.PathUnescape(chi.URLParam(r, "name"))
		if err != nil {
			return nil, unprocessable("invalid_name")
		}
		if method == rpc.MDBPActivate { // the short-lived phpMyAdmin logins are on the server used until now
			s.prunePMAUsers(r.Context(), -time.Minute)
		}
		if err := s.agentCall(r, method, rpc.DBProfileRef{Name: name}, nil); err != nil {
			return nil, err
		}
		if action != "" {
			s.audit(r, action, name, "", true)
		}
		return map[string]any{"ok": true}, nil
	}
}

// dbServer is where the sites of the accounts find their databases.
func (s *Server) dbServer(ctx context.Context) rpc.DBServer {
	out := rpc.DBServer{Host: "localhost", Port: 3306}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var d rpc.DBServer
	if s.Agent.Call(ctx, rpc.MDBPActive, rpc.Empty{}, &d) == nil && d.Host != "" {
		out = d
	}
	return out
}

// dbHostName is the value for the configuration of a site.
func (s *Server) dbHostName(ctx context.Context) string {
	d := s.dbServer(ctx)
	if d.Remote && d.Port != 3306 {
		return d.Host + ":" + strconv.Itoa(d.Port)
	}
	return d.Host
}
