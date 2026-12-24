// SPDX-License-Identifier: Apache-2.0

package api

// External authentication with OpenID Connect: authorization code flow with
// PKCE, state and nonce, all bound to the browser with a cookie. The ID token
// comes straight from the provider over TLS, which vouches for it (OpenID
// Connect Core 3.1.3.7); issuer, audience, time and nonce are checked here.
// An identity opens the panel only after its owner linked it with the password.

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/xmarthost/x-panel/internal/auth"
	"github.com/xmarthost/x-panel/internal/rbac"
	"github.com/xmarthost/x-panel/internal/store"
)

const (
	extTTL    = 10 * time.Minute
	extCookie = "xp_ext"
	extPath   = "/api/v1/auth/ext"
	extMax    = 5000
)

// ExtProvider is a provider as the administrator sees it.
type ExtProvider struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Discovery string `json:"discovery"` // address of the openid-configuration
	ClientID  string `json:"client_id"`
	User      bool   `json:"user"`  // on the login page of the user panel
	Admin     bool   `json:"admin"` // on the login page of the server administration
	Custom    bool   `json:"custom"`
	Ready     bool   `json:"ready"`
}

type ExtProviderReq struct {
	Name      string `json:"name"`
	Discovery string `json:"discovery"`
	ClientID  string `json:"client_id"`
	Secret    string `json:"secret,omitempty"` // empty keeps the stored one
	User      bool   `json:"user"`
	Admin     bool   `json:"admin"`
}

type ExtFinishReq struct {
	Ticket       string   `json:"ticket"`
	TOTP         string   `json:"totp,omitempty"`
	RecoveryCode string   `json:"recovery_code,omitempty"`
	Answers      []string `json:"answers,omitempty"`
}

var extKnown = []ExtProvider{
	{ID: "google", Name: "Google", Discovery: "https://accounts.google.com/.well-known/openid-configuration"},
	{ID: "microsoft", Name: "Microsoft", Discovery: "https://login.microsoftonline.com/common/v2.0/.well-known/openid-configuration"},
	{ID: "slack", Name: "Slack", Discovery: "https://slack.com/.well-known/openid-configuration"},
}

var reExtID = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)

// extFlow is one login on its way to the provider and back.
type extFlow struct {
	provider, nonce, verifier, browser, realm, redirect string
	uid                                                 int64  // > 0: link to this user
	back                                                string // session path for a link
	subject, name                                       string // set after the provider answered
	until                                               time.Time
}

type extState struct {
	mu    sync.Mutex
	flows map[string]extFlow // state before, ticket after the provider
}

func (e *extState) put(k string, f extFlow) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.flows == nil {
		e.flows = map[string]extFlow{}
	}
	now := time.Now()
	if len(e.flows) >= extMax {
		for k, f := range e.flows {
			if now.After(f.until) {
				delete(e.flows, k)
			}
		}
	}
	if len(e.flows) >= extMax {
		return false
	}
	e.flows[k] = f
	return true
}

func (e *extState) get(k, browser string, remove bool) (extFlow, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	f, ok := e.flows[k]
	if !ok || k == "" || browser == "" || f.browser != browser || time.Now().After(f.until) {
		return extFlow{}, false
	}
	if remove {
		delete(e.flows, k)
	}
	return f, true
}

func (s *Server) mountExtAuth(r chi.Router) {
	r.Get("/auth/ext/callback", s.extCallback)
	r.Get("/auth/ext/{id}/start", s.extStart)
	s.op(r, "POST", "/auth/ext/finish", "auth", "Finish a login that an external provider confirmed", ExtFinishReq{}, s.h(s.extFinish))
}

func (s *Server) mountExtAccount(r chi.Router) {
	s.op(r, "GET", "/account/external", "account", "External logins: providers and own links", nil, s.h(s.extMine))
	s.op(r, "POST", "/account/external/{id}/link", "account", "Start linking an external identity (returns the address of the provider)", nil, s.h(s.extLinkStart))
	s.op(r, "DELETE", "/account/external/{id}", "account", "Remove the own links to a provider", nil, s.h(s.extUnlink))
}

