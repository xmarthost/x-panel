package api

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/distro"
	"github.com/xmarthost/x-panel/internal/ea4"
	"github.com/xmarthost/x-panel/internal/store"
)

// Functions for administrators (whmapi1, /json-api/ on the administration port).
var whmFuncs map[string]func(*compatCall) (any, error)

// compatSecurity adds the functions of compat_security.go.
var compatSecurity func()

func init() {
	whmFuncs = map[string]func(*compatCall) (any, error){
		"version":                        whmVersion,
		"gethostname":                    func(c *compatCall) (any, error) { return map[string]any{"hostname": c.s.Cfg.Hostname}, nil },
		"xpanel_pkgacct":                 whmPkgacct,
		"xpanel_restorepkg":              whmRestorepkg,
		"xpanel_job":                     whmJob,
		"xpanel_point":                   whmPoint,
		"xpanel_maildest":                whmMailDest,
		"xpanel_logins":                  whmLogins,
		"applist":                        whmAppList,
		"listaccts":                      whmListAccts,
		"accountsummary":                 whmAccountSummary,
		"createacct":                     whmCreate,
		"suspendacct":                    whmSuspend,
		"unsuspendacct":                  whmUnsuspend,
		"removeacct":                     whmRemove,
		"changepackage":                  whmChangePackage,
		"passwd":                         whmPasswd,
		"listpkgs":                       whmListPkgs,
		"domainuserdata":                 whmDomainUserData,
		"get_domain_info":                whmDomainInfo,
		"create_user_session":            whmUserSession,
		"php_get_installed_versions":     whmPHPInstalled,
		"php_get_system_default_version": whmPHPDefault,
		"php_get_vhost_versions":         whmPHPVhosts,
		"php_set_vhost_versions":         whmPHPSet,
		"listips":                        whmListIPs,
		"sethostname": func(c *compatCall) (any, error) {
			if c.arg("hostname") == "" {
				return nil, needArg("hostname")
			}
			var out map[string]any
			err := c.call("PUT", "/admin/hostname", HostnameReq{Hostname: c.arg("hostname")}, &out)
			return out, err
		},
		"xpanel_hostname_ssl": func(c *compatCall) (any, error) {
			var out map[string]any
			err := c.call("POST", "/admin/hostname/certificate", nil, &out)
			return out, err
		},
		"sync_files":       func(c *compatCall) (any, error) { return nil, c.s.compatFiles(c.r.Context(), true) },
		"listresellers":    whmListResellers,
		"configureservice": whmConfigureService,
		"systemloadavg":    whmLoad,
		"listsuspended":    whmListSuspended,
		"getpkginfo":       whmPkgInfo,
		"php_get_handlers": whmPHPHandlers,
		"php_set_handler":  whmPHPSetHandler,
	}
	compatSecurity()
	maps.Copy(whmFuncs, compatMore)
}

type compatAcct struct {
	store.User
	IP          string `json:"ip"`
	Partition   string `json:"partition"`
	QuotaMB     int64  `json:"quota_mb"`
	BandwidthMB int64  `json:"bandwidth_mb"`
	DiskBytes   int64  `json:"disk_bytes"`
}

func (c *compatCall) accts() ([]compatAcct, error) {
	var l []compatAcct
	err := c.call("GET", "/admin/accounts?limit=100000", nil, &l)
	return slices.DeleteFunc(l, func(a compatAcct) bool { return !a.SystemUser }), err
}

func (c *compatCall) acct() (compatAcct, error) {
	name, dom := c.arg("user", "username"), strings.ToLower(c.arg("domain"))
	if name == "" && dom == "" {
		return compatAcct{}, needArg("user")
	}
	l, err := c.accts()
	if err != nil {
		return compatAcct{}, err
	}
	for _, a := range l {
		if name != "" && a.Username == name || name == "" && a.PrimaryDomain == dom {
			return a, nil
		}
	}
	return compatAcct{}, compatErr("The account does not exist.")
}

