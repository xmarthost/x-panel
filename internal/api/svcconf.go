// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/netip"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/certs"
	"github.com/xmarthost/x-panel/internal/rbac"
	"github.com/xmarthost/x-panel/internal/store"
	"github.com/xmarthost/x-panel/internal/svcconf"
)

// Service Configuration: web servers, FTP, mailbox server, the panel's own
// ports, log rotation. Like the mail settings these are tweaks with a page of
// their own; the agent gets the whole configuration of a service.

const (
	svcOff  = "disabled"
	setSvc  = "svc_" // svc_ftp, svc_dns: "off" while the administrator has switched the server off
	pageWeb = "web"
)

type svcState struct {
	mu   sync.Mutex
	last map[string]string // hash of what the agent has, by method
}

var defaultIndex = svcconf.DefaultWeb().Index

var svcCatalogue = func() []tweak {
	b := func(p, g, k, def string) tweak { return tweak{Key: k, Kind: "bool", Default: def, Group: g, Page: p} }
	num := func(p, g, k, def, unit, none string, lo, hi int) tweak {
		return tweak{Key: k, Kind: "int", Default: def, Unit: unit, Off: none, Min: lo, Max: hi, Group: g, Page: p}
	}
	enum := func(p, g, k, def string, o ...string) tweak {
		return tweak{Key: k, Kind: "enum", Default: def, Options: o, Group: g, Page: p}
	}
	ciphers := func(p, g, k, of string) tweak {
		return tweak{Key: k, Kind: "string", Off: "builtin", Of: of, Max: 2000, Group: g, Page: p}
	}
	l := svcconf.DefaultLogs
	return []tweak{
		ciphers(pageWeb, "web", "wa_ciphers", "ciphers"),
		enum(pageWeb, "web", "wa_min_tls", "1.2", "1.2", "1.3"),
		b(pageWeb, "web", "wa_stapling", "0"),
		b(pageWeb, "web", "wa_status", "1"),
		enum(pageWeb, "web", "wa_log", "warn", "emerg", "alert", "crit", "error", "warn", "notice", "info", "debug"),
		enum(pageWeb, "web", "wa_signature", "off", "email", "off", "on"),
		enum(pageWeb, "web", "wa_tokens", "prod", "full", "min", "os", "prod"),
		enum(pageWeb, "web", "wa_etag", "mtime_size", "all", "mtime", "mtime_size", "none", "size"),
		num(pageWeb, "web", "wa_start", "3", "", "", 1, 1000),
		num(pageWeb, "web", "wa_min_spare", "75", "", "", 1, 100000),
		num(pageWeb, "web", "wa_max_spare", "250", "", "", 26, 200000),
		num(pageWeb, "web", "wa_server_limit", "16", "", "", 1, 2000),
		num(pageWeb, "web", "wa_workers", "400", "", "", 25, 50000),
		num(pageWeb, "web", "wa_per_child", "10000", "", "unlimited", 1, 10000000),
		b(pageWeb, "web", "wa_keepalive", "1"),
		num(pageWeb, "web", "wa_keepalive_timeout", "65", "seconds", "", 1, 3600),
		num(pageWeb, "web", "wa_keepalive_requests", "1000", "", "unlimited", 1, 10000000),
		num(pageWeb, "web", "wa_timeout", "300", "seconds", "", 3, 604800),

		{Key: "wi_index", Kind: "list", Of: "index", Max: 40, Default: strings.Join(defaultIndex, "\n"), Group: "web", Page: "web_index"},
		{Key: "wr_reserved", Kind: "list", Of: "ip", Off: "empty", Max: 1000, Group: "web", Page: "web_ips"},
		num("web_memory", "web", "wm_php_soft", "85", "percent", "unlimited", 5, 100),
		num("web_memory", "web", "wm_php_max", "92", "percent", "unlimited", 5, 100),
		num("web_memory", "web", "wm_apache_max", "", "percent", "unlimited", 5, 100),

		b("web_logs", "logs", "wl_access", "1"),
		b("web_logs", "logs", "wl_error", "1"),
		b("web_logs", "logs", "wl_apache_error", "1"),
		num("web_logs", "logs", "wl_days", strconv.Itoa(l.Days), "days", "", 1, 3650),
		{Key: "lr_skip", Kind: "list", Of: "log", Off: "empty", Max: 200, Group: "logs", Page: "logs"},
		num("logs", "logs", "lr_size", strconv.Itoa(l.SizeMB), "mb", "", 1, 100000),
		num("logs", "logs", "lr_keep", strconv.Itoa(l.Keep), "", "", 1, 1000),

		enum("ftp", "ftp", "ft_tls", "control", "off", "optional", "control", "full"),
		ciphers("ftp", "ftp", "ft_ciphers", "ciphers"),
		b("ftp", "ftp", "ft_anonymous", "1"),
		b("ftp", "ftp", "ft_uploads", "1"),
		num("ftp", "ftp", "ft_max_load", "4", "", "", 1, 1000),
		num("ftp", "ftp", "ft_idle", "15", "minutes", "", 1, 1440),
		num("ftp", "ftp", "ft_clients", "50", "", "", 1, 100000),
		num("ftp", "ftp", "ft_per_ip", "8", "", "", 1, 100000),
		b("ftp", "ftp", "ft_broken", "0"),

		b("mailbox", "mailbox", "dv_imap", "1"),
		b("mailbox", "mailbox", "dv_pop3", "1"),
		b("mailbox", "mailbox", "dv_ipv6", "1"),
		b("mailbox", "mailbox", "dv_plain", "0"),
		ciphers("mailbox", "mailbox", "dv_ciphers", "ciphers"),
		enum("mailbox", "mailbox", "dv_min_tls", "1.2", "1.0", "1.1", "1.2", "1.3"),
		b("mailbox", "mailbox", "dv_sni", "1"),
		num("mailbox", "mailbox", "dv_mail_procs", "512", "", "", 1, 100000),
		num("mailbox", "mailbox", "dv_mail_mb", "512", "mb", "", 64, 65536),
		num("mailbox", "mailbox", "dv_imap_per_ip", "20", "", "", 1, 10000),
		num("mailbox", "mailbox", "dv_idle_notify", "24", "minutes", "", 1, 29),
		num("mailbox", "mailbox", "dv_pop3_per_ip", "3", "", "", 1, 10000),
		num("mailbox", "mailbox", "dv_spare_auth", "2", "", "", 0, 1000),
		num("mailbox", "mailbox", "dv_auth_procs", "500", "", "", 1, 100000),
		num("mailbox", "mailbox", "dv_auth_mb", "128", "mb", "", 32, 65536),
		num("mailbox", "mailbox", "dv_hibernate", "30", "seconds", "disabled", 1, 86400),
		num("mailbox", "mailbox", "dv_cache_mb", "1", "mb", "disabled", 1, 4096),
		num("mailbox", "mailbox", "dv_cache_ok", "3600", "seconds", "", 1, 604800),
		num("mailbox", "mailbox", "dv_cache_fail", "3600", "seconds", "", 0, 604800),
		b("mailbox", "mailbox", "dv_new_process", "1"),
		num("mailbox", "mailbox", "dv_other_mb", "2048", "mb", "", 128, 65536),
		num("mailbox", "mailbox", "dv_idle_check", "30", "seconds", "", 1, 1800),
		b("mailbox", "mailbox", "dv_trash_counts", "1"),
		num("mailbox", "mailbox", "dv_compress", "", "", "disabled", 1, 9),
		num("mailbox", "mailbox", "dv_trash_days", "", "days", "never", 1, 3650),
		num("mailbox", "mailbox", "dv_spam_days", "", "days", "never", 1, 3650),
		enum("mailbox", "mailbox", "dv_quota_full", "bounce", "bounce", "defer"),
		num("mailbox", "mailbox", "dv_lmtp_min", "0", "", "", 0, 1000),
		num("mailbox", "mailbox", "dv_lmtp_procs", "500", "", "", 1, 100000),
		num("mailbox", "mailbox", "dv_lmtp_user", "4", "", "unlimited", 1, 1000),

		ciphers("webdisk", "panel", "pd_ciphers", "goCiphers"),
		enum("webdisk", "panel", "pd_min_tls", "1.2", "1.2", "1.3"),
		ciphers("webservices", "panel", "ps_ciphers", "goCiphers"),
		enum("webservices", "panel", "ps_min_tls", "1.2", "1.2", "1.3"),
	}
}()

