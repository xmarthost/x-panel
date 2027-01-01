// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/jobs"
	"github.com/xmarthost/x-panel/internal/mailconf"
	"github.com/xmarthost/x-panel/internal/mailx"
	"github.com/xmarthost/x-panel/internal/rbac"
	"github.com/xmarthost/x-panel/internal/store"
	"github.com/xmarthost/x-panel/internal/validate"
)

// Mail server settings. They are tweaks (tweaks.go) of the page "mail"; the
// agent gets the whole configuration at every change.

const (
	setMailRBLs  = "mc_rbl_custom"
	setMailExtra = "mc_extra"
	setMailRules = "mc_rules"
	setMailCopy  = "mc_copies"
	setMailSPF   = "mc_spf_applied"
	setGreyNets  = "mg_known_nets"
	secSmarthost = "mail:smarthost"
	jobMailSPF   = "mail.spf"
	jobMailSpam  = "mail.spam_all"
	maxMailCopy  = 10
)

type mailConfState struct {
	mu   sync.Mutex
	last string // hash of the configuration the agent has
}

// builtinRBLs come with a switch of their own.
var builtinRBLs = []struct{ Key, Zone string }{{"mc_rbl_spamcop", "bl.spamcop.net"}, {"mc_rbl_spamhaus", "zen.spamhaus.org"}}

type mailRBL struct {
	Name string `json:"name"`
	Zone string `json:"zone"`
	URL  string `json:"url"`
	On   bool   `json:"on"`
}

var mailCatalogue = func() []tweak {
	on := func(g, k string) tweak { return tweak{Key: k, Kind: "bool", Default: "1", Group: g, Page: "mail"} }
	off := func(g, k string) tweak { return tweak{Key: k, Kind: "bool", Default: "0", Group: g, Page: "mail"} }
	num := func(g, k, def, unit, none string, lo, hi int) tweak {
		return tweak{Key: k, Kind: "int", Default: def, Unit: unit, Off: none, Min: lo, Max: hi, Group: g, Page: "mail"}
	}
	list := func(g, k, of string) tweak {
		return tweak{Key: k, Kind: "list", Off: "empty", Of: of, Max: 5000, Group: g, Page: "mail"}
	}
	str := func(g, k, def, none, of string, n int) tweak {
		return tweak{Key: k, Kind: "string", Default: def, Off: none, Of: of, Max: n, Group: g, Page: "mail"}
	}
	return []tweak{
		num("acl", "mc_reject_score", "15", "points", "never", 1, 100),
		on("acl", "mc_dictionary"),
		off("acl", "mc_block_hostname"),
		num("acl", "mc_conn_rate", "100", "", "unlimited", 1, 100000),
		on("acl", "mc_require_helo"),
		num("acl", "mc_delay", "2", "seconds", "disabled", 1, 30),
		on("acl", "mc_nodelay_trusted"),
		on("acl", "mc_nodelay_known"),
		on("acl", "mc_helo_not_ours"),
		off("acl", "mc_helo_not_local"),
		on("acl", "mc_helo_syntax"),
		on("acl", "mc_dkim_verify"),
		off("acl", "mc_dkim_reject"),
		num("acl", "mc_rcpt_limit", "", "", "unlimited", 1, 1000),

		list("lists", "mc_block_ips", "net"),
		list("lists", "mc_no_callout", "net"),
		list("lists", "mc_no_spam_check", "net"),
		list("lists", "mc_trust_ips", "net"),
		list("lists", "mc_backup_mx", "host"),
		list("lists", "mc_block_domains", "wild"),
		list("lists", "mc_block_countries", "country"),

		off("ips", "mc_account_ip"),
		on("ips", "mc_rdns_helo"),
		off("ips", "mc_mailhelo"),
		off("ips", "mc_mailips"),

		on("filters", "mc_attachments"),
		on("filters", "mc_spam_rewrite"),
		str("filters", "mc_spam_prefix", "***SPAM***", "", "text", 60),

		off("mail", "mc_callout"),
		str("mail", "mc_smarthost", "", "empty", "hostport", 260),
		str("mail", "mc_smarthost_user", "", "empty", "login", 200),
		{Key: "mc_smarthost_pass", Kind: "secret", Off: "empty", Max: 200, Group: "mail", Page: "mail"},
		on("mail", "mc_spf_auto"),
		{Key: "mc_spf_include", Kind: "list", Off: "empty", Of: "domain", Max: 8, Group: "mail", Page: "mail"},
		off("mail", "mc_arc"),
		on("mail", "mc_sender_domain"),
		off("mail", "mc_login_header"),
		on("mail", "mc_scan_fail_accept"),
		off("mail", "mc_srs"),
		off("mail", "mc_dsn"),
		on("mail", "mc_smtputf8"),
		{Key: "mc_suspended", Kind: "enum", Default: "deliver", Options: []string{"deliver", "discard", "block", "queue"}, Group: "mail", Page: "mail"},
		num("mail", "mc_line_limit", "998", "bytes", "", 78, 1000000),
		off("mail", "mc_no_pipelining"),

		off("rbl", "mc_rbl_spamcop"),
		off("rbl", "mc_rbl_spamhaus"),
		on("rbl", "mc_rbl_neighbours"),
		on("rbl", "mc_rbl_skip_known"),
		off("rbl", "mc_rbl_skip_trusted"),
		list("rbl", "mc_rbl_skip", "net"),

		off("tls", "mc_weak_ciphers"),
		on("tls", "mc_secure_auth"),
		off("tls", "mc_virus"),
		{Key: "mc_min_tls", Kind: "enum", Default: "1.2", Options: []string{"1.0", "1.1", "1.2", "1.3"}, Group: "tls", Page: "mail"},
		str("tls", "mc_ciphers", "", "builtin", "ciphers", 2000),

		off("spam", "mc_spam_forced"),
		num("spam", "mc_out_score", "", "points", "disabled", 1, 100),

		// Greylisting has a page of its own
		{Key: "mg_on", Kind: "bool", Default: "1", Group: "grey", Page: "grey"},
		{Key: "mg_delay", Kind: "int", Default: "5", Unit: "minutes", Min: 1, Max: 240, Group: "grey", Page: "grey"},
		{Key: "mg_expire", Kind: "int", Default: "72", Unit: "hours", Min: 1, Max: 2160, Group: "grey", Page: "grey"},
		{Key: "mg_spf", Kind: "bool", Default: "0", Group: "grey", Page: "grey"},
		{Key: "mg_trusted", Kind: "list", Off: "empty", Of: "net", Max: 5000, Group: "grey", Page: "grey"},
		{Key: "mg_known", Kind: "list", Off: "empty", Of: "word", Max: 100, Default: strings.Join(knownNames(), "\n"), Group: "grey", Page: "grey"},
	}
}()

