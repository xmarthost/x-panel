// SPDX-License-Identifier: Apache-2.0

package api

// Configuration Cluster: other xPanel servers that get the settings of this
// one. A copy goes through the API of the other server with a token of its
// administrator, so every value is checked there again.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/xmarthost/x-panel/internal/rbac"
	"github.com/xmarthost/x-panel/internal/store"
)

type confServer struct {
	ID        int64  `db:"id" json:"id"`
	Server    string `db:"server" json:"server"`
	User      string `db:"user" json:"user"`
	LastCopy  int64  `db:"last_copy" json:"last_copy"`
	LastError string `db:"last_error" json:"last_error"`
	CreatedAt int64  `db:"created_at" json:"created_at"`
}

type ConfServerReq struct {
	Server string `json:"server"` // host name, or host:port (2087)
	User   string `json:"user"`
	Token  string `json:"token"` // empty when editing = as before
}

type ConfCopyReq struct {
	Groups []string `json:"groups"`
	IDs    []int64  `json:"ids,omitempty"` // empty = all servers
}

// confGroup is a page of settings that can be copied.
type confGroup struct {
	ID, Path string
	Items    bool // a list of keys and values
	Field    string
	Only     []string
	Never    []string // read only there
}

var confGroups = []confGroup{
	{ID: "tweaks", Path: "/admin/tweak-settings", Items: true},
	{ID: "mail", Path: "/admin/mail-config", Items: true},
	{ID: "greylisting", Path: "/admin/greylisting", Items: true},
	{ID: "brute", Path: "/admin/brute-force/config", Field: "conf"},
	{ID: "strength", Path: "/admin/password-strength", Only: []string{"default", "kinds"}},
	{ID: "updates", Path: "/admin/updates/prefs", Field: "prefs"},
	{ID: "backups", Path: "/admin/backups/policy", Never: []string{"cron"}},
}

// confNever are settings that belong to one server only, and secrets.
func confNever(key string) bool {
	return strings.HasSuffix(key, "_pass") || strings.Contains(key, "secret") || strings.HasSuffix(key, "_ip") || strings.HasSuffix(key, "hostname")
}

func (s *Server) mountConfCluster(r chi.Router) {
	const tg = "server"
	s.opPerm(r, rbac.ServerRead, "GET", "/admin/config-cluster", tg, "Configuration Cluster: the servers and what can be copied", nil, s.h(s.confList))
	s.opPermReauth(r, rbac.ServerWrite, "POST", "/admin/config-cluster", tg, "Configuration Cluster: add a server", ConfServerReq{}, s.h(s.confSave))
	s.opPermReauth(r, rbac.ServerWrite, "PUT", "/admin/config-cluster/{id}", tg, "Configuration Cluster: change a server", ConfServerReq{}, s.h(s.confSave))
	s.opPerm(r, rbac.ServerWrite, "DELETE", "/admin/config-cluster/{id}", tg, "Configuration Cluster: remove a server", nil, s.h(s.confDel))
	s.opPermReauth(r, rbac.ServerWrite, "POST", "/admin/config-cluster/copy", tg, "Copy settings of this server to the servers of the cluster", ConfCopyReq{}, s.h(s.confCopy))
}

func confSecret(id int64) string { return "confcluster." + strconv.FormatInt(id, 10) }

func (s *Server) confServers(ctx context.Context) ([]confServer, error) {
	return store.Select[confServer](ctx, s.Store.DB, `SELECT * FROM config_cluster ORDER BY server`)
}

func (s *Server) confList(_ http.ResponseWriter, r *http.Request) (any, error) {
	l, err := s.confServers(r.Context())
	if err != nil {
		return nil, err
	}
	g := []string{}
	for _, x := range confGroups {
		g = append(g, x.ID)
	}
	return map[string]any{"servers": l, "groups": g}, nil
}

