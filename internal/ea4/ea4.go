// SPDX-License-Identifier: Apache-2.0

// Package ea4 connects the EasyApache 4 packages (Apache and PHP for
// AlmaLinux) with xPanel: the package source, the files the packages expect
// from the panel, and the checks after every package change.
package ea4

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/xmarthost/x-panel/internal/distro"
)

const (
	KeyURL  = "https://securedownloads.cpanel.net/cPanelPublicPkgKey.asc"
	KeyFPR  = "7FB69A062F334F2510CCDFFE2378B5957E931C7C"
	KeyFile = "/etc/pki/rpm-gpg/RPM-GPG-KEY-ea4"

	RepoFile  = "/etc/yum.repos.d/EA4.repo"
	Dir       = "/etc/cpanel/ea4"
	HTTPConf  = "/etc/apache2/conf/httpd.conf"
	JobFile   = "/var/lib/xpanel/ea4/job.json"
	JobLog    = "/var/lib/xpanel/ea4/job.log"
	JobMark   = "== EasyApache: "
	FrontLog  = "/var/lib/xpanel/ea4/front.log" // NGINX Manager
	FrontMark = "== Web server: "
	Unit      = "/etc/systemd/system/httpd.service"
	oldDropIn = "/etc/systemd/system/httpd.service.d/xpanel.conf" // until 1.3.2
	Action    = "/etc/dnf/plugins/post-transaction-actions.d/xpanel-ea4.action"
	// the Apache package restarts the server itself unless this file exists;
	// Rebuild does it instead, after a check
	NoRestart = "/etc/sysconfig/httpd-disable-posttrans"
)

var root = "" // tests change it

// RPM is xpanel-ea4-config, see rpm/xpanel-ea4-config.spec.
//
//go:embed rpm/xpanel-ea4-config.rpm
var RPM []byte

//go:embed dnf.py
var helper string

// Repo is the package source. Left out are packages that are licensed for
// another panel or replaced by xpanel-ea4-config.
const Repo = `# Managed by xPanel: Apache and PHP packages (EasyApache 4)
[EA4]
name=EasyApache 4
mirrorlist=http://httpupdate.cpanel.net/ea4-c$releasever-$basearch-mirrorlist
gpgcheck=1
gpgkey=file://` + KeyFile + `
enabled=1
cost=50
includepkgs=ea-*
excludepkgs=` + glue + `
`

// glue are packages that connect Apache with the other panel. xPanel has files
// of its own for that.
const glue = "ea-apache24-config,ea-apache24-config-runtime,ea-cpanel-tools,ea-php-cli,ea-php-cli-lsphp,ea-apache24-mod_bwlimited,ea-apache24-mod_cpanel*,ea-passenger-runtime*,ea-profiles-cpanel"

// Paths tells other software where Apache keeps its files.
const Paths = `# Managed by xPanel
bin_apachectl=/usr/sbin/apachectl
bin_httpd=/usr/sbin/httpd
bin_suexec=/usr/sbin/suexec
dir_base=/etc/apache2
dir_conf=/etc/apache2/conf.d
dir_conf_includes=/etc/apache2/conf.d/includes
dir_conf_userdata=/etc/apache2/conf.d/userdata
dir_docroot=/var/www/html
dir_domlogs=/etc/apache2/logs/domlogs
dir_logs=/etc/apache2/logs
dir_modules=/etc/apache2/modules
dir_run=/run/apache2
file_access_log=/etc/apache2/logs/access_log
file_conf=/etc/apache2/conf/httpd.conf
file_conf_mime_types=/etc/apache2/conf/mime.types
file_conf_php_conf=/etc/cpanel/ea4/php.conf
file_conf_srm_conf=/etc/apache2/conf.d/srm.conf
file_error_log=/etc/apache2/logs/error_log
`

