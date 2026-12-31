// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/jobs"
	"github.com/xmarthost/x-panel/internal/rbac"
	"github.com/xmarthost/x-panel/internal/store"
)

// AutoSSL: every few hours each site is looked at; one without a good
// certificate gets a new one from Let's Encrypt.

const (
	jobAutoSSL     = "autossl.run"
	autoSSLEvery   = 3 * time.Hour
	autoSSLLogDays = 30
	setSSLLast     = "autossl_last"
	setSSLOwn      = "autossl_replace_own"
)

// who hears what: nothing | failures | failures and warnings | everything
var sslTell = []string{"none", "fail", "warn", "all"}

type AutoSSLReq struct {
	Provider   *string `json:"provider,omitempty"` // letsencrypt | "" = switched off
	Agree      bool    `json:"agree,omitempty"`    // to the terms of the authority
	Renew      bool    `json:"renew,omitempty"`    // make a new registration
	TellUser   *string `json:"tell_user,omitempty"`
	TellAdmin  *string `json:"tell_admin,omitempty"`
	ReplaceOwn *bool   `json:"replace_own,omitempty"`
}

type AutoSSLUsersReq struct {
	IDs  []int64 `json:"ids"`
	Mode string  `json:"mode"` // on | off | default
}

type AutoSSLRunReq struct {
	UserID int64 `json:"user_id"` // 0 = everybody
}

type autoSSLState struct {
	host  sync.Mutex // the certificate of the hostname
	all   sync.Mutex // one run over every account at a time
	users sync.Map   // account id -> *sync.Mutex
}

func (s *Server) mountAutoSSL(r chi.Router) {
	const tg = "ssl"
	s.opPerm(r, rbac.ServerRead, "GET", "/admin/autossl", tg, "AutoSSL: provider, options, next check", nil, s.h(s.autoSSLGet))
	s.opPerm(r, rbac.ServerRead, "GET", "/admin/autossl/account", tg, "The server's registration at the certificate authority", nil, s.h(s.autoSSLAccount))
	s.opPerm(r, rbac.ServerWrite, "PUT", "/admin/autossl", tg, "Change the provider and the options of AutoSSL", AutoSSLReq{}, s.h(s.autoSSLPut))
	s.opPerm(r, rbac.ServerRead, "GET", "/admin/autossl/users", tg, "AutoSSL per account", nil, s.h(s.autoSSLUsers))
	s.opPerm(r, rbac.ServerWrite, "PUT", "/admin/autossl/users", tg, "Switch AutoSSL on or off for accounts", AutoSSLUsersReq{}, s.h(s.autoSSLUsersPut))
	s.opPerm(r, rbac.ServerWrite, "POST", "/admin/autossl/run", tg, "Check one or every account now (background job)", AutoSSLRunReq{}, s.h(s.autoSSLStart))
	s.opPerm(r, rbac.ServerRead, "GET", "/admin/autossl/logs", tg, "The runs of the last 30 days", nil, s.h(s.autoSSLLogs))
	s.opPerm(r, rbac.ServerRead, "GET", "/admin/autossl/logs/{id}", tg, "The log of one run", nil, s.h(s.autoSSLLog))
	s.Jobs().Register(jobAutoSSL, s.runAutoSSLJob)
}

func (s *Server) sslTellOf(who string) string {
	if v := s.Store.Get("autossl_tell_"+who, "warn"); slices.Contains(sslTell, v) {
		return v
	}
	return "warn"
}

func (s *Server) autoSSLOn(ctx context.Context, uid int64) bool {
	if s.Store.Get("feature_autossl", "1") != "1" {
		return false
	}
	on := true
	_ = s.Store.R.QueryRowContext(ctx, `SELECT enabled FROM autossl_users WHERE user_id=?`, uid).Scan(&on)
	return on
}

// ---- does a name reach this server? -------------------------------------------------