func (c *compatCall) packages() ([]store.Package, error) {
	var l []store.Package
	return l, c.call("GET", "/admin/packages", nil, &l)
}

func (c *compatCall) packageID(name string) (store.Package, error) {
	l, err := c.packages()
	if err != nil {
		return store.Package{}, err
	}
	for _, p := range l {
		if p.Name == name || name == "" && p.Name == "default" {
			return p, nil
		}
	}
	if name == "" && len(l) > 0 {
		return l[0], nil
	}
	return store.Package{}, compatErr("The package “" + name + "” does not exist.")
}

// lim is a limit in the notation of the interface.
func lim(n int64, unit string) string {
	if n < 0 {
		return "unlimited"
	}
	return strconv.FormatInt(n, 10) + unit
}

func whmListResellers(c *compatCall) (any, error) {
	var all []compatAcct
	if err := c.call("GET", "/admin/accounts?limit=100000", nil, &all); err != nil {
		return nil, err
	}
	l := []string{}
	for _, a := range all {
		if a.Role == "reseller" {
			l = append(l, a.Username)
		}
	}
	sort.Strings(l)
	return map[string]any{"reseller": l}, nil
}

// whmServices are the names of the interface and what the services are called here.
var whmServices = map[string][]string{"httpd": {"Apache", "Nginx", "LiteSpeed"}, "exim": {"Postfix"}, "named": {"PowerDNS"}, "mysql": {"MariaDB", "MySQL"}, "imap": {"Dovecot"}, "pop": {"Dovecot"},
	"ftpd": {"Pure-FTPd"}, "sshd": {"OpenSSH"}, "crond": {"Cron"}, "apache_php_fpm": nil}

// whmConfigureService: "monitored" is the same switch as in the Service
// Manager. The services cannot be turned off here.
func whmConfigureService(c *compatCall) (any, error) {
	name := c.arg("service")
	if name == "" {
		return nil, needArg("service")
	}
	titles, ok := whmServices[name]
	if !ok {
		return nil, compatErr("The service “" + name + "” does not exist.")
	}
	if v := c.arg("enabled"); v != "" && v != "1" {
		return nil, compatErr("The service “" + name + "” cannot be switched off with this function.")
	}
	want := c.arg("monitored")
	if want == "" || titles == nil && want == "1" {
		return nil, nil
	}
	if want != "0" && want != "1" {
		return nil, compatErr("The parameter “monitored” must be 0 or 1.")
	}
	now, err := c.s.svcManagerRows(c.r.Context())
	if err != nil {
		return nil, err
	}
	items := []SvcManagerItem{}
	for _, x := range now {
		if slices.Contains(titles, x.Name) {
			x.Monitor = want == "1"
			items = append(items, x.SvcManagerItem)
		}
	}
	if len(items) == 0 {
		if want == "1" {
			return nil, nil
		}
		return nil, compatErr("The service “" + name + "” is not monitored here.")
	}
	return nil, c.s.svcManagerSet(c.r, items)
}

func whmVersion(*compatCall) (any, error) { return map[string]any{"version": CompatVersion}, nil }

func whmAppList(*compatCall) (any, error) {
	l := []string{}
	for k := range whmFuncs {
		l = append(l, k)
	}
	sort.Strings(l)
	return map[string]any{"app": l}, nil
}

