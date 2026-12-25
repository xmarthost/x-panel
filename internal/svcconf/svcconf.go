// SPDX-License-Identifier: Apache-2.0

// Package svcconf turns the typed settings of the pages below "Service
// Configuration" into the files of the web, FTP and mailbox servers. It
// decides nothing about the system: the agent writes the files, has them
// checked by the programs themselves and takes them back when they refuse.
package svcconf

import (
	"cmp"
	"fmt"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var (
	reCipher = regexp.MustCompile(`^[A-Za-z0-9:!+@=_-]*$`)
	reIndex  = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]{0,63}$`)
	reLog    = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,60}\.log$`)
)

// IndexName tells whether a name may be a directory index file.
func IndexName(s string) bool { return reIndex.MatchString(s) }

// LogName tells whether a name may be a log file of the panel.
func LogName(s string) bool { return reLog.MatchString(s) && !strings.Contains(s, "..") }

func between(what string, v, lo, hi int) error {
	if v < lo || v > hi {
		return fmt.Errorf("%s out of range", what)
	}
	return nil
}

func oneOf(what, v string, l ...string) error {
	if !slices.Contains(l, v) {
		return fmt.Errorf("%s: unknown value", what)
	}
	return nil
}

func first(errs ...error) error {
	for _, e := range errs {
		if e != nil {
			return e
		}
	}
	return nil
}

// ---- web servers ----------------------------------------------------------------------

// Web is the global configuration of nginx (what visitors reach) and Apache
// (behind it).
type Web struct {
	Ciphers  string `json:"ciphers"`
	MinTLS   string `json:"min_tls"` // 1.2 | 1.3
	Stapling bool   `json:"stapling"`

	ExtendedStatus bool   `json:"extended_status"`
	LogLevel       string `json:"log_level"`
	Signature      string `json:"signature"` // off | on | email
	Tokens         string `json:"tokens"`    // prod | min | os | full
	ETag           string `json:"etag"`      // none | size | mtime | mtime_size | all

	StartServers int `json:"start_servers"`
	MinSpare     int `json:"min_spare"` // threads
	MaxSpare     int `json:"max_spare"`
	ServerLimit  int `json:"server_limit"`
	MaxWorkers   int `json:"max_workers"`
	MaxPerChild  int `json:"max_per_child"` // 0 = no limit

	KeepAlive         bool `json:"keep_alive"`
	KeepAliveTimeout  int  `json:"keep_alive_timeout"`
	KeepAliveRequests int  `json:"keep_alive_requests"` // 0 = no limit
	Timeout           int  `json:"timeout"`

	Index []string `json:"index"`
	// Listen are the addresses the web server answers on; empty = every one.
	Listen []string `json:"listen"`

	// limits in percent of the installed memory, 0 = none
	PHPSoft, PHPMax, ApacheMax int
}

const threadsPerChild = 25

// DefaultWeb is what the installer writes; the panel's catalogue has the same values.
func DefaultWeb() *Web {
	return &Web{MinTLS: "1.2", ExtendedStatus: true, LogLevel: "warn", Signature: "off", Tokens: "prod", ETag: "mtime_size", StartServers: 3, MinSpare: 75, MaxSpare: 250,
		ServerLimit: 16, MaxWorkers: 400, MaxPerChild: 10000, KeepAlive: true, KeepAliveTimeout: 65, KeepAliveRequests: 1000, Timeout: 300,
		Index: strings.Fields("index.php index.html index.htm index.shtml index.xhtml default.html default.htm home.html home.htm welcome.html"), PHPSoft: 85, PHPMax: 92}
}

// FieldError names the field the administrator has to change.
type FieldError struct{ Field, Msg string }

func (e *FieldError) Error() string { return e.Msg }