// unreachable answers with the names a certificate authority would not find
// here, and why.
func (s *Server) unreachable(ctx context.Context, names []string) map[string]string {
	out := map[string]string{}
	if s.Cfg.Dev {
		return out
	}
	own := map[string]bool{s.serverIP(): true}
	if l, _, err := s.poolOf(ctx); err == nil {
		for _, x := range l {
			own[x.IP] = true
		}
	}
	var probe rpc.ACMEProbe
	if err := s.Agent.Call(ctx, rpc.MACMEProbe, rpc.Empty{}, &probe); err != nil {
		s.Log.Warn("autossl probe", "err", err)
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	slots := make(chan struct{}, 8)
	for _, n := range names {
		wg.Add(1)
		go func() {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
			defer cancel()
			if why := reachName(cctx, n, own, probe.Token); why != "" {
				mu.Lock()
				out[n] = why
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	return out
}

var reachName = nameReaches // a variable for tests

// nameReaches: an address of this server is enough; for any other, such as a
// proxy in front of the site, the answer to a request decides: every site here
// answers the test path in the same way.
func nameReaches(ctx context.Context, name string, own map[string]bool, token string) string {
	ips, err := lookupHost(ctx, name)
	if err != nil || len(ips) == 0 {
		return "the name has no address in DNS"
	}
	mine := true
	for _, ip := range ips {
		mine = mine && own[ip]
	}
	if mine {
		return ""
	}
	return askName(ctx, name, own, token)
}

func askName(ctx context.Context, name string, own map[string]bool, token string) string {
	d := net.Dialer{Timeout: 8 * time.Second}
	hc := &http.Client{Transport: &http.Transport{DisableKeepAlives: true, Proxy: nil, DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil || port != "80" && port != "443" {
			return nil, errBlockedTarget
		}
		ips, err := lookupHost(ctx, host)
		if err != nil {
			return nil, err
		}
		for _, ip := range ips { // the address that was checked is the one that is used
			if own[ip] || !blockedIP(net.ParseIP(ip)) {
				return d.DialContext(ctx, network, net.JoinHostPort(ip, port))
			}
		}
		return nil, errBlockedTarget
	}}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+name+rpc.ACMEProbePath, nil)
	if err != nil {
		return "the name cannot be asked"
	}
	res, err := hc.Do(req)
	if err != nil {
		return "the name points to another server, which does not answer"
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
	if token == "" || strings.TrimSpace(string(b)) != token {
		return "the name points to another server"
	}
	return ""
}

// ---- a run --------------------------------------------------------------------------

type sslRun struct {
	s        *Server
	id       int64
	issued   int
	problems int
	news     []string // for the administrator
}

func (x *sslRun) log(ctx context.Context, level, account, format string, args ...any) {
	if _, err := x.s.Store.DB.ExecContext(context.WithoutCancel(ctx), `INSERT INTO autossl_lines(run_id,at,level,account,text) VALUES(?,?,?,?,?)`,
		x.id, x.s.Now().Unix(), level, account, fmt.Sprintf(format, args...)); err != nil {
		x.s.Log.Warn("autossl log", "err", err)
	}
}

func (s *Server) startSSLRun(ctx context.Context, account string) (*sslRun, error) {
	res, err := s.Store.DB.ExecContext(ctx, `INSERT INTO autossl_runs(account,started) VALUES(?,?)`, account, s.Now().Unix())
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	return &sslRun{s: s, id: id}, err
}

func (x *sslRun) finish(ctx context.Context) {
	s := x.s
	x.log(ctx, "info", "", "Finished: %d new certificates, %d problems.", x.issued, x.problems)
	if _, err := s.Store.DB.ExecContext(context.WithoutCancel(ctx), `UPDATE autossl_runs SET finished=?, issued=?, problems=? WHERE id=?`, s.Now().Unix(), x.issued, x.problems, x.id); err != nil {
		s.Log.Warn("autossl log", "err", err)
	}
	if len(x.news) > 0 {
		s.noticeServer(ctx, "autossl", "AutoSSL", strings.Join(x.news, "\n")+"\n\nThe whole log is under SSL/TLS, Manage AutoSSL, Logs.")
	}
}

// autoSSLTick starts the regular check when it is due.
func (s *Server) autoSSLTick(ctx context.Context) {
	last, _ := strconv.ParseInt(s.Store.Get(setSSLLast, "0"), 10, 64)
	if s.Now().Sub(time.Unix(last, 0)) < autoSSLEvery {
		return
	}
	if err := s.Store.Set(setSSLLast, strconv.FormatInt(s.Now().Unix(), 10)); err != nil {
		s.Log.Warn("autossl", "err", err)
	}
	go s.autoSSLRun(ctx)
}

// autoSSLRun checks the server's own certificate and every account.
func (s *Server) autoSSLRun(ctx context.Context) {
	if !s.ssl.all.TryLock() {
		return
	}
	defer s.ssl.all.Unlock()
	s.renewHostnameCert(ctx)
	if s.Store.Get("feature_autossl", "1") != "1" {
		return
	}
	users, err := store.Select[store.User](ctx, s.Store.R, userSelect+` WHERE u.system_user=1 AND u.status='active' ORDER BY u.username`)
	if err != nil {
		s.Log.Warn("autossl", "err", err)
		return
	}
	x, err := s.startSSLRun(ctx, "")
	if err != nil {
		s.Log.Warn("autossl", "err", err)
		return
	}
	defer x.finish(ctx)
	for i := range users {
		if ctx.Err() != nil {
			return
		}
		s.autoSSLAccountRun(ctx, x, &users[i], false)
	}
}

// autoSSLSoon checks an account in the background, after it got a domain.
func (s *Server) autoSSLSoon(ctx context.Context, uid int64) {
	if s.Cfg.Dev || !s.autoSSLOn(ctx, uid) {
		return
	}
	if _, err := s.Jobs().Enqueue(context.WithoutCancel(ctx), jobs.Spec{Kind: jobAutoSSL, Payload: AutoSSLRunReq{UserID: uid}}); err != nil {
		s.Log.Warn("autossl", "err", err)
	}
}

func (s *Server) runAutoSSLJob(ctx context.Context, j *jobs.Job) (any, error) {
	var in AutoSSLRunReq
	if err := json.Unmarshal(j.Payload, &in); err != nil {
		return nil, err
	}
	if in.UserID == 0 {
		s.autoSSLRun(ctx)
		return map[string]any{"ok": true}, nil
	}
	u, err := s.userByID(ctx, in.UserID)
	if err != nil {
		return nil, err
	}
	x, err := s.startSSLRun(ctx, u.Username)
	if err != nil {
		return nil, err
	}
	defer x.finish(ctx)
	s.autoSSLAccountRun(ctx, x, &u, j.OwnerID != 0) // asked for by a person: failed domains too
	return map[string]any{"run": x.id, "issued": x.issued, "problems": x.problems}, nil
}

func (s *Server) autoSSLAccountRun(ctx context.Context, x *sslRun, u *store.User, now bool) {
	m, _ := s.ssl.users.LoadOrStore(u.ID, &sync.Mutex{})
	m.(*sync.Mutex).Lock()
	defer m.(*sync.Mutex).Unlock()
	if u.Status != "active" {
		x.log(ctx, "info", u.Username, "The account is not active; nothing is checked.")
		return
	}
	if !s.autoSSLOn(ctx, u.ID) {
		x.log(ctx, "info", u.Username, "AutoSSL is switched off for this account.")
		return
	}
	doms, err := store.Select[store.Domain](ctx, s.Store.R, `SELECT *, '' AS parent_name FROM domains WHERE user_id=? AND kind<>'alias' ORDER BY name`, u.ID)
	if err != nil {
		x.log(ctx, "error", u.Username, "The domains cannot be read: %v", err)
		return
	}
	x.log(ctx, "info", u.Username, "Checking %d websites.", len(doms))
	for _, d := range doms {
		if ctx.Err() != nil {
			return
		}
		cctx, cancel := context.WithTimeout(ctx, rpc.MethodTimeout(rpc.MSSLIssue)+time.Minute)
		s.autoSSLSite(cctx, x, u, d, now)
		cancel()
	}
}

func (s *Server) autoSSLSite(ctx context.Context, x *sslRun, u *store.User, d store.Domain, force bool) {
	now := s.Now()
	names, err := s.sslNames(ctx, d)
	if err != nil {
		x.log(ctx, "error", u.Username, "%s: %v", d.Name, err)
		return
	}
	exp, perr := time.Parse(time.RFC3339, d.SSLExpires)
	left := exp.Sub(now)
	recent := !force && d.SSLAttemptAt > 0 && now.Sub(time.Unix(d.SSLAttemptAt, 0)) < sslRetryFailed
	why := "has no certificate"
	switch {
	case d.SSLStatus == "active" && d.SSLOwn:
		if perr == nil && left > sslOwnEnds {
			x.log(ctx, "ok", u.Username, "%s: has its own certificate until %s.", d.Name, exp.UTC().Format("2006-01-02"))
			return
		}
		if s.Store.Get(setSSLOwn, "0") != "1" {
			x.log(ctx, "warn", u.Username, "%s: its own certificate ends or ended on %s. AutoSSL may not replace it (Options).", d.Name, d.SSLExpires)
			return
		}
		why = "its own certificate ends"
	case d.SSLStatus == "active" && perr == nil && left >= sslRenewBefore:
		missing := s.sslMissing(ctx, u, d, names)
		if len(missing) == 0 || recent {
			x.log(ctx, "ok", u.Username, "%s: the certificate is good until %s.", d.Name, exp.UTC().Format("2006-01-02"))
			return
		}
		if bad := s.unreachable(ctx, missing); len(bad) == len(missing) {
			x.log(ctx, "ok", u.Username, "%s: the certificate is good until %s. Not in it, because they do not reach this server: %s.", d.Name, exp.UTC().Format("2006-01-02"), strings.Join(missing, ", "))
			return
		}
		why = "the certificate misses " + strings.Join(missing, ", ")
	case d.SSLStatus == "active" && perr == nil:
		why = "the certificate ends on " + d.SSLExpires
	case d.SSLStatus == "active":
		why = "the end of the certificate is not known"
	}
	if recent && (d.SSLStatus == "failed" || d.SSLError != "") {
		x.log(ctx, "warn", u.Username, "%s: the last try failed at %s; the next one is a day later.", d.Name, time.Unix(d.SSLAttemptAt, 0).UTC().Format("2006-01-02 15:04 UTC"))
		return
	}
	x.log(ctx, "info", u.Username, "%s: %s; a new one is needed.", d.Name, why)
	bad := s.unreachable(ctx, names)
	good := []string{}
	for _, n := range names {
		if w := bad[n]; w != "" {
			x.log(ctx, "warn", u.Username, "%s: %s. It is left out.", n, w)
		} else if n != d.Name {
			good = append(good, n)
		}
	}
	if w := bad[d.Name]; w != "" {
		x.problems++
		x.log(ctx, "warn", u.Username, "%s: put off, because the main name does not reach this server.", d.Name)
		s.tellSSL(ctx, x, u, d.Name, "warn", "No certificate for "+d.Name+" yet: "+w+". AutoSSL tries again by itself.")
		return
	}
	info, err := s.orderSSL(ctx, u, d, good)
	if err != nil {
		x.problems++
		s.auditSystem("ssl.renew", d.Name, err.Error(), false)
		x.log(ctx, "error", u.Username, "%s: %v", d.Name, err)
		s.tellSSL(ctx, x, u, d.Name, "fail", "The certificate for "+d.Name+" could not be issued: "+err.Error())
		return
	}
	x.issued++
	s.auditSystem("ssl.renew", d.Name, info.NotAfter, true)
	x.log(ctx, "ok", u.Username, "%s: a new certificate is installed. Names: %s. Good until %s.", d.Name, strings.Join(append([]string{d.Name}, good...), ", "), info.NotAfter)
	s.tellSSL(ctx, x, u, d.Name, "all", "A new certificate for "+d.Name+" is installed.")
}

// sslMissing: names of the site that the certificate in use does not cover.
func (s *Server) sslMissing(ctx context.Context, u *store.User, d store.Domain, names []string) []string {
	var info rpc.SSLInfo
	if err := s.Agent.Call(ctx, rpc.MSSLInfo, rpc.DomainRef{Owner: u.Username, Domain: d.Name}, &info); err != nil || !info.Present || len(info.SANs) == 0 {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(names), func(n string) bool {
		_, parent, _ := strings.Cut(n, ".")
		return slices.Contains(info.SANs, n) || slices.Contains(info.SANs, "*."+parent)
	})
}

// tellSSL sends one message per site and state, not one per check.
func (s *Server) tellSSL(ctx context.Context, x *sslRun, u *store.User, domain, level, text string) {
	ctx = context.WithoutCancel(ctx)
	if level != "all" {
		res, err := s.Store.DB.ExecContext(ctx, `INSERT OR IGNORE INTO user_notices(user_id,kind,ref,at) VALUES(?,'autossl',?,?)`, u.ID, domain+" "+level, s.Now().Unix())
		if err != nil {
			return
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return
		}
	} else if _, err := s.Store.DB.ExecContext(ctx, `DELETE FROM user_notices WHERE user_id=? AND kind='autossl' AND ref IN (?,?)`, u.ID, domain+" warn", domain+" fail"); err != nil {
		s.Log.Warn("autossl notice", "err", err)
	}
	wants := func(who string) bool {
		return slices.Index(sslTell, s.sslTellOf(who)) >= slices.Index(sslTell, level)
	}
	if wants("admin") {
		x.news = append(x.news, u.Username+": "+text)
	}
	if wants("user") {
		s.notify(ctx, u, "ssl", "AutoSSL: "+domain, text)
	}
}

// ---- pages --------------------------------------------------------------------------

func (s *Server) autoSSLGet(http.ResponseWriter, *http.Request) (any, error) {
	prov := "letsencrypt"
	if s.Store.Get("feature_autossl", "1") != "1" {
		prov = ""
	}
	last, _ := strconv.ParseInt(s.Store.Get(setSSLLast, "0"), 10, 64)
	next := time.Unix(last, 0).Add(autoSSLEvery).Unix()
	next = max(next, s.Now().Unix())
	running := !s.ssl.all.TryLock()
	if !running {
		s.ssl.all.Unlock()
	}
	return map[string]any{"provider": prov, "next": next, "running": running, "tell_user": s.sslTellOf("user"), "tell_admin": s.sslTellOf("admin"),
		"replace_own": s.Store.Get(setSSLOwn, "0") == "1"}, nil
}

func (s *Server) acmeMail() string {
	if a := s.Store.Get("acme_email", ""); a != "" {
		return a
	}
	if l := addressList(s.Store.Get("contact_email", "")); len(l) > 0 {
		return l[0]
	}
	return ""
}

func (s *Server) autoSSLAccount(_ http.ResponseWriter, r *http.Request) (any, error) {
	var out rpc.ACMEAccount
	err := s.agentCall(r, rpc.MACMEAccount, rpc.ACMEAccountReq{Email: s.acmeMail()}, &out)
	return out, err
}

func (s *Server) autoSSLPut(w http.ResponseWriter, r *http.Request) (any, error) {
	var in AutoSSLReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	for f, v := range map[string]*string{"tell_user": in.TellUser, "tell_admin": in.TellAdmin} {
		if v != nil && !slices.Contains(sslTell, *v) {
			return nil, badField("bad_params", f)
		}
	}
	set := map[string]string{}
	if in.Provider != nil {
		switch *in.Provider {
		case "":
			set["feature_autossl"] = "0"
		case "letsencrypt":
			if !in.Agree {
				return nil, badField("autossl_terms", "agree")
			}
			set["feature_autossl"] = "1"
			if in.Renew {
				if err := s.agentCall(r, rpc.MACMEAccount, rpc.ACMEAccountReq{Email: s.acmeMail(), Renew: true}, nil); err != nil {
					return nil, err
				}
			}
		default:
			return nil, badField("bad_params", "provider")
		}
	}
	if in.TellUser != nil {
		set["autossl_tell_user"] = *in.TellUser
	}
	if in.TellAdmin != nil {
		set["autossl_tell_admin"] = *in.TellAdmin
	}
	if in.ReplaceOwn != nil {
		set[setSSLOwn] = strconv.Itoa(boolInt(*in.ReplaceOwn))
	}
	for k, v := range set {
		if err := s.Store.Set(k, v); err != nil {
			return nil, err
		}
	}
	s.audit(r, "autossl.settings", "", fmt.Sprint(set), true)
	return s.autoSSLGet(w, r)
}

func (s *Server) autoSSLUsers(_ http.ResponseWriter, r *http.Request) (any, error) {
	type row struct {
		ID       int64  `db:"id" json:"id"`
		Username string `db:"username" json:"username"`
		Mode     string `db:"mode" json:"mode"`
		Sites    int64  `db:"sites" json:"sites"`
		Good     int64  `db:"good" json:"good"`
	}
	l, err := store.Select[row](r.Context(), s.Store.R, `SELECT u.id, u.username, CASE a.enabled WHEN 1 THEN 'on' WHEN 0 THEN 'off' ELSE 'default' END AS mode,
		(SELECT COUNT(*) FROM domains d WHERE d.user_id=u.id AND d.kind<>'alias') AS sites,
		(SELECT COUNT(*) FROM domains d WHERE d.user_id=u.id AND d.kind<>'alias' AND d.ssl_status='active') AS good
		FROM users u LEFT JOIN autossl_users a ON a.user_id=u.id WHERE u.system_user=1 ORDER BY u.username`)
	return map[string]any{"users": l}, err
}

func (s *Server) autoSSLUsersPut(w http.ResponseWriter, r *http.Request) (any, error) {
	var in AutoSSLUsersReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if !slices.Contains([]string{"on", "off", "default"}, in.Mode) {
		return nil, badField("bad_params", "mode")
	}
	if len(in.IDs) == 0 {
		return nil, bad("nothing_to_change")
	}
	names := []string{}
	for _, id := range in.IDs {
		u, err := s.userByID(r.Context(), id)
		if err != nil || !u.SystemUser {
			return nil, notFound()
		}
		q, args := `DELETE FROM autossl_users WHERE user_id=?`, []any{id}
		if in.Mode != "default" {
			q, args = `INSERT INTO autossl_users(user_id,enabled) VALUES(?,?) ON CONFLICT(user_id) DO UPDATE SET enabled=excluded.enabled`, []any{id, boolInt(in.Mode == "on")}
		}
		if _, err := s.Store.DB.ExecContext(r.Context(), q, args...); err != nil {
			return nil, err
		}
		names = append(names, u.Username)
	}
	s.audit(r, "autossl.users", strings.Join(names, " "), in.Mode, true)
	return s.autoSSLUsers(w, r)
}

func (s *Server) autoSSLStart(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in AutoSSLRunReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if s.Store.Get("feature_autossl", "1") != "1" {
		return nil, conflict("autossl_off")
	}
	who := "*"
	if in.UserID == 0 {
		if !s.ssl.all.TryLock() {
			return nil, conflict("autossl_running")
		}
		s.ssl.all.Unlock()
	} else {
		u, err := s.userByID(r.Context(), in.UserID)
		if err != nil || !u.SystemUser {
			return nil, notFound()
		}
		who = u.Username
	}
	id, err := s.Jobs().Enqueue(r.Context(), jobs.Spec{Kind: jobAutoSSL, ActorID: userOf(r).ID, Payload: in})
	if err != nil {
		return nil, err
	}
	s.audit(r, "autossl.run", who, "", true)
	return map[string]any{"job": id}, nil
}

type autoSSLRunRow struct {
	ID       int64  `db:"id" json:"id"`
	Account  string `db:"account" json:"account"`
	Started  int64  `db:"started" json:"started"`
	Finished int64  `db:"finished" json:"finished"`
	Issued   int64  `db:"issued" json:"issued"`
	Problems int64  `db:"problems" json:"problems"`
}

func (s *Server) autoSSLLogs(_ http.ResponseWriter, r *http.Request) (any, error) {
	l, err := store.Select[autoSSLRunRow](r.Context(), s.Store.R, `SELECT * FROM autossl_runs ORDER BY id DESC LIMIT 500`)
	return map[string]any{"runs": l}, err
}

func (s *Server) autoSSLLog(_ http.ResponseWriter, r *http.Request) (any, error) {
	run, err := store.One[autoSSLRunRow](r.Context(), s.Store.R, `SELECT * FROM autossl_runs WHERE id=?`, idParam(r, "id"))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, notFound()
	}
	if err != nil {
		return nil, err
	}
	type line struct {
		At      int64  `db:"at" json:"at"`
		Level   string `db:"level" json:"level"`
		Account string `db:"account" json:"account"`
		Text    string `db:"text" json:"text"`
	}
	l, err := store.Select[line](r.Context(), s.Store.R, `SELECT at, level, account, text FROM autossl_lines WHERE run_id=? ORDER BY id LIMIT 20000`, run.ID)
	return map[string]any{"run": run, "lines": l}, err
}