// svcFields: the field of svcconf a refused combination names -> the setting.
var svcFields = map[string]string{"svc_max_workers": "wa_workers", "svc_max_spare": "wa_max_spare", "svc_php_soft": "wm_php_soft", "svc_per_ip": "ft_per_ip",
	"svc_spare_auth": "dv_spare_auth", "svc_lmtp_min": "dv_lmtp_min"}

type SvcUnitReq struct {
	On bool `json:"on"`
}

type SvcIncludeReq struct {
	Name string `json:"name"`
	Text string `json:"text"`
}

type SvcCertReq struct {
	Services []string `json:"services"`
	Cert     string   `json:"cert"`
	Key      string   `json:"key"`    // "" = the stored key that fits
	Bundle   string   `json:"bundle"` // certificates of the authority
}

func (s *Server) mountSvcConf(r chi.Router) {
	const tg = "server"
	s.opPerm(r, rbac.ServerRead, "GET", "/admin/service-config/{page}", tg, "Settings of one service: web, web_index, web_ips, web_memory, web_logs, logs, ftp, mailbox, webdisk, webservices", nil, s.h(s.svcGet))
	s.opPermReauth(r, rbac.ServerWrite, "PUT", "/admin/service-config/{page}", tg, "Change settings of a service; what the service refuses is not kept", TweakReq{}, s.h(s.svcPut))
	s.opPerm(r, rbac.ServerWrite, "GET", "/admin/apache-includes", tg, "Own directives for Apache, by place", nil, s.h(s.svcIncludes))
	s.opPermReauth(r, rbac.ServerWrite, "PUT", "/admin/apache-includes", tg, "Save own directives for Apache", SvcIncludeReq{}, s.h(s.svcIncludePut))
	s.opPerm(r, rbac.ServerRead, "GET", "/admin/service-choice/{service}", tg, "Is the FTP server (ftp) or the nameserver (dns) switched on?", nil, s.h(s.svcChoice))
	s.opPermReauth(r, rbac.ServerWrite, "PUT", "/admin/service-choice/{service}", tg, "Switch the FTP server or the nameserver on or off", SvcUnitReq{}, s.h(s.svcChoicePut))
	s.opPerm(r, rbac.ServerRead, "GET", "/admin/service-certs", "ssl", "Certificates of the panel, the mail servers and the FTP server", nil, s.h(s.svcCertList))
	s.opPermReauth(r, rbac.ServerWrite, "PUT", "/admin/service-certs", "ssl", "Install a certificate for services; without one they go back to the certificate of the hostname", SvcCertReq{}, s.h(s.svcCertPut))
}