func (s *Server) mountExtAdmin(r chi.Router) {
	const tg = "security"
	s.opPerm(r, rbac.SecurityRead, "GET", "/admin/external-auth", tg, "External login providers and linked users", nil, s.h(s.extList))
	s.opPermReauth(r, rbac.SecurityWrite, "PUT", "/admin/external-auth/{id}", tg, "Configure an external login provider", ExtProviderReq{}, s.h(s.extPut))
	s.opPerm(r, rbac.SecurityWrite, "DELETE", "/admin/external-auth/{id}", tg, "Remove the settings of a provider and all its links", nil, s.h(s.extDelete))
	s.opPerm(r, rbac.SecurityWrite, "DELETE", "/admin/external-auth/{id}/users/{user}", tg, "Remove the link of a user", nil, s.h(s.extAdminUnlink))
}

func (s *Server) extProviders() []ExtProvider {
	saved := map[string]ExtProvider{}
	_ = json.Unmarshal([]byte(s.Store.Get("ext_auth", "{}")), &saved)
	out := []ExtProvider{}
	for _, p := range extKnown {
		if x, ok := saved[p.ID]; ok {
			x.ID, x.Name, x.Custom = p.ID, p.Name, false
			p = x
			delete(saved, p.ID)
		}
		out = append(out, p)
	}
	n := len(out)
	for id, p := range saved {
		p.ID, p.Custom = id, true
		out = append(out, p)
	}
	slices.SortFunc(out[n:], func(a, b ExtProvider) int { return strings.Compare(a.Name, b.Name) })
	for i := range out {
		out[i].Ready = out[i].ClientID != "" && out[i].Discovery != ""
	}
	return out
}

func (s *Server) extProvider(id string) (ExtProvider, bool) {
	for _, p := range s.extProviders() {
		if p.ID == id {
			return p, true
		}
	}
	return ExtProvider{}, false
}

func (s *Server) extSave(p ExtProvider, remove bool) error {
	saved := map[string]ExtProvider{}
	_ = json.Unmarshal([]byte(s.Store.Get("ext_auth", "{}")), &saved)
	if remove {
		delete(saved, p.ID)
	} else {
		saved[p.ID] = p
	}
	return s.Store.Set("ext_auth", mustJSON(saved))
}

func (p ExtProvider) on(realm string) bool {
	return p.Ready && (realm == RealmUser && p.User || realm == RealmAdmin && p.Admin)
}

// extButtons is what the login page of a realm offers.
func (s *Server) extButtons(realm string) []map[string]string {
	out := []map[string]string{}
	for _, p := range s.extProviders() {
		if p.on(realm) {
			out = append(out, map[string]string{"id": p.ID, "name": p.Name})
		}
	}
	return out
}

func (s *Server) extBase(r *http.Request) string {
	if s.Cfg.Dev {
		return "http://" + r.Host
	}
	port, scheme := s.Cfg.UserPort, "https"
	if realmOf(r) == RealmAdmin {
		port = s.Cfg.AdminPort
	}
	if s.Cfg.PlainHTTP {
		scheme = "http"
	}
	return scheme + "://" + s.Cfg.Hostname + ":" + itoa64(int64(port))
}

type oidcConf struct {
	Issuer string   `json:"issuer"`
	Auth   string   `json:"authorization_endpoint"`
	Token  string   `json:"token_endpoint"`
	Ways   []string `json:"token_endpoint_auth_methods_supported"`
}

// extHTTP asks a provider; a variable for tests.
var extHTTP = func(s *Server, req *http.Request) (int, []byte, error) {
	c := publicClient(20*time.Second, s.allowPrivateHooks())
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err := c.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	return res.StatusCode, b, err
}

func httpsURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil && len(raw) <= 1000
}

func (s *Server) extConf(ctx context.Context, discovery string) (oidcConf, error) {
	var c oidcConf
	if !httpsURL(discovery) {
		return c, errors.New("https needed")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, discovery, nil)
	if err != nil {
		return c, err
	}
	code, b, err := extHTTP(s, req)
	if err != nil {
		return c, err
	}
	if code != 200 || json.Unmarshal(b, &c) != nil || c.Issuer == "" || !httpsURL(c.Auth) || !httpsURL(c.Token) {
		return c, errors.New("not an OpenID Connect configuration")
	}
	return c, nil
}

