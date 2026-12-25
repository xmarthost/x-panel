// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"database/sql"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/auth"
	"github.com/xmarthost/x-panel/internal/compat"
	"github.com/xmarthost/x-panel/internal/fcgi"
	"github.com/xmarthost/x-panel/internal/store"
	"github.com/xmarthost/x-panel/internal/validate"
)

// The webmail service (port 2096). Somebody signs in with a mail address and
// gets the webmail page: open the inbox (Roundcube, without typing the
// password again), set up a phone, and the mail tools for this one address.
// "Check Email" in the user panel comes here with a one-time token.
//
// Such a session carries the account that owns the mailbox, so the handlers
// of the user panel work as they are, and Session.Mailbox, which limits every
// one of them to that address (ownBoxes, ownBox, ownMailbox, webBox).

const RealmWebmail = "webmail"

// webBox is the only address this request may touch; "" = the whole account.
func webBox(ctx context.Context) string {
	if ss, _ := ctx.Value(kSession).(*store.Session); ss != nil {
		return ss.Mailbox
	}
	return ""
}

type WebmailOpenReq struct {
	Email string `json:"email"`
}

// WebmailInboxReq: the program to open, "" = the default of the server.
type WebmailInboxReq struct {
	App string `json:"app,omitempty"`
}

// WebmailApp is a program that can open the mailbox; the first one is the default.
type WebmailApp struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Icon string `json:"icon"`
	url  string
}

type WebmailHome struct {
	store.Mailbox
	Apps []WebmailApp `json:"apps"`
}

type WebmailSettingsReq struct {
	OpenInbox *bool   `json:"open_inbox,omitempty"`
	Contact   *string `json:"contact,omitempty"`
}

type DeviceMailReq struct {
	To       string `json:"to"`
	Device   string `json:"device,omitempty"` // apple | android | other
	Email    *bool  `json:"email,omitempty"`
	Calendar bool   `json:"calendar,omitempty"`
	Contacts bool   `json:"contacts,omitempty"`
}

func (s *Server) webmailRoutes(r chi.Router) {
	s.op(r, "GET", "/webmail", "webmail", "Webmail page: the signed-in address, its storage and settings", nil, s.h(s.webmailHome))
	s.op(r, "PUT", "/webmail/settings", "webmail", "Open the inbox after signing in; contact address for a new password", WebmailSettingsReq{}, s.h(s.webmailSettings))
	s.op(r, "POST", "/webmail/inbox", "webmail", "Address that opens the inbox in a webmail program", WebmailInboxReq{}, s.h(s.webmailInbox))
	s.op(r, "POST", "/webmail/password", "webmail", "Change the password of the signed-in mailbox", PasswordChangeReq{}, s.h(s.webmailPassword))
	s.op(r, "GET", "/user/email/accounts", "email", "List email accounts", nil, s.h(s.webmailAccounts))
	s.op(r, "GET", "/user/email/forwarders", "email", "List forwarders and catch-alls", nil, s.h(s.listForwarders))
	s.op(r, "POST", "/user/email/forwarders", "email", "Add a forwarder (source * = default address/catch-all)", ForwarderReq{}, s.h(s.createForwarder))
	s.op(r, "DELETE", "/user/email/forwarders/{id}", "email", "Delete a forwarder", nil, s.h(s.deleteForwarder))
	s.mountMailTools(r)
	s.mountDevice(r)
	s.mountBoxTrapper(r)
}

func (s *Server) mountDevice(r chi.Router) {
	s.op(r, "GET", "/user/email/device/{id}", "email", "Settings for a mail program (id = mailbox id, 0 = the account's own mailbox)", nil, s.h(s.deviceInfo))
	s.op(r, "POST", "/user/email/device/{id}", "email", "Send these settings to an address", DeviceMailReq{}, s.h(s.deviceMail))
	s.op(r, "GET", "/user/email/device/{id}/profile", "email", "Configuration profile for iPhone, iPad and Mac", nil, s.deviceProfile)
}

// ---- signing in ------------------------------------------------------------------------

