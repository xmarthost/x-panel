package api

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/store"
	"github.com/xmarthost/x-panel/internal/validate"
)

// ---- phpMyAdmin SSO users ------------------------------------------------------

// pmaUserTTL is how long a phpMyAdmin single-sign-on MariaDB user lives.
const pmaUserTTL = 4 * time.Hour

func pmaUserName(username string) string {
	n := username + "_pma"
	if len(n) > 32 {
		n = n[:32]
	}
	return n
}

// panelDBUser reports whether name is one of the logins the panel itself uses
// for the account: phpMyAdmin single sign-on and the loading of dumps.
func panelDBUser(username, name string) bool {
	return name == pmaUserName(username) || name == username+"_"+rpc.DBLoaderSuffix
}

// prunePMAUsers drops phpMyAdmin SSO MariaDB users older than ttl, so their
// grants do not linger (and do not apply to a later database with the same
// name).
func (s *Server) prunePMAUsers(ctx context.Context, ttl time.Duration) {
	type row struct {
		DBUser  string `db:"db_user"`
		OwnerID int64  `db:"owner_id"`
	}
	rows, err := store.Select[row](ctx, s.Store.DB, `SELECT db_user, owner_id FROM pma_users WHERE created_at<?`, s.Now().Add(-ttl).Unix())
	if err != nil {
		s.Log.Warn("pma cleanup", "err", err)
		return
	}
	for _, r := range rows {
		owner, _, _ := strings.Cut(r.DBUser, "_")
		method, params := rpc.MDBUserDrop, any(rpc.DBUserRef{Owner: owner, User: r.DBUser})
		if r.DBUser == rpc.DBSAdminUser {
			method, params = rpc.MDBSAdminUser, rpc.DBSPassword{}
		}
		if err := s.Agent.Call(ctx, method, params, nil); err != nil {
			s.Log.Warn("pma cleanup: drop user", "user", r.DBUser, "err", err)
			continue
		}
		if _, err := s.Store.DB.ExecContext(ctx, `DELETE FROM pma_users WHERE db_user=?`, r.DBUser); err != nil {
			s.Log.Warn("pma cleanup", "err", err)
		}
	}
}

// ---- AutoSSL (CODE-6 / SYS-4) --------------------------------------------------

// sslRenewBefore: certificates expiring sooner than this are renewed.
const sslRenewBefore = 30 * 24 * time.Hour

// sslOwnEnds: when AutoSSL may replace an account's own certificate (Options).
const sslOwnEnds = 3 * 24 * time.Hour

// sslRetryFailed: a failed domain is retried at most this often.
const sslRetryFailed = 24 * time.Hour

// issueSSL obtains a certificate for one site (domain + www + aliases),
// records the outcome and re-applies the account's vhosts so nginx serves it.
//
// Names that do not reach this server are left out, because the authority
// refuses the whole certificate for one of them. Nothing is asked for when
// the main name is among them.
func (s *Server) issueSSL(ctx context.Context, u *store.User, d store.Domain) (rpc.SSLInfo, error) {
	names, err := s.sslNames(ctx, d)
	if err != nil {
		return rpc.SSLInfo{}, err
	}
	bad := s.unreachable(ctx, names)
	if why := bad[d.Name]; why != "" {
		return rpc.SSLInfo{}, &apiError{Status: 409, Code: "ssl_not_here", Message: why, Field: "domain_id"}
	}
	return s.orderSSL(ctx, u, d, slices.DeleteFunc(names[1:], func(n string) bool { return bad[n] != "" }))
}

// sslNames are the names the certificate of a site should have, the domain first.
func (s *Server) sslNames(ctx context.Context, d store.Domain) ([]string, error) {
	aliases, err := store.Select[store.Domain](ctx, s.Store.DB, `SELECT *, '' AS parent_name FROM domains WHERE parent_id=? AND kind='alias'`, d.ID)
	if err != nil {
		return nil, err
	}
	names := siteNames(d, aliases)
	if s.featureOn("mail") { // mail programs connect to mail.<domain>
		for _, x := range append([]store.Domain{d}, aliases...) {
			if x.Kind != "sub" {
				names = append(names, "mail."+x.Name)
			}
		}
	}
	if d.SSLNames != "" { // names chosen in the wizard; one that left the site is dropped
		want := strings.Split(d.SSLNames, ",")
		names = slices.DeleteFunc(names, func(n string) bool { return n != d.Name && !slices.Contains(want, n) })
	}
	return names, nil
}

