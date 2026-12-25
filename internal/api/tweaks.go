// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/certs"
	"github.com/xmarthost/x-panel/internal/store"
	"github.com/xmarthost/x-panel/internal/validate"
)

// Tweak Settings: the catalogue and the places a setting acts on. Every
// entry changes something; a setting without a function is not listed.

// tweak is one entry. With Off the value may be empty: no limit, or switched off.
type tweak struct {
	Key     string   `json:"key"`
	Kind    string   `json:"kind"`         // bool | int | enum | string | list | secret
	Of      string   `json:"of,omitempty"` // what a text or an entry of a list is (mailconf.go checkOne)
	Page    string   `json:"-"`            // "" = Tweak Settings, mail, grey
	Default string   `json:"default"`
	Min     int      `json:"min,omitempty"`
	Max     int      `json:"max,omitempty"`
	Unit    string   `json:"unit,omitempty"`
	Off     string   `json:"off,omitempty"` // text key of the empty value: unlimited | disabled | all | none | never
	Options []string `json:"options,omitempty"`
	Group   string   `json:"group"`
}

// toolFeatures are optional tools an administrator can switch off for the
// whole server. Unlike gatedFeatures they need no install profile: switching
// one off hides it and refuses its API.
var toolFeatures = []string{"visitors", "email_routing", "boxtrapper", "encryption", "calendars", "ssh_keys",
	"site_publisher", "images", "pg_browser", "cloudflare", "leech_protection", "mailing_lists", "spam_filter", "greylisting"}

var featureGroup = map[string]string{"email_routing": "mail", "boxtrapper": "mail", "encryption": "mail", "calendars": "mail", "mailing_lists": "mail",
	"spam_filter": "mail", "greylisting": "mail", "visitors": "stats", "leech_protection": "security", "ssh_keys": "security"}

var bwLevels = []int64{70, 75, 80, 85, 90, 95, 97, 98, 99}