func (c *compatCall) acctRow(a compatAcct, pk map[int64]store.Package) map[string]any {
	p := store.Package{MaxDomains: -1, MaxSubdomains: -1, MaxAliases: -1, MaxEmail: -1, MaxDB: -1, MaxFTP: -1, MaxLists: -1, MailQuotaMB: -1, HourlyMail: -1}
	if a.PackageID != nil {
		if x, ok := pk[*a.PackageID]; ok {
			p = x
		}
	}
	c.s.applyAccountOverrides(c.r.Context(), &a.User, &p) // what the account has of its own
	used := "none"
	if a.DiskBytes >= 0 {
		used = strconv.FormatInt((a.DiskBytes+1<<20-1)>>20, 10) + "M"
	}
	reason, at := "not suspended", any("not suspended")
	if a.Status == "suspended" {
		at = time.Unix(a.SuspendedAt, 0).UTC().Format("Mon Jan _2 15:04:05 2006")
		if reason = a.SuspendReason; reason == "" {
			reason = "Unknown"
		}
	}
	shell := map[string]string{"normal": "/bin/bash", "jailed": "/usr/local/cpanel/bin/jailshell"}[a.Shell]
	if shell == "" {
		shell = "/usr/local/cpanel/bin/noshell"
	}
	return map[string]any{"user": a.Username, "domain": a.PrimaryDomain, "email": cmpOr(a.Email, "*unknown*"), "owner": a.OwnerName, "plan": cmpOr(a.PackageName, "undefined"),
		"ip": a.IP, "ipv6": []string{}, "startdate": time.Unix(a.CreatedAt, 0).UTC().Format("06 Jan 02 15:04"), "unix_startdate": a.CreatedAt,
		"suspended": yn(a.Status == "suspended"), "suspendreason": reason, "suspendtime": at, "is_locked": yn(a.SuspendLocked), "shell": shell, "partition": strings.TrimPrefix(cmpOr(a.Partition, "/home"), "/"),
		"theme": "jupiter", "uid": strconv.FormatInt(a.UID, 10), "disklimit": lim(a.QuotaMB, "M"), "diskused": used, "inodeslimit": "unlimited", "inodesused": 0,
		"maxaddons": lim(p.MaxDomains, ""), "maxsub": lim(p.MaxSubdomains, ""), "maxparked": lim(p.MaxAliases, ""), "maxpark": lim(p.MaxAliases, ""), "maxsql": lim(p.MaxDB, ""), "maxftp": lim(p.MaxFTP, ""), "maxpop": lim(p.MaxEmail, ""), "maxlst": lim(p.MaxLists, ""),
		"max_emailacct_quota": lim(p.MailQuotaMB, ""), "max_email_per_hour": lim(p.HourlyMail, ""), "max_defer_fail_percentage": "unlimited", "min_defer_fail_to_trigger_protection": 5,
		"mailbox_format": "maildir", "backup": 1, "legacy_backup": 0, "has_backup": 0, "temporary": 0, "outgoing_mail_hold": yn(a.MailOut == "hold"), "outgoing_mail_suspended": yn(a.MailOut == "suspend"), "child_nodes": []any{}}
}

func (c *compatCall) pkgMap() (map[int64]store.Package, error) {
	l, err := c.packages()
	m := map[int64]store.Package{}
	for _, p := range l {
		m[p.ID] = p
	}
	var ae *apiError
	if errors.As(err, &ae) && ae.Status == 403 { // may see accounts but not packages: the limits stay unknown
		err = nil
	}
	return m, err
}

func whmListAccts(c *compatCall) (any, error) {
	l, err := c.accts()
	if err != nil {
		return nil, err
	}
	pk, err := c.pkgMap()
	if err != nil {
		return nil, err
	}
	q, by, exact := strings.ToLower(c.arg("search")), c.arg("searchtype"), c.arg("searchmethod") == "exact"
	var want []string
	if w := c.arg("want"); w != "" {
		want = strings.Split(w, ",")
	}
	out := []map[string]any{}
	for _, a := range l {
		v := map[string]string{"domain": a.PrimaryDomain, "owner": a.OwnerName, "user": a.Username, "username": a.Username, "ip": a.IP, "package": a.PackageName}[cmpOr(by, "domain")]
		if q != "" && (exact && strings.ToLower(v) != q || !strings.Contains(strings.ToLower(v), q)) {
			continue
		}
		row := c.acctRow(a, pk)
		if want != nil {
			for k := range row {
				if !slices.Contains(want, k) {
					delete(row, k)
				}
			}
		}
		out = append(out, row)
	}
	return map[string]any{"acct": out}, nil
}