// extBegin makes the address of the provider for a new flow and sets the browser cookie.
func (s *Server) extBegin(w http.ResponseWriter, r *http.Request, p ExtProvider, uid int64, back string) (string, error) {
	c, err := s.extConf(r.Context(), p.Discovery)
	if err != nil {
		s.Log.Warn("external login", "provider", p.ID, "err", err)
		return "", &apiError{Status: 502, Code: "ext_provider_failed"}
	}
	f := extFlow{provider: p.ID, nonce: auth.RandomToken(16), verifier: auth.RandomToken(32), browser: auth.RandomToken(32), realm: realmOf(r),
		redirect: s.extBase(r) + extPath + "/callback", uid: uid, back: back, until: time.Now().Add(extTTL)}
	state := auth.RandomToken(24)
	if !s.ext.put(state, f) {
		return "", &apiError{Status: 429, Code: "rate_limited"}
	}
	http.SetCookie(w, &http.Cookie{Name: extCookie, Value: f.browser, Path: "/api/v1/auth", HttpOnly: true, Secure: !s.Cfg.PlainHTTP, SameSite: http.SameSiteLaxMode, MaxAge: int(extTTL.Seconds())})
	sum := sha256.Sum256([]byte(f.verifier))
	q := url.Values{"response_type": {"code"}, "client_id": {p.ClientID}, "redirect_uri": {f.redirect}, "scope": {"openid email profile"}, "state": {state}, "nonce": {f.nonce},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"}, "prompt": {"select_account"}}
	sep := "?"
	if strings.Contains(c.Auth, "?") {
		sep = "&"
	}
	return c.Auth + sep + q.Encode(), nil
}

func extFail(w http.ResponseWriter, r *http.Request, code string) {
	http.Redirect(w, r, "/login?ext_error="+url.QueryEscape(code), http.StatusSeeOther)
}

func (s *Server) extStart(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	p, ok := s.extProvider(chi.URLParam(r, "id"))
	if !ok || !p.on(realmOf(r)) {
		extFail(w, r, "ext_provider_off")
		return
	}
	if !s.loginIP.Allow(s.clientIP(r)) {
		extFail(w, r, "rate_limited")
		return
	}
	// the provider only sends back to the registered name; the cookie has to be there too
	if base := s.extBase(r); !strings.EqualFold(strings.SplitN(base, "://", 2)[1], r.Host) {
		if r.URL.Query().Get("moved") != "" {
			extFail(w, r, "ext_provider_failed")
			return
		}
		http.Redirect(w, r, base+extPath+"/"+p.ID+"/start?moved=1", http.StatusSeeOther)
		return
	}
	to, err := s.extBegin(w, r, p, 0, "")
	if err != nil {
		code := "ext_provider_failed"
		var ae *apiError
		if errors.As(err, &ae) {
			code = ae.Code
		}
		extFail(w, r, code)
		return
	}
	http.Redirect(w, r, to, http.StatusSeeOther)
}

type idClaims struct {
	Iss      string          `json:"iss"`
	Sub      string          `json:"sub"`
	Aud      json.RawMessage `json:"aud"`
	Azp      string          `json:"azp"`
	Exp      float64         `json:"exp"`
	Nonce    string          `json:"nonce"`
	Email    string          `json:"email"`
	Name     string          `json:"name"`
	Tid      string          `json:"tid"` // Microsoft: tenant, part of the issuer
	Username string          `json:"preferred_username"`
}

// checkIDToken reads the claims of an ID token that came directly from the provider.
func checkIDToken(tok, issuer, client, nonce string, now time.Time) (idClaims, error) {
	var c idClaims
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		return c, errors.New("no ID token")
	}
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return c, err
	}
	var one string
	var many []string
	if json.Unmarshal(c.Aud, &one) == nil {
		many = []string{one}
	} else if err := json.Unmarshal(c.Aud, &many); err != nil {
		return c, errors.New("audience")
	}
	switch {
	case !regexp.MustCompile(`^[0-9A-Za-z-]*$`).MatchString(c.Tid) || c.Iss != strings.ReplaceAll(issuer, "{tenantid}", c.Tid):
		return c, errors.New("issuer")
	case !slices.Contains(many, client) || len(many) > 1 && c.Azp != client:
		return c, errors.New("audience")
	case now.Unix() > int64(c.Exp)+60:
		return c, errors.New("expired")
	case c.Nonce != nonce:
		return c, errors.New("nonce")
	case c.Sub == "" || len(c.Sub) > 255:
		return c, errors.New("subject")
	}
	return c, nil
}