var tweakCatalogue = func() []tweak {
	on := func(g, k string) tweak { return tweak{Key: k, Kind: "bool", Default: "1", Group: g} }
	off := func(g, k string) tweak { return tweak{Key: k, Kind: "bool", Default: "0", Group: g} }
	num := func(g, k, def, unit, none string, lo, hi int) tweak {
		return tweak{Key: k, Kind: "int", Default: def, Unit: unit, Off: none, Min: lo, Max: hi, Group: g}
	}
	t := []tweak{
		num("display", "accounts_per_page", "30", "", "all", 5, 500),
		{Key: "default_lang", Kind: "enum", Default: "en", Options: []string{"en", "tr"}, Group: "display"},

		off("domains", "hostname_subdomains"),
		off("domains", "domains_across_accounts"),
		on("domains", "allow_remote_domains"),
		on("domains", "allow_unregistered_domains"),
		on("domains", "block_common_domains"),
		on("domains", "new_dkim"),
		on("domains", "new_spf"),
		on("domains", "new_dmarc"),
		off("domains", "docroot_public_only"),
		on("domains", "share_docroot_default"),

		num("logging", "obsx_ret_audit_days", "180", "days", "", 7, 3650),
		num("logging", "events_retention_days", "90", "days", "", 1, 3650),
		num("logging", "obsx_ret_incidents_days", "365", "days", "", 7, 3650),

		tweak{Key: "webmail_app", Kind: "enum", Default: "installed", Options: []string{"installed", roundcubeID}, Group: "mail"},
		num("mail", "mailbox_quota_default", "", "mb", "package", 1, 1<<30),
		num("mail", "mail_queue_page_size", "500", "", "", 50, 5000),
		num("mail", "mail_hourly_domain", "", "", "unlimited", 1, 1000000),
		num("mail", "mail_hourly_percent", "125", "percent", "", 100, 10000),
		num("mail", "mail_message_mb", "50", "mb", "", 1, 2000),
		num("mail", "mail_queue_days", "5", "days", "", 1, 100),
		num("mail", "mail_retry_minutes", "5", "minutes", "", 1, 1440),

		on("notifications", "notify_quota"),
		num("notifications", "quota_warn_percent", "80", "percent", "disabled", 1, 100),
		off("notifications", "quota_warn_admin"),
		num("notifications", "quota_critical_percent", "90", "percent", "disabled", 1, 100),
		on("notifications", "quota_critical_admin"),
		num("notifications", "quota_full_percent", "98", "percent", "disabled", 1, 100),
		on("notifications", "quota_full_admin"),
		on("notifications", "notify_bandwidth"),
	}
	for _, l := range bwLevels {
		d := off
		if l == 80 {
			d = on
		}
		t = append(t, d("notifications", "bandwidth_warn_"+strconv.FormatInt(l, 10)))
	}
	t = append(t,
		on("notifications", "notify_certificates"),

		num("packages", "pkg_mail_quota_mb", "1024", "mb", "unlimited", 1, 1<<30),
		num("packages", "pkg_disk_mb", "10240", "mb", "unlimited", 1, 1<<30),
		num("packages", "pkg_bandwidth_mb", "1048576", "mb", "unlimited", 1, 1<<30),

		tweak{Key: "logout_url", Kind: "string", Default: "", Off: "none", Max: 500, Group: "redirection"},

		on("security", "login_autocomplete"),
		tweak{Key: "session_ip_check", Kind: "enum", Default: "strict", Options: []string{"disabled", "loose", "strict"}, Group: "security"},
		num("security", "session_idle_hours", "24", "hours", "", 1, 720),
		num("security", "session_max_days", "30", "days", "", 1, 365),
		tweak{Key: "ssl_key_type", Kind: "enum", Default: certs.KeyTypes[0], Options: certs.KeyTypes, Group: "security"},
		num("security", "leech_sweep_minutes", "10", "minutes", "", 5, 1440),

		on("stats", "bandwidth_enforce"),
		on("stats", "stats_awstats"),
		on("stats", "stats_webalizer"),
		on("stats", "stats_def_awstats"),
		on("stats", "stats_def_webalizer"),
		on("stats", "stats_users_choose"),
		num("stats", "stats_hours", "20", "hours", "", 1, 720),
		num("stats", "bandwidth_minutes", "15", "minutes", "", 5, 1440),
		on("stats", "stats_archive"),
		on("stats", "stats_drop_previous"),
		num("stats", "stats_retention_days", "", "days", "never", 1, 999),
		num("stats", "obsx_ret_bandwidth_days", "400", "days", "", 31, 3650),

		num("status", "load_threshold", "", "", "cpus", 1, 1024),

		tweak{Key: "account_login_access", Kind: "enum", Default: "root_owner_user", Options: []string{"root_owner_user", "owner_user", "user"}, Group: "system"},
		on("system", "allow_ssl_install"),
		on("system", "reset_password"),
		on("system", "reset_password_sub"),
		num("system", "trash_days", "", "days", "disabled", 1, 365),
		num("system", "obsx_eval_interval_min", "5", "minutes", "", 1, 60),
	)
	for _, f := range toolFeatures {
		g := featureGroup[f]
		if g == "" {
			g = "software"
		}
		t = append(t, on(g, "feature_"+f))
	}
	order := map[string]int{}
	for i, g := range []string{"display", "domains", "logging", "mail", "notifications", "packages", "redirection", "security", "software", "stats", "status", "system"} {
		order[g] = i
	}
	slices.SortStableFunc(t, func(a, b tweak) int { return order[a.Group] - order[b.Group] })
	return t
}()

var tweakByKey = func() map[string]tweak {
	m := map[string]tweak{}
	for _, t := range slices.Concat(tweakCatalogue, mailCatalogue, svcCatalogue) {
		m[t.Key] = t
	}
	return m
}()

func (t tweak) check(v string) bool {
	if v == "" {
		return t.Off != ""
	}
	switch t.Kind {
	case "bool":
		return v == "0" || v == "1"
	case "int":
		n, err := strconv.Atoi(v)
		return err == nil && n >= t.Min && n <= t.Max
	case "enum":
		return slices.Contains(t.Options, v) || t.Key == "default_lang" && v != "" && validate.Lang(v) == nil
	case "secret":
		return len(v) <= t.Max && !strings.ContainsAny(v, "\r\n\x00")
	case "list":
		l := lines(v)
		return len(l) <= t.Max && !slices.ContainsFunc(l, func(x string) bool { return !checkOne(t.Of, x) })
	}
	if t.Of != "" {
		return len(v) <= t.Max && checkOne(t.Of, v)
	}
	if t.Key == "logout_url" {
		x, err := url.Parse(v)
		return err == nil && len(v) <= t.Max && (x.Scheme == "https" || x.Scheme == "http") && x.Host != "" && x.User == nil
	}
	return false
}

// tweakStr is the value in use; a stored one that is not allowed any more
// counts as the default. It reads through the read pool: rules ask for
// settings inside a transaction, which holds the only write connection.
func (s *Server) tweakStr(key string) string {
	t := tweakByKey[key]
	var v string
	if s.Store.R.QueryRow(`SELECT value FROM settings WHERE key=?`, key).Scan(&v) == nil && t.check(v) {
		return v
	}
	return t.Default
}

func (s *Server) tweakOn(key string) bool { return s.tweakStr(key) == "1" }