// webOwner finds the account behind a mail address or the account's own mailbox.
func (s *Server) webOwner(ctx context.Context, name string) (store.User, error) {
	if !strings.Contains(name, "@") {
		return s.userByName(ctx, name)
	}
	var id int64
	if err := s.Store.DB.QueryRowContext(ctx, `SELECT user_id FROM mailboxes WHERE email=?`, name).Scan(&id); err != nil {
		return store.User{}, err
	}
	return s.userByID(ctx, id)
}

// webmailLogin checks an address and its password. The address limits and
// the lockout are those of login().
func (s *Server) webmailLogin(w http.ResponseWriter, r *http.Request, in LoginReq, ip string) (any, error) {
	refuse := func(why string) (any, error) {
		s.recordFailure(r, ip, in.Username)
		s.authFailure(r, in.Username, ip, why)
		s.audit(r, "auth.login", in.Username, why, false)
		return nil, &apiError{Status: 401, Code: "invalid_credentials"}
	}
	u, err := s.webOwner(r.Context(), in.Username)
	if err != nil || !u.SystemUser {
		_, _ = s.checkPassword(r.Context(), dummyHash, in.Password) // equalise timing
		return refuse("bad credentials")
	}
	ok := false
	if strings.Contains(in.Username, "@") {
		var res rpc.MailboxVerifyResult
		err = s.agentCall(r, rpc.MMailboxVerify, rpc.Mailbox{User: u.Username, Email: in.Username, Password: in.Password}, &res)
		ok = res.OK
	} else {
		ok, err = s.checkPassword(r.Context(), u.PasswordHash, in.Password)
	}
	if err != nil {
		var re *rpc.Error
		if errors.As(err, &re) && (re.Code == "not_found" || re.Code == "mailbox_login_off") {
			return refuse(re.Code)
		}
		return nil, err
	}
	if !ok {
		return refuse("bad credentials")
	}
	if u.Status != "active" {
		return nil, &apiError{Status: 403, Code: "account_suspended"}
	}
	s.loginOK(ip, in.Username)
	return s.startBoxSession(w, r, &u, 0, in.Username)
}

// openWebmail gives the panel's "Check Email" a one-time address of the
// webmail page.
func (s *Server) openWebmail(w http.ResponseWriter, r *http.Request) (any, error) {
	var in WebmailOpenReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	u := userOf(r)
	name := strings.ToLower(strings.TrimSpace(in.Email))
	if name == "" {
		name = u.Username
	}
	if name != u.Username && s.count(`SELECT COUNT(*) FROM mailboxes WHERE email=? AND user_id=?`, name, u.ID) == 0 {
		return nil, notFound()
	}
	tok := auth.RandomToken(24)
	if _, err := s.Store.DB.ExecContext(r.Context(), `INSERT INTO once_tokens(hash,user_id,realm,impersonator_id,expires_at,mailbox) VALUES(?,?,?,?,?,?)`,
		auth.SHA256Hex(tok), u.ID, RealmWebmail, u.ID, time.Now().Add(time.Minute).Unix(), name); err != nil {
		return nil, err
	}
	s.audit(r, "email.webmail", name, "", true)
	return map[string]any{"port": s.Cfg.WebmailPort, "path": "/login/once/" + tok}, nil
}

func (s *Server) webmailMe(r *http.Request) map[string]any {
	u, ss := userOf(r), sessionOf(r)
	return map[string]any{"csrf": ss.CSRF, "realm": RealmWebmail, "default_lang": s.Store.Get("default_lang", "en"), "features": s.features(),
		"user": map[string]any{"username": ss.Mailbox, "role": RealmWebmail, "lang": u.Lang, "theme": s.defaultTheme("webmail")},
		// opened from the user panel: the page offers the way back
		"from_panel": ss.ImpersonatorID != 0}
}

// ---- the page ----------------------------------------------------------------------------