func whmAccountSummary(c *compatCall) (any, error) {
	a, err := c.acct()
	if err != nil {
		return nil, err
	}
	pk, err := c.pkgMap()
	if err != nil {
		return nil, err
	}
	return map[string]any{"acct": []any{c.acctRow(a, pk)}}, nil
}

func whmCreate(c *compatCall) (any, error) {
	for _, n := range []string{"username", "domain", "password"} {
		if c.arg(n) == "" {
			return nil, needArg(n)
		}
	}
	p, err := c.packageID(c.arg("plan", "pkgname"))
	if err != nil {
		return nil, err
	}
	in := map[string]any{"username": c.arg("username"), "domain": c.arg("domain"), "password": c.arg("password"), "email": c.arg("contactemail"), "package_id": p.ID}
	if c.on("reseller") {
		in["role"] = "reseller"
	}
	if c.on("hasshell") {
		in["shell"] = "normal"
	}
	if c.on("ip") {
		in["dedicated_ip"] = true
	}
	if c.on("useregns") {
		in["registrar_ns"] = true
	}
	limits := map[string]int64{}
	for arg, key := range map[string]string{"quota": "disk_mb", "bwlimit": "bandwidth_mb", "maxaddon": "max_domains", "maxsub": "max_subdomains", "maxpark": "max_aliases", "maxpop": "max_email", "maxsql": "max_db", "maxftp": "max_ftp", "maxlst": "max_lists"} {
		v := c.arg(arg)
		if v == "" {
			continue
		}
		n, err := strconv.ParseInt(v, 10, 64)
		if strings.EqualFold(v, "unlimited") || err == nil && n == 0 && (key == "disk_mb" || key == "bandwidth_mb") {
			n, err = -1, nil
		}
		if err != nil {
			return nil, compatErr("The parameter “" + arg + "” is not a number.")
		}
		limits[key] = n
	}
	if len(limits) > 0 {
		in["limits"] = limits
	}
	if err := c.call("POST", "/admin/accounts", in, nil); err != nil {
		return nil, err
	}
	a, err := c.acct()
	if err != nil {
		return nil, err
	}
	c.meta["reason"] = "Account Creation Ok"
	out := map[string]any{"ip": a.IP, "package": a.PackageName, "options": map[string]any{}}
	ns := c.s.nameservers()
	for i := range 4 {
		k, v := "nameserver", ""
		if i > 0 {
			k += strconv.Itoa(i + 1)
		}
		if i < len(ns) {
			v = ns[i]
		}
		out[k] = v
	}
	return out, nil
}

func (c *compatCall) onAcct(method, path string, in any) error {
	a, err := c.acct()
	if err != nil {
		return err
	}
	return c.call(method, fmt.Sprintf("/admin/accounts/%d%s", a.ID, path), in, nil)
}

func whmSuspend(c *compatCall) (any, error) {
	return nil, c.onAcct("POST", "/suspend", map[string]any{"reason": c.arg("reason"), "lock": c.on("disallowun")})
}
func whmUnsuspend(c *compatCall) (any, error) { return nil, c.onAcct("POST", "/unsuspend", nil) }
func whmRemove(c *compatCall) (any, error) {
	if c.arg("user", "username") == "" { // never by a domain that happens to match
		return nil, needArg("username")
	}
	q := ""
	if c.on("keepdns") {
		q = "?keep_dns=1"
	}
	return nil, c.onAcct("DELETE", q, nil)
}
func whmPasswd(c *compatCall) (any, error) {
	if c.arg("password") == "" {
		return nil, needArg("password")
	}
	if err := c.onAcct("POST", "/password", map[string]string{"password": c.arg("password")}); err != nil {
		return nil, err
	}
	return map[string]any{"app": []string{"system", "ftp", "mail", "mySQL"}}, nil
}
func whmChangePackage(c *compatCall) (any, error) {
	if c.arg("pkg") == "" {
		return nil, needArg("pkg")
	}
	p, err := c.packageID(c.arg("pkg"))
	if err != nil {
		return nil, err
	}
	return nil, c.onAcct("PUT", "/package", map[string]int64{"package_id": p.ID})
}