func (w *Web) Check() error {
	if !reCipher.MatchString(w.Ciphers) {
		return fmt.Errorf("invalid cipher list")
	}
	if len(w.Index) == 0 || len(w.Index) > 40 {
		return fmt.Errorf("index files missing")
	}
	for _, f := range w.Index {
		if !IndexName(f) {
			return fmt.Errorf("invalid index file name")
		}
	}
	for _, ip := range w.Listen {
		if _, err := netip.ParseAddr(ip); err != nil {
			return fmt.Errorf("invalid address")
		}
	}
	if w.MaxWorkers > w.ServerLimit*threadsPerChild {
		return &FieldError{"max_workers", "more workers than the server limit allows"}
	}
	if w.MaxSpare < w.MinSpare+threadsPerChild {
		return &FieldError{"max_spare", "too few spare threads"}
	}
	if w.PHPSoft > 0 && w.PHPMax > 0 && w.PHPSoft > w.PHPMax {
		return &FieldError{"php_soft", "the soft limit is above the hard one"}
	}
	return first(oneOf("tls", w.MinTLS, "1.2", "1.3"),
		oneOf("log level", w.LogLevel, "emerg", "alert", "crit", "error", "warn", "notice", "info", "debug"),
		oneOf("signature", w.Signature, "off", "on", "email"), oneOf("tokens", w.Tokens, "prod", "min", "os", "full"),
		oneOf("etag", w.ETag, "none", "size", "mtime", "mtime_size", "all"),
		between("start servers", w.StartServers, 1, 1000), between("spare", w.MinSpare, 1, 100000), between("spare", w.MaxSpare, 1, 200000),
		between("server limit", w.ServerLimit, 1, 2000), between("workers", w.MaxWorkers, threadsPerChild, 50000), between("per child", w.MaxPerChild, 0, 10000000),
		between("keep-alive", w.KeepAliveTimeout, 1, 3600), between("keep-alive", w.KeepAliveRequests, 0, 10000000), between("timeout", w.Timeout, 3, 604800),
		between("memory", w.PHPSoft, 0, 100), between("memory", w.PHPMax, 0, 100), between("memory", w.ApacheMax, 0, 100))
}

// NginxNames are the http-level directives Nginx() writes. They may stand in
// no other file: nginx refuses a directive given twice.
var NginxNames = []string{"server_tokens", "ssl_protocols", "ssl_ciphers", "ssl_prefer_server_ciphers", "ssl_stapling", "resolver", "etag", "keepalive_timeout",
	"keepalive_requests", "proxy_read_timeout", "proxy_send_timeout", "fastcgi_read_timeout", "client_body_timeout", "index"}

// Nginx renders conf.d/xpanel-tuning.conf. The resolver is asked for the
// address of the certificate authority when stapling is on.
func (w *Web) Nginx(resolver string) string {
	var b strings.Builder
	p := func(f string, a ...any) { fmt.Fprintf(&b, f+"\n", a...) }
	p("# Managed by xPanel (Apache Configuration): changes are overwritten.")
	p("index %s;", strings.Join(w.Index, " "))
	p("server_tokens %s;", map[bool]string{true: "off", false: "on"}[w.Tokens == "prod"])
	if w.MinTLS == "1.3" {
		p("ssl_protocols TLSv1.3;")
	} else {
		p("ssl_protocols TLSv1.2 TLSv1.3;")
	}
	if w.Ciphers != "" {
		p("ssl_ciphers %s;", w.Ciphers)
	}
	if w.Stapling && resolver != "" {
		p("ssl_stapling on;\nresolver %s valid=300s;", resolver)
	}
	p("etag %s;", map[bool]string{true: "off", false: "on"}[w.ETag == "none"])
	if w.KeepAlive {
		n := w.KeepAliveRequests
		if n == 0 {
			n = 1000000000
		}
		p("keepalive_timeout %d;\nkeepalive_requests %d;", w.KeepAliveTimeout, n)
	} else {
		p("keepalive_timeout 0;")
	}
	p("proxy_read_timeout %[1]d;\nproxy_send_timeout %[1]d;\nfastcgi_read_timeout %[1]d;", w.Timeout)
	return b.String()
}

// Apache renders the file read before the sites.
func (w *Web) Apache() string {
	var b strings.Builder
	p := func(f string, a ...any) { fmt.Fprintf(&b, f+"\n", a...) }
	onOff := map[bool]string{true: "On", false: "Off"}
	p("# Managed by xPanel (Apache Configuration): changes are overwritten.")
	p("ServerTokens %s", map[string]string{"prod": "Prod", "min": "Min", "os": "OS", "full": "Full"}[w.Tokens])
	p("ServerSignature %s", map[string]string{"off": "Off", "on": "On", "email": "EMail"}[w.Signature])
	p("LogLevel %s", w.LogLevel)
	p("FileETag %s", map[string]string{"none": "None", "size": "Size", "mtime": "MTime", "mtime_size": "MTime Size", "all": "All"}[w.ETag])
	p("<IfModule mod_status.c>\n    ExtendedStatus %s\n</IfModule>", onOff[w.ExtendedStatus])
	p("<IfModule mpm_event_module>\n    ServerLimit %d\n    StartServers %d\n    ThreadsPerChild %d\n    MinSpareThreads %d\n    MaxSpareThreads %d\n    MaxRequestWorkers %d\n    MaxConnectionsPerChild %d\n</IfModule>",
		w.ServerLimit, w.StartServers, threadsPerChild, w.MinSpare, w.MaxSpare, w.MaxWorkers, w.MaxPerChild)
	p("KeepAlive %s\nKeepAliveTimeout %d\nMaxKeepAliveRequests %d", onOff[w.KeepAlive], w.KeepAliveTimeout, w.KeepAliveRequests)
	p("Timeout %[1]d\n<IfModule mod_proxy.c>\n    ProxyTimeout %[1]d\n</IfModule>", w.Timeout)
	// used while Apache itself answers on the public ports
	p("<IfModule ssl_module>\n    SSLProtocol -all %s\n    SSLCipherSuite %s\n    SSLHonorCipherOrder off", map[bool]string{true: "+TLSv1.3", false: "+TLSv1.2 +TLSv1.3"}[w.MinTLS == "1.3"], cmp.Or(w.Ciphers, "HIGH:!aNULL:!MD5"))
	if w.Stapling {
		p("    SSLUseStapling On\n    SSLStaplingResponderTimeout 5\n    SSLStaplingReturnResponderErrors off\n    SSLStaplingCache \"shmcb:/run/apache2/ssl_stapling(128000)\"")
	}
	p("</IfModule>")
	// further DirectoryIndex lines add to the list, so it is emptied first
	p("<IfModule mod_dir.c>\n    DirectoryIndex disabled\n    DirectoryIndex %s\n</IfModule>", strings.Join(w.Index, " "))
	return b.String()
}

