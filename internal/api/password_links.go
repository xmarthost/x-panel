// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"database/sql"
	"fmt"
	"mime"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/auth"
	"github.com/xmarthost/x-panel/internal/store"
	"github.com/xmarthost/x-panel/internal/validate"
)

// Links that let somebody choose a password without knowing the old one:
// "Reset Password" on the login page (sent to the account's contact address)
// and the invitation for a new mailbox (sent to an address its owner names).
// Only the hash of a token is stored, and a link works once.

const (
	resetLinkTTL  = time.Hour
	inviteLinkTTL = 72 * time.Hour
	inviteTTLDays = 3
)

type ResetReq struct {
	Username string `json:"username"`
}

type PasswordLinkReq struct {
	Token string `json:"token"`
}

type PasswordLinkSetReq struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

type passwordLink struct {
	UserID    int64
	MailboxID sql.NullInt64
	SubID     sql.NullInt64 // a user of the User Manager
	Name      string        // user name or mail address
}

// panelMail sends one plain-text message from the panel's own address.
func (s *Server) panelMail(to, subject, body string) error {
	host := s.Cfg.Hostname
	if host == "" {
		host = "localhost"
	}
	from := s.Store.Get("obsx_mail_from", "xpanel@"+host)
	name := s.Store.Get("contact_name", "")
	if name == "" {
		name = "xPanel on " + host
	}
	reply := ""
	if a := s.Store.Get("contact_reply", ""); a != "" {
		reply = "\r\nReply-To: " + a
	}
	msg := "From: \"" + mime.QEncoding.Encode("utf-8", name) + "\" <" + from + ">" + reply + "\r\nTo: " + to + "\r\nSubject: " + mime.QEncoding.Encode("utf-8", subject) +
		"\r\nDate: " + s.Now().Format(time.RFC1123Z) + "\r\nMessage-ID: <" + auth.RandomToken(12) + "@" + host + ">\r\nAuto-Submitted: auto-generated\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: base64\r\n\r\n" + wrap76(body)
	return obsxSendMail(obsxSMTPAddr, nil, from, []string{to}, []byte(msg))
}

// userPanelURL uses the configured host name, never the request's Host
// header: whoever asks for a link must not choose where it points.
func (s *Server) userPanelURL(path string) string {
	scheme := "https"
	if s.Cfg.PlainHTTP {
		scheme = "http"
	}
	return scheme + "://" + net.JoinHostPort(s.Cfg.Hostname, strconv.Itoa(s.Cfg.UserPort)) + path
}