func whmListPkgs(c *compatCall) (any, error) {
	l, err := c.packages()
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for _, p := range l {
		out = append(out, compatPackage(p))
	}
	return map[string]any{"pkg": out}, nil
}

// compatPackage names the limits of a package as plugins know them.
func compatPackage(p store.Package) map[string]any {
	yesno := func(b bool) string {
		if b {
			return "y"
		}
		return "n"
	}
	return map[string]any{"name": p.Name, "QUOTA": lim(p.DiskMB, ""), "BWLIMIT": lim(p.BandwidthMB, ""), "MAXADDON": lim(p.MaxDomains, ""), "MAXSUB": lim(p.MaxSubdomains, ""), "MAXPARK": lim(p.MaxAliases, ""),
		"MAXPOP": lim(p.MaxEmail, ""), "MAXSQL": lim(p.MaxDB, ""), "MAXFTP": lim(p.MaxFTP, ""), "MAXLST": lim(p.MaxLists, ""), "MAX_EMAILACCT_QUOTA": lim(p.MailQuotaMB, ""), "MAX_EMAIL_PER_HOUR": lim(p.HourlyMail, ""),
		"HASSHELL": yesno(p.Shell == "jailed" || p.Shell == "normal"), "IP": yesno(p.DedicatedIP), "CGI": "n", "CPMOD": "jupiter", "LANG": cmpOr(p.Lang, "en"), "FEATURELIST": cmpOr(p.FeatureList, "default")}
}

func whmPkgInfo(c *compatCall) (any, error) {
	v, err := whmListPkgs(c)
	if err != nil {
		return nil, err
	}
	name := c.arg("pkg", "pkgname")
	for _, p := range v.(map[string]any)["pkg"].([]map[string]any) {
		if p["name"] == name {
			return map[string]any{"pkg": p}, nil
		}
	}
	return nil, compatErr("The package “" + name + "” does not exist.")
}

func whmListSuspended(c *compatCall) (any, error) {
	l, err := c.accts()
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for _, a := range l {
		if a.Status == "suspended" {
			row := c.acctRow(a, nil)
			out = append(out, map[string]any{"user": a.Username, "owner": a.OwnerName, "domain": a.PrimaryDomain, "reason": row["suspendreason"], "unixsuspendtime": row["suspendtime"], "is_locked": row["is_locked"]})
		}
	}
	return map[string]any{"account": out}, nil
}

func whmPHPHandlers(c *compatCall) (any, error) {
	var l rpc.PHPVersionsResult
	if err := c.s.agentCall(c.r, rpc.MPHPVersions, rpc.Empty{}, &l); err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for _, x := range l.Versions {
		v := eaPHP(x.Version)
		if w := c.arg("version"); x.Installed && (w == "" || w == v) {
			can := x.Handlers
			if len(can) == 0 {
				can = []string{"none"}
			}
			out = append(out, map[string]any{"version": v, "current_handler": cmpOr(x.Handler, "none"), "available_handlers": can})
		}
	}
	return map[string]any{"version_handlers": out}, nil
}

func whmPHPSetHandler(c *compatCall) (any, error) {
	v, h := c.arg("version"), c.arg("handler")
	if v == "" {
		return nil, needArg("version")
	}
	if h == "" {
		return nil, needArg("handler")
	}
	php := distro.PHPVersionOf(v)
	if php == "" {
		return nil, compatErr("The PHP version “" + v + "” is not installed.")
	}
	if err := c.call("PUT", "/admin/php/"+php+"/handler", map[string]string{"handler": h}, nil); err != nil {
		return nil, err
	}
	return map[string]any{}, nil
}

type compatDom struct {
	adminDomain
	acct compatAcct
}

func (d compatDom) home() string { return d.acct.Home }
func (d compatDom) root() string {
	if strings.HasPrefix(d.DocRoot, "/") {
		return d.DocRoot
	}
	return d.acct.Home + "/" + cmpOr(d.DocRoot, "public_html")
}