// inTweaks are the mail settings on the page Tweak Settings.
var inTweaks = []string{"mail_hourly_domain", "mail_hourly_percent", "mail_message_mb", "mail_queue_days", "mail_retry_minutes"}

func isMailSetting(k string) bool {
	return strings.HasPrefix(k, "mc_") || strings.HasPrefix(k, "mg_") || slices.Contains(inTweaks, k)
}

type MailRBLReq struct {
	Name string `json:"name"`
	Zone string `json:"zone"`
	URL  string `json:"url"`
	On   *bool  `json:"on,omitempty"`
}

type MailExtraReq struct {
	Extra []mailconf.Param             `json:"extra"`
	Rules map[string]mailconf.OwnRules `json:"rules"` // by stage: rules before and after the ones of the panel
}

type MailCopyReq struct {
	Name   string          `json:"name"`
	Config json.RawMessage `json:"config,omitempty"` // restore from a file
}

func (s *Server) mountMailConf(r chi.Router) {
	const tg = "email"
	s.opPerm(r, rbac.ServerRead, "GET", "/admin/mail-config", tg, "Mail server settings with defaults, block lists and copies", nil, s.h(s.mailConfGet))
	s.opPermReauth(r, rbac.ServerWrite, "PUT", "/admin/mail-config", tg, "Change mail server settings", TweakReq{}, s.h(s.mailConfPut))
	s.opPerm(r, rbac.ServerRead, "GET", "/admin/mail-config/advanced", tg, "Every parameter of the mail server that differs from its default, and the own ones", nil, s.h(s.mailExtraGet))
	s.opPermReauth(r, rbac.ServerWrite, "PUT", "/admin/mail-config/advanced", tg, "Set own parameters of the mail server", MailExtraReq{}, s.h(s.mailExtraPut))
	s.opPermReauth(r, rbac.ServerWrite, "POST", "/admin/mail-config/rbls", tg, "Add a DNS block list, or switch one on or off", MailRBLReq{}, s.h(s.mailRBLPut))
	s.opPermReauth(r, rbac.ServerWrite, "DELETE", "/admin/mail-config/rbls/{name}", tg, "Delete an added DNS block list", nil, s.h(s.mailRBLDelete))
	s.opPerm(r, rbac.ServerWrite, "POST", "/admin/mail-config/refresh", tg, "Look up reverse names and provider networks again and apply the settings", nil, s.h(s.mailRefresh))
	s.opPerm(r, rbac.ServerRead, "GET", "/admin/mail-config/export", tg, "The settings as a file (without the password of the smarthost)", nil, s.h(s.mailExport))
	s.opPerm(r, rbac.ServerWrite, "POST", "/admin/mail-config/copies", tg, "Keep a copy of the settings on the server", MailCopyReq{}, s.h(s.mailCopyAdd))
	s.opPerm(r, rbac.ServerWrite, "DELETE", "/admin/mail-config/copies/{name}", tg, "Delete a copy", nil, s.h(s.mailCopyDelete))
	s.opPermReauth(r, rbac.ServerWrite, "POST", "/admin/mail-config/restore", tg, "Restore a copy or a file", MailCopyReq{}, s.h(s.mailRestore))
	s.opPermReauth(r, rbac.ServerWrite, "POST", "/admin/mail-config/reset", tg, "Set every mail setting back to its default", nil, s.h(s.mailReset))
	s.opPerm(r, rbac.ServerRead, "GET", "/admin/greylisting", tg, "Greylisting: settings, trusted hosts, big providers", nil, s.h(s.greyGet))
	s.opPermReauth(r, rbac.ServerWrite, "PUT", "/admin/greylisting", tg, "Change greylisting", TweakReq{}, s.h(s.greyPut))
	s.opPerm(r, rbac.ServerRead, "GET", "/admin/greylisting/report", tg, "Messages the mail server delayed or refused lately (delayed=1: only the delayed ones)", nil, s.h(s.mailRefused))
	s.Jobs().Register(jobMailSPF, s.runMailSPF)
	s.Jobs().Register(jobMailPerms, s.runMailPerms)
	s.Jobs().Register(jobMailConvert, s.runMailConvert)
	s.Jobs().Register(jobMailSpam, s.runMailSpamAll)
}

// ---- values -------------------------------------------------------------------------

var (
	reHostPort  = regexp.MustCompile(`^([A-Za-z0-9.-]{1,253}|\[[0-9a-fA-F:.]{2,45}\])(:[0-9]{1,5})?$`)
	reCipherStr = regexp.MustCompile(`^[A-Za-z0-9:!+@=_-]+$`)
	reCountry   = regexp.MustCompile(`^[A-Z]{2}$`)
)

// checkOne tells whether an entry of a list or a text is of the kind a setting wants.
func checkOne(of, v string) bool {
	if ok, known := checkSvcValue(of, v); known {
		return ok
	}
	switch of {
	case "net":
		_, err := mailconf.Net(v)
		return err == nil
	case "host":
		_, err := mailconf.Net(v)
		return err == nil || validate.Domain(strings.TrimPrefix(v, ".")) == nil
	case "domain":
		return validate.Domain(v) == nil
	case "wild":
		return validate.Domain(strings.TrimPrefix(v, "*.")) == nil
	case "country":
		return reCountry.MatchString(v)
	case "word":
		return slices.Contains(knownNames(), v)
	case "hostport":
		m := reHostPort.FindStringSubmatch(v)
		if m == nil {
			return false
		}
		if p := strings.TrimPrefix(m[2], ":"); p != "" {
			if n, err := strconv.Atoi(p); err != nil || n < 1 || n > 65535 {
				return false
			}
		}
		if strings.HasPrefix(m[1], "[") {
			return net.ParseIP(strings.Trim(m[1], "[]")) != nil
		}
		return validate.Domain(strings.ToLower(m[1])) == nil || net.ParseIP(m[1]) != nil
	case "login":
		return !strings.ContainsAny(v, ": \t\r\n")
	case "ciphers":
		return reCipherStr.MatchString(v)
	case "text":
		return !strings.ContainsFunc(v, func(r rune) bool { return r < 32 || r == '"' || r == '\\' || r == '%' })
	}
	return false
}

