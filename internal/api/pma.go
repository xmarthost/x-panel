// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httputil"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/auth"
	"github.com/xmarthost/x-panel/internal/fcgi"
	"github.com/xmarthost/x-panel/internal/store"
)

// phpMyAdmin belongs to the session of the panel: its address starts with the
// session (/xpsess.../3rdparty/phpMyAdmin/), every request is checked like one
// of the panel, and the panel hands PHP the MariaDB login with the request.
// So it stays open as long as the session does, and not longer.

const (
	pmaPath  = "/3rdparty/phpMyAdmin/"
	pmaAgain = "xpanel-signon.php" // phpMyAdmin goes here when MariaDB refused the login
	// pmaCheck: how often the rights of the visitor are looked at again.
	pmaCheck = time.Minute
	// pmaRemake is well below pmaUserTTL: a login in use is not dropped.
	pmaRemake = time.Hour
)

// pmaLogin is the MariaDB login of phpMyAdmin for one account. Its password
// stays the same while the panel runs, so another tab or session does not end
// the first one. It is only in memory, never in the database (SEC-8).
type pmaLogin struct {
	mu   sync.Mutex // held while the login is made
	user string
	pw   string
	dbs  []string // databases it was given rights on
	made time.Time
}

// pmaSession is what a session of the panel uses.
type pmaSession struct {
	work    sync.Mutex // held while pmaReady looks after the login
	again   time.Time  // the last new password after a refusal, goes with work
	mu      sync.Mutex // the fields below, never held while waiting for a login
	login   *pmaLogin
	host    string // of a remote database server
	port    int
	checked time.Time
}

type pmaInner struct{} // context: asked by phpMyAdmin itself, not by a click

// pmaLoginOf returns the login, locked. The id is part of the key: a new
// account with the name of a deleted one gets a password of its own.
func (s *Server) pmaLoginOf(uid int64, name string) *pmaLogin {
	v, _ := s.pmaLogins.LoadOrStore(strconv.FormatInt(uid, 10)+" "+name, &pmaLogin{user: name})
	l := v.(*pmaLogin)
	l.mu.Lock()
	return l
}

// keep reports whether the login can go on with these databases. It cannot
// when one of its databases is gone: rights on it must not stay behind.
func (l *pmaLogin) keep(dbs []string) bool {
	ok := l.pw != ""
	for _, d := range l.dbs {
		ok = ok && slices.Contains(dbs, d)
	}
	if !ok {
		l.pw = auth.RandomPassword(24)
	}
	return ok
}

// fresh: nothing to do for a request of phpMyAdmin itself.
func (l *pmaLogin) fresh(r *http.Request, now time.Time, dbs []string) bool {
	return r.Context().Value(pmaInner{}) != nil && l.pw != "" && slices.Equal(l.dbs, dbs) && now.Sub(l.made) < pmaRemake
}

// pmaOpened notes the login in the session and returns the address.
func (s *Server) pmaOpened(r *http.Request, l *pmaLogin) (any, error) {
	ss := sessionOf(r)
	if ss == nil { // an API token has no session to open it in
		return nil, &apiError{Status: 401, Code: "unauthenticated"}
	}
	v, _ := s.pmaSessions.LoadOrStore(ss.IDHash, &pmaSession{})
	p := v.(*pmaSession)
	host, port := "", 0
	if l.user != rpc.DBSAdminUser {
		if d := s.dbServer(r.Context()); d.Remote {
			host, port = d.Host, d.Port
		}
	}
	p.mu.Lock()
	p.login, p.host, p.port, p.checked = l, host, port, s.Now()
	p.mu.Unlock()
	return map[string]string{"url": sessPrefix + ss.URLToken + pmaPath + "index.php"}, nil
}

// pmaReady looks after the login of the session: through the route of the
// button, so that its permissions and features count here too.
func (s *Server) pmaReady(r *http.Request, realm string, again bool) (*pmaSession, error) {
	ss := sessionOf(r)
	v, _ := s.pmaSessions.LoadOrStore(ss.IDHash, &pmaSession{})
	p := v.(*pmaSession)
	p.work.Lock()
	defer p.work.Unlock()
	now := s.Now()
	p.mu.Lock()
	l, checked := p.login, p.checked
	p.mu.Unlock()
	if again {
		if now.Sub(p.again) < 15*time.Second {
			return nil, errors.New("MariaDB refuses the login")
		}
		p.again = now
		if l != nil {
			l.mu.Lock()
			l.pw = ""
			l.mu.Unlock()
		}
	} else if l != nil && now.Sub(checked) < pmaCheck {
		return p, nil
	}
	path := "/user/phpmyadmin"
	if realm == RealmAdmin {
		path = "/admin/phpmyadmin"
	}
	c := &compatCall{s: s, r: r.WithContext(context.WithValue(r.Context(), pmaInner{}, true))}
	if err := c.call(http.MethodPost, path, nil, nil); err != nil {
		p.mu.Lock()
		p.login = nil
		p.mu.Unlock()
		return nil, err
	}
	return p, nil
}