// ---- building and applying ------------------------------------------------------------

func (s *Server) buildWeb(ctx context.Context) (svcconf.Web, error) {
	w := svcconf.Web{Ciphers: s.tweakStr("wa_ciphers"), MinTLS: s.tweakStr("wa_min_tls"), Stapling: s.tweakOn("wa_stapling"), ExtendedStatus: s.tweakOn("wa_status"),
		LogLevel: s.tweakStr("wa_log"), Signature: s.tweakStr("wa_signature"), Tokens: s.tweakStr("wa_tokens"), ETag: s.tweakStr("wa_etag"),
		StartServers: s.tweakInt("wa_start", 3), MinSpare: s.tweakInt("wa_min_spare", 75), MaxSpare: s.tweakInt("wa_max_spare", 250), ServerLimit: s.tweakInt("wa_server_limit", 16),
		MaxWorkers: s.tweakInt("wa_workers", 400), MaxPerChild: s.tweakInt("wa_per_child", 0), KeepAlive: s.tweakOn("wa_keepalive"), KeepAliveTimeout: s.tweakInt("wa_keepalive_timeout", 65),
		KeepAliveRequests: s.tweakInt("wa_keepalive_requests", 0), Timeout: s.tweakInt("wa_timeout", 300), Index: s.tweakList("wi_index"),
		PHPSoft: s.tweakInt("wm_php_soft", 0), PHPMax: s.tweakInt("wm_php_max", 0), ApacheMax: s.tweakInt("wm_apache_max", 0)}
	reserved := s.tweakList("wr_reserved")
	if len(reserved) == 0 {
		return w, nil
	}
	pool, _, err := s.poolOf(ctx)
	if err != nil {
		return w, err
	}
	for _, x := range pool {
		if !slices.Contains(reserved, x.IP) {
			w.Listen = append(w.Listen, x.IP)
		}
	}
	if len(w.Listen) == len(pool) { // the reserved ones are not on this server any more
		w.Listen = nil
		return w, nil
	}
	if len(w.Listen) == 0 {
		return w, badField("svc_ip_last", "wr_reserved")
	}
	w.Listen = append(w.Listen, "127.0.0.1")
	slices.Sort(w.Listen)
	return w, nil
}