func (s *Server) newPasswordLink(ctx context.Context, userID int64, mailbox, sub any, ttl time.Duration) (string, error) {
	tok := auth.RandomToken(24)
	return s.userPanelURL("/login/set/" + tok), s.Store.Tx(ctx, func(tx *sql.Tx) error {
		// a new link replaces the ones sent before
		if _, err := tx.ExecContext(ctx, `DELETE FROM password_links WHERE user_id=? AND mailbox_id IS ? AND sub_id IS ?`, userID, mailbox, sub); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO password_links(hash,user_id,mailbox_id,sub_id,expires_at) VALUES(?,?,?,?,?)`, auth.SHA256Hex(tok), userID, mailbox, sub, s.Now().Add(ttl).Unix())
		return err
	})
}

// requestReset always gives the same answer, so it does not tell which user
// names exist or which have an address on file.
func (s *Server) requestReset(w http.ResponseWriter, r *http.Request) (any, error) {
	var in ResetReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	ip := s.clientIP(r)
	if !s.loginIP.Allow(ip) {
		w.Header().Set("Retry-After", "10")
		return nil, &apiError{Status: 429, Code: "rate_limited"}
	}
	name := strings.ToLower(strings.TrimSpace(in.Username))
	if name == "" || len(name) > 254 {
		return nil, badField("invalid_username", "username")
	}
	switch realmOf(r) {
	case RealmUser:
		if !s.tweakOn("reset_password") {
			return nil, forbidden()
		}
	case RealmWebmail:
		if !s.tweakOn("reset_password_sub") {
			return nil, forbidden()
		}
		if strings.Contains(name, "@") {
			go s.sendBoxReset(name, ip)
			return nil, nil
		}
	default:
		return nil, notFound()
	}
	go s.sendReset(name, ip) // in the background: the time taken tells nothing either
	return nil, nil
}

func (s *Server) sendReset(name, ip string) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	u, err := s.userByName(ctx, name)
	if err != nil || u.Status != "active" || u.Username == rootUser || (u.Role != "user" && u.Role != "reseller") || validate.Email(u.Email) != nil {
		return
	}
	// one message in five minutes per account
	if n := s.count(`SELECT COUNT(*) FROM password_links WHERE user_id=? AND mailbox_id IS NULL AND sub_id IS NULL AND expires_at>?`, u.ID, s.Now().Add(resetLinkTTL-5*time.Minute).Unix()); n > 0 {
		return
	}
	link, err := s.newPasswordLink(ctx, u.ID, nil, nil, resetLinkTTL)
	if err == nil {
		err = s.panelMail(u.Email, "Reset the password of "+u.Username, fmt.Sprintf(`Somebody asked for a new password for the hosting account "%s" on %s.

Open this link to choose one. It works once, for one hour:

%s

The request came from the address %s. If it was not you, ignore this message: the password stays as it is.
`, u.Username, s.Cfg.Hostname, link, ip))
	}
	if err != nil {
		s.Log.Warn("password reset mail", "user", u.Username, "err", err)
	}
}

func (s *Server) findPasswordLink(ctx context.Context, token string) (passwordLink, error) {
	var l passwordLink
	err := s.Store.DB.QueryRowContext(ctx, `SELECT l.user_id, l.mailbox_id, l.sub_id, COALESCE(m.email, su.login, u.username) FROM password_links l
		JOIN users u ON u.id=l.user_id LEFT JOIN mailboxes m ON m.id=l.mailbox_id LEFT JOIN sub_users su ON su.id=l.sub_id
		WHERE l.hash=? AND l.expires_at>? AND u.status='active'`, auth.SHA256Hex(token), s.Now().Unix()).Scan(&l.UserID, &l.MailboxID, &l.SubID, &l.Name)
	if err == sql.ErrNoRows {
		return l, &apiError{Status: 400, Code: "password_link_invalid"}
	}
	return l, err
}

func (s *Server) checkPasswordLink(w http.ResponseWriter, r *http.Request) (any, error) {
	var in PasswordLinkReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if !s.loginIP.Allow(s.clientIP(r)) {
		return nil, &apiError{Status: 429, Code: "rate_limited"}
	}
	l, err := s.findPasswordLink(r.Context(), in.Token)
	if err != nil {
		return nil, err
	}
	return map[string]any{"name": l.Name, "mailbox": l.MailboxID.Valid || l.SubID.Valid}, nil
}

func (s *Server) setByPasswordLink(w http.ResponseWriter, r *http.Request) (any, error) {
	var in PasswordLinkSetReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if !s.loginIP.Allow(s.clientIP(r)) {
		return nil, &apiError{Status: 429, Code: "rate_limited"}
	}
	ctx := r.Context()
	l, err := s.findPasswordLink(ctx, in.Token)
	if err != nil {
		return nil, err
	}
	if err := s.passwordErr("passwd", in.Password, "password"); err != nil {
		return nil, err
	}
	u, err := s.userByID(ctx, l.UserID)
	if err != nil {
		return nil, err
	}
	var hash string
	if !l.MailboxID.Valid && !l.SubID.Valid {
		if hash, err = s.hashPassword(ctx, in.Password); err != nil {
			return nil, err
		}
	}
	// used up first: two requests with the same link cannot both go on
	res, err := s.Store.DB.ExecContext(ctx, `DELETE FROM password_links WHERE hash=?`, auth.SHA256Hex(in.Token))
	if err != nil {
		return nil, err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return nil, &apiError{Status: 400, Code: "password_link_invalid"}
	}
	if l.SubID.Valid {
		if err := s.subPassword(ctx, &u, l.Name, in.Password); err != nil {
			return nil, err
		}
		s.audit(r, "sub_user.password", l.Name, "by link", true)
		return map[string]any{"name": l.Name, "mailbox": true}, nil
	}
	if l.MailboxID.Valid {
		if err := s.Agent.Call(ctx, rpc.MMailboxPassword, rpc.Mailbox{User: u.Username, Email: l.Name, Password: in.Password}, nil); err != nil {
			return nil, err
		}
		s.endBoxSessions(l.Name, "")
		s.audit(r, "email.password", l.Name, "by link", true)
		return map[string]any{"name": l.Name, "mailbox": true}, nil
	}
	if u.SystemUser {
		if err := s.Agent.Call(ctx, rpc.MAccountPassword, rpc.AccountPassword{User: u.Username, Password: in.Password}, nil); err != nil {
			return nil, err
		}
	}
	if err := s.Store.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE users SET password_hash=?, must_change_password=0, version=version+1 WHERE id=?`, hash, u.ID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id=?`, u.ID) // whoever was signed in is not any more
		return err
	}); err != nil {
		return nil, err
	}
	s.digestFollow(ctx, u.Username, hash, in.Password)
	s.audit(r, "account.password", u.Username, "by link", true)
	s.noticePassword(r, &u)
	return map[string]any{"name": u.Username, "mailbox": false}, nil
}

// ---- mailbox settings -----------------------------------------------------------------

// MailboxSettingsReq is the "Update Email Settings" form; absent fields stay as they are.
type MailboxSettingsReq struct {
	Password    string  `json:"password,omitempty"`
	QuotaMB     Limit   `json:"quota_mb"`
	StopIn      *bool   `json:"stop_in,omitempty"`
	StopLogin   *bool   `json:"stop_login,omitempty"`
	OutMode     *string `json:"out_mode,omitempty"` // allow | suspend | hold
	PlusFolders *bool   `json:"plus_folders,omitempty"`
}

func (s *Server) mailboxSettings(w http.ResponseWriter, r *http.Request) (any, error) {
	var in MailboxSettingsReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	m, err := s.ownMailbox(r)
	if err != nil {
		return nil, err
	}
	ctx, u := r.Context(), userOf(r)
	// check everything first: a refused form changes nothing
	if in.Password != "" {
		if err := s.passwordErr("virtual", in.Password, "password"); err != nil {
			return nil, err
		}
	}
	quota := m.QuotaMB
	if in.QuotaMB.Set {
		if quota, err = s.mailQuota(s.packageOf(ctx, u), in.QuotaMB.Value); err != nil {
			return nil, err
		}
	}
	n := m
	if in.StopIn != nil {
		n.StopIn = *in.StopIn
	}
	if in.StopLogin != nil {
		n.StopLogin = *in.StopLogin
	}
	if in.OutMode != nil {
		n.OutMode = *in.OutMode
	}
	if n.OutMode != "allow" && n.OutMode != "suspend" && n.OutMode != "hold" {
		return nil, badField("invalid_value", "out_mode")
	}
	if in.PlusFolders != nil {
		n.PlusFolders = *in.PlusFolders
	}
	out := map[string]any{"released": 0}
	if in.Password != "" {
		if err := s.agentCall(r, rpc.MMailboxPassword, rpc.Mailbox{User: u.Username, Email: m.Email, Password: in.Password}, nil); err != nil {
			return nil, err
		}
		s.audit(r, "email.password", m.Email, "", true)
		if err := s.subFollows(r, m.Email, in.Password); err != nil {
			return nil, err
		}
	}
	if quota != m.QuotaMB {
		if err := s.agentCall(r, rpc.MMailboxQuota, rpc.Mailbox{User: u.Username, Email: m.Email, QuotaMB: agentLimit(quota)}, nil); err != nil {
			return nil, err
		}
		if _, err := s.Store.DB.ExecContext(ctx, `UPDATE mailboxes SET quota_mb=? WHERE id=?`, quota, m.ID); err != nil {
			return nil, err
		}
	}
	if n.StopIn != m.StopIn || n.StopLogin != m.StopLogin || n.OutMode != m.OutMode {
		var res rpc.MailRestrictResult
		if err := s.agentCall(r, rpc.MMailboxRestrict, rpc.MailRestrict{User: u.Username, Email: m.Email, StopIncoming: n.StopIn, StopLogin: n.StopLogin, Outgoing: n.OutMode}, &res); err != nil {
			return nil, err
		}
		if _, err := s.Store.DB.ExecContext(ctx, `UPDATE mailboxes SET stop_in=?, stop_login=?, out_mode=? WHERE id=?`, boolInt(n.StopIn), boolInt(n.StopLogin), n.OutMode, m.ID); err != nil {
			return nil, err
		}
		out["released"] = res.Released
	}
	if n.PlusFolders != m.PlusFolders {
		st, err := s.setPlusFolders(r, m, n.PlusFolders)
		if err != nil {
			return nil, err
		}
		out["filters"] = st
	}
	if n.StopLogin || in.Password != "" {
		s.endBoxSessions(m.Email, "")
	}
	s.audit(r, "email.settings", m.Email, fmt.Sprintf("quota=%d in=%t out=%s login=%t plus=%t", quota, !n.StopIn, n.OutMode, !n.StopLogin, n.PlusFolders), true)
	return out, nil
}

// setPlusFolders rewrites the mailbox's script with everything else it holds.
func (s *Server) setPlusFolders(r *http.Request, m store.Mailbox, on bool) (rpc.MailxStatus, error) {
	mailxMu.Lock()
	defer mailxMu.Unlock()
	ctx := r.Context()
	var st rpc.MailxStatus
	filters, err := s.boxFilters(ctx, m)
	if err != nil {
		return st, err
	}
	m.PlusFolders = on
	if st, err = s.reapplySieve(r, m, filters); err != nil {
		return st, err
	}
	_, err = s.Store.DB.ExecContext(ctx, `UPDATE mailboxes SET plus_folders=? WHERE id=?`, boolInt(on), m.ID)
	return st, err
}

// welcomeMailbox writes how to set up a mail program into the new mailbox.
func (s *Server) welcomeMailbox(email string) error {
	return s.panelMail(email, "Your new mailbox "+email, "Your mailbox "+email+" is ready.\n\n"+s.mailSettingsText(email)+"\nWebmail: "+s.webmailURLFor("/")+"\n")
}

func (s *Server) inviteMailbox(ctx context.Context, userID, id int64, email, to string) error {
	link, err := s.newPasswordLink(ctx, userID, id, nil, inviteLinkTTL)
	if err != nil {
		return err
	}
	return s.panelMail(to, "Choose the password of "+email, fmt.Sprintf(`The mailbox %s was made for you on %s.

Open this link to choose its password. It works once, for %d days:

%s
`, email, s.Cfg.Hostname, inviteTTLDays, link))
}
