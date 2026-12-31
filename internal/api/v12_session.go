// SPDX-License-Identifier: Apache-2.0

package api

// v1.2: security token in the panel address, and sign-in as root.
//
// Every session gets its own path prefix, /xpsess<10 digits>/. The session
// cookie alone is not accepted: a request must also come through that
// prefix, so a link or a form on another site cannot reach a signed-in
// session, and a copied address is useless without the cookie.

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/store"
)

const (
	sessPrefix   = "/xpsess"
	compatPrefix = "/cpsess" // the same token in the form plugins look for
	// rootUser signs in with the root password of the server itself.
	rootUser = "root"
	// noPassword never matches in auth.CheckPassword.
	noPassword = "!"
)

type (
	urlTokenKey struct{}
	sessBaseKey struct{} // "/xpsess0123456789" as the browser wrote it
)

var reSessPath = regexp.MustCompile(`^/(?:xp|cp)sess(\d{10})(/.*)?$`)

func newURLToken() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(10_000_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%010d", n), nil
}

// panelHome are the addresses plugins use for "back to the panel".
var panelHome = []string{"", "/scripts/command", "/frontend/jupiter", "/frontend/jupiter/index.html", "/webmail/jupiter", "/webmail/jupiter/index.html"}

// sessionPath removes the token from the address and keeps it in the context.
type sessionPath struct{ next http.Handler }

func (h sessionPath) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m := reSessPath.FindStringSubmatch(r.URL.Path)
	if m == nil {
		if strings.TrimSuffix(r.URL.Path, "/") == "/logout" && r.Method == http.MethodGet { // plugins of accounts name it without the token
			if u, err := url.Parse(r.Referer()); err == nil && u.Host == r.Host {
				if t := reSessPath.FindStringSubmatch(u.Path); t != nil {
					http.Redirect(w, r, sessPrefix+t[1]+"/logout", http.StatusSeeOther)
					return
				}
			}
		}
		h.next.ServeHTTP(w, r)
		return
	}
	if strings.HasPrefix(r.URL.Path, compatPrefix) && slices.Contains(panelHome, strings.TrimSuffix(m[2], "/")) {
		http.Redirect(w, r, sessPrefix+m[1]+"/", http.StatusSeeOther)
		return
	}
	if strings.HasPrefix(r.URL.Path, compatPrefix) && strings.TrimSuffix(m[2], "/") == "/logout" && r.Method == http.MethodGet {
		http.Redirect(w, r, sessPrefix+m[1]+"/logout", http.StatusSeeOther)
		return
	}
	r2 := r.WithContext(context.WithValue(context.WithValue(r.Context(), urlTokenKey{}, m[1]), sessBaseKey{}, strings.TrimSuffix(r.URL.Path, m[2])))
	r2.URL = new(url.URL)
	*r2.URL = *r.URL
	if r2.URL.Path = m[2]; m[2] == "" {
		r2.URL.Path = "/"
	}
	if r.URL.RawPath != "" {
		if r2.URL.RawPath = r.URL.RawPath[min(len(r.URL.RawPath), len(sessPrefix+m[1])):]; r2.URL.RawPath == "" {
			r2.URL.RawPath = "/"
		}
	}
	h.next.ServeHTTP(w, r2)
}

// tokenMatches: the address carries the token of this very session.
func tokenMatches(r *http.Request, ss *store.Session) bool {
	t, _ := r.Context().Value(urlTokenKey{}).(string)
	return ss.URLToken != "" && subtle.ConstantTimeCompare([]byte(t), []byte(ss.URLToken)) == 1
}

// verifyPassword checks pw for u: root against the system, everybody else
// against the hash in the panel database.
func (s *Server) verifyPassword(ctx context.Context, u *store.User, pw string) (bool, error) {
	if u.Username == rootUser && u.Role == "admin" {
		ok, _, err := s.verifyRoot(ctx, pw)
		return ok, err
	}
	return s.checkPassword(ctx, u.PasswordHash, pw)
}

// verifyRoot also returns the ticket that opens the terminal later.
func (s *Server) verifyRoot(ctx context.Context, pw string) (bool, string, error) {
	var out rpc.RootVerifyResult
	if err := s.Agent.Call(ctx, rpc.MRootVerify, rpc.RootVerifyParams{Password: pw}, &out); err != nil {
		return false, "", err
	}
	return out.OK, out.Ticket, nil
}

type rootTicketKey struct{}

// rootTicketCookie holds the ticket in the browser that logged in, for the
// address of the terminal only. The panel keeps no copy: the database alone
// opens no shell.
const rootTicketCookie = "xp_rt"

var reRootTicket = regexp.MustCompile(`^[0-9a-f]{64}$`)

func (s *Server) setRootTicket(w http.ResponseWriter, sessionPath, ticket string, life int) {
	http.SetCookie(w, &http.Cookie{Name: rootTicketCookie, Value: ticket, Path: sessionPath + "/api/v1/admin/terminal", HttpOnly: true,
		Secure: !s.Cfg.PlainHTTP, SameSite: http.SameSiteStrictMode, MaxAge: life})
}

func rootTicket(r *http.Request) string {
	if c, err := r.Cookie(rootTicketCookie); err == nil && reRootTicket.MatchString(c.Value) {
		return c.Value
	}
	return ""
}

// EnsureRoot adds the administrator "root". It has no password of its own.
func EnsureRoot(ctx context.Context, st *store.Store, email string) (int64, error) {
	if _, err := st.DB.ExecContext(ctx, `INSERT INTO users(username,role,email,password_hash,status,created_at)
		SELECT ?,'admin',?,?,'active',? WHERE NOT EXISTS (SELECT 1 FROM users WHERE username=?)`,
		rootUser, email, noPassword, time.Now().Unix(), rootUser); err != nil {
		return 0, err
	}
	var id int64
	err := st.DB.QueryRowContext(ctx, `SELECT id FROM users WHERE username=? AND role='admin'`, rootUser).Scan(&id)
	return id, err
}