func (s *Server) extCallback(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	ck, _ := r.Cookie(extCookie)
	q := r.URL.Query()
	if ck == nil {
		extFail(w, r, "ext_expired")
		return
	}
	f, ok := s.ext.get(q.Get("state"), ck.Value, true)
	if !ok || f.realm != realmOf(r) {
		extFail(w, r, "ext_expired")
		return
	}
	fail := func(code string) {
		if f.uid > 0 {
			http.Redirect(w, r, f.back+"/external-login?ext_error="+url.QueryEscape(code), http.StatusSeeOther)
			return
		}
		extFail(w, r, code)
	}
	p, ok := s.extProvider(f.provider)
	if !ok || !p.on(f.realm) {
		fail("ext_provider_off")
		return
	}
	if q.Get("error") != "" || q.Get("code") == "" {
		fail("ext_refused")
		return
	}
	c, err := s.extExchange(r.Context(), p, f, q.Get("code"))
	if err != nil {
		s.Log.Warn("external login", "provider", p.ID, "err", err)
		fail("ext_provider_failed")
		return
	}
	f.subject = c.Sub
	for _, n := range []string{c.Email, c.Username, c.Name, c.Sub} {
		if n = strings.TrimSpace(n); n != "" {
			f.name = trunc(n, 200)
			break
		}
	}
	if f.uid > 0 {
		if err := s.extLink(r, f, f.uid); err != nil {
			code := "internal_error"
			var ae *apiError
			if errors.As(err, &ae) {
				code = ae.Code
			}
			fail(code)
			return
		}
		http.Redirect(w, r, f.back+"/external-login?linked=1", http.StatusSeeOther)
		return
	}
	ticket := auth.RandomToken(24)
	f.until = time.Now().Add(extTTL)
	if !s.ext.put(ticket, f) {
		fail("rate_limited")
		return
	}
	http.Redirect(w, r, "/login?ext="+ticket, http.StatusSeeOther)
}