// webMailbox is the mailbox of a webmail session; ID 0 = the account's own.
func (s *Server) webMailbox(r *http.Request) (store.Mailbox, error) {
	name := webBox(r.Context())
	if name == "" {
		return store.Mailbox{}, notFound()
	}
	if !strings.Contains(name, "@") {
		return store.Mailbox{UserID: userOf(r).ID, Email: name, QuotaMB: -1}, nil
	}
	m, err := store.One[store.Mailbox](r.Context(), s.Store.DB, `SELECT * FROM mailboxes WHERE email=? AND user_id=?`, name, userOf(r).ID)
	if err != nil {
		return m, notFound()
	}
	return m, nil
}

func (s *Server) webmailHome(w http.ResponseWriter, r *http.Request) (any, error) {
	m, err := s.webMailbox(r)
	if err != nil {
		return nil, err
	}
	doms := []string{}
	if d := mxDomain(m.Email); d != "" {
		doms = append(doms, d)
	}
	var usage rpc.MailUsage
	if err := s.agentCall(r, rpc.MMailUsage, rpc.MailUsageReq{User: userOf(r).Username, Domains: doms}, &usage); err != nil {
		s.Log.Info("mail usage", "err", err)
	}
	m.UsedBytes = usage.Bytes[m.Email]
	return WebmailHome{Mailbox: m, Apps: s.webmailApps(r)}, nil
}

func (s *Server) webmailAccounts(w http.ResponseWriter, r *http.Request) (any, error) {
	m, err := s.webMailbox(r)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"accounts": []store.Mailbox{}, "domains": []string{}, "max_accounts": 0, "package_quota_mb": 0}
	if m.ID != 0 {
		out["accounts"], out["domains"] = []store.Mailbox{m}, []string{mxDomain(m.Email)}
	}
	return out, nil
}

func (s *Server) webmailSettings(w http.ResponseWriter, r *http.Request) (any, error) {
	var in WebmailSettingsReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	m, err := s.webMailbox(r)
	if err != nil {
		return nil, err
	}
	if m.ID == 0 {
		return nil, notFound()
	}
	if in.OpenInbox != nil {
		m.OpenInbox = *in.OpenInbox
	}
	if in.Contact != nil {
		c := strings.ToLower(strings.TrimSpace(*in.Contact))
		if c != "" && (validate.Email(c) != nil || c == m.Email) {
			return nil, badField("invalid_email", "contact")
		}
		m.Contact = c
	}
	_, err = s.Store.DB.ExecContext(r.Context(), `UPDATE mailboxes SET open_inbox=?, contact=? WHERE id=?`, boolInt(m.OpenInbox), m.Contact, m.ID)
	return nil, err
}

func (s *Server) webmailPassword(w http.ResponseWriter, r *http.Request) (any, error) {
	var in PasswordChangeReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	m, err := s.webMailbox(r)
	if err != nil {
		return nil, err
	}
	if m.ID == 0 { // it is the account's password: changed in the user panel
		return nil, notFound()
	}
	u := userOf(r)
	if !s.loginIP.Allow(s.clientIP(r)) {
		return nil, &apiError{Status: 429, Code: "rate_limited"}
	}
	var res rpc.MailboxVerifyResult
	if err := s.agentCall(r, rpc.MMailboxVerify, rpc.Mailbox{User: u.Username, Email: m.Email, Password: in.Current}, &res); err != nil {
		return nil, err
	}
	if !res.OK {
		return nil, &apiError{Status: 400, Code: "wrong_current_password", Field: "current"}
	}
	if err := s.passwordErr("virtual", in.New, "new"); err != nil {
		return nil, err
	}
	if err := s.agentCall(r, rpc.MMailboxPassword, rpc.Mailbox{User: u.Username, Email: m.Email, Password: in.New}, nil); err != nil {
		return nil, err
	}
	s.endBoxSessions(m.Email, sessionOf(r).IDHash)
	s.audit(r, "email.password", m.Email, "", true)
	return nil, nil
}

// endBoxSessions signs a mailbox out of the webmail page (new password,
// login switched off, mailbox deleted), except the session keep.
func (s *Server) endBoxSessions(email, keep string) {
	if _, err := s.Store.DB.Exec(`DELETE FROM sessions WHERE mailbox=? AND id_hash<>?`, email, keep); err != nil {
		s.Log.Warn("end webmail sessions", "err", err)
	}
}