// tidyList writes one entry per line, without comments, doubles and spaces.
func tidyList(of, v string) string {
	out := []string{}
	for _, x := range strings.FieldsFunc(v, func(r rune) bool { return r == '\n' || r == '\r' || r == ',' || r == ' ' || r == '\t' }) {
		if of == "country" {
			x = strings.ToUpper(x)
		} else if of != "word" && of != "index" {
			x = strings.ToLower(x)
		}
		if a, err := netip.ParseAddr(x); of == "ip" && err == nil {
			x = a.String()
		}
		if of == "net" || of == "host" {
			if n, err := mailconf.Net(x); err == nil {
				x = n
			}
		}
		if !slices.Contains(out, x) {
			out = append(out, x)
		}
	}
	return strings.Join(out, "\n")
}

func (s *Server) tweakList(key string) []string { return lines(s.tweakStr(key)) }

func lines(v string) []string {
	if v == "" {
		return []string{}
	}
	return strings.Split(v, "\n")
}

func (s *Server) mailJSON(key string, out any) {
	if v := s.Store.Get(key, ""); v != "" {
		if err := json.Unmarshal([]byte(v), out); err != nil {
			s.Log.Warn("mail settings", "key", key, "err", err)
		}
	}
}

// ---- the whole configuration ----------------------------------------------------------