func (s *Server) extExchange(ctx context.Context, p ExtProvider, f extFlow, code string) (idClaims, error) {
	conf, err := s.extConf(ctx, p.Discovery)
	if err != nil {
		return idClaims{}, err
	}
	st, usable := s.secretsUsable()
	if !usable {
		return idClaims{}, errSecretsUnavailable
	}
	secret, err := st.Get(ctx, "extauth/"+p.ID)
	if err != nil {
		return idClaims{}, err
	}
	form := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {f.redirect}, "code_verifier": {f.verifier}, "client_id": {p.ClientID}}
	basic := len(conf.Ways) == 0 || !slices.Contains(conf.Ways, "client_secret_post")
	if !basic {
		form.Set("client_secret", string(secret))
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, conf.Token, strings.NewReader(form.Encode()))
	if err != nil {
		return idClaims{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	if basic {
		req.SetBasicAuth(url.QueryEscape(p.ClientID), url.QueryEscape(string(secret)))
	}
	status, b, err := extHTTP(s, req)
	if err != nil {
		return idClaims{}, err
	}
	var t struct {
		IDToken string `json:"id_token"`
		Error   string `json:"error"`
	}
	if json.Unmarshal(b, &t) != nil || status != 200 || t.IDToken == "" {
		return idClaims{}, errors.New("token refused: HTTP " + itoa64(int64(status)) + " " + trunc(t.Error, 60))
	}
	return checkIDToken(t.IDToken, conf.Issuer, p.ClientID, f.nonce, s.Now())
}

// extLink connects a confirmed identity with a user.
func (s *Server) extLink(r *http.Request, f extFlow, uid int64) error {
	var owner int64
	if err := s.Store.DB.QueryRowContext(r.Context(), `SELECT user_id FROM ext_links WHERE provider=? AND subject=?`, f.provider, f.subject).Scan(&owner); err == nil && owner != uid {
		return conflict("ext_linked_elsewhere")
	}
	now := s.Now().Unix()
	_, err := s.Store.DB.ExecContext(r.Context(), `INSERT INTO ext_links(provider,subject,user_id,name,created_at,used_at) VALUES(?,?,?,?,?,?)
		ON CONFLICT(provider,subject) DO UPDATE SET name=excluded.name, used_at=excluded.used_at WHERE user_id=excluded.user_id`, f.provider, f.subject, uid, f.name, now, now)
	if u, e := s.userByID(r.Context(), uid); e == nil {
		s.audit(r.WithContext(context.WithValue(r.Context(), kUser, &u)), "account.external", u.Username, f.provider+" "+f.name, err == nil)
	}
	return err
}

func (s *Server) extFinish(w http.ResponseWriter, r *http.Request) (any, error) {
	var in ExtFinishReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	ip := s.clientIP(r)
	if !s.loginIP.Allow(ip) {
		w.Header().Set("Retry-After", "10")
		return nil, &apiError{Status: 429, Code: "rate_limited"}
	}
	f, err := s.extTicket(r, in.Ticket, false)
	if err != nil {
		return nil, err
	}
	p, ok := s.extProvider(f.provider)
	if !ok || !p.on(realmOf(r)) {
		return nil, forbiddenCode("ext_provider_off")
	}
	var uid int64
	if err := s.Store.DB.QueryRowContext(r.Context(), `SELECT user_id FROM ext_links WHERE provider=? AND subject=?`, f.provider, f.subject).Scan(&uid); err != nil {
		return map[string]any{"link_required": true, "provider": p.Name, "name": f.name}, nil
	}
	u, err := s.userByID(r.Context(), uid)
	if err != nil {
		return nil, err
	}
	byIP, byUserIP, _, err := s.recentFailures(ip, u.Username)
	if err != nil {
		return nil, err
	}
	if byIP >= maxFailuresPerIP || byUserIP >= maxFailuresPerUserIP {
		return nil, &apiError{Status: 429, Code: "too_many_attempts"}
	}
	out, err := s.finishLogin(w, r, &u, LoginReq{Username: u.Username, TOTP: in.TOTP, RecoveryCode: in.RecoveryCode, Answers: in.Answers}, ip)
	if m, ok := out.(map[string]any); ok && err == nil && m["csrf"] != nil {
		_, _ = s.extTicket(r, in.Ticket, true)
		_, _ = s.Store.DB.Exec(`UPDATE ext_links SET used_at=? WHERE provider=? AND subject=?`, s.Now().Unix(), f.provider, f.subject)
	}
	return out, err
}

func forbiddenCode(code string) error { return &apiError{Status: 403, Code: code} }

func (s *Server) extTicket(r *http.Request, ticket string, remove bool) (extFlow, error) {
	ck, _ := r.Cookie(extCookie)
	if ck != nil {
		if f, ok := s.ext.get(ticket, ck.Value, remove); ok && f.subject != "" && f.realm == realmOf(r) {
			return f, nil
		}
	}
	return extFlow{}, &apiError{Status: 401, Code: "ext_expired"}
}

type extLinkRow struct {
	Provider string `db:"provider" json:"provider"`
	Username string `db:"username" json:"username"`
	Name     string `db:"name" json:"name"`
	Created  int64  `db:"created_at" json:"created_at"`
	Used     int64  `db:"used_at" json:"used_at"`
}

const extLinkSelect = `SELECT l.provider, u.username, l.name, l.created_at, l.used_at FROM ext_links l JOIN users u ON u.id=l.user_id`

func (s *Server) extMine(_ http.ResponseWriter, r *http.Request) (any, error) {
	l, err := store.Select[extLinkRow](r.Context(), s.Store.DB, extLinkSelect+` WHERE l.user_id=? ORDER BY l.created_at`, userOf(r).ID)
	if err != nil {
		return nil, err
	}
	return map[string]any{"providers": s.extButtons(realmOf(r)), "links": append([]extLinkRow{}, l...)}, nil
}

func (s *Server) extLinkStart(w http.ResponseWriter, r *http.Request) (any, error) {
	ss := sessionOf(r)
	if ss == nil || ss.ImpersonatorID != 0 {
		return nil, forbiddenCode("ext_own_login_only")
	}
	p, ok := s.extProvider(chi.URLParam(r, "id"))
	if !ok || !p.on(realmOf(r)) {
		return nil, notFound()
	}
	if base := s.extBase(r); !strings.EqualFold(strings.SplitN(base, "://", 2)[1], r.Host) {
		return nil, &apiError{Status: 409, Code: "ext_open_by_name", Message: base}
	}
	to, err := s.extBegin(w, r, p, userOf(r).ID, sessPrefix+ss.URLToken)
	if err != nil {
		return nil, err
	}
	return map[string]string{"url": to}, nil
}

func (s *Server) extRemove(r *http.Request, id string, uid int64, name string) (any, error) {
	res, err := s.Store.DB.ExecContext(r.Context(), `DELETE FROM ext_links WHERE provider=? AND user_id=?`, id, uid)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, notFound()
	}
	s.audit(r, "account.external", name, id+" removed", true)
	return nil, nil
}