type pmaEnv struct{}

// pmaApp serves phpMyAdmin to a session of the panel.
func (s *Server) pmaApp(realm string) http.Handler {
	next := s.pmaProxy()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page := r.Method == http.MethodGet && r.Header.Get("X-Requested-With") == "" && strings.Contains(r.Header.Get("Accept"), "text/html")
		if sessionOf(r) == nil {
			w.Header().Set("Cache-Control", "no-store")
			if page {
				http.Redirect(w, r, "/", http.StatusFound)
				return
			}
			writeJSON(w, 401, apiError{Code: "unauthenticated"})
			return
		}
		rel := strings.TrimPrefix(r.URL.Path, pmaPath)
		if rel != "" && !strings.HasSuffix(rel, ".php") && !strings.HasSuffix(rel, "/") {
			next.ServeHTTP(w, r)
			return
		}
		p, err := s.pmaReady(r, realm, rel == pmaAgain)
		if err != nil {
			s.Log.Warn("phpmyadmin", "user", userOf(r).Username, "err", err)
			code, text := http.StatusBadGateway, "phpMyAdmin could not log in to the database server. Try again in a minute."
			var ae *apiError
			if errors.As(err, &ae) && ae.Status < 500 {
				code, text = http.StatusForbidden, "phpMyAdmin is not available for this login."
			}
			w.Header().Set("Cache-Control", "no-store")
			http.Error(w, text, code)
			return
		}
		if rel == pmaAgain {
			w.Header().Set("Cache-Control", "no-store")
			http.Redirect(w, r, pmaBase(r)+pmaPath+"index.php", http.StatusFound)
			return
		}
		p.mu.Lock()
		l, host, port := p.login, p.host, p.port
		p.mu.Unlock()
		if l == nil {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		l.mu.Lock()
		env := [][2]string{{"XPANEL_BASE", pmaBase(r)}, {"XPANEL_DB_USER", l.user}, {"XPANEL_DB_PASSWORD", l.pw}}
		l.mu.Unlock()
		if host != "" {
			env = append(env, [2]string{"XPANEL_DB_HOST", host}, [2]string{"XPANEL_DB_PORT", strconv.Itoa(port)})
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), pmaEnv{}, env)))
	})
}

func pmaBase(r *http.Request) string {
	b, _ := r.Context().Value(sessBaseKey{}).(string)
	return b
}

func (s *Server) pmaProxy() http.Handler {
	if s.Cfg.AppsSocket != "" {
		return &fcgi.App{Prefix: pmaPath, Dir: "/usr/share/xpanel/phpmyadmin", Socket: s.Cfg.AppsSocket, Port: s.Cfg.UserPort,
			Deny: rePMADeny, Client: s.clientIP, Max: 64 << 20, Base: pmaBase, NoStore: true,
			Env: func(r *http.Request) [][2]string {
				e, _ := r.Context().Value(pmaEnv{}).([][2]string)
				return e
			}}
	}
	u, err := url.Parse(s.Cfg.PMAUpstream)
	if err != nil || s.Cfg.PMAUpstream == "" {
		return http.NotFoundHandler()
	}
	return httputil.NewSingleHostReverseProxy(u)
}

// prunePMASessions forgets the sessions that have ended.
func (s *Server) prunePMASessions(ctx context.Context) {
	ids, err := store.Select[struct {
		ID string `db:"id_hash"`
	}](ctx, s.Store.DB, `SELECT id_hash FROM sessions`)
	if err != nil {
		s.Log.Warn("housekeeping", "err", err)
		return
	}
	live := map[string]bool{}
	for _, x := range ids {
		live[x.ID] = true
	}
	s.pmaSessions.Range(func(k, _ any) bool {
		if !live[k.(string)] {
			s.pmaSessions.Delete(k)
		}
		return true
	})
}