// ---- Roundcube ---------------------------------------------------------------------------

const roundcubeID = "roundcube"

func (s *Server) webmailApps(r *http.Request) []WebmailApp {
	at := compatTokenPath(sessionOf(r))
	own := []WebmailApp{}
	for _, a := range compat.WebmailApps() {
		x := WebmailApp{ID: a.ID, Name: a.Name, url: at + a.URL}
		if a.Icon != "" {
			x.Icon = at + a.Icon
		}
		own = append(own, x)
	}
	rc := WebmailApp{ID: roundcubeID, Name: "Roundcube", Icon: "/3rdparty/roundcube/skins/elastic/images/logo.svg"}
	if s.tweakStr("webmail_app") == roundcubeID {
		return append([]WebmailApp{rc}, own...)
	}
	return append(own, rc)
}

const webmailTokenPrefix = "webmail:" // in pma_tokens.db_user

func (s *Server) webmailInbox(w http.ResponseWriter, r *http.Request) (any, error) {
	u, box := userOf(r), webBox(r.Context())
	if box == "" {
		return nil, notFound()
	}
	var in WebmailInboxReq
	if err := decode(r, &in); err != nil && !errors.Is(err, io.EOF) && r.ContentLength != 0 {
		return nil, err
	}
	apps := s.webmailApps(r)
	i := 0
	if in.App != "" {
		if i = slices.IndexFunc(apps, func(a WebmailApp) bool { return a.ID == in.App }); i < 0 {
			return nil, badField("invalid_value", "app")
		}
	}
	if apps[i].ID != roundcubeID {
		return map[string]string{"url": apps[i].url}, nil
	}
	var l rpc.WebmailLogin
	if err := s.agentCall(r, rpc.MWebmailLogin, rpc.MailboxRef{User: u.Username, Email: box}, &l); err != nil {
		return nil, err
	}
	tok := auth.RandomToken(24)
	sealed, err := auth.SealWithToken(tok, l.Password)
	if err != nil {
		return nil, err
	}
	if _, err := s.Store.DB.ExecContext(r.Context(), `INSERT INTO pma_tokens(hash,db_user,password,expires_at) VALUES(?,?,?,?)`,
		auth.SHA256Hex(tok), webmailTokenPrefix+box, sealed, s.Now().Add(time.Minute).Unix()); err != nil {
		return nil, err
	}
	return map[string]string{"url": "/3rdparty/roundcube/?_xp=" + tok}, nil
}

func (s *Server) webmailTokenExchange(w http.ResponseWriter, r *http.Request) {
	s.tokenExchange(w, r, webmailTokenPrefix)
}

// roundcubeProxy passes Roundcube on; it has a session of its own, which only
// webmailInbox can start.
func (s *Server) roundcubeProxy() http.Handler {
	if s.Cfg.AppsSocket != "" {
		return &fcgi.App{Prefix: "/3rdparty/roundcube/", Dir: "/usr/share/xpanel/roundcube", Socket: s.Cfg.AppsSocket, Port: s.Cfg.WebmailPort,
			Deny: reRCDeny, Client: s.clientIP, Max: 64 << 20}
	}
	u, err := url.Parse(s.Cfg.RoundcubeUpstream)
	if err != nil || s.Cfg.RoundcubeUpstream == "" {
		return http.NotFoundHandler()
	}
	return &httputil.ReverseProxy{Rewrite: func(p *httputil.ProxyRequest) {
		p.SetURL(u)
		p.Out.Host = p.In.Host
		p.Out.Header.Set("X-Real-Ip", s.clientIP(p.In))
	}}
}

// roundcubeSignOut makes the browser forget Roundcube's session as well.
func (s *Server) roundcubeSignOut(w http.ResponseWriter) {
	for _, n := range []string{"roundcube_sessid", "roundcube_sessauth"} {
		http.SetCookie(w, &http.Cookie{Name: n, Path: "/3rdparty/roundcube/", MaxAge: -1, HttpOnly: true, Secure: true})
	}
}

