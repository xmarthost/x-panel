// SPDX-License-Identifier: Apache-2.0

package api

// EasyApache 4: packages of Apache and PHP, profiles.

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/ea4"
	"github.com/xmarthost/x-panel/internal/rbac"
)

type EA4FetchReq struct {
	URL string `json:"url"`
}

func (s *Server) mountEasyApache(r chi.Router) {
	const base = "/admin/easyapache"
	s.opPerm(r, rbac.RootAccess, "GET", base, "server", "EasyApache: state of the last change, its log, profiles", nil, agentGet[rpc.EA4State](s, rpc.MEA4State))
	s.opPerm(r, rbac.RootAccess, "GET", base+"/packages", "server", "EasyApache: installed and available packages", nil, agentGet[rpc.EA4ListResult](s, rpc.MEA4List))
	s.opPerm(r, rbac.RootAccess, "POST", base+"/review", "server", "EasyApache: what a change would install, upgrade and remove", rpc.EA4Change{}, s.h(func(_ http.ResponseWriter, r *http.Request) (any, error) {
		var in rpc.EA4Change
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		var out rpc.EA4PlanResult
		return &out, s.agentCall(r, rpc.MEA4Plan, in, &out)
	}))
	s.opPerm(r, rbac.RootAccess, "POST", base, "server", "EasyApache: carry out a change", rpc.EA4Change{}, s.h(s.ea4Start))
	s.opPerm(r, rbac.RootAccess, "PUT", base+"/profiles", "server", "EasyApache: save a profile", rpc.EA4ProfileSave{}, s.h(s.ea4ProfileSave))
	s.opPerm(r, rbac.RootAccess, "POST", base+"/profiles/fetch", "server", "EasyApache: read a profile from an https address", EA4FetchReq{}, s.h(s.ea4ProfileFetch))
	s.opPerm(r, rbac.RootAccess, "DELETE", base+"/profiles/{id}", "server", "EasyApache: delete an own profile", nil, s.h(func(_ http.ResponseWriter, r *http.Request) (any, error) {
		id := chi.URLParam(r, "id")
		err := s.agentCall(r, rpc.MEA4ProfileDelete, rpc.EA4ProfileDelete{ID: id}, nil)
		s.audit(r, "server.ea4_profile_delete", id, "", err == nil)
		return nil, err
	}))
}

func (s *Server) ea4Start(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in rpc.EA4Change
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	err := s.agentCall(r, rpc.MEA4Apply, in, nil)
	s.audit(r, "server.ea4_provision", "", "install="+strconv.Itoa(len(in.Install))+" remove="+strconv.Itoa(len(in.Remove))+" upgrade="+strconv.FormatBool(in.Upgrade), err == nil)
	return nil, err
}

func (s *Server) ea4ProfileSave(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in rpc.EA4ProfileSave
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if ea4.CleanProfile(&in.Profile) != nil {
		return nil, badField("ea4_profile_invalid", "profile")
	}
	err := s.agentCall(r, rpc.MEA4ProfileSave, in, nil)
	s.audit(r, "server.ea4_profile_save", in.Profile.ID, in.Profile.Name, err == nil)
	return nil, err
}

func (s *Server) ea4ProfileFetch(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in EA4FetchReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	u, err := url.Parse(strings.TrimSpace(in.URL))
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || len(in.URL) > 1000 {
		return nil, badField("invalid_url", "url")
	}
	b, err := modsecFetch(r.Context(), u.String(), 1<<20)
	if err != nil {
		return nil, badField("ea4_profile_unreachable", "url")
	}
	var p rpc.EA4Profile
	if json.Unmarshal(b, &p) != nil {
		return nil, badField("ea4_profile_invalid", "url")
	}
	f := u.Path[strings.LastIndex(u.Path, "/")+1:]
	p.ID = strings.TrimSuffix(f, ".json")
	if ea4.CleanProfile(&p) != nil {
		return nil, badField("ea4_profile_invalid", "url")
	}
	return p, nil
}