func (c *compatCall) allDomains() ([]compatDom, error) {
	l, err := c.accts()
	if err != nil {
		return nil, err
	}
	m := map[int64]compatAcct{}
	for _, a := range l {
		m[a.ID] = a
	}
	var d []adminDomain
	if err := c.call("GET", "/admin/domains?limit=100000", nil, &d); err != nil {
		return nil, err
	}
	out := []compatDom{}
	for _, x := range d {
		if a, ok := m[x.UserID]; ok {
			if x.Kind == "alias" {
				x.DocRoot = "public_html"
			}
			out = append(out, compatDom{x, a})
		}
	}
	return out, nil
}

func (c *compatCall) defaultPHP() string {
	var v rpc.PHPVersionsResult
	if c.s.agentCall(c.r, rpc.MPHPVersions, rpc.Empty{}, &v) == nil {
		for _, x := range v.Versions {
			if x.Default {
				return x.Version
			}
		}
	}
	return c.s.Store.Get("default_php", "")
}

func eaPHP(v string) string { return distro.EAName(v) }

func whmDomainUserData(c *compatCall) (any, error) {
	name := strings.ToLower(c.arg("domain"))
	if name == "" {
		return nil, needArg("domain")
	}
	l, err := c.allDomains()
	if err != nil {
		return nil, err
	}
	for _, d := range l {
		if d.Name == name {
			return map[string]any{"userdata": domData(d, cmpOr(d.PHPVersion, cmpOr(d.acct.PHPVersion, c.defaultPHP())))}, nil
		}
	}
	return nil, compatErr("The domain “" + name + "” does not exist on this server.")
}

func domData(d compatDom, php string) map[string]any {
	return map[string]any{"servername": d.Name, "serveralias": "www." + d.Name, "serveradmin": "webmaster@" + d.Name, "documentroot": d.root(), "homedir": d.home(), "ip": d.acct.IP, "port": "80",
		"user": d.acct.Username, "group": d.acct.Username, "owner": d.acct.OwnerName, "phpversion": eaPHP(php), "usecanonicalname": "Off", "userdirprotect": "", "hascgi": 0}
}

func whmDomainInfo(c *compatCall) (any, error) {
	l, err := c.allDomains()
	if err != nil {
		return nil, err
	}
	def := c.defaultPHP()
	out := []map[string]any{}
	for _, d := range l {
		out = append(out, map[string]any{"domain": d.Name, "domain_type": map[string]string{"main": "main", "addon": "addon", "sub": "sub", "alias": "parked"}[d.Kind], "user": d.acct.Username, "user_owner": d.acct.OwnerName,
			"docroot": d.root(), "parent_domain": cmpOr(d.Parent, d.acct.PrimaryDomain), "ipv4": d.acct.IP, "ipv4_ssl": d.acct.IP, "ipv6": nil, "ipv6_is_dedicated": nil, "port": "80", "port_ssl": "443", "modsecurity_enabled": 1,
			"php_version": eaPHP(cmpOr(d.PHPVersion, cmpOr(d.acct.PHPVersion, def)))})
	}
	return map[string]any{"domains": out}, nil
}

func whmUserSession(c *compatCall) (any, error) {
	if s := c.arg("service"); s != "" && s != "cpaneld" {
		return nil, compatErr("A session can be opened for the service cpaneld only.")
	}
	a, err := c.acct()
	if err != nil {
		return nil, err
	}
	var out struct {
		URL string `json:"url"`
	}
	if err := c.call("POST", fmt.Sprintf("/admin/accounts/%d/login", a.ID), nil, &out); err != nil {
		return nil, err
	}
	return map[string]any{"url": out.URL, "service": "cpaneld", "session": out.URL[strings.LastIndex(out.URL, "/")+1:], "cp_security_token": "", "expires": c.s.Now().Unix() + 60}, nil
}