// ---- Connect Devices ------------------------------------------------------------------------

func (s *Server) deviceBox(r *http.Request) (store.Mailbox, error) {
	if webBox(r.Context()) != "" {
		return s.webMailbox(r)
	}
	if chi.URLParam(r, "id") == "0" {
		u := userOf(r)
		return store.Mailbox{UserID: u.ID, Email: u.Username, QuotaMB: -1}, nil
	}
	return s.ownMailbox(r)
}

// mailHost is the name mail programs connect to. The mail server presents the
// certificate of the server's host name, so only that name matches it.
func (s *Server) mailHost() string { return s.Cfg.Hostname }

func (s *Server) deviceInfo(w http.ResponseWriter, r *http.Request) (any, error) {
	m, err := s.deviceBox(r)
	if err != nil {
		return nil, err
	}
	return map[string]any{"id": m.ID, "email": m.Email, "host": s.mailHost(), "imaps": 993, "pop3s": 995, "smtps": 465, "imap": 143, "pop3": 110, "smtp": 587, "dav_url": s.davURL()}, nil
}

func (s *Server) deviceMail(w http.ResponseWriter, r *http.Request) (any, error) {
	var in DeviceMailReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	m, err := s.deviceBox(r)
	if err != nil {
		return nil, err
	}
	to := strings.TrimSpace(in.To)
	if validate.Email(to) != nil {
		return nil, badField("invalid_email", "to")
	}
	mail := in.Email == nil || *in.Email
	if !mail && !in.Calendar && !in.Contacts {
		return nil, badField("bad_params", "email")
	}
	if !s.loginIP.Allow(s.clientIP(r)) { // not a way to send mail in bulk
		w.Header().Set("Retry-After", "10")
		return nil, &apiError{Status: 429, Code: "rate_limited"}
	}
	if err := s.panelMail(to, "Settings for "+m.Email, s.deviceText(m.Email, in.Device, mail, in.Calendar, in.Contacts)); err != nil {
		s.Log.Warn("device settings mail", "err", err)
		return nil, &apiError{Status: 502, Code: "mail_not_sent"}
	}
	s.audit(r, "email.device_mail", m.Email, to, true)
	return nil, nil
}

func (s *Server) deviceText(email, device string, mail, cal, card bool) string {
	var b strings.Builder
	if mail {
		b.WriteString(s.mailSettingsText(email))
		switch device {
		case "apple":
			fmt.Fprintf(&b, "\niPhone or iPad: open %s in Safari, sign in, choose\n\"Configure Mail Client\" and install the profile for iOS and macOS.\n", s.webmailURLFor("/"))
		case "android":
			b.WriteString("\nAndroid: in Gmail or your mail app choose \"Add account\", \"Other\" and\n\"Personal (IMAP)\", then enter the settings above.\n")
		}
	}
	if cal || card {
		what := map[[2]bool]string{{true, false}: "Calendars (CalDAV)", {false, true}: "Contacts (CardDAV)", {true, true}: "Calendars and contacts (CalDAV, CardDAV)"}[[2]bool{cal, card}]
		fmt.Fprintf(&b, "\n%s\n\nServer:           %s\nUser name:        %s\nPassword:         the password of this mailbox\n", what, s.davURL(), email)
	}
	return strings.TrimLeft(b.String(), "\n")
}

func (s *Server) mailSettingsText(email string) string {
	h := s.mailHost()
	return fmt.Sprintf(`Settings for a mail program or phone:

User name:        %s
Password:         the password of this mailbox
Incoming (IMAP):  %s, port 993, SSL/TLS
Incoming (POP3):  %s, port 995, SSL/TLS
Outgoing (SMTP):  %s, port 465, SSL/TLS
IMAP, POP3 and SMTP all need the user name and password.
`, email, h, h, h)
}

func (s *Server) webmailURLFor(path string) string {
	return "https://" + net.JoinHostPort(s.Cfg.Hostname, strconv.Itoa(s.Cfg.WebmailPort)) + path
}