func (s *Server) buildMailConf(ctx context.Context) (mailconf.Conf, error) {
	c := mailconf.Conf{Hostname: s.Cfg.Hostname,
		RejectScore: s.tweakInt("mc_reject_score", 0), Dictionary: s.tweakOn("mc_dictionary"), BlockHostname: s.tweakOn("mc_block_hostname"), ConnRate: s.tweakInt("mc_conn_rate", 0),
		RequireHelo: s.tweakOn("mc_require_helo"), HeloNotOurs: s.tweakOn("mc_helo_not_ours"), HeloNotLocal: s.tweakOn("mc_helo_not_local"), HeloSyntax: s.tweakOn("mc_helo_syntax"),
		DelaySeconds: s.tweakInt("mc_delay", 0), DelayTrusted: !s.tweakOn("mc_nodelay_trusted"), DelayKnown: !s.tweakOn("mc_nodelay_known"),
		DKIMVerify: s.tweakOn("mc_dkim_verify"), DKIMReject: s.tweakOn("mc_dkim_reject"), RcptLimit: s.tweakInt("mc_rcpt_limit", 0),
		SenderDomain: s.tweakOn("mc_sender_domain"), SenderCallout: s.tweakOn("mc_callout"), Attachments: s.tweakOn("mc_attachments"), ScanFailAccept: s.tweakOn("mc_scan_fail_accept"),
		Virus: s.tweakOn("mc_virus"), BlockIPs: s.tweakList("mc_block_ips"), TrustIPs: s.tweakList("mc_trust_ips"), NoSpamCheck: s.tweakList("mc_no_spam_check"), NoCallout: s.tweakList("mc_no_callout"),
		BackupMX: s.tweakList("mc_backup_mx"), BlockDomains: s.tweakList("mc_block_domains"), BlockCountries: s.tweakList("mc_block_countries"),
		RBLSkip: s.tweakList("mc_rbl_skip"), RBLNeighbours: s.tweakOn("mc_rbl_neighbours"), RBLSkipKnown: s.tweakOn("mc_rbl_skip_known"), RBLSkipTrusted: s.tweakOn("mc_rbl_skip_trusted"),
		GreyOn: s.tweakOn("mg_on"), GreyDelay: s.tweakInt("mg_delay", 5), GreyExpire: s.tweakInt("mg_expire", 72), GreySPF: s.tweakOn("mg_spf"), GreyTrusted: s.tweakList("mg_trusted"), GreyKnown: s.knownNets(),
		Smarthost: s.tweakStr("mc_smarthost"), SmarthostUser: s.tweakStr("mc_smarthost_user"), OutScore: s.tweakInt("mc_out_score", 0), ARC: s.tweakOn("mc_arc"), SRS: s.tweakOn("mc_srs"),
		LoginHeader: s.tweakOn("mc_login_header"), LineLimit: s.tweakInt("mc_line_limit", 998), NoPipelining: s.tweakOn("mc_no_pipelining"), DSN: s.tweakOn("mc_dsn"), SMTPUTF8: s.tweakOn("mc_smtputf8"),
		WeakCiphers: s.tweakOn("mc_weak_ciphers"), SecureAuth: s.tweakOn("mc_secure_auth"), MinTLS: s.tweakStr("mc_min_tls"), Ciphers: s.tweakStr("mc_ciphers"),
		MessageMB: s.tweakInt("mail_message_mb", 50), QueueDays: s.tweakInt("mail_queue_days", 5), RetryMinutes: s.tweakInt("mail_retry_minutes", 5),
		HourlyDefault: s.tweakInt("mail_hourly_domain", 0), HourlyPercent: s.tweakInt("mail_hourly_percent", 125), Hourly: map[string]int{},
		SuspendedAction: s.tweakStr("mc_suspended"), Suspended: []string{}, Extra: []mailconf.Param{}, OwnIPs: []string{}}
	if s.tweakOn("mc_spam_rewrite") {
		c.SpamPrefix = s.tweakStr("mc_spam_prefix")
	}
	if c.SmarthostUser != "" && c.Smarthost != "" {
		st, ok := s.secretsUsable()
		if !ok {
			return c, conflict("secrets_unavailable")
		}
		b, err := st.Get(ctx, secSmarthost)
		if err != nil {
			return c, badField("smarthost_password", "mc_smarthost_pass")
		}
		c.SmarthostPass = string(b)
	}
	for _, b := range builtinRBLs {
		if s.tweakOn(b.Key) {
			c.RBLs = append(c.RBLs, b.Zone)
		}
	}
	own := []mailRBL{}
	s.mailJSON(setMailRBLs, &own)
	for _, b := range own {
		if b.On && !slices.Contains(c.RBLs, b.Zone) {
			c.RBLs = append(c.RBLs, b.Zone)
		}
	}
	s.mailJSON(setMailExtra, &c.Extra)
	s.mailJSON(setMailRules, &c.Rules)
	if l, _, err := s.poolOf(ctx); err == nil {
		for _, x := range l {
			c.OwnIPs = append(c.OwnIPs, x.IP)
		}
	} else {
		return c, err
	}
	if len(c.OwnIPs) == 0 {
		c.OwnIPs = append(c.OwnIPs, s.serverIP())
	}
	type dom struct {
		Name   string `db:"name"`
		UserID int64  `db:"user_id"`
		Status string `db:"status"`
		IP     string `db:"ip"`
		Hourly int    `db:"hourly"`
	}
	doms, err := store.Select[dom](ctx, s.Store.R, `SELECT d.name, d.user_id, u.status, COALESCE(i.ip,'') AS ip, COALESCE(o.hourly_mail, p.hourly_mail, -1) AS hourly
		FROM domains d JOIN users u ON u.id=d.user_id LEFT JOIN packages p ON p.id=u.package_id LEFT JOIN account_overrides o ON o.user_id=u.id LEFT JOIN account_ips i ON i.user_id=u.id WHERE d.kind<>'sub' ORDER BY d.name`)
	if err != nil {
		return c, err
	}
	stopped, err := store.Select[store.User](ctx, s.Store.R, `SELECT * FROM users WHERE mail_out<>'allow' AND system_user=1 ORDER BY username`)
	if err != nil {
		return c, err
	}
	for _, u := range stopped {
		x := mailconf.Sender{User: u.Username, Domains: []string{}}
		for _, d := range doms {
			if d.UserID == u.ID {
				x.Domains = append(x.Domains, d.Name)
			}
		}
		if u.MailOut == "hold" {
			c.OutHold = append(c.OutHold, x)
		} else {
			c.OutStop = append(c.OutStop, x)
		}
	}
	ips, helos := map[string]string{}, map[string]string{}
	if s.tweakOn("mc_mailips") {
		ips = readPairs(mailIPsFile)
	}
	if s.tweakOn("mc_mailhelo") {
		helos = readPairs(mailHeloFile)
	}
	main, rdns := s.serverIP(), map[string]string{}
	reverse := func(ip string) string {
		if !s.tweakOn("mc_rdns_helo") {
			return ""
		}
		if n, ok := rdns[ip]; ok {
			return n
		}
		rdns[ip] = s.reverseName(ctx, ip)
		return rdns[ip]
	}
	for _, d := range doms {
		if d.Status != "active" {
			c.Suspended = append(c.Suspended, d.Name)
		}
		if d.Hourly > 0 {
			c.Hourly[d.Name] = d.Hourly
		}
		rt := mailconf.Route{Domain: d.Name}
		if s.tweakOn("mc_account_ip") && d.IP != "" && d.IP != main {
			rt.IP = d.IP
		}
		if ip := cmpOr(ips[d.Name], ips["*"]); ip != "" && slices.Contains(c.OwnIPs, ip) && ip != main {
			rt.IP = ip
		}
		if rt.Helo = cmpOr(helos[d.Name], helos["*"]); rt.Helo == "" && rt.IP != "" {
			rt.Helo = reverse(rt.IP)
		}
		if validate.Domain(rt.Helo) != nil {
			rt.Helo = ""
		}
		if rt.IP != "" || rt.Helo != "" {
			c.Routes = append(c.Routes, rt)
		}
	}
	if n := reverse(main); n != s.Cfg.Hostname {
		c.MainHelo = n
	}
	return c, nil
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// Files with an address or a name per domain, "example.com: 192.0.2.1"; the
// paths are the ones hosting tools expect.
var mailIPsFile, mailHeloFile = "/etc/mailips", "/etc/mailhelo"

func readPairs(path string) map[string]string {
	out := map[string]string{}
	b, err := os.ReadFile(path)
	if err != nil {
		return out
	}
	for _, l := range strings.Split(string(b), "\n") {
		if k, v, ok := strings.Cut(l, ":"); ok && !strings.HasPrefix(strings.TrimSpace(l), "#") {
			out[strings.ToLower(strings.TrimSpace(k))] = strings.ToLower(strings.TrimSpace(v))
		}
	}
	return out
}

// lookupAddr is a variable for tests.
var lookupAddr = net.DefaultResolver.LookupAddr

// reverseName is the reverse name of an address when it also leads back to it.
func (s *Server) reverseName(ctx context.Context, ip string) string {
	if s.Cfg.Dev {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	names, err := lookupAddr(ctx, ip)
	if err != nil {
		return ""
	}
	for _, n := range names {
		n = strings.ToLower(strings.TrimSuffix(n, "."))
		if validate.Domain(n) != nil {
			continue
		}
		if back, err := lookupHost(ctx, n); err == nil && slices.Contains(back, ip) {
			return n
		}
	}
	return ""
}

// applyMail sends the configuration to the agent, unless it has it already.
func (s *Server) applyMail(ctx context.Context, always bool) error {
	s.mail.mu.Lock()
	defer s.mail.mu.Unlock()
	return s.applyMailLocked(ctx, always)
}

func (s *Server) applyMailLocked(ctx context.Context, always bool) error {
	if !s.featureOn("mail") {
		return nil
	}
	c, err := s.buildMailConf(ctx)
	if err != nil {
		return err
	}
	b, err := json.Marshal(c)
	if err != nil {
		return err
	}
	h := sha256.Sum256(b)
	sum := hex.EncodeToString(h[:])
	if !always && sum == s.mail.last {
		return nil
	}
	if err := s.Agent.Call(ctx, rpc.MMailConfApply, c, nil); err != nil {
		s.mail.last = ""
		return err
	}
	s.mail.last = sum
	return nil
}

// mailSoon applies in the background, after an account or domain changed.
func (s *Server) mailSoon(ctx context.Context) {
	ctx = context.WithoutCancel(ctx)
	go func() {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
		defer cancel()
		if err := s.applyMail(ctx, false); err != nil {
			s.Log.Warn("mail settings", "err", err)
		}
	}()
}

// ---- saving ---------------------------------------------------------------------------

// saveValues stores checked settings. When mail settings are among them the
// mail server gets them at once; if it refuses, nothing changes.
func (s *Server) saveValues(r *http.Request, page string, values map[string]string) error {
	if len(values) == 0 {
		return bad("nothing_to_change")
	}
	keys, mail := []string{}, false
	clean := map[string]string{}
	for k, v := range values {
		t, ok := tweakByKey[k]
		if !ok || t.Page != page {
			return badField("unknown_setting", k)
		}
		if v = strings.TrimSpace(v); t.Kind == "list" {
			v = tidyList(t.Of, v)
		}
		if !t.check(v) {
			return badField("invalid_setting", k)
		}
		keys, clean[k], mail = append(keys, k), v, mail || isMailSetting(k)
	}
	slices.Sort(keys)
	svc := isSvcPage(page)
	if !mail && !svc {
		return s.setAll(keys, clean)
	}
	if svc {
		s.svc.mu.Lock()
		defer s.svc.mu.Unlock()
	} else {
		s.mail.mu.Lock()
		defer s.mail.mu.Unlock()
	}
	ctx := r.Context()
	old := map[string]string{}
	for _, k := range keys {
		var v string
		if err := s.Store.DB.QueryRowContext(ctx, `SELECT value FROM settings WHERE key=?`, k).Scan(&v); err == nil {
			old[k] = v
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}
	back := func() {}
	if pw, ok := clean["mc_smarthost_pass"]; ok { // the text itself is in the secret store
		undo, err := s.setSmarthostPass(ctx, pw)
		if err != nil {
			return err
		}
		back = undo
		if pw != "" {
			clean["mc_smarthost_pass"] = "set"
		}
	}
	revert := func() {
		uctx, cancel := undoCtx(ctx)
		defer cancel()
		back()
		for _, k := range keys {
			var err error
			if v, had := old[k]; had {
				err = s.Store.Set(k, v)
			} else {
				_, err = s.Store.DB.ExecContext(uctx, `DELETE FROM settings WHERE key=?`, k)
			}
			if err != nil {
				s.Log.Error("mail settings: could not go back", "key", k, "err", err)
			}
		}
	}
	forced := s.tweakOn("mc_spam_forced")
	if err := s.setAll(keys, clean); err != nil {
		revert()
		return err
	}
	if svc {
		err := s.applySvc(ctx, page, true)
		if err != nil {
			revert()
		}
		return err
	}
	if slices.Contains(keys, "mg_known") {
		s.refreshKnown(ctx, true)
	}
	if err := s.applyMailLocked(ctx, false); err != nil {
		revert()
		return err
	}
	if forced != s.tweakOn("mc_spam_forced") {
		s.enqueue(r, jobMailSpam)
	}
	if slices.ContainsFunc(keys, func(k string) bool { return strings.HasPrefix(k, "mc_spf") || k == "mc_smarthost" }) {
		s.enqueue(r, jobMailSPF)
	}
	return nil
}

func (s *Server) enqueue(r *http.Request, kind string) {
	if _, err := s.Jobs().Enqueue(r.Context(), jobs.Spec{Kind: kind, ActorID: userOf(r).ID, Payload: map[string]any{}}); err != nil {
		s.Log.Warn("job", "kind", kind, "err", err)
	}
}

func (s *Server) setAll(keys []string, v map[string]string) error {
	for _, k := range keys {
		if err := s.Store.Set(k, v[k]); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) setSmarthostPass(ctx context.Context, pw string) (func(), error) {
	st, ok := s.secretsUsable()
	if !ok {
		return nil, conflict("secrets_unavailable")
	}
	old, oldErr := st.Get(ctx, secSmarthost)
	var err error
	if pw == "" {
		if oldErr == nil {
			err = st.Delete(ctx, secSmarthost)
		}
	} else {
		err = st.Put(ctx, secSmarthost, []byte(pw))
	}
	return func() {
		uctx, cancel := undoCtx(ctx)
		defer cancel()
		if oldErr == nil {
			_ = st.Put(uctx, secSmarthost, old)
		} else {
			_ = st.Delete(uctx, secSmarthost)
		}
	}, err
}

// ---- pages ------------------------------------------------------------------------------

type mailCopy struct {
	Name string       `json:"name"`
	At   int64        `json:"at"`
	Conf mailSnapshot `json:"config"`
}

// mailSnapshot is what a copy holds: values that differ from the default.
type mailSnapshot struct {
	Kind   string                       `json:"kind"` // xpanel-mail-config
	Values map[string]string            `json:"values"`
	RBLs   []mailRBL                    `json:"rbls"`
	Extra  []mailconf.Param             `json:"extra"`
	Rules  map[string]mailconf.OwnRules `json:"rules,omitempty"`
}

func (s *Server) mailConfGet(http.ResponseWriter, *http.Request) (any, error) {
	rbls := []mailRBL{}
	s.mailJSON(setMailRBLs, &rbls)
	copies := []mailCopy{}
	s.mailJSON(setMailCopy, &copies)
	list := []map[string]any{}
	for _, c := range copies {
		list = append(list, map[string]any{"name": c.Name, "at": c.At})
	}
	return map[string]any{"settings": s.tweakItems("mail"), "rbls": rbls, "copies": list}, nil
}

func (s *Server) mailConfPut(w http.ResponseWriter, r *http.Request) (any, error) {
	var in TweakReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	err := s.saveValues(r, "mail", in.Values)
	s.audit(r, "mail.config", "", strings.Join(sortedKeys(in.Values), ","), err == nil)
	if err != nil {
		return nil, err
	}
	return s.mailConfGet(w, r)
}

func (s *Server) mailExtraGet(_ http.ResponseWriter, r *http.Request) (any, error) {
	var st rpc.MailConfStatus
	if err := s.agentCall(r, rpc.MMailConfStatus, rpc.Empty{}, &st); err != nil {
		return nil, err
	}
	extra := []mailconf.Param{}
	s.mailJSON(setMailExtra, &extra)
	rules := map[string]mailconf.OwnRules{}
	s.mailJSON(setMailRules, &rules)
	type stage struct {
		Stage string   `json:"stage"`
		Param string   `json:"param"`
		Begin []string `json:"begin"`
		Fixed []string `json:"fixed"` // the rules of the panel, in use now
		End   []string `json:"end"`
	}
	stages := []stage{}
	for _, x := range mailconf.Stages {
		own := rules[x[0]]
		v := stage{Stage: x[0], Param: x[1], Begin: append([]string{}, own.Begin...), End: append([]string{}, own.End...), Fixed: []string{}}
		for _, p := range st.Params {
			if p.Name == x[1] {
				for _, r := range strings.Split(p.Value, ",") {
					if r = strings.TrimSpace(r); r != "" {
						v.Fixed = append(v.Fixed, r)
					}
				}
			}
		}
		if n := len(v.Begin) + len(v.End); n <= len(v.Fixed) {
			v.Fixed = v.Fixed[len(v.Begin) : len(v.Fixed)-len(v.End)]
		}
		stages = append(stages, v)
	}
	return map[string]any{"version": st.Postfix, "params": st.Params, "known": st.Known, "clamd": st.Clamd != "", "extra": extra, "stages": stages,
		"rule_words": slices.Concat(mailconf.RuleWords, mailconf.RuleLists)}, nil
}

// swapSetting stores JSON settings and applies them, or keeps the old ones.
func (s *Server) swapSetting(ctx context.Context, values map[string]any) error {
	s.mail.mu.Lock()
	defer s.mail.mu.Unlock()
	keys, old, clean := []string{}, map[string]string{}, map[string]string{}
	for k, v := range values {
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		keys, old[k], clean[k] = append(keys, k), s.Store.Get(k, ""), string(b)
	}
	err := s.setAll(keys, clean)
	if err == nil {
		err = s.applyMailLocked(ctx, false)
	}
	if err != nil {
		if e := s.setAll(keys, old); e != nil {
			s.Log.Error("mail settings: could not go back", "err", e)
		}
	}
	return err
}

func (s *Server) mailExtraPut(w http.ResponseWriter, r *http.Request) (any, error) {
	var in MailExtraReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	names := []string{}
	for i, p := range in.Extra {
		p.Name, p.Value = strings.TrimSpace(p.Name), strings.TrimSpace(p.Value)
		if !mailconf.PostfixMayChange(p.Name) || slices.Contains(names, p.Name) {
			return nil, &apiError{Status: 400, Code: "mail_param", Field: p.Name}
		}
		if p.Value == "" || len(p.Value) > 1000 || strings.ContainsAny(p.Value, "\r\n") {
			return nil, badField("invalid_setting", p.Name)
		}
		in.Extra[i], names = p, append(names, p.Name)
	}
	if len(names) > 100 {
		return nil, limitReached("mail_params")
	}
	if bad := mailconf.CheckRules(in.Rules); bad != "" {
		return nil, &apiError{Status: 400, Code: "mail_rule", Field: "rules", Message: truncLog(bad)}
	}
	err := s.swapSetting(r.Context(), map[string]any{setMailExtra: append([]mailconf.Param{}, in.Extra...), setMailRules: in.Rules})
	s.audit(r, "mail.config", "advanced", strings.Join(names, ","), err == nil)
	if err != nil {
		return nil, err
	}
	return s.mailExtraGet(w, r)
}

var reRBLName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)

func (s *Server) mailRBLPut(w http.ResponseWriter, r *http.Request) (any, error) {
	var in MailRBLReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	in.Name, in.Zone, in.URL = strings.ToLower(strings.TrimSpace(in.Name)), strings.ToLower(strings.Trim(strings.TrimSpace(in.Zone), ".")), strings.TrimSpace(in.URL)
	if !reRBLName.MatchString(in.Name) {
		return nil, badField("invalid_name", "name")
	}
	l := []mailRBL{}
	s.mailJSON(setMailRBLs, &l)
	i := slices.IndexFunc(l, func(x mailRBL) bool { return x.Name == in.Name })
	switch {
	case i >= 0 && in.On != nil && in.Zone == "":
		l[i].On = *in.On
	case i >= 0:
		return nil, &apiError{Status: 409, Code: "name_taken", Field: "name"}
	default:
		if validate.Domain(in.Zone) != nil {
			return nil, badField("invalid_domain", "zone")
		}
		if in.URL != "" && !strings.HasPrefix(in.URL, "https://") && !strings.HasPrefix(in.URL, "http://") || len(in.URL) > 300 {
			return nil, badField("invalid_url", "url")
		}
		if len(l) >= 30 {
			return nil, limitReached("rbls")
		}
		l = append(l, mailRBL{in.Name, in.Zone, in.URL, in.On == nil || *in.On})
	}
	err := s.swapSetting(r.Context(), map[string]any{setMailRBLs: l})
	s.audit(r, "mail.config", "rbl "+in.Name, in.Zone, err == nil)
	if err != nil {
		return nil, err
	}
	return s.mailConfGet(w, r)
}

func (s *Server) mailRBLDelete(w http.ResponseWriter, r *http.Request) (any, error) {
	l, name := []mailRBL{}, chi.URLParam(r, "name")
	s.mailJSON(setMailRBLs, &l)
	i := slices.IndexFunc(l, func(x mailRBL) bool { return x.Name == name })
	if i < 0 {
		return nil, notFound()
	}
	err := s.swapSetting(r.Context(), map[string]any{setMailRBLs: slices.Delete(l, i, i+1)})
	s.audit(r, "mail.config", "rbl "+name, "deleted", err == nil)
	if err != nil {
		return nil, err
	}
	return s.mailConfGet(w, r)
}

func (s *Server) mailRefresh(_ http.ResponseWriter, r *http.Request) (any, error) {
	s.refreshKnown(r.Context(), true)
	err := s.applyMail(r.Context(), true)
	s.audit(r, "mail.config", "refresh", "", err == nil)
	return map[string]any{"ok": err == nil}, err
}

func (s *Server) mailSnapshot() mailSnapshot {
	c := mailSnapshot{Kind: "xpanel-mail-config", Values: map[string]string{}, RBLs: []mailRBL{}, Extra: []mailconf.Param{}}
	for k, t := range tweakByKey {
		if v := s.tweakStr(k); isMailSetting(k) && t.Kind != "secret" && v != t.Default {
			c.Values[k] = v
		}
	}
	s.mailJSON(setMailRBLs, &c.RBLs)
	s.mailJSON(setMailExtra, &c.Extra)
	s.mailJSON(setMailRules, &c.Rules)
	return c
}

func (s *Server) mailExport(http.ResponseWriter, *http.Request) (any, error) {
	return s.mailSnapshot(), nil
}

func (s *Server) mailCopyAdd(w http.ResponseWriter, r *http.Request) (any, error) {
	l := []mailCopy{}
	s.mailJSON(setMailCopy, &l)
	if len(l) >= maxMailCopy {
		return nil, limitReached("mail_copies")
	}
	now := s.Now()
	c := mailCopy{Name: now.UTC().Format("20060102-150405"), At: now.Unix(), Conf: s.mailSnapshot()}
	if slices.ContainsFunc(l, func(x mailCopy) bool { return x.Name == c.Name }) {
		return nil, conflict("name_taken")
	}
	if err := s.saveCopies(append([]mailCopy{c}, l...)); err != nil {
		return nil, err
	}
	s.audit(r, "mail.config", "copy "+c.Name, "saved", true)
	return s.mailConfGet(w, r)
}

func (s *Server) saveCopies(l []mailCopy) error {
	b, err := json.Marshal(l)
	if err != nil {
		return err
	}
	return s.Store.Set(setMailCopy, string(b))
}

func (s *Server) mailCopyDelete(w http.ResponseWriter, r *http.Request) (any, error) {
	l, name := []mailCopy{}, chi.URLParam(r, "name")
	s.mailJSON(setMailCopy, &l)
	n := len(l)
	if l = slices.DeleteFunc(l, func(x mailCopy) bool { return x.Name == name }); len(l) == n {
		return nil, notFound()
	}
	if err := s.saveCopies(l); err != nil {
		return nil, err
	}
	s.audit(r, "mail.config", "copy "+name, "deleted", true)
	return s.mailConfGet(w, r)
}

func (s *Server) mailRestore(w http.ResponseWriter, r *http.Request) (any, error) {
	var in MailCopyReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	var c mailSnapshot
	if in.Name != "" {
		l := []mailCopy{}
		s.mailJSON(setMailCopy, &l)
		i := slices.IndexFunc(l, func(x mailCopy) bool { return x.Name == in.Name })
		if i < 0 {
			return nil, notFound()
		}
		c = l[i].Conf
	} else if err := json.Unmarshal(in.Config, &c); err != nil || c.Kind != "xpanel-mail-config" {
		return nil, badField("mail_file", "config")
	}
	err := s.replaceMail(r, c)
	s.audit(r, "mail.config", "restore "+in.Name, "", err == nil)
	if err != nil {
		return nil, err
	}
	return s.mailConfGet(w, r)
}

func (s *Server) mailReset(w http.ResponseWriter, r *http.Request) (any, error) {
	err := s.replaceMail(r, mailSnapshot{})
	s.audit(r, "mail.config", "reset", "", err == nil)
	if err != nil {
		return nil, err
	}
	return s.mailConfGet(w, r)
}

// replaceMail makes a snapshot the configuration in use; the password of the
// smarthost stays.
func (s *Server) replaceMail(r *http.Request, c mailSnapshot) error {
	for k, v := range c.Values {
		if t, ok := tweakByKey[k]; !ok || !isMailSetting(k) || t.Kind == "secret" || !t.check(v) {
			return badField("invalid_setting", k)
		}
	}
	for _, x := range c.RBLs {
		if !reRBLName.MatchString(x.Name) || validate.Domain(x.Zone) != nil || len(x.URL) > 300 || x.URL != "" && !strings.HasPrefix(x.URL, "http") {
			return badField("mail_file", "rbls")
		}
	}
	for _, x := range c.Extra {
		if !mailconf.PostfixMayChange(x.Name) || strings.ContainsAny(x.Value, "\r\n") {
			return &apiError{Status: 400, Code: "mail_param", Field: x.Name}
		}
	}
	if bad := mailconf.CheckRules(c.Rules); bad != "" {
		return &apiError{Status: 400, Code: "mail_rule", Field: "rules", Message: truncLog(bad)}
	}
	s.mail.mu.Lock()
	defer s.mail.mu.Unlock()
	write := func(ctx context.Context, c mailSnapshot) error {
		rb, _ := json.Marshal(append([]mailRBL{}, c.RBLs...))
		ex, _ := json.Marshal(append([]mailconf.Param{}, c.Extra...))
		ru, _ := json.Marshal(c.Rules)
		return s.Store.Tx(ctx, func(tx *sql.Tx) error {
			for k, t := range tweakByKey {
				if isMailSetting(k) && t.Kind != "secret" {
					if _, err := tx.ExecContext(ctx, `DELETE FROM settings WHERE key=?`, k); err != nil {
						return err
					}
				}
			}
			set := map[string]string{setMailRBLs: string(rb), setMailExtra: string(ex), setMailRules: string(ru)}
			for k, v := range c.Values {
				set[k] = v
			}
			for k, v := range set {
				if _, err := tx.ExecContext(ctx, `INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, k, v); err != nil {
					return err
				}
			}
			return nil
		})
	}
	old := s.mailSnapshot()
	if err := write(r.Context(), c); err != nil {
		return err
	}
	if err := s.applyMailLocked(r.Context(), false); err != nil {
		uctx, cancel := undoCtx(r.Context())
		defer cancel()
		if e := write(uctx, old); e != nil {
			s.Log.Error("mail settings: could not go back", "err", e)
		}
		return err
	}
	s.enqueue(r, jobMailSpam)
	s.enqueue(r, jobMailSPF)
	return nil
}

// ---- jobs over every account ---------------------------------------------------------------

func (s *Server) runMailSpamAll(ctx context.Context, _ *jobs.Job) (any, error) {
	ids, err := store.Select[struct {
		ID int64 `db:"user_id"`
	}](ctx, s.Store.R, `SELECT user_id FROM mail_spam`)
	if err != nil {
		return nil, err
	}
	for _, x := range ids {
		if u, err := s.userByID(ctx, x.ID); err == nil {
			s.resyncSpam(ctx, &u)
		}
	}
	return map[string]any{"accounts": len(ids)}, nil
}

// spfIncludes are the hosts every SPF record names besides this server.
func (s *Server) spfIncludes(ctx context.Context) []string {
	out := s.tweakList("mc_spf_include")
	host := s.tweakStr("mc_smarthost")
	if host == "" || !s.tweakOn("mc_spf_auto") || strings.HasPrefix(host, "[") {
		return out
	}
	host, _, _ = strings.Cut(strings.ToLower(host), ":")
	for d := host; strings.Contains(d, "."); _, d, _ = strings.Cut(d, ".") {
		cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		txt, err := lookupTXT(cctx, d)
		cancel()
		if err == nil && slices.ContainsFunc(txt, func(t string) bool { return strings.HasPrefix(strings.ToLower(t), "v=spf1") }) {
			if !slices.Contains(out, d) {
				out = append(out, d)
			}
			break
		}
	}
	return out
}

// withIncludes puts the includes into an SPF record and takes old ones out.
func withIncludes(rec string, old, now []string) string {
	if in, ok := strings.CutPrefix(rec, `"`); ok && strings.HasSuffix(in, `"`) { // as DNS writes it
		if in = strings.TrimSuffix(in, `"`); strings.Contains(in, `"`) {
			in = strings.ReplaceAll(in, `" "`, "") // a long record in parts
		}
		if next := withIncludes(in, old, now); next != in {
			return quoteTXT(next)
		}
		return rec
	}
	f := strings.Fields(rec)
	if len(f) == 0 || !strings.EqualFold(f[0], "v=spf1") {
		return rec
	}
	f = slices.DeleteFunc(f, func(x string) bool {
		d, ok := strings.CutPrefix(strings.ToLower(strings.TrimPrefix(x, "+")), "include:")
		return ok && slices.Contains(old, d) && !slices.Contains(now, d)
	})
	at := slices.IndexFunc(f, func(x string) bool {
		x = strings.ToLower(x)
		return strings.HasSuffix(x, "all") && len(x) <= 4 || strings.HasPrefix(x, "redirect=")
	})
	if at < 0 {
		at = len(f)
	}
	for _, d := range now {
		if !slices.ContainsFunc(f, func(x string) bool { return strings.EqualFold(strings.TrimPrefix(x, "+"), "include:"+d) }) {
			f = slices.Insert(f, at, "+include:"+d)
			at++
		}
	}
	return strings.Join(f, " ")
}

// quoteTXT writes a text in parts of at most 255 characters.
func quoteTXT(v string) string {
	parts := []string{}
	for len(v) > 255 {
		parts, v = append(parts, `"`+v[:255]+`"`), v[255:]
	}
	return strings.Join(append(parts, `"`+v+`"`), " ")
}

func (s *Server) runMailSPF(ctx context.Context, _ *jobs.Job) (any, error) {
	old, now := lines(s.Store.Get(setMailSPF, "")), s.spfIncludes(ctx)
	if slices.Equal(old, now) {
		return map[string]any{"changed": false}, nil
	}
	users, err := store.Select[store.User](ctx, s.Store.R, userSelect+` WHERE u.system_user=1`)
	if err != nil {
		return nil, err
	}
	failed := []string{}
	for i := range users {
		for _, w := range s.eachZone(ctx, &users[i], func(sets map[[2]string][]string) map[[2]string][]string {
			out := map[[2]string][]string{}
			for k, recs := range sets {
				if k[1] != "TXT" {
					continue
				}
				next := slices.Clone(recs)
				for i, x := range next {
					next[i] = withIncludes(x, old, now)
				}
				if !slices.Equal(next, recs) {
					out[k] = next
				}
			}
			return out
		}) {
			failed = append(failed, w.Detail)
		}
	}
	if err := s.Store.Set(setMailSPF, strings.Join(now, "\n")); err != nil {
		return nil, err
	}
	return map[string]any{"changed": true, "failed": failed}, nil
}

// ---- greylisting -----------------------------------------------------------------------------

// knownProviders publish their sending networks in SPF records.
var knownProviders = [][2]string{{"Google", "_spf.google.com"}, {"Microsoft 365", "spf.protection.outlook.com"}, {"Outlook.com", "outlook.com"}, {"Yahoo", "_spf.mail.yahoo.com"},
	{"Apple iCloud", "icloud.com"}, {"Zoho", "zoho.com"}, {"Amazon SES", "amazonses.com"}, {"Mailchimp", "servers.mcsv.net"}, {"SendGrid", "sendgrid.net"}, {"Proton", "_spf.protonmail.ch"}, {"GMX", "gmx.net"}, {"Yandex", "_spf.yandex.net"}}

func knownNames() []string {
	out := []string{}
	for _, p := range knownProviders {
		out = append(out, strings.ReplaceAll(p[0], " ", "_"))
	}
	return out
}

type knownNet struct {
	Name string   `json:"name"`
	Nets []string `json:"nets"`
	At   int64    `json:"at"`
}

// knownNets are the networks of the providers that are switched on.
func (s *Server) knownNets() []string {
	l, on, out := []knownNet{}, s.tweakList("mg_known"), []string{}
	s.mailJSON(setGreyNets, &l)
	for _, p := range l {
		if slices.Contains(on, p.Name) {
			out = append(out, p.Nets...)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// refreshKnown reads the networks of the providers from DNS, once a day.
func (s *Server) refreshKnown(ctx context.Context, now bool) {
	if s.Cfg.Dev {
		return
	}
	l := []knownNet{}
	s.mailJSON(setGreyNets, &l)
	changed := false
	for i, p := range knownProviders {
		name := knownNames()[i]
		if !slices.Contains(s.tweakList("mg_known"), name) {
			continue
		}
		at := slices.IndexFunc(l, func(x knownNet) bool { return x.Name == name })
		if at >= 0 && s.Now().Unix()-l[at].At < map[bool]int64{true: 60, false: 86400}[now] {
			continue
		}
		cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		left := 30
		nets := spfNets(cctx, p[1], &left)
		cancel()
		if len(nets) == 0 {
			continue // no answer: the last list stays
		}
		if at < 0 {
			l = append(l, knownNet{})
			at = len(l) - 1
		}
		l[at], changed = knownNet{name, nets, s.Now().Unix()}, true
	}
	if !changed {
		return
	}
	b, err := json.Marshal(l)
	if err == nil {
		err = s.Store.Set(setGreyNets, string(b))
	}
	if err != nil {
		s.Log.Warn("provider networks", "err", err)
	}
}

// spfNets collects the addresses an SPF record allows.
func spfNets(ctx context.Context, domain string, left *int) []string {
	if *left--; *left < 0 {
		return nil
	}
	txt, err := lookupTXT(ctx, domain)
	if err != nil {
		return nil
	}
	out := []string{}
	for _, t := range txt {
		f := strings.Fields(t)
		if len(f) == 0 || !strings.EqualFold(f[0], "v=spf1") {
			continue
		}
		for _, x := range f[1:] {
			x = strings.TrimPrefix(strings.ToLower(x), "+")
			switch k, v, _ := strings.Cut(strings.Replace(x, "redirect=", "redirect:", 1), ":"); k {
			case "ip4", "ip6":
				if n, err := mailconf.Net(v); err == nil && !tooWide(n) {
					out = append(out, n)
				}
			case "include", "redirect":
				if !strings.Contains(v, "%") {
					out = append(out, spfNets(ctx, v, left)...)
				}
			}
		}
	}
	return out
}

func tooWide(n string) bool {
	_, bits, ok := strings.Cut(n, "/")
	b, _ := strconv.Atoi(bits)
	return ok && (strings.Contains(n, ":") && b < 24 || !strings.Contains(n, ":") && b < 10)
}

func (s *Server) greyGet(http.ResponseWriter, *http.Request) (any, error) {
	l, out := []knownNet{}, []map[string]any{}
	s.mailJSON(setGreyNets, &l)
	on := s.tweakList("mg_known")
	for i, p := range knownProviders {
		name := knownNames()[i]
		x := map[string]any{"id": name, "name": p[0], "trusted": slices.Contains(on, name), "nets": []string{}, "at": int64(0)}
		if at := slices.IndexFunc(l, func(k knownNet) bool { return k.Name == name }); at >= 0 {
			x["nets"], x["at"] = l[at].Nets, l[at].At
		}
		out = append(out, x)
	}
	return map[string]any{"settings": s.tweakItems("grey"), "providers": out}, nil
}

func (s *Server) greyPut(w http.ResponseWriter, r *http.Request) (any, error) {
	var in TweakReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	err := s.saveValues(r, "grey", in.Values)
	s.audit(r, "mail.greylisting", "", strings.Join(sortedKeys(in.Values), ","), err == nil)
	if err != nil {
		return nil, err
	}
	return s.greyGet(w, r)
}

func (s *Server) mailRefused(_ http.ResponseWriter, r *http.Request) (any, error) {
	var out rpc.MailRefusedResult
	if err := s.agentCall(r, rpc.MMailRefused, rpc.MailRefusedReq{Delayed: r.URL.Query().Get("delayed") == "1"}, &out); err != nil {
		return nil, err
	}
	if out.Entries == nil {
		out.Entries = []mailx.Refused{}
	}
	return out, nil
}

// mailTick runs with the housekeeping.
func (s *Server) mailTick(ctx context.Context) {
	if !s.featureOn("mail") {
		return
	}
	s.refreshKnown(ctx, false)
	if err := s.applyMail(ctx, false); err != nil {
		s.Log.Warn("mail settings", "err", err)
	}
}