func (c *compatCall) phpInstalled() ([]string, error) {
	var v rpc.PHPVersionsResult
	if err := c.s.agentCall(c.r, rpc.MPHPVersions, rpc.Empty{}, &v); err != nil {
		return nil, err
	}
	out := []string{}
	for _, x := range v.Versions {
		if x.Installed {
			out = append(out, eaPHP(x.Version))
		}
	}
	return out, nil
}

func whmPHPInstalled(c *compatCall) (any, error) {
	l, err := c.phpInstalled()
	return map[string]any{"versions": l}, err
}

func whmPHPDefault(c *compatCall) (any, error) {
	return map[string]any{"version": eaPHP(c.defaultPHP())}, nil
}

func whmPHPVhosts(c *compatCall) (any, error) {
	l, err := c.allDomains()
	if err != nil {
		return nil, err
	}
	def := c.defaultPHP()
	out := []map[string]any{}
	for _, d := range l {
		if d.Kind != "alias" {
			out = append(out, vhostPHP(d, def))
		}
	}
	return map[string]any{"versions": out}, nil
}

// phpFPM: Apache hands the scripts to PHP-FPM, LiteSpeed runs them itself. The
// PHP Selector of CloudLinux works only for sites without PHP-FPM.
func phpFPM() int { return yn(!ea4.Replaced()) }

func vhostPHP(d compatDom, def string) map[string]any {
	src := map[string]any{"domain": d.Name}
	v := cmpOr(d.PHPVersion, d.acct.PHPVersion)
	if v == "" {
		v, src = def, map[string]any{"system_default": 1}
	}
	return map[string]any{"account": d.acct.Username, "account_owner": d.acct.OwnerName, "vhost": d.Name, "version": eaPHP(v), "documentroot": d.root(), "homedir": d.home(), "main_domain": yn(d.Kind == "main"),
		"is_suspended": yn(d.acct.Status == "suspended"), "php_fpm": phpFPM(), "php_fpm_pool_parms": map[string]any{}, "phpversion_source": src}
}

func whmPHPSet(c *compatCall) (any, error) {
	php := ""
	if v := c.arg("version"); v == "" {
		return nil, needArg("version")
	} else if v != "inherit" {
		l, err := c.phpInstalled()
		if err != nil {
			return nil, err
		}
		if !slices.Contains(l, v) {
			return nil, compatErr("The PHP version “" + v + "” is not installed.")
		}
		php = distro.PHPVersionOf(v)
	}
	want := c.list("vhost")
	if len(want) == 0 {
		return nil, needArg("vhost")
	}
	l, err := c.allDomains()
	if err != nil {
		return nil, err
	}
	done := []string{}
	for _, name := range want {
		i := slices.IndexFunc(l, func(d compatDom) bool { return d.Name == strings.ToLower(name) && d.Kind != "alias" })
		if i < 0 {
			return nil, compatErr("The domain “" + name + "” does not exist on this server.")
		}
		if err := c.call("PUT", fmt.Sprintf("/admin/as/%d/user/domains/%d", l[i].UserID, l[i].ID), map[string]string{"php_version": php}, nil); err != nil {
			return nil, err
		}
		done = append(done, l[i].Name)
	}
	return map[string]any{"vhosts": done}, nil
}

func whmListIPs(c *compatCall) (any, error) {
	main := c.s.serverIP()
	out := []map[string]any{{"ip": main, "mainaddr": 1, "active": 1, "dedicated": 0, "removable": 0, "used": 1}}
	l, err := c.accts()
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{main: true}
	for _, a := range l {
		if a.IP != "" && !seen[a.IP] {
			seen[a.IP] = true
			out = append(out, map[string]any{"ip": a.IP, "mainaddr": 0, "active": 1, "dedicated": 1, "removable": 1, "used": 1})
		}
	}
	return map[string]any{"ip": out}, nil
}

func whmLoad(*compatCall) (any, error) {
	b, err := readLoadavg()
	if err != nil {
		return nil, err
	}
	f := strings.Fields(b)
	if len(f) < 3 {
		return nil, compatErr("The load cannot be read.")
	}
	return map[string]any{"one": f[0], "five": f[1], "fifteen": f[2]}, nil
}