// deviceProfile is a configuration profile (.mobileconfig) for Apple devices.
func (s *Server) deviceProfile(w http.ResponseWriter, r *http.Request) {
	m, err := s.deviceBox(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/x-apple-aspen-config; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="email.mobileconfig"`)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(appleProfile(m.Email, s.mailHost())))
}

func appleProfile(email, host string) string {
	esc := func(v string) string {
		var b strings.Builder
		_ = xml.EscapeText(&b, []byte(v))
		return b.String()
	}
	uuid := func(k string) string {
		h := strings.ToUpper(auth.SHA256Hex(k + "|" + email + "|" + host))
		return h[:8] + "-" + h[8:12] + "-4" + h[13:16] + "-8" + h[17:20] + "-" + h[20:32]
	}
	addr := email
	if !strings.Contains(addr, "@") {
		addr += "@" + host
	}
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>PayloadContent</key><array><dict>
<key>EmailAccountDescription</key><string>%[1]s</string>
<key>EmailAccountType</key><string>EmailTypeIMAP</string>
<key>EmailAddress</key><string>%[2]s</string>
<key>IncomingMailServerAuthentication</key><string>EmailAuthPassword</string>
<key>IncomingMailServerHostName</key><string>%[3]s</string>
<key>IncomingMailServerPortNumber</key><integer>993</integer>
<key>IncomingMailServerUseSSL</key><true/>
<key>IncomingMailServerUsername</key><string>%[1]s</string>
<key>OutgoingMailServerAuthentication</key><string>EmailAuthPassword</string>
<key>OutgoingMailServerHostName</key><string>%[3]s</string>
<key>OutgoingMailServerPortNumber</key><integer>465</integer>
<key>OutgoingMailServerUseSSL</key><true/>
<key>OutgoingMailServerUsername</key><string>%[1]s</string>
<key>OutgoingPasswordSameAsIncomingPassword</key><true/>
<key>PayloadDescription</key><string>Mail settings</string>
<key>PayloadDisplayName</key><string>%[1]s</string>
<key>PayloadIdentifier</key><string>xpanel.mail.%[4]s.account</string>
<key>PayloadType</key><string>com.apple.mail.managed</string>
<key>PayloadUUID</key><string>%[4]s</string>
<key>PayloadVersion</key><integer>1</integer>
</dict></array>
<key>PayloadDescription</key><string>Sets up %[1]s in Mail.</string>
<key>PayloadDisplayName</key><string>%[1]s</string>
<key>PayloadIdentifier</key><string>xpanel.mail.%[5]s</string>
<key>PayloadRemovalDisallowed</key><false/>
<key>PayloadType</key><string>Configuration</string>
<key>PayloadUUID</key><string>%[5]s</string>
<key>PayloadVersion</key><integer>1</integer>
</dict></plist>
`, esc(email), esc(addr), esc(host), uuid("account"), uuid("profile"))
}

// ---- automatic set-up of mail programs ---------------------------------------------------------

// Thunderbird and KMail ask http(s)://<domain>/.well-known/autoconfig/mail/
// config-v1.1.xml, Outlook https://<domain>/autodiscover/autodiscover.xml.
// The web server passes both on. The answers hold no secret and are the same
// whether the address exists or not.
func (s *Server) mountAutoconfig(r chi.Router) {
	r.Get("/internal/mail-autoconfig", s.autoconfig)
	r.Post("/internal/mail-autodiscover", s.autodiscover)
	r.Get("/internal/mail-autodiscover", s.autodiscover)
}