// HTTPD is the main Apache configuration. Sites are in xpanel.d.
const HTTPD = `# Managed by xPanel: written again after every EasyApache change.
# Own settings go to conf.d/includes/pre_main_global.conf,
# pre_virtualhost_global.conf or post_virtualhost_global.conf.
ServerRoot "/etc/apache2"
PidFile /run/apache2/httpd.pid
Listen 127.0.0.1:8080
ServerAdmin root@localhost
User nobody
Group nobody

IncludeOptional conf.d/includes/pre_main_global.conf
Include conf.modules.d/*.conf

<Directory />
    AllowOverride None
    Require all denied
</Directory>
DocumentRoot "/var/www/html"
<Directory "/var/www/html">
    Options None
    AllowOverride None
    Require all granted
</Directory>
<Files ".ht*">
    Require all denied
</Files>
<IfModule dir_module>
    DirectoryIndex index.php index.html index.htm
</IfModule>
<IfModule mime_module>
    TypesConfig conf/mime.types
    AddType application/x-compress .Z
    AddType application/x-gzip .gz .tgz
    AddType text/html .shtml
    AddOutputFilter INCLUDES .shtml
</IfModule>
<IfModule mime_magic_module>
    MIMEMagicFile conf/magic
</IfModule>
ErrorLog "logs/error_log"
LogLevel warn
LogFormat "%h %l %u %t \"%r\" %>s %b \"%{Referer}i\" \"%{User-Agent}i\"" combined
LogFormat "%h %l %u %t \"%r\" %>s %b" common
CustomLog "logs/access_log" combined
EnableSendfile on

IncludeOptional conf.d/includes/pre_virtualhost_global.conf
IncludeOptional conf.d/*.conf
IncludeOptional conf.d/includes/post_virtualhost_global.conf
`

// UnitText replaces the packaged unit, which calls a program of another panel.
// It is a whole unit, not a drop-in: LiteSpeed puts its own unit at this name
// while it takes the place of Apache, and a drop-in would still start Apache.
const UnitText = `# Managed by xPanel
[Unit]
Description=Apache web server (EasyApache 4)
Documentation=man:httpd(8)
After=network-online.target remote-fs.target nss-lookup.target
Wants=network-online.target

[Service]
Type=notify
# an Apache that was started without this service would keep the port
ExecStartPre=-/bin/sh -c 'for i in 1 2 3 4 5 6 7 8 9 10; do l=$$(ss -ltnpH "sport = :8080 or sport = :80" | grep -o "httpd.,pid=[0-9]*" | cut -d= -f2); [ -n "$$l" ] || exit 0; kill $$l; sleep 0.5; done'
# /run/apache2 with the group of the web server, which has to reach the helper for CGI there
ExecStartPre=-/usr/bin/systemd-tmpfiles --create /usr/lib/tmpfiles.d/apache2.conf
ExecStart=/usr/sbin/httpd -DFOREGROUND
ExecStop=/bin/kill -WINCH ${MAINPID}
ExecReload=/usr/sbin/httpd -t
ExecReload=/usr/sbin/httpd -k graceful
KillMode=mixed
PrivateTmp=true

[Install]
WantedBy=multi-user.target
`

// Replaced reports whether another web server stands in for Apache: its unit
// is linked at the name of Apache's, which waits next to it.
func Replaced() bool {
	fi, err := os.Lstat(root + Unit)
	return err == nil && fi.Mode()&os.ModeSymlink != 0
}