// tweakInt: def when the setting is empty.
func (s *Server) tweakInt(key string, def int) int {
	if n, err := strconv.Atoi(s.tweakStr(key)); err == nil {
		return n
	}
	return def
}

type tweakItem struct {
	tweak
	Value string `json:"value"`
}

func (s *Server) tweakItems(page string) []tweakItem {
	out := []tweakItem{}
	for _, t := range slices.Concat(tweakCatalogue, mailCatalogue, svcCatalogue) {
		if t.Page == page {
			out = append(out, tweakItem{tweak: t, Value: s.tweakStr(t.Key)})
		}
	}
	return out
}

func (s *Server) tweakGet(http.ResponseWriter, *http.Request) (any, error) {
	return map[string]any{"settings": s.tweakItems("")}, nil
}

// uiDefaults are the values forms start with (/auth/me).
func (s *Server) uiDefaults(role string) map[string]any {
	size := func(k string) int64 { return int64(s.tweakInt(k, int(Unlimited))) }
	out := map[string]any{"share_docroot": s.tweakOn("share_docroot_default"), "mailbox_quota_mb": s.tweakInt("mailbox_quota_default", 0),
		"ssl_install": s.tweakOn("allow_ssl_install"), "docroot_public_only": s.tweakOn("docroot_public_only")}
	if role != "user" {
		out["accounts_per_page"] = s.tweakInt("accounts_per_page", 0)
		out["package"] = map[string]int64{"disk_mb": size("pkg_disk_mb"), "bandwidth_mb": size("pkg_bandwidth_mb"), "mail_quota_mb": size("pkg_mail_quota_mb")}
		out["load_threshold"] = s.tweakInt("load_threshold", 0)
		out["new_dmarc"] = s.tweakOn("new_dmarc")
	}
	return out
}

// ---- domains ------------------------------------------------------------------------

// commonDomains are names an account could use to catch other people's mail
// and logins on this server.
var commonDomains = map[string]bool{"gmail.com": true, "googlemail.com": true, "google.com": true, "yahoo.com": true, "yahoo.co.uk": true, "ymail.com": true,
	"outlook.com": true, "hotmail.com": true, "hotmail.co.uk": true, "live.com": true, "msn.com": true, "microsoft.com": true, "office.com": true, "office365.com": true,
	"icloud.com": true, "me.com": true, "mac.com": true, "apple.com": true, "aol.com": true, "gmx.com": true, "gmx.de": true, "gmx.net": true, "web.de": true,
	"proton.me": true, "protonmail.com": true, "zoho.com": true, "yandex.com": true, "yandex.ru": true, "mail.ru": true, "qq.com": true, "163.com": true,
	"facebook.com": true, "instagram.com": true, "whatsapp.com": true, "x.com": true, "twitter.com": true, "linkedin.com": true, "youtube.com": true,
	"amazon.com": true, "paypal.com": true, "ebay.com": true, "netflix.com": true, "github.com": true, "cloudflare.com": true}

