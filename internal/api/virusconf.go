// SPDX-License-Identifier: Apache-2.0

package api

// Configure ClamAV Scanner: which parts of an account its owner may scan, for
// all accounts and for single ones.

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/xmarthost/x-panel/internal/rbac"
)

const (
	setVirusScopes = "virus_scopes"       // names, or "none"
	setVirusUsers  = "virus_scopes_users" // JSON: account -> names
)

var virusAll = []string{"home", "mail", "ftp", "web"}

type VirusConf struct {
	Scopes []string `json:"scopes"`
	User   string   `json:"user,omitempty"`   // "" = all accounts
	Global bool     `json:"global,omitempty"` // with user: use what counts for all accounts again
}

func (s *Server) mountVirusConf(r chi.Router) {
	s.opPerm(r, rbac.ServerWrite, "GET", "/admin/virus-scan/config", "shield", "Which scans the accounts may run", nil, s.h(s.virusConf))
	s.opPerm(r, rbac.ServerWrite, "PUT", "/admin/virus-scan/config", "shield", "Allow scans for all accounts or for one", VirusConf{}, s.h(s.virusConfSet))
}

func (s *Server) virusGlobal() []string {
	out := []string{}
	for _, x := range strings.Fields(s.Store.Get(setVirusScopes, strings.Join(virusAll, " "))) {
		if slices.Contains(virusAll, x) {
			out = append(out, x)
		}
	}
	return out
}

func (s *Server) virusUsers() map[string][]string {
	m := map[string][]string{}
	_ = json.Unmarshal([]byte(s.Store.Get(setVirusUsers, "{}")), &m)
	return m
}

func (s *Server) virusScopes(user string) []string {
	if l, ok := s.virusUsers()[user]; ok {
		return l
	}
	return s.virusGlobal()
}

func (s *Server) virusConf(http.ResponseWriter, *http.Request) (any, error) {
	return map[string]any{"scopes": s.virusGlobal(), "users": s.virusUsers()}, nil
}

func (s *Server) virusConfSet(w http.ResponseWriter, r *http.Request) (any, error) {
	var in VirusConf
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	l := []string{}
	for _, x := range in.Scopes {
		if !slices.Contains(virusAll, x) {
			return nil, badField("invalid_value", "scopes")
		}
		if !slices.Contains(l, x) {
			l = append(l, x)
		}
	}
	virus.Lock()
	defer virus.Unlock()
	var err error
	if in.User == "" {
		v := strings.Join(l, " ")
		if v == "" {
			v = "none"
		}
		err = s.Store.Set(setVirusScopes, v)
	} else {
		if _, err := s.userByName(r.Context(), in.User); err != nil {
			return nil, badField("invalid_value", "user")
		}
		m := s.virusUsers()
		if m[in.User] = l; in.Global {
			delete(m, in.User)
		}
		b, _ := json.Marshal(m) //nolint:errcheck // strings only
		err = s.Store.Set(setVirusUsers, string(b))
	}
	if err != nil {
		return nil, err
	}
	s.audit(r, "virus_scan.config", in.User, strings.Join(l, " "), true)
	return s.virusConf(w, r)
}