// Disown comments out the http-level lines of names in an nginx file; server
// and location blocks keep theirs.
func Disown(conf string, names []string, httpDepth int) string {
	depth, lines := 0, strings.Split(conf, "\n")
	for i, l := range lines {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "#") {
			continue
		}
		code, _, _ := strings.Cut(t, "#")
		if f := strings.Fields(code); depth == httpDepth && len(f) > 1 && slices.Contains(names, f[0]) && strings.HasSuffix(strings.TrimSpace(code), ";") {
			lines[i] = "# set in xpanel-tuning.conf: " + t
		}
		depth += strings.Count(code, "{") - strings.Count(code, "}")
	}
	return strings.Join(lines, "\n")
}

var reListen = regexp.MustCompile(`^(\s*)listen\s+(?:(?:\d+\.){3}\d+:|\[[0-9A-Fa-f:.]*\]:)?(80|443)((?:\s+[a-z0-9_]+)*)\s*;\s*$`)

// Relisten sets the addresses of the public ports in a site file. Without a
// list every address is meant. nginx picks the site by address first, so all
// files have to say the same.
func Relisten(conf string, ips []string) string {
	out, seen := []string{}, map[string]bool{}
	for _, l := range strings.Split(conf, "\n") {
		m := reListen.FindStringSubmatch(l)
		if m == nil {
			if t := strings.TrimSpace(l); strings.HasPrefix(t, "server ") || t == "server{" {
				clear(seen)
			}
			out = append(out, l)
			continue
		}
		if seen[m[2]] {
			continue
		}
		seen[m[2]] = true
		if len(ips) == 0 {
			out = append(out, m[1]+"listen "+m[2]+m[3]+";", m[1]+"listen [::]:"+m[2]+m[3]+";")
			continue
		}
		for _, ip := range ips {
			if strings.Contains(ip, ":") {
				ip = "[" + ip + "]"
			}
			out = append(out, m[1]+"listen "+ip+":"+m[2]+m[3]+";")
		}
	}
	return strings.Join(out, "\n")
}

// Includes are the files of the Include Editor, by place. Their names are the
// ones hosting tools write to.
var Includes = []string{"pre_main_global", "pre_main_2", "pre_virtualhost_global", "pre_virtualhost_2", "post_virtualhost_global", "post_virtualhost_2"}

// ---- log rotation ----------------------------------------------------------------------

// Logs says which log files are cut off and how long the old ones stay.
type Logs struct {
	Access      bool     `json:"access"`
	Error       bool     `json:"error"`
	ApacheError bool     `json:"apache_error"`
	Days        int      `json:"days"`
	Skip        []string `json:"skip"` // files of the panel that are left alone
	SizeMB      int      `json:"size_mb"`
	Keep        int      `json:"keep"`
}

// DefaultLogs is what a new server starts with.
var DefaultLogs = Logs{Access: true, Error: true, ApacheError: true, Days: 14, SizeMB: 300, Keep: 3}

func (l *Logs) Check() error {
	for _, f := range l.Skip {
		if !LogName(f) {
			return fmt.Errorf("invalid log name")
		}
	}
	return first(between("days", l.Days, 1, 3650), between("size", l.SizeMB, 1, 100000), between("copies", l.Keep, 1, 1000))
}