var reConfHost = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]{0,251}[a-z0-9])?$`)

func (in *ConfServerReq) check() error {
	h := strings.TrimSuffix(strings.TrimPrefix(strings.ToLower(strings.TrimSpace(in.Server)), "https://"), "/")
	host, port, err := net.SplitHostPort(h)
	if err != nil {
		host, port = h, "2087"
	}
	if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 || !reConfHost.MatchString(host) {
		return badField("invalid_hostname", "server")
	}
	in.Server, in.User, in.Token = net.JoinHostPort(host, port), strings.TrimSpace(in.User), strings.TrimSpace(in.Token)
	if in.User == "" || len(in.User) > 64 {
		return badField("invalid_username", "user")
	}
	return nil
}

func (s *Server) confSave(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in ConfServerReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if err := in.check(); err != nil {
		return nil, err
	}
	if s.Secrets().Status()["status"] != "ok" {
		return nil, errSecretsUnavailable
	}
	id := int64(0)
	if chi.URLParam(r, "id") != "" {
		id = idParam(r, "id")
		if s.count(`SELECT COUNT(*) FROM config_cluster WHERE id=?`, id) == 0 {
			return nil, notFound()
		}
		if in.Token == "" { // the stored token goes only to the server it was made for
			if s.count(`SELECT COUNT(*) FROM config_cluster WHERE id=? AND server=?`, id, in.Server) == 0 {
				return nil, badField("cc_token", "token")
			}
			b, err := s.Secrets().Get(r.Context(), confSecret(id))
			if err != nil {
				return nil, errSecretsUnavailable
			}
			in.Token = string(b)
		}
	}
	if !strings.HasPrefix(in.Token, apiTokenPrefix) || len(in.Token) > 200 {
		return nil, badField("cc_token", "token")
	}
	if s.count(`SELECT COUNT(*) FROM config_cluster WHERE server=? AND id<>?`, in.Server, id) > 0 {
		return nil, conflict("already_exists")
	}
	var me struct {
		User struct {
			Username string `json:"username"`
		} `json:"user"`
	}
	c := s.confClient(in.Server, in.Token)
	if err := c.call(r.Context(), "GET", "/auth/me", nil, &me); err != nil {
		return nil, err
	}
	if me.User.Username != in.User {
		return nil, badField("cc_user", "user")
	}
	if err := c.call(r.Context(), "GET", confGroups[0].Path, nil, nil); err != nil {
		return nil, err
	}
	if id == 0 {
		res, err := s.Store.DB.ExecContext(r.Context(), `INSERT INTO config_cluster(server,user,created_at) VALUES(?,?,?)`, in.Server, in.User, s.Now().Unix())
		if err != nil {
			return nil, err
		}
		if id, err = res.LastInsertId(); err != nil {
			return nil, err
		}
		if err := s.Secrets().Put(r.Context(), confSecret(id), []byte(in.Token)); err != nil {
			_, _ = s.Store.DB.ExecContext(r.Context(), `DELETE FROM config_cluster WHERE id=?`, id)
			return nil, err
		}
	} else {
		if err := s.Secrets().Put(r.Context(), confSecret(id), []byte(in.Token)); err != nil {
			return nil, err
		}
		if _, err := s.Store.DB.ExecContext(r.Context(), `UPDATE config_cluster SET server=?, user=?, last_error='' WHERE id=?`, in.Server, in.User, id); err != nil {
			return nil, err
		}
	}
	s.audit(r, "config_cluster.save", in.Server, "", true)
	return map[string]any{"id": id}, nil
}

func (s *Server) confDel(_ http.ResponseWriter, r *http.Request) (any, error) {
	id := idParam(r, "id")
	res, err := s.Store.DB.ExecContext(r.Context(), `DELETE FROM config_cluster WHERE id=?`, id)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, notFound()
	}
	_ = s.Secrets().Delete(r.Context(), confSecret(id))
	s.audit(r, "config_cluster.delete", strconv.FormatInt(id, 10), "", true)
	return nil, nil
}

// confClient talks to another xPanel server.
type confClient struct {
	http       *http.Client
	base, auth string
}

func (s *Server) confClient(server, token string) *confClient {
	c := s.webhookClient() // never to addresses inside the network, no redirects
	c.Timeout = time.Minute
	if t, ok := c.Transport.(*http.Transport); ok {
		t.ResponseHeaderTimeout = time.Minute
		if s.confTLS != nil {
			t.TLSClientConfig = s.confTLS
		}
	}
	return &confClient{http: c, base: "https://" + server + "/api/v1", auth: "Bearer " + token}
}

func (c *confClient) call(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", c.auth)
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		if errors.Is(err, errBlockedTarget) {
			return &apiError{Status: 422, Code: "webhook_url_blocked", Field: "server"}
		}
		var u *url.Error
		if errors.As(err, &u) {
			err = u.Err
		}
		return &apiError{Status: 422, Code: "cc_unreachable", Message: err.Error(), Field: "server"}
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return &apiError{Status: 422, Code: "cc_unreachable", Message: err.Error()}
	}
	if res.StatusCode != http.StatusOK {
		var e apiError
		_ = json.Unmarshal(b, &e)
		switch {
		case res.StatusCode == 401 || res.StatusCode == 403:
			return &apiError{Status: 422, Code: "cc_refused", Message: e.Code, Field: "token"}
		case e.Code == "":
			return &apiError{Status: 422, Code: "cc_answer", Message: strconv.Itoa(res.StatusCode)}
		}
		return &apiError{Status: 422, Code: "cc_answer", Message: strings.TrimSpace(e.Code + " " + e.Field)}
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(b, out); err != nil {
		return &apiError{Status: 422, Code: "cc_answer", Message: "not an answer of xPanel"}
	}
	return nil
}

type confItems struct {
	Settings []struct {
		Key   string `json:"key"`
		Value string `json:"value"`
	} `json:"settings"`
}

// confSend copies one group; own is the answer of the same page here.
func (c *confClient) send(ctx context.Context, g confGroup, own json.RawMessage) (int, error) {
	if g.Items {
		var a, b confItems
		if err := json.Unmarshal(own, &a); err != nil {
			return 0, err
		}
		if err := c.call(ctx, "GET", g.Path, nil, &b); err != nil {
			return 0, err
		}
		there, v := map[string]string{}, map[string]string{}
		for _, x := range b.Settings {
			there[x.Key] = x.Value
		}
		for _, x := range a.Settings { // a setting the other version does not have stays out
			if now, ok := there[x.Key]; ok && now != x.Value && !confNever(x.Key) {
				v[x.Key] = x.Value
			}
		}
		if len(v) == 0 {
			return 0, nil
		}
		return len(v), c.call(ctx, "PUT", g.Path, TweakReq{Values: v}, nil)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(own, &m); err != nil {
		return 0, err
	}
	if g.Field != "" {
		return 1, c.call(ctx, "PUT", g.Path, m[g.Field], nil)
	}
	if g.Only != nil {
		for k := range m {
			if !slices.Contains(g.Only, k) {
				delete(m, k)
			}
		}
	}
	for _, k := range g.Never {
		delete(m, k)
	}
	return 1, c.call(ctx, "PUT", g.Path, m, nil)
}

func (s *Server) confCopy(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in ConfCopyReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	self := &compatCall{s: s, r: r}
	own := map[string]json.RawMessage{}
	for _, id := range in.Groups {
		i := slices.IndexFunc(confGroups, func(g confGroup) bool { return g.ID == id })
		if i < 0 {
			return nil, badField("invalid_value", "groups")
		}
		var b json.RawMessage
		if err := self.call("GET", confGroups[i].Path, nil, &b); err != nil {
			return nil, err
		}
		own[id] = b
	}
	if len(own) == 0 {
		return nil, badField("invalid_value", "groups")
	}
	l, err := s.confServers(r.Context())
	if err != nil {
		return nil, err
	}
	type result struct {
		Server string            `json:"server"`
		Done   map[string]int    `json:"done"` // group -> changed settings
		Failed map[string]string `json:"failed"`
	}
	out := []*result{}
	var wg sync.WaitGroup
	for _, x := range l {
		if len(in.IDs) > 0 && !slices.Contains(in.IDs, x.ID) {
			continue
		}
		res := &result{Server: x.Server, Done: map[string]int{}, Failed: map[string]string{}}
		out = append(out, res)
		tok, err := s.Secrets().Get(r.Context(), confSecret(x.ID))
		if err != nil {
			return nil, errSecretsUnavailable
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, last := s.confClient(x.Server, string(tok)), ""
			for _, g := range confGroups {
				b, ok := own[g.ID]
				if !ok {
					continue
				}
				n, err := c.send(r.Context(), g, b)
				if err != nil {
					last = err.Error()
					var e *apiError
					if errors.As(err, &e) {
						last = strings.TrimSpace(e.Code + " " + e.Message)
					}
					res.Failed[g.ID] = last
					continue
				}
				res.Done[g.ID] = n
			}
			if _, err := s.Store.DB.ExecContext(r.Context(), `UPDATE config_cluster SET last_copy=?, last_error=? WHERE id=?`, s.Now().Unix(), last, x.ID); err != nil {
				s.Log.Warn("configuration cluster", "err", err)
			}
		}()
	}
	wg.Wait()
	for _, x := range out {
		s.audit(r, "config_cluster.copy", x.Server, strings.Join(in.Groups, " "), len(x.Failed) == 0)
	}
	return map[string]any{"results": out}, nil
}