func (s *Server) buildLogs() svcconf.Logs {
	return svcconf.Logs{Access: s.tweakOn("wl_access"), Error: s.tweakOn("wl_error"), ApacheError: s.tweakOn("wl_apache_error"), Days: s.tweakInt("wl_days", 14),
		Skip: s.tweakList("lr_skip"), SizeMB: s.tweakInt("lr_size", 300), Keep: s.tweakInt("lr_keep", 3)}
}

func (s *Server) buildFTP() svcconf.FTP {
	return svcconf.FTP{TLS: s.tweakStr("ft_tls"), Ciphers: s.tweakStr("ft_ciphers"), Anonymous: s.tweakOn("ft_anonymous"), Uploads: s.tweakOn("ft_uploads"),
		MaxLoad: s.tweakInt("ft_max_load", 4), Idle: s.tweakInt("ft_idle", 15), Clients: s.tweakInt("ft_clients", 50), PerIP: s.tweakInt("ft_per_ip", 8), Broken: s.tweakOn("ft_broken")}
}

func (s *Server) buildMailbox() svcconf.Dovecot {
	n := func(k string) int { return s.tweakInt("dv_"+k, 0) }
	on := func(k string) bool { return s.tweakOn("dv_" + k) }
	return svcconf.Dovecot{IMAP: on("imap"), POP3: on("pop3"), IPv6: on("ipv6"), Plain: on("plain"), Ciphers: s.tweakStr("dv_ciphers"), MinTLS: s.tweakStr("dv_min_tls"), SNI: on("sni"),
		MailProcs: n("mail_procs"), MailMB: n("mail_mb"), IMAPPerIP: n("imap_per_ip"), POP3PerIP: n("pop3_per_ip"), IdleNotify: n("idle_notify"), SpareAuth: n("spare_auth"), AuthProcs: n("auth_procs"),
		AuthMB: n("auth_mb"), Hibernate: n("hibernate"), CacheMB: n("cache_mb"), CacheOK: n("cache_ok"), CacheFail: n("cache_fail"), NewProcess: on("new_process"), OtherMB: n("other_mb"),
		IdleCheck: n("idle_check"), TrashCounts: on("trash_counts"), Compress: n("compress"), TrashDays: n("trash_days"), SpamDays: n("spam_days"), QuotaFull: s.tweakStr("dv_quota_full"),
		LMTPMin: n("lmtp_min"), LMTPProcs: n("lmtp_procs"), LMTPPerUser: n("lmtp_user")}
}

// applySvc gives the agent the configuration a page belongs to.
func (s *Server) applySvc(ctx context.Context, page string, always bool) error {
	var method string
	var conf any
	switch page {
	case pageWeb, "web_index", "web_ips", "web_memory":
		w, err := s.buildWeb(ctx)
		if err != nil {
			return err
		}
		method, conf = rpc.MSvcWeb, w
	case "web_logs", "logs":
		method, conf = rpc.MSvcLogs, s.buildLogs()
	case "ftp":
		if s.Store.Get("feature_ftp", "1") == "0" {
			return conflict("not_installed")
		}
		f := s.buildFTP()
		own, err := store.Select[struct {
			IP   string `db:"ip"`
			Name string `db:"username"`
		}](ctx, s.Store.R, `SELECT a.ip, u.username FROM account_ips a JOIN users u ON u.id=a.user_id WHERE a.shared=0`)
		if err != nil {
			return err
		}
		f.IPs = map[string]string{}
		for _, x := range own {
			f.IPs[x.IP] = x.Name
		}
		method, conf = rpc.MSvcFTP, f
	case "mailbox":
		if !s.featureOn("mail") {
			return conflict("not_installed")
		}
		method, conf = rpc.MSvcDovecot, s.buildMailbox()
	default: // the panel's own ports read the settings themselves
		return nil
	}
	b, err := json.Marshal(conf)
	if err != nil {
		return err
	}
	h := sha256.Sum256(b)
	sum := hex.EncodeToString(h[:])
	if !always && s.svc.last[method] == sum {
		return nil
	}
	if err := s.Agent.Call(ctx, method, conf, nil); err != nil {
		delete(s.svc.last, method)
		if k := svcFields[agentCode(err)]; k != "" {
			return badField(agentCode(err), k)
		}
		return err
	}
	if s.svc.last == nil {
		s.svc.last = map[string]string{}
	}
	s.svc.last[method] = sum
	return nil
}

