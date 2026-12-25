// SPDX-License-Identifier: Apache-2.0

package api

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/store"
)

// Userdir says where http://example.com/~user works. With Protect an account
// is only reachable on its own names, so nobody spends the traffic of others.
type Userdir struct {
	On      bool                `json:"on"`
	Protect bool                `json:"protect"`
	Exclude []string            `json:"exclude"` // host names where every account works
	Users   map[string][]string `json:"users"`   // host name -> more accounts
}

const userdirDefault = "DefaultHost" // the server's own name and addresses

func (s *Server) userdir() Userdir {
	// never set: every account can be looked at on the address of the server, before its domain points here
	d := Userdir{On: true, Protect: true, Exclude: []string{userdirDefault}, Users: map[string][]string{}}
	_ = json.Unmarshal([]byte(s.Store.Get("userdir", "{}")), &d)
	if d.Exclude == nil {
		d.Exclude = []string{}
	}
	if d.Users == nil {
		d.Users = map[string][]string{}
	}
	return d
}

type userdirRow struct {
	Name     string `db:"name"`
	Kind     string `db:"kind"`
	DocRoot  string `db:"docroot"`
	PHP      string `db:"php_version"`
	Username string `db:"username"`
	Status   string `db:"status"`
}

func (s *Server) userdirRows(ctx context.Context) ([]userdirRow, error) {
	return store.Select[userdirRow](ctx, s.Store.R, `SELECT d.name, d.kind, d.docroot, COALESCE(NULLIF(d.php_version,''),u.php_version) AS php_version, u.username, u.status FROM domains d JOIN users u ON u.id=d.user_id
		WHERE u.system_user=1 AND (d.docroot<>'' OR d.kind='alias') ORDER BY d.name`)
}

func (s *Server) userdirGet(_ http.ResponseWriter, r *http.Request) (any, error) {
	rows, err := s.userdirRows(r.Context())
	if err != nil {
		return nil, err
	}
	hosts := []map[string]string{{"host": userdirDefault, "user": "nobody"}}
	for _, x := range rows {
		hosts = append(hosts, map[string]string{"host": x.Name, "user": x.Username})
	}
	return map[string]any{"settings": s.userdir(), "hosts": hosts}, nil
}

func (s *Server) userdirPut(w http.ResponseWriter, r *http.Request) (any, error) {
	var in Userdir
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	rows, err := s.userdirRows(r.Context())
	if err != nil {
		return nil, err
	}
	hosts, users := map[string]bool{userdirDefault: true}, map[string]bool{}
	for _, x := range rows {
		hosts[x.Name], users[x.Username] = true, true
	}
	clean := Userdir{On: in.On, Protect: in.Protect, Exclude: []string{}, Users: map[string][]string{}}
	for _, h := range in.Exclude {
		if hosts[h] && !slices.Contains(clean.Exclude, h) {
			clean.Exclude = append(clean.Exclude, h)
		}
	}
	for h, l := range in.Users {
		for _, u := range l {
			if !users[u] {
				return nil, &apiError{Status: 400, Code: "no_such_user", Field: h, Message: trunc(u, 40)}
			}
		}
		if hosts[h] && len(l) > 0 {
			clean.Users[h] = l
		}
	}
	old := s.Store.Get("userdir", "{}")
	if err := s.Store.Set("userdir", mustJSON(clean)); err != nil {
		return nil, err
	}
	err = s.userdirSync(r.Context())
	if err != nil {
		_ = s.Store.Set("userdir", old)
	}
	s.audit(r, "security.userdir", "", "", err == nil)
	if err != nil {
		return nil, err
	}
	return s.userdirGet(w, r)
}

// userdirSync tells the agent which accounts work where. The agent compares,
// so calling it without a change costs no reload.
func (s *Server) userdirSync(ctx context.Context) error {
	d := s.userdir()
	if !d.On && s.Store.Get("userdir_active", "") == "" {
		return nil
	}
	p := rpc.UserdirSetParams{Sites: []rpc.UserdirSite{}}
	if d.On {
		rows, err := s.userdirRows(ctx)
		if err != nil {
			return err
		}
		server := []string{rpc.UserdirDefault, strings.ToLower(s.Cfg.Hostname)}
		if ip := s.serverIP(); ip != "" {
			server = append(server, ip)
		}
		names := func(h string) []string {
			if h == userdirDefault {
				return server
			}
			return []string{h, "www." + h}
		}
		common := []string{}
		for _, h := range d.Exclude {
			common = append(common, names(h)...)
		}
		own, extra := map[string][]string{}, map[string][]string{}
		for _, x := range rows {
			own[x.Username] = append(own[x.Username], names(x.Name)...)
		}
		for h, l := range d.Users {
			for _, u := range l {
				extra[u] = append(extra[u], names(h)...)
			}
		}
		for _, x := range rows {
			if x.Kind != "main" || x.Status != "active" {
				continue
			}
			h := slices.Concat(own[x.Username], common, extra[x.Username])
			h = slices.DeleteFunc(h, func(n string) bool { return n == "" || strings.HasPrefix(n, "*") })
			slices.Sort(h)
			site := rpc.UserdirSite{User: x.Username, DocRoot: x.DocRoot, PHPVersion: cmp.Or(x.PHP, s.Store.Get("default_php", "8.3")), Any: !d.Protect, Hosts: slices.Compact(h)}
			if site.Any {
				site.Hosts = []string{}
			}
			p.Sites = append(p.Sites, site)
		}
	}
	var out rpc.UserdirSetResult
	if err := s.Agent.Call(ctx, rpc.MUserdirSet, p, &out); err != nil {
		return err
	}
	v := ""
	if d.On {
		v = "1"
	}
	return s.Store.Set("userdir_active", v)
}