func (s *Server) orderSSL(ctx context.Context, u *store.User, d store.Domain, sans []string) (rpc.SSLInfo, error) {
	email := s.Store.Get("acme_email", u.Email)
	now := s.Now().Unix()
	var info rpc.SSLInfo
	if err := s.Agent.Call(ctx, rpc.MSSLIssue, rpc.SSLIssue{User: u.Username, Domain: d.Name, SANs: sans, Email: email, KeyType: s.sslKeyTypeOf(ctx, u.ID)}, &info); err != nil {
		status := "failed"
		if d.SSLStatus == "active" {
			status = "active" // keep serving the old certificate until it expires
		}
		msg := err.Error()
		if len(msg) > 500 {
			msg = msg[:500]
		}
		if _, derr := s.Store.DB.ExecContext(context.WithoutCancel(ctx), `UPDATE domains SET ssl_status=?, ssl_attempt_at=?, ssl_error=? WHERE id=?`, status, now, msg, d.ID); derr != nil {
			s.Log.Warn("autossl bookkeeping", "err", derr)
		}
		return info, err
	}
	if _, err := s.Store.DB.ExecContext(ctx, `UPDATE domains SET ssl_status='active', ssl_expires=?, ssl_attempt_at=?, ssl_error='', ssl_own=0 WHERE id=?`, info.NotAfter, now, d.ID); err != nil {
		return info, err
	}
	return info, s.applyWeb(ctx, u)
}

// renewHostnameCert renews the panel hostname certificate (R2-WB-5): it
// was issued once by the installer and never renewed. A Let's Encrypt
// certificate is renewed sslRenewBefore its expiry; a self-signed fallback
// is replaced by a real one, tried at most once a day. The agent copies it
// to the panel, Postfix, Dovecot and Pure-FTPd and reloads them.
func (s *Server) renewHostnameCert(ctx context.Context) {
	if _, err := s.hostnameCert(ctx, false); err != nil {
		s.Log.Warn("hostname certificate", "host", s.Cfg.Hostname, "err", err)
	}
}

// hostnameCertLoop: the first look comes soon after the start, which also
// follows a change of the hostname; later ones find a name whose DNS record
// came after it.
func (s *Server) hostnameCertLoop(ctx context.Context) {
	for wait := 5 * time.Second; ; wait = 10 * time.Minute {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		s.renewHostnameCert(ctx)
	}
}

// hostnameCert returns the certificate in use after getting a new one where
// it is due; force does not wait after a failure.
func (s *Server) hostnameCert(ctx context.Context, force bool) (rpc.SSLInfo, error) {
	s.ssl.host.Lock()
	defer s.ssl.host.Unlock()
	host := s.Cfg.Hostname
	if host == "" || s.Cfg.Dev || validate.Domain(host) != nil {
		return rpc.SSLInfo{}, bad("hostname_not_configured")
	}
	var info rpc.SSLInfo
	if err := s.Agent.Call(ctx, rpc.MSSLInfo, rpc.DomainRef{Domain: host}, &info); err != nil {
		return info, err
	}
	now := s.Now()
	due := !info.Present || info.SelfSigned
	if info.Present && !info.SelfSigned {
		exp, err := time.Parse(time.RFC3339, info.NotAfter)
		due = err != nil || exp.Sub(now) < sslRenewBefore
	}
	if !due {
		return info, nil
	}
	last, _ := strconv.ParseInt(s.Store.Get("hostname_ssl_attempt_at", "0"), 10, 64)
	if !force && s.Store.Get("hostname_ssl_attempt_for", host) == host && now.Sub(time.Unix(last, 0)) < sslRetryFailed {
		return info, nil
	}
	// a name that does not lead here yet costs no attempt at the authority
	if why := s.unreachable(ctx, []string{host})[host]; why != "" {
		s.Log.Info("no certificate for the hostname yet", "host", host, "why", why)
		return info, badMsg("hostname_not_reached", host+": "+why)
	}
	if err := errors.Join(s.Store.Set("hostname_ssl_attempt_at", strconv.FormatInt(now.Unix(), 10)), s.Store.Set("hostname_ssl_attempt_for", host)); err != nil {
		s.Log.Warn("hostname cert bookkeeping", "err", err)
	}
	cctx, cancel := context.WithTimeout(ctx, rpc.MethodTimeout(rpc.MSSLIssue)+time.Minute)
	defer cancel()
	var out rpc.SSLInfo
	err := s.Agent.Call(cctx, rpc.MSSLIssue, rpc.SSLIssue{Domain: host, Email: s.acmeMail()}, &out)
	if err != nil {
		s.auditSystem("ssl.renew_hostname", host, agentCode(err), false)
		return info, err
	}
	s.auditSystem("ssl.renew_hostname", host, out.NotAfter, true)
	return out, nil
}

// auditSystem writes an audit row for background jobs.
func (s *Server) auditSystem(action, target, detail string, ok bool) {
	if _, err := s.Store.DB.Exec(`INSERT INTO audit_log(at,actor_id,actor,ip,realm,action,target,detail,ok) VALUES(?,?,?,?,?,?,?,?,?)`,
		s.Now().Unix(), 0, "system", "", "", action, target, detail, ok); err != nil {
		s.Log.Error("audit write", "err", err)
	}
	s.noticeAudit(context.Background(), "system", "", action, target, detail)
}