// svcTick runs at the start, when an update may have written the files of the
// installer again, and with the housekeeping.
func (s *Server) svcTick(ctx context.Context) error {
	s.svc.mu.Lock()
	defer s.svc.mu.Unlock()
	pages := []string{pageWeb, "logs"}
	if s.Store.Get("feature_ftp", "1") != "0" {
		pages = append(pages, "ftp")
	}
	if s.featureOn("mail") {
		pages = append(pages, "mailbox")
	}
	var web error
	for _, p := range pages {
		if err := s.applySvc(ctx, p, false); err != nil {
			s.Log.Warn("service settings", "service", p, "err", err)
			if p == pageWeb {
				web = err
			}
		}
	}
	return web
}

// svcStart keeps servers off that the administrator switched off: an update
// of the panel enables every service of the profile.
func (s *Server) svcStart(ctx context.Context) {
	for _, x := range []string{"ftp", "dns"} {
		if s.Store.Get(setSvc+x, "") == "off" {
			if err := s.Agent.Call(ctx, rpc.MSvcUnit, rpc.SvcUnit{Service: x}, nil); err != nil {
				s.Log.Warn("service", "service", x, "err", err)
			}
		}
	}
}

// ---- pages ------------------------------------------------------------------------------

func (s *Server) svcGet(_ http.ResponseWriter, r *http.Request) (any, error) {
	page := chi.URLParam(r, "page")
	if !slices.ContainsFunc(svcCatalogue, func(t tweak) bool { return t.Page == page }) {
		return nil, notFound()
	}
	out := map[string]any{"settings": s.tweakItems(page)}
	switch page {
	case "web_ips":
		list, err := s.ipUse(r.Context())
		if err != nil {
			return nil, err
		}
		out["ips"] = list
	case "web_logs", "logs":
		var l rpc.SvcLogList
		if err := s.agentCall(r, rpc.MSvcLogList, rpc.Empty{}, &l); err != nil {
			return nil, err
		}
		out["files"] = l
	case "webdisk", "webservices":
		out["ciphers"] = goCipherNames()
	}
	return out, nil
}

// ipUse lists the addresses with the accounts whose sites need them.
func (s *Server) ipUse(ctx context.Context) ([]map[string]any, error) {
	pool, _, err := s.poolOf(ctx)
	if err != nil {
		return nil, err
	}
	used, err := s.ipAccounts(ctx)
	if err != nil {
		return nil, err
	}
	out, seen := []map[string]any{}, map[string]bool{}
	for _, x := range pool {
		seen[x.IP] = true
		out = append(out, map[string]any{"ip": x.IP, "main": x.Main, "accounts": used[x.IP], "present": true})
	}
	for _, ip := range s.tweakList("wr_reserved") {
		if !seen[ip] {
			out = append(out, map[string]any{"ip": ip, "main": false, "accounts": 0, "present": false})
		}
	}
	return out, nil
}

func (s *Server) ipAccounts(ctx context.Context) (map[string]int, error) {
	rows, err := s.Store.R.QueryContext(ctx, `SELECT ip, COUNT(*) FROM account_ips GROUP BY ip`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var ip string
		var n int
		if err := rows.Scan(&ip, &n); err != nil {
			return nil, err
		}
		out[ip] = n
	}
	return out, rows.Err()
}

func (s *Server) svcPut(w http.ResponseWriter, r *http.Request) (any, error) {
	page := chi.URLParam(r, "page")
	var in TweakReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if v, ok := in.Values["wr_reserved"]; ok {
		used, err := s.ipAccounts(r.Context())
		if err != nil {
			return nil, err
		}
		for _, ip := range lines(tidyList("ip", v)) {
			if ip == s.serverIP() || used[ip] > 0 {
				return nil, badField("svc_ip_used", "wr_reserved")
			}
		}
	}
	err := s.saveValues(r, page, in.Values)
	s.audit(r, "service.config", page, strings.Join(sortedKeys(in.Values), ","), err == nil)
	if err != nil {
		return nil, err
	}
	return s.svcGet(w, r)
}

func isSvcPage(p string) bool {
	return slices.ContainsFunc(svcCatalogue, func(t tweak) bool { return t.Page == p })
}