// checkNewDomain applies the settings for domains an account adds itself.
func (s *Server) checkNewDomain(ctx context.Context, name string) error {
	if s.tweakOn("block_common_domains") {
		for d := name; d != ""; {
			if commonDomains[d] {
				return &apiError{Status: 403, Code: "domain_common", Field: "name"}
			}
			_, d, _ = strings.Cut(d, ".")
		}
	}
	remote, unregistered := s.tweakOn("allow_remote_domains"), s.tweakOn("allow_unregistered_domains")
	if remote && unregistered {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	ns, err := lookupNS(ctx, name)
	if len(ns) == 0 {
		var de *net.DNSError
		if errors.As(err, &de) && !de.IsNotFound {
			return &apiError{Status: 503, Code: "dns_lookup_failed", Field: "name"}
		}
		if !unregistered {
			return &apiError{Status: 403, Code: "domain_unregistered", Field: "name"}
		}
		return nil
	}
	if remote {
		return nil
	}
	here := append([]string{s.serverIP()}, s.ipSetting(setDNSIPs)...)
	own := s.nameservers()
	for _, n := range ns {
		h := strings.ToLower(strings.TrimSuffix(n.Host, "."))
		if slices.Contains(own, h) {
			return nil
		}
		ips, _ := lookupHost(ctx, h)
		for _, ip := range ips {
			if slices.Contains(here, ip) {
				return nil
			}
		}
	}
	return &apiError{Status: 403, Code: "domain_remote", Field: "name"}
}

// publicOnly refuses a document root outside public_html when the setting says so.
func (s *Server) publicOnly(docroot string) error {
	if s.tweakOn("docroot_public_only") && docroot != "public_html" && !strings.HasPrefix(docroot, "public_html/") {
		return badField("docroot_not_public", "docroot")
	}
	return nil
}

// newZoneRecords leaves out the mail records the settings switch off.
func (s *Server) newZoneRecords(zone string, recs []rpc.DNSRecord, dmarc bool) []rpc.DNSRecord {
	spf, dkim := s.tweakOn("new_spf"), s.tweakOn("new_dkim")
	if inc := lines(s.Store.Get(setMailSPF, "")); len(inc) > 0 {
		for i, r := range recs {
			if r.Type == "TXT" && strings.Contains(r.Content, "v=spf1") {
				recs[i].Content = withIncludes(r.Content, nil, inc)
			}
		}
	}
	return slices.DeleteFunc(recs, func(r rpc.DNSRecord) bool {
		return r.Type == "TXT" && (!dmarc && r.Name == "_dmarc."+zone || !spf && strings.Contains(r.Content, "v=spf1") || !dkim && strings.HasSuffix(r.Name, "._domainkey."+zone))
	})
}

// ---- sessions -----------------------------------------------------------------------

// sessionIdle is how long a session may be unused, in seconds.
func (s *Server) sessionIdle() int64 { return int64(s.tweakInt("session_idle_hours", 24)) * 3600 }

// sameNetwork compares the address of a session with the one of a request.
// IPv6 devices change the last half of their address every day by themselves,
// so there the network counts in both modes.
func sameNetwork(mode, a, b string) bool {
	if mode == "disabled" || a == b {
		return true
	}
	x, err := netip.ParseAddr(a)
	y, err2 := netip.ParseAddr(b)
	if err != nil || err2 != nil {
		return false
	}
	x, y = x.Unmap(), y.Unmap()
	if x.Is4() != y.Is4() || mode != "loose" && x.Is4() {
		return x == y
	}
	bits := 24
	if x.Is6() {
		bits = 64
	}
	p, err := x.Prefix(bits)
	return err == nil && p.Contains(y)
}

// mayEnter: who may open an account without its password.
func (s *Server) mayEnter(by, u *store.User) bool {
	switch s.tweakStr("account_login_access") {
	case "user":
		return false
	case "owner_user":
		if u.OwnerID == nil || *u.OwnerID == 0 { // nobody else owns it
			return by.Role == "admin"
		}
		return *u.OwnerID == by.ID
	}
	return true
}

// ---- notices ------------------------------------------------------------------------

type noticeLevel struct {
	percent int64
	admin   bool
}

func (s *Server) quotaLevels() []noticeLevel {
	out := []noticeLevel{}
	for _, k := range []string{"warn", "critical", "full"} {
		if n := s.tweakInt("quota_"+k+"_percent", 0); n > 0 {
			out = append(out, noticeLevel{int64(n), s.tweakOn("quota_" + k + "_admin")})
		}
	}
	slices.SortFunc(out, func(a, b noticeLevel) int { return int(a.percent - b.percent) })
	return out
}

func (s *Server) bandwidthLevels() []noticeLevel {
	out := []noticeLevel{}
	for _, l := range bwLevels {
		if s.tweakOn("bandwidth_warn_" + strconv.FormatInt(l, 10)) {
			out = append(out, noticeLevel{percent: l})
		}
	}
	return out
}

// noticeAdmin tells the owner of an account (the reseller, else the server contact).
func (s *Server) noticeAdmin(ctx context.Context, u *store.User, kind, subject, text string) {
	if u.OwnerID != nil {
		if o, err := s.userByID(ctx, *u.OwnerID); err == nil && o.Role == "reseller" && validate.Email(o.Email) == nil {
			if err := s.panelMail(o.Email, "["+s.Cfg.Hostname+"] "+u.Username+": "+subject, text); err != nil {
				s.Log.Warn("notice to the owner", "user", u.Username, "err", err)
			}
			return
		}
	}
	s.noticeServer(ctx, "account_"+kind, u.Username+": "+subject, text)
}

// ---- trash --------------------------------------------------------------------------

func (s *Server) trashSweep(ctx context.Context) {
	days := s.tweakInt("trash_days", 0)
	if days == 0 {
		return
	}
	users, err := store.Select[store.User](ctx, s.Store.R, userSelect+` WHERE u.system_user=1 AND u.status='active'`)
	if err != nil {
		s.Log.Warn("trash", "err", err)
		return
	}
	for _, u := range users {
		if ctx.Err() != nil {
			return
		}
		if err := s.agentCallCtx(ctx, rpc.MFiles, rpc.FileOp{User: u.Username, Op: "expire_trash", Path: ".trash", Length: int64(days)}, nil); err != nil {
			s.Log.Warn("trash", "user", u.Username, "err", err)
		}
	}
}