func (s *Server) autoconfig(w http.ResponseWriter, r *http.Request) {
	type srv struct {
		Type     string `xml:"type,attr"`
		Hostname string `xml:"hostname"`
		Port     int    `xml:"port"`
		Socket   string `xml:"socketType"`
		User     string `xml:"username"`
		Auth     string `xml:"authentication"`
	}
	type prov struct {
		ID       string `xml:"id,attr"`
		Domain   string `xml:"domain"`
		Name     string `xml:"displayName"`
		Incoming []srv  `xml:"incomingServer"`
		Outgoing srv    `xml:"outgoingServer"`
	}
	dom := strings.ToLower(r.Header.Get("X-Mail-Domain"))
	if validate.Domain(dom) != nil {
		http.NotFound(w, r)
		return
	}
	h := s.mailHost()
	one := func(t string, port int) srv {
		return srv{t, h, port, "SSL", "%EMAILADDRESS%", "password-cleartext"}
	}
	writeXML(w, struct {
		XMLName xml.Name `xml:"clientConfig"`
		Version string   `xml:"version,attr"`
		P       prov     `xml:"emailProvider"`
	}{Version: "1.1", P: prov{ID: dom, Domain: dom, Name: dom, Incoming: []srv{one("imap", 993), one("pop3", 995)}, Outgoing: one("smtp", 465)}})
}

func (s *Server) autodiscover(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email string `xml:"Request>EMailAddress"`
	}
	_ = xml.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&in)
	if validate.Email(in.Email) != nil {
		in.Email = ""
	}
	type proto struct {
		Type   string `xml:"Type"`
		Server string `xml:"Server"`
		Port   int    `xml:"Port"`
		Login  string `xml:"LoginName,omitempty"`
		Domain string `xml:"DomainRequired"`
		SPA    string `xml:"SPA"`
		SSL    string `xml:"SSL"`
		Auth   string `xml:"AuthRequired"`
	}
	one := func(t string, port int) proto {
		return proto{t, s.mailHost(), port, in.Email, "off", "off", "on", "on"}
	}
	type account struct {
		Type   string  `xml:"AccountType"`
		Action string  `xml:"Action"`
		P      []proto `xml:"Protocol"`
	}
	type response struct {
		NS string  `xml:"xmlns,attr"`
		A  account `xml:"Account"`
	}
	writeXML(w, struct {
		XMLName xml.Name `xml:"Autodiscover"`
		NS      string   `xml:"xmlns,attr"`
		R       response `xml:"Response"`
	}{NS: "http://schemas.microsoft.com/exchange/autodiscover/responseschema/2006",
		R: response{NS: "http://schemas.microsoft.com/exchange/autodiscover/outlook/responseschema/2006a",
			A: account{"email", "settings", []proto{one("IMAP", 993), one("POP3", 995), one("SMTP", 465)}}}})
}

func writeXML(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	_, _ = w.Write([]byte(xml.Header))
	_ = xml.NewEncoder(w).Encode(v) // the client went away: nothing left to do
}

// ---- new password for a mailbox -------------------------------------------------------------------

// sendBoxReset mails a link to the contact address its user has set.
func (s *Server) sendBoxReset(name, ip string) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	var id, uid int64
	var to string
	err := s.Store.DB.QueryRowContext(ctx, `SELECT m.id, m.user_id, m.contact FROM mailboxes m JOIN users u ON u.id=m.user_id
		WHERE m.email=? AND m.contact<>'' AND m.stop_login=0 AND u.status='active'`, name).Scan(&id, &uid, &to)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			s.Log.Warn("mailbox password reset", "err", err)
		}
		return
	}
	if s.count(`SELECT COUNT(*) FROM password_links WHERE mailbox_id=? AND expires_at>?`, id, s.Now().Add(resetLinkTTL-5*time.Minute).Unix()) > 0 {
		return
	}
	link, err := s.newPasswordLink(ctx, uid, id, nil, resetLinkTTL)
	if err == nil {
		err = s.panelMail(to, "Reset the password of "+name, fmt.Sprintf(`Somebody asked for a new password for the mailbox %s on %s.

Open this link to choose one. It works once, for one hour:

%s

The request came from the address %s. If it was not you, ignore this message: the password stays as it is.
`, name, s.Cfg.Hostname, link, ip))
	}
	if err != nil {
		s.Log.Warn("mailbox password reset mail", "mailbox", name, "err", err)
	}
}

// boxOnly refuses what the user of one mailbox may not do: programs run with
// the rights of the whole account.
func boxOnly(r *http.Request, kinds ...string) error {
	if webBox(r.Context()) != "" && slices.Contains(kinds, "pipe") {
		return &apiError{Status: 403, Code: "forbidden"}
	}
	return nil
}