func (s *Server) svcIncludes(_ http.ResponseWriter, r *http.Request) (any, error) {
	var out rpc.SvcIncludes
	err := s.agentCall(r, rpc.MSvcInclude, rpc.SvcInclude{}, &out)
	return out, err
}

func (s *Server) svcIncludePut(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in SvcIncludeReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if !slices.Contains(svcconf.Includes, in.Name) {
		return nil, badField("bad_params", "name")
	}
	if len(in.Text) > 256<<10 {
		return nil, tooLong("text", 256<<10)
	}
	var out rpc.SvcIncludes
	err := s.agentCall(r, rpc.MSvcInclude, rpc.SvcInclude{Name: in.Name, Text: in.Text}, &out)
	s.audit(r, "service.config", "apache include "+in.Name, "", err == nil)
	return out, err
}

func svcService(r *http.Request) (string, error) {
	x := chi.URLParam(r, "service")
	if x != "ftp" && x != "dns" {
		return "", notFound()
	}
	return x, nil
}

func (s *Server) svcChoice(_ http.ResponseWriter, r *http.Request) (any, error) {
	x, err := svcService(r)
	if err != nil {
		return nil, err
	}
	return map[string]any{"installed": s.Store.Get("feature_"+x, "1") != "0", "on": s.featureOn(x), "zones_missing": x == "dns" && s.featureOn(x) && s.Store.Get("dns_zones_missing", "") == "1"}, nil
}

func (s *Server) svcChoicePut(w http.ResponseWriter, r *http.Request) (any, error) {
	x, err := svcService(r)
	if err != nil {
		return nil, err
	}
	var in SvcUnitReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if s.Store.Get("feature_"+x, "1") == "0" {
		return nil, conflict("not_installed")
	}
	err = s.agentCall(r, rpc.MSvcUnit, rpc.SvcUnit{Service: x, On: in.On}, nil)
	s.audit(r, "service.choice", x, map[bool]string{true: "on", false: "off"}[in.On], err == nil)
	if err != nil {
		return nil, err
	}
	v := "off"
	if in.On {
		v = ""
	}
	if err := s.Store.Set(setSvc+x, v); err != nil {
		return nil, err
	}
	return s.svcChoice(w, r)
}

// ---- certificates of the services --------------------------------------------------------

type svcCertRow struct {
	Service string       `json:"service"`
	Own     bool         `json:"own"`
	Cert    *sslItemInfo `json:"cert"`
	Self    bool         `json:"self_signed"`
	Text    string       `json:"text"`
}

func (s *Server) svcCertList(_ http.ResponseWriter, r *http.Request) (any, error) {
	var l rpc.SvcCerts
	if err := s.agentCall(r, rpc.MSvcCerts, rpc.Empty{}, &l); err != nil {
		return nil, err
	}
	out := []svcCertRow{}
	for _, x := range l.Certs {
		row := svcCertRow{Service: x.Service, Own: x.Own, Text: x.Chain}
		if c, err := certs.ParseCerts([]byte(x.Chain)); err == nil {
			it := certItem(c[0])
			row.Cert, row.Self = &it, certs.SelfSigned(c[0])
		}
		out = append(out, row)
	}
	return map[string]any{"services": out, "hostname": s.Cfg.Hostname}, nil
}

func (s *Server) svcCertPut(w http.ResponseWriter, r *http.Request) (any, error) {
	var in SvcCertReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if len(in.Services) == 0 || slices.ContainsFunc(in.Services, func(x string) bool { return !slices.Contains(rpc.SvcServices, x) }) {
		return nil, badField("svc_none", "services")
	}
	call, detail := rpc.SvcCertSet{Services: in.Services}, "hostname"
	if strings.TrimSpace(in.Cert) != "" {
		c, err := certs.ParseCerts([]byte(in.Cert))
		if err != nil {
			return nil, sslErr(err, "cert")
		}
		if strings.TrimSpace(in.Key) == "" {
			k, err := s.serverKeyOf(r.Context(), certs.KeyID(c[0].PublicKey))
			if err != nil {
				return nil, err
			}
			in.Key = k
		}
		key, err := certs.ParseKey([]byte(in.Key))
		if err != nil {
			return nil, sslErr(err, "key")
		}
		name := ""
		if n := certs.Names(c[0]); len(n) > 0 {
			name = strings.Replace(n[0], "*.", "www.", 1)
		}
		chain, _, err := certs.Chain([]byte(in.Cert), []byte(in.Bundle), key, name, nil, s.Now())
		if err != nil {
			return nil, sslErr(err, "cert")
		}
		pem, err := certs.KeyPEM(key)
		if err != nil {
			return nil, err
		}
		call.Chain, call.Key, detail = string(certs.CertPEM(chain...)), string(pem), name
	}
	err := s.agentCall(r, rpc.MSvcCertSet, call, nil)
	s.audit(r, "service.certificate", strings.Join(in.Services, ","), detail, err == nil)
	if err != nil {
		return nil, err
	}
	return s.svcCertList(w, r)
}