func (s *Server) extUnlink(_ http.ResponseWriter, r *http.Request) (any, error) {
	return s.extRemove(r, chi.URLParam(r, "id"), userOf(r).ID, userOf(r).Username)
}

func (s *Server) extAdminUnlink(_ http.ResponseWriter, r *http.Request) (any, error) {
	u, err := s.userByName(r.Context(), chi.URLParam(r, "user"))
	if err != nil {
		return nil, notFound()
	}
	return s.extRemove(r, chi.URLParam(r, "id"), u.ID, u.Username)
}

func (s *Server) extList(_ http.ResponseWriter, r *http.Request) (any, error) {
	l, err := store.Select[extLinkRow](r.Context(), s.Store.DB, extLinkSelect+` ORDER BY u.username, l.provider`)
	if err != nil {
		return nil, err
	}
	port := func(n int) string {
		return "https://" + s.Cfg.Hostname + ":" + itoa64(int64(n)) + extPath + "/callback"
	}
	return map[string]any{"providers": s.extProviders(), "links": append([]extLinkRow{}, l...), "callbacks": map[string]string{"user": port(s.Cfg.UserPort), "admin": port(s.Cfg.AdminPort)}}, nil
}

func (s *Server) extPut(w http.ResponseWriter, r *http.Request) (any, error) {
	var in ExtProviderReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	id := chi.URLParam(r, "id")
	if !reExtID.MatchString(id) || id == "callback" || id == "finish" {
		return nil, badField("invalid_name", "name")
	}
	p, ok := s.extProvider(id)
	if !ok {
		p = ExtProvider{ID: id, Custom: true}
	}
	if p.Custom {
		p.Name, p.Discovery = strings.TrimSpace(in.Name), strings.TrimSpace(in.Discovery)
		if p.Name == "" || len(p.Name) > 60 || strings.ContainsAny(p.Name, "\r\n\x00") {
			return nil, badField("invalid_name", "name")
		}
	}
	if p.ClientID = strings.TrimSpace(in.ClientID); p.ClientID == "" || len(p.ClientID) > 300 {
		return nil, badField("invalid_client_id", "client_id")
	}
	st, usable := s.secretsUsable()
	if !usable {
		return nil, errSecretsUnavailable
	}
	key := "extauth/" + id
	if in.Secret == "" {
		if b, err := st.Get(r.Context(), key); err != nil || len(b) == 0 {
			return nil, badField("secret_required", "secret")
		}
	} else if len(in.Secret) > 2000 {
		return nil, tooLong("secret", 2000)
	}
	if _, err := s.extConf(r.Context(), p.Discovery); err != nil {
		return nil, &apiError{Status: 400, Code: "invalid_discovery", Field: "discovery", Message: trunc(err.Error(), 200)}
	}
	if in.Secret != "" {
		if err := st.Put(r.Context(), key, []byte(in.Secret)); err != nil {
			return nil, err
		}
	}
	p.User, p.Admin = in.User, in.Admin
	if err := s.extSave(p, false); err != nil {
		return nil, err
	}
	s.audit(r, "security.external", id, "", true)
	return s.extList(w, r)
}

func (s *Server) extDelete(w http.ResponseWriter, r *http.Request) (any, error) {
	p, ok := s.extProvider(chi.URLParam(r, "id"))
	if !ok {
		return nil, notFound()
	}
	if err := s.extSave(p, true); err != nil {
		return nil, err
	}
	if _, err := s.Store.DB.ExecContext(r.Context(), `DELETE FROM ext_links WHERE provider=?`, p.ID); err != nil {
		return nil, err
	}
	if st, usable := s.secretsUsable(); usable {
		if b, err := st.Get(r.Context(), "extauth/"+p.ID); err == nil && len(b) > 0 {
			if err := st.Delete(r.Context(), "extauth/"+p.ID); err != nil {
				return nil, err
			}
		}
	}
	s.audit(r, "security.external", p.ID, "removed", true)
	return s.extList(w, r)
}