// Render returns /etc/logrotate.d/xpanel. panel are the panel's own log files;
// /var/log/xpanel belongs to root, so no "su" is needed. nginx and Apache open
// the sites' files again on USR1 and a graceful reload.
func (l *Logs) Render(apacheUnit string, panel []string) string {
	var b strings.Builder
	b.WriteString("# Managed by xPanel\n")
	files := []string{}
	for _, f := range panel {
		if LogName(f) && !slices.Contains(l.Skip, f) {
			files = append(files, "/var/log/xpanel/"+f)
		}
	}
	if len(files) > 0 {
		fmt.Fprintf(&b, "%s {\n    size %dM\n    rotate %d\n    missingok\n    notifempty\n    compress\n    nocreate\n}\n\n", strings.Join(files, " "), l.SizeMB, l.Keep)
	}
	sites := []string{}
	for _, x := range []struct {
		on   bool
		glob string
	}{{l.Access, "*.access.log"}, {l.Error, "*.error.log"}, {l.ApacheError, "*.apache-error.log"}} {
		if x.on {
			sites = append(sites, "/var/log/xpanel/domlogs/"+x.glob)
		}
	}
	if len(sites) > 0 {
		reload := "        [ ! -s /run/nginx.pid ] || kill -USR1 \"$(cat /run/nginx.pid)\" 2>/dev/null || true\n"
		if apacheUnit != "" {
			reload += "        systemctl try-reload-or-restart " + apacheUnit + " >/dev/null 2>&1 || true\n"
		}
		fmt.Fprintf(&b, "%s {\n    daily\n    rotate %d\n    missingok\n    notifempty\n    compress\n    delaycompress\n    sharedscripts\n    create 0640 root xpanel\n    postrotate\n%s    endscript\n}\n",
			strings.Join(sites, " "), l.Days, reload)
	}
	return b.String()
}

// ---- FTP -------------------------------------------------------------------------------

type FTP struct {
	TLS       string `json:"tls"` // off | optional | control | full
	Ciphers   string `json:"ciphers"`
	Anonymous bool   `json:"anonymous"`
	Uploads   bool   `json:"uploads"` // by anonymous visitors
	MaxLoad   int    `json:"max_load"`
	Idle      int    `json:"idle"` // minutes
	Clients   int    `json:"clients"`
	PerIP     int    `json:"per_ip"`
	Broken    bool   `json:"broken"`
	// IPs: address -> the account that has it for itself. Visitors who log in
	// as "anonymous" there get its public folder.
	IPs map[string]string `json:"ips,omitempty"`
}

// FTPAuthSocket is where the agent answers for anonymous visitors.
const FTPAuthSocket = "/run/xpanel/ftp-auth.sock"

func (f *FTP) Check() error {
	if !reCipher.MatchString(f.Ciphers) {
		return fmt.Errorf("invalid cipher list")
	}
	if f.PerIP > f.Clients {
		return &FieldError{"per_ip", "more connections per address than in all"}
	}
	return first(oneOf("tls", f.TLS, "off", "optional", "control", "full"), between("load", f.MaxLoad, 1, 1000), between("idle", f.Idle, 1, 1440),
		between("clients", f.Clients, 1, 100000), between("per address", f.PerIP, 1, 100000))
}

// Options are the directives of Pure-FTPd; an empty value removes one.
func (f *FTP) Options() map[string]string {
	yes := map[bool]string{true: "yes", false: "no"}
	return map[string]string{"TLS": map[string]string{"off": "0", "optional": "1", "control": "2", "full": "3"}[f.TLS], "TLSCipherSuite": f.Ciphers,
		// the built-in anonymous login knows one folder for the whole server only
		"NoAnonymous": "yes", "AnonymousCantUpload": "yes", "ExtAuth": map[bool]string{true: FTPAuthSocket}[f.Anonymous], "MaxLoad": strconv.Itoa(f.MaxLoad), "MaxIdleTime": strconv.Itoa(f.Idle),
		"MaxClientsNumber": strconv.Itoa(f.Clients), "MaxClientsPerIP": strconv.Itoa(f.PerIP), "BrokenClientsCompatibility": yes[f.Broken]}
}

// SetOptions changes directives in the single configuration file of the RHEL
// family. A directive that stands there twice is written once.
func SetOptions(conf string, set map[string]string) string {
	done, out := map[string]bool{}, []string{}
	for _, l := range strings.Split(strings.TrimRight(conf, "\n"), "\n") {
		t := strings.TrimSpace(l)
		k, _, _ := strings.Cut(strings.TrimSpace(strings.TrimLeft(t, "# ")), " ")
		v, ours := set[k]
		if !ours || strings.HasPrefix(t, "#") {
			out = append(out, l)
			continue
		}
		if !done[k] && v != "" {
			out = append(out, k+"  "+v)
		}
		done[k] = true
	}
	keys := []string{}
	for k := range set {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		if !done[k] && set[k] != "" {
			out = append(out, k+"  "+set[k])
		}
	}
	return strings.Join(out, "\n") + "\n"
}