// serverKeyOf finds a stored key of the server.
func (s *Server) serverKeyOf(ctx context.Context, id string) (string, error) {
	var row string
	if s.Store.R.QueryRowContext(ctx, `SELECT id FROM server_ssl WHERE kind='keys' AND key_id=?`, id).Scan(&row) != nil {
		return "", badField("svc_key_missing", "key")
	}
	st, ok := s.secretsUsable()
	if !ok {
		return "", conflict("secrets_unavailable")
	}
	b, err := st.Get(ctx, serverKeyName(row))
	return string(b), err
}

// ---- TLS of the panel's own ports -----------------------------------------------------------

// goCiphers: OpenSSL name -> suite. TLS 1.3 has fixed suites.
var goCiphers = func() map[string]uint16 {
	m := map[string]uint16{}
	for _, c := range tls.CipherSuites() {
		n := c.Name
		if strings.HasPrefix(n, "TLS_ECDHE_") {
			n = strings.TrimPrefix(n, "TLS_")
			n = strings.NewReplacer("_WITH_", "_", "AES_128", "AES128", "AES_256", "AES256", "_CBC_SHA", "_SHA", "CHACHA20_POLY1305_SHA256", "CHACHA20_POLY1305").Replace(n)
			m[strings.ReplaceAll(n, "_", "-")] = c.ID
		}
	}
	return m
}()

func goCipherNames() []string {
	out := []string{}
	for _, c := range tls.CipherSuites() { // best first
		for n, id := range goCiphers {
			if id == c.ID {
				out = append(out, n)
			}
		}
	}
	return out
}

// tlsFor returns the TLS settings of a port; they are read for every
// connection, so a change needs no restart.
func (s *Server) tlsFor(prefix string, cert *certSource) *tls.Config {
	base := &tls.Config{MinVersion: tls.VersionTLS12, GetCertificate: cert.get}
	var mu sync.Mutex
	var key string
	var cur *tls.Config
	var read time.Time
	cfg := base.Clone()
	cfg.GetConfigForClient = func(*tls.ClientHelloInfo) (*tls.Config, error) {
		mu.Lock()
		defer mu.Unlock()
		if cur != nil && time.Since(read) < 2*time.Second {
			return cur, nil
		}
		read = time.Now()
		v, c := s.tweakStr(prefix+"_min_tls"), s.tweakStr(prefix+"_ciphers")
		if k := v + " " + c; cur == nil || k != key {
			key, cur = k, base.Clone()
			if v == "1.3" {
				cur.MinVersion = tls.VersionTLS13
			}
			for _, n := range strings.Split(c, ":") {
				if id, ok := goCiphers[n]; ok {
					cur.CipherSuites = append(cur.CipherSuites, id)
				}
			}
		}
		return cur, nil
	}
	return cfg
}

// checkSvcValue: the kinds of entries only these pages have.
func checkSvcValue(of, v string) (ok, known bool) {
	switch of {
	case "index":
		return svcconf.IndexName(v), true
	case "log":
		return svcconf.LogName(v), true
	case "ip":
		_, err := netip.ParseAddr(v)
		return err == nil, true
	case "goCiphers":
		return !slices.ContainsFunc(strings.Split(v, ":"), func(n string) bool { _, ok := goCiphers[n]; return !ok }), true
	}
	return false, false
}

// panelCertFiles: a certificate installed for the panel alone comes before
// the one of the hostname.
func panelCertFiles(cert, key string) [][2]string {
	d := filepath.Join(filepath.Dir(filepath.Dir(cert)), "svc-panel")
	return [][2]string{{filepath.Join(d, "fullchain.pem"), filepath.Join(d, "privkey.pem")}, {cert, key}}
}