func writeUnit() error {
	f := Unit
	if Replaced() {
		f += ".ls_bak" // comes back with the switch to Apache
	}
	if _, err := write(root+f, UnitText); err != nil {
		return err
	}
	if err := os.Remove(root + oldDropIn); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// PHPUnitDropIn gives every PHP-FPM master its own /tmp, separate from the
// host and from other services. Per-account isolation inside FPM comes from
// the pool's TMPDIR/upload_tmp_dir/session.save_path (= ~/tmp, mode 0700).
const PHPUnitDropIn = `# Managed by xPanel
[Service]
PrivateTmp=yes
Slice=xpanel-php.slice
`

const actionFile = "# Managed by xPanel: check Apache and PHP after package changes\nea-*:any:[ ! -x /usr/local/bin/xpanel ] || /usr/local/bin/xpanel ea4-rebuild\n"

// Emptied files of packages: their settings are for a server without nginx.
var emptied = []string{"/etc/apache2/conf.d/cperror.conf", "/etc/apache2/conf.d/autoindex.conf", "/etc/apache2/conf.d/modsec2.conf"}

// ModSecurity: the module, our base settings and the OWASP rules.
const (
	ModSecModule = "/usr/lib64/apache2/modules/mod_security2.so"
	ModSecConf   = "/etc/apache2/conf.d/modsec2.xpanel.conf"
	ModSecCRS    = "/etc/apache2/conf.d/modsec_vendor_configs/OWASP3"
)

const modSecBase = `# Managed by xPanel: base settings of ModSecurity. The engine is Off here and
# switched on per domain by /etc/xpanel/waf/<domain>.conf.
<IfModule security2_module>
    SecRuleEngine Off
    SecRequestBodyAccess On
    SecRequestBodyLimit 13107200
    SecRequestBodyNoFilesLimit 131072
    SecRequestBodyLimitAction ProcessPartial
    SecResponseBodyAccess Off
    SecPcreMatchLimit 100000
    SecPcreMatchLimitRecursion 100000
    SecTmpDir /var/lib/xpanel-modsec
    SecDataDir /var/lib/xpanel-modsec
    SecAuditEngine RelevantOnly
    SecAuditLogRelevantStatus "^(?:5|4(?!04))"
    SecAuditLogParts ABIJDEFHZ
    SecAuditLogType Serial
    SecAuditLog logs/modsec_audit.log
    SecDebugLog logs/modsec_debug.log
    SecDebugLogLevel 0
    SecArgumentSeparator &
    SecCookieFormat 0
	IncludeOptional ` + ModSecCRS + `/crs-setup.conf
	IncludeOptional ` + ModSecCRS + `/rules/*.conf
</IfModule>
`

// ModSecBase writes the base settings once; later changes are kept.
func ModSecBase() error {
	if _, err := os.Stat(ModSecModule); err != nil {
		return nil
	}
	const dir = "/var/lib/xpanel-modsec"
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if u, err := user.Lookup("nobody"); err == nil {
		uid, _ := strconv.Atoi(u.Uid) //nolint:errcheck
		gid, _ := strconv.Atoi(u.Gid) //nolint:errcheck
		if err := os.Chown(dir, uid, gid); err != nil {
			return err
		}
	}
	if _, err := os.Stat(ModSecConf); err == nil {
		return nil
	}
	_, err := write(ModSecConf, modSecBase)
	return err
}

// Packages are installed on a new server.
func Packages() []string {
	return []string{"ea-apache24", "ea-apache24-mod_mpm_event", "ea-apache24-mod_auth_digest", "ea-apache24-mod_deflate", "ea-apache24-mod_env", "ea-apache24-mod_expires",
		"ea-apache24-mod_headers", "ea-apache24-mod_http2", "ea-apache24-mod_cgid", "ea-apache24-mod_proxy", "ea-apache24-mod_proxy_fcgi", "ea-apache24-mod_proxy_http", "ea-apache24-mod_proxy_wstunnel",
		"ea-apache24-mod_remoteip", "ea-apache24-mod_ssl", "ea-apache24-mod_suexec", "ea-apache24-mod_unique_id", "ea-apache24-mod_version", "ea-documentroot"}
}

// Needed are packages the sites do not work without.
var Needed = []string{"ea-apache24", "ea-apache24-mod_headers", "ea-apache24-mod_proxy", "ea-apache24-mod_proxy_fcgi", "ea-apache24-mod_proxy_http",
	"ea-apache24-mod_remoteip", "ea-apache24-mod_ssl", "ea-apache24-mod_suexec", "ea-apache24-tools"}

func write(path, body string) (bool, error) {
	if b, err := os.ReadFile(path); err == nil && string(b) == body {
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	tmp := path + ".xpanel-new"
	if err := os.WriteFile(tmp, []byte(body), 0o644); err != nil {
		return false, err
	}
	return true, os.Rename(tmp, path)
}

// Prepare writes the files that must be there before the packages.
func Prepare() error {
	for p, c := range map[string]string{RepoFile: Repo, distro.EA4Paths: Paths, Action: actionFile, NoRestart: ""} {
		if _, err := write(p, c); err != nil {
			return err
		}
	}
	if err := writeUnit(); err != nil {
		return err
	}
	old, _ := os.ReadFile(distro.EA4PHP) //nolint:errcheck // not there on a new server
	_, err := write(distro.EA4PHP, phpConf(string(old), PHPInstalled()))
	return err
}

// phpConf lists the default version and the installed ones with their handler,
// as "ea-php83: none"; other software learns from it which there are. "none":
// PHP-FPM or LiteSpeed runs the scripts, not a handler of Apache.
func phpConf(old string, installed []string) string {
	def, had := "ea-php83", map[string]string{}
	for _, l := range strings.Split(old, "\n") {
		k, v, ok := strings.Cut(l, ":")
		if k, v = strings.TrimSpace(k), strings.Trim(v, " '\"\t\r"); !ok || v == "" {
			continue
		} else if k == "default" {
			def = v
		} else {
			had[k] = v
		}
	}
	b := "default: " + def + "\n"
	for _, n := range installed {
		h := had[n]
		if h == "" {
			h = "none"
		}
		b += n + ": " + h + "\n"
	}
	return b
}

// link makes path a symbolic link; anything else that is there stays.
func link(target, path string) error {
	if fi, err := os.Lstat(path); err == nil {
		if fi.Mode()&os.ModeSymlink == 0 {
			return nil
		}
		if t, _ := os.Readlink(path); t == target { //nolint:errcheck
			return nil
		}
		if err := os.Remove(path); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.Symlink(target, path)
}

var reRepoHead = regexp.MustCompile(`(?m)^\[cl-ea4[^\]]*\]\s*$`)

// keepGlueOut writes the same exceptions into the EasyApache 4 repositories of
// CloudLinux: they have packages with the names of ours.
func keepGlueOut(dir string) error {
	l, _ := filepath.Glob(dir + "/cloudlinux-ea4*.repo")
	for _, f := range l {
		b, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		if strings.Contains(string(b), "excludepkgs=") {
			continue
		}
		if _, err := write(f, reRepoHead.ReplaceAllString(string(b), "$0\nexcludepkgs="+glue)); err != nil {
			return err
		}
	}
	return nil
}

// Configure writes the files around the installed packages.
func Configure() error {
	if _, err := write(distro.EA4Mark, ""); err != nil {
		return err
	}
	if err := keepGlueOut("/etc/yum.repos.d"); err != nil {
		return err
	}
	if _, err := write(HTTPConf, httpdText()); err != nil {
		return err
	}
	if err := writeUnit(); err != nil { // Prepare has done it, except on an update from an older version
		return err
	}
	for _, f := range emptied {
		if _, err := os.Stat(f); err == nil {
			if _, err := write(f, "# Managed by xPanel: not used here.\n"); err != nil {
				return err
			}
		}
	}
	if err := writeSites(); err != nil {
		return err
	}
	for _, d := range []string{"/etc/apache2/xpanel-direct.d", "/etc/apache2/conf.d/includes", "/etc/apache2/conf.d/userdata", "/etc/apache2/xpanel.d", Dir + "/profiles/custom"} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	for _, l := range [][2]string{
		{"/var/log/xpanel/domlogs", "/var/log/apache2/domlogs"},
		{"/etc/apache2/conf", "/usr/local/apache/conf"}, {"/etc/apache2/conf.d", "/usr/local/apache/conf.d"},
		{"/etc/apache2/logs", "/usr/local/apache/logs"}, {"/etc/apache2/logs/domlogs", "/usr/local/apache/domlogs"},
		{"/etc/apache2/modules", "/usr/local/apache/modules"}, {"/etc/apache2/bin", "/usr/local/apache/bin"},
		{"/var/www/html", "/usr/local/apache/htdocs"},
	} {
		if err := link(l[0], l[1]); err != nil {
			return err
		}
	}
	return ModSecBase()
}

func run(ctx context.Context, argv ...string) (string, error) {
	out, err := exec.CommandContext(ctx, argv[0], argv[1:]...).CombinedOutput() // #nosec G204 -- fixed programs
	return strings.TrimSpace(string(out)), err
}

var rePHPUnit = regexp.MustCompile(`^ea-php\d+$`)

// PHPInstalled lists the installed versions, "ea-php83" ...
func PHPInstalled() (out []string) {
	m, _ := filepath.Glob("/opt/cpanel/ea-php*/root/usr/sbin/php-fpm") //nolint:errcheck
	for _, f := range m {
		if n := strings.Split(f, "/")[3]; rePHPUnit.MatchString(n) {
			out = append(out, n)
		}
	}
	return out
}

// Check tests the configuration of Apache and of every PHP version in use.
func Check(ctx context.Context) error {
	if out, err := run(ctx, "/usr/sbin/httpd", "-t"); err != nil {
		return fmt.Errorf("apache: %s", out)
	}
	for _, n := range PHPInstalled() {
		if pools, _ := filepath.Glob("/opt/cpanel/" + n + "/root/etc/php-fpm.d/*.conf"); len(pools) == 0 { //nolint:errcheck
			continue
		}
		if out, err := run(ctx, "/opt/cpanel/"+n+"/root/usr/sbin/php-fpm", "-t"); err != nil {
			return fmt.Errorf("%s: %s", n, out)
		}
	}
	return nil
}

// Rebuild runs after every change of the ea-* packages, also one made with
// dnf by hand: it writes the configuration again, tests it and only then
// restarts Apache and PHP. With a broken configuration they keep running.
func Rebuild(ctx context.Context, l *distro.Layout) error {
	if err := errors.Join(Prepare(), Configure()); err != nil {
		return err
	}
	for _, n := range PHPInstalled() {
		v := n[6:7] + "." + n[7:]
		if err := PHPReady(l, v); err != nil {
			return err
		}
	}
	for _, n := range PHPInstalled() {
		if _, err := write("/etc/systemd/system/"+n+"-php-fpm.service.d/xpanel.conf", PHPUnitDropIn); err != nil {
			return err
		}
	}
	if err := Check(ctx); err != nil {
		return err
	}
	if out, err := run(ctx, "systemctl", "daemon-reload"); err != nil {
		return errors.New(out)
	}
	units := []string{"httpd"}
	for _, n := range PHPInstalled() {
		units = append(units, n+"-php-fpm")
	}
	for _, u := range units {
		if u != "httpd" || !Replaced() { // the name of a unit that is linked cannot be enabled
			if out, err := run(ctx, "systemctl", "enable", u); err != nil {
				return errors.New(out)
			}
		}
		if out, err := run(ctx, "systemctl", "restart", u); err != nil {
			return fmt.Errorf("%s: %s", u, out)
		}
	}
	return nil
}

// PHPReady prepares a new PHP version for the accounts; set by the agent
// package, which owns the pool files.
var PHPReady = func(*distro.Layout, string) error { return nil }

// Call runs the package helper: list, plan or apply.
func Call(ctx context.Context, cmd string, in []byte, log *os.File) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 40*time.Minute)
	defer cancel()
	c := exec.CommandContext(ctx, "/usr/bin/python3", "-I", "-c", helper, cmd)
	c.Stdin = bytes.NewReader(in)
	var out, errb bytes.Buffer
	c.Stdout, c.Stderr = &out, &errb
	if log != nil {
		c.Stderr = log
	}
	if err := c.Run(); err != nil {
		return nil, &HelperError{Text: strings.TrimSpace(errb.String()), Err: err}
	}
	// the library may print notes before the answer
	b := bytes.TrimSpace(out.Bytes())
	if i := bytes.LastIndexByte(b, '\n'); i >= 0 {
		b = b[i+1:]
	}
	return b, nil
}

// HelperError is a failed call; Text ends with a code such as ea4_source_failed.
type HelperError struct {
	Text string
	Err  error
}

func (e *HelperError) Error() string { return e.Text }
func (e *HelperError) Unwrap() error { return e.Err }
