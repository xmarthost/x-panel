// SPDX-License-Identifier: Apache-2.0

// Package compat puts the folders and commands on the server that software
// for hosting servers looks for: /usr/local/cpanel, /var/cpanel, /scripts,
// whmapi1, uapi and the PHP class for plugins. All of it is our own code in
// front of the panel's API. It is switched with "xpanel compat on|off".
package compat

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// Version is the level of the interface that installers compare.
const Version = "11.136.0.1"

const (
	Socket    = "/run/xpanel-compat/api.sock" // served by xpanel-api
	Base      = "/usr/local/cpanel"
	Marker    = Base + "/.xpanel" // the list of our files, one path per line
	Var       = "/var/cpanel"
	Apps      = Var + "/apps"
	CGI       = Base + "/whostmgr/docroot/cgi"
	Templates = Base + "/whostmgr/docroot/templates"
	Theme     = Base + "/base/frontend/jupiter"
	Items     = Theme + "/dynamicui"
)

// Root is put before every path; tests change it.
var Root = ""

func p(path string) string { return Root + path }

//go:embed files
var files embed.FS

const tool = "#!/bin/sh\n# Installed by \"xpanel compat on\".\nexec /usr/local/bin/xpanel compat-tool %s \"$@\"\n"

// tools are commands handled by the xpanel program.
var tools = map[string][]string{
	"whmapi1": {Base + "/bin/whmapi1", "/usr/local/bin/whmapi1", "/usr/sbin/whmapi1"},
	"uapi":    {Base + "/bin/uapi", "/usr/local/bin/uapi", "/usr/bin/uapi"},
	"cpapi2":  {Base + "/bin/cpapi2", "/usr/local/bin/cpapi2", "/usr/bin/cpapi2"},

	"register_appconfig": {Base + "/bin/register_appconfig"}, "unregister_appconfig": {Base + "/bin/unregister_appconfig"},
	"show_appconfig": {Base + "/bin/show_appconfig"}, "is_registered_with_appconfig": {Base + "/bin/is_registered_with_appconfig"},
	"install_plugin": {Base + "/scripts/install_plugin"}, "uninstall_plugin": {Base + "/scripts/uninstall_plugin"},
	"pkgacct": {Base + "/scripts/pkgacct", Base + "/bin/pkgacct"}, "restorepkg": {Base + "/scripts/restorepkg"},
	"xferpoint": {Base + "/scripts/xferpoint"}, "xfertool": {Base + "/scripts/xfertool"},
	"cpanel": {Base + "/cpanel"}, "manage_hooks": {Base + "/bin/manage_hooks"}, "rebuild_sprites": {Base + "/bin/rebuild_sprites", Base + "/bin/sprite_generator"}, "register_cpanelplugin": {Base + "/bin/register_cpanelplugin"},
	"unregister_cpanelplugin": {Base + "/bin/unregister_cpanelplugin"},
	"rebuild_phpconf":         {Base + "/bin/rebuild_phpconf"},
	"rebuildhttpdconf":        {Base + "/scripts/rebuildhttpdconf"}, "update_apachectl": {Base + "/scripts/update_apachectl"},
	"rebuild_dbmap":             {Base + "/scripts/rebuild_dbmap"},
	"update_local_rpm_versions": {Base + "/scripts/update_local_rpm_versions"}, "register_hooks": {Base + "/bin/register_hooks"},
	"set_hostname": {Base + "/bin/set_hostname", Base + "/scripts/set_hostname"}, "checkallsslcerts": {Base + "/bin/checkallsslcerts"},
	"suspendacct": {Base + "/scripts/suspendacct"}, "unsuspendacct": {Base + "/scripts/unsuspendacct"}, "startcpsrvd": {Base + "/etc/init/startcpsrvd"}, "distro_changed_hook": {Base + "/scripts/distro_changed_hook"},
}

var dirs = []string{Base, Base + "/Cpanel", Base + "/Cpanel/Config", Base + "/Cpanel/Config/Httpd", Base + "/Whostmgr", Templates, Templates + "/master_templates", Base + "/bin", Base + "/scripts", Base + "/3rdparty", Base + "/3rdparty/bin", Base + "/php", CGI, Icons, Theme, Items, Theme + "/branding",
	Var, Apps, Var + "/users", Var + "/packages", Var + "/userdata", Var + "/suspended", dbMaps, rpmVersions, Base + "/base/3rdparty", WebReg, Base + "/logs", Var + "/hulkd"}

func Active() bool { _, err := os.Stat(p(Marker)); return err == nil }

// Foreign reports whether another panel owns the folder.
func Foreign() bool {
	for _, n := range []string{"/cpanel", "/cpsrvd", "/cpkeyclt"} {
		if _, err := os.Lstat(p(Base + n)); err != nil {
			continue
		}
		if b, _ := os.ReadFile(p(Base + n)); len(b) > 4096 || !strings.Contains(string(b), "compat-tool") { // not ours
			return true
		}
	}
	return false
}

// envType names the kind of machine: "standard" is real hardware.
func envType() string {
	b, _ := exec.Command("systemd-detect-virt").Output() // ends with an error on real hardware
	switch t := strings.TrimSpace(string(b)); t {
	case "", "none":
		return "standard"
	case "openvz":
		return "virtuozzo"
	default:
		return t
	}
}

// ModuleRunner runs, as an account, what plugins bring for accounts.
const ModuleRunner = Base + "/bin/xpanel-module.pl"

var (
	reModule = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,60}$`)
	reWrap   = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,60}/[A-Za-z][A-Za-z0-9_]{0,60}$`)
)

// ModuleFile is the file with the functions of a plugin for accounts, "" for
// a name that is none.
func ModuleFile(module string) string {
	if !reModule.MatchString(module) {
		return ""
	}
	return Root + Base + "/Cpanel/API/" + module + ".pm"
}

// WrapFile is the part of a plugin that needs root, by its name "Vendor/Program".
func WrapFile(name string) string {
	if !reWrap.MatchString(name) {
		return ""
	}
	return Root + Base + "/bin/admin/" + name
}

func content() map[string][]byte {
	m := map[string][]byte{Base + "/version": []byte(Version + "\n"), Var + "/envtype": []byte(envType())}
	for name, at := range tools {
		for _, f := range at {
			m[f] = fmt.Appendf(nil, tool, name)
		}
	}
	for f, name := range scriptFiles() {
		m[f] = fmt.Appendf(nil, tool, name)
	}
	for src, dst := range map[string]string{"cpanel.php": Base + "/php/cpanel.php", "WHM.php": Base + "/php/WHM.php", "php.sh": Base + "/3rdparty/bin/php", "php-cgi.sh": Base + "/3rdparty/bin/php-cgi", "perl.sh": Base + "/3rdparty/bin/perl", "Httpd.pm": Base + "/Cpanel/Config/Httpd.pm", "Perms.pm": Base + "/Cpanel/Config/Httpd/Perms.pm",
		"ACLS.pm": Base + "/Whostmgr/ACLS.pm", "Template.pm": Base + "/Cpanel/Template.pm", "module.pl": ModuleRunner, "master.html.tt": Theme + "/_assets/master.html.tt", "return_link.html.tt": Theme + "/_assets/return_link.html.tt", "master.tmpl": Templates + "/master_templates/master.tmpl"} {
		b, err := files.ReadFile("files/" + src)
		if err != nil {
			panic(err)
		}
		m[dst] = b
	}
	_ = fs.WalkDir(files, "files/perl", func(name string, d fs.DirEntry, err error) error { // modules under their own names
		if err != nil {
			panic(err)
		}
		if !d.IsDir() {
			b, err := files.ReadFile(name)
			if err != nil {
				panic(err)
			}
			m[Base+strings.TrimPrefix(name, "files/perl")] = b
		}
		return nil
	})
	return m
}

// folders are all folders of our files, the outer ones first.
func folders() []string {
	out := slices.Clone(dirs)
	for name := range content() {
		for d := filepath.Dir(name); strings.HasPrefix(d, Base+"/"); d = filepath.Dir(d) {
			if !slices.Contains(out, d) {
				out = append(out, d)
			}
		}
	}
	sort.Strings(out)
	return out
}

// MissingInstall is the command that installs what plugins expect on a server,
// nil when it is there: the Perl Template Toolkit for their pages, and the
// commands "service" and "chkconfig" (LiteSpeed switches the web server with them),
// and the ones security software sets firewall rules with.
func MissingInstall() []string {
	_, dnf := exec.LookPath("dnf")
	var pk []string
	need := map[string]string{"iptables": "iptables", "ipset": "ipset", "conntrack": "conntrack"} // security software sets its own firewall rules with them
	if exec.Command("/usr/bin/perl", "-MTemplate", "-MJSON", "-MJSON::PP", "-MJSON::XS", "-MCGI", "-MIPC::Open3", "-Mexperimental", "-MMath::BigInt", "-e", "1").Run() != nil {
		if dnf != nil {
			pk = append(pk, "libtemplate-perl", "libjson-perl", "libjson-xs-perl", "libcgi-pm-perl")
		} else {
			pk = append(pk, "perl-Template-Toolkit", "perl-JSON", "perl-JSON-PP", "perl-JSON-XS", "perl-CGI", "perl-experimental", "perl-Math-BigInt", "perl-Digest-MD5")
		}
	}
	if dnf == nil {
		need["service"], need["chkconfig"], need["iptables"], need["conntrack"] = "initscripts-service", "chkconfig", "iptables-nft", "conntrack-tools"
	}
	for cmd, name := range need {
		if _, err := exec.LookPath(cmd); err != nil {
			pk = append(pk, name)
		}
	}
	if pk == nil {
		return nil
	}
	if dnf == nil {
		return append([]string{"dnf", "-y", "-q", "install"}, pk...)
	}
	return append([]string{"apt-get", "-y", "-q", "install"}, pk...)
}

// On writes the files. Files of others with the same name are not replaced.
func On() error {
	if Foreign() {
		return errors.New("another control panel is installed in " + Base)
	}
	old, extra := owned(), scriptFiles()
	for _, d := range folders() {
		if err := os.MkdirAll(p(d), 0o755); err != nil {
			return err
		}
	}
	if err := os.Chmod(p(Var+"/userdata"), 0o711); err != nil {
		return err
	}
	list := []string{}
	for name, b := range content() {
		if fi, err := os.Lstat(p(name)); err == nil && !slices.Contains(old, name) {
			if cur, _ := os.ReadFile(p(name)); !fi.Mode().IsRegular() || string(cur) != string(b) {
				switch extra[name] {
				case "analyze_config", "dump_databases_and_users":
					// put here by the Transfer Tool of a WHM server; they cannot work without its panel
				case "":
					return fmt.Errorf("%s exists and is not from xPanel; move it away first", name)
				default: // other software has brought its own one
					continue
				}
			}
		}
		mode := os.FileMode(0o755)
		if name == Var+"/envtype" || name == Base+"/version" || strings.HasSuffix(name, ".php") || strings.HasSuffix(name, ".pm") || strings.HasSuffix(name, ".tmpl") || strings.HasSuffix(name, ".tt") {
			mode = 0o644
		}
		if err := write(name, b, mode); err != nil {
			return err
		}
		list = append(list, name)
	}
	if t, err := os.Readlink(p("/scripts")); err == nil && t == Base+"/scripts" {
		list = append(list, "/scripts")
	} else if _, err := os.Lstat(p("/scripts")); errors.Is(err, fs.ErrNotExist) {
		if err := os.Symlink(Base+"/scripts", p("/scripts")); err != nil {
			return err
		}
		list = append(list, "/scripts")
	}
	for _, f := range old { // from an older version of xPanel
		if !slices.Contains(list, f) {
			_ = os.Remove(p(f))
		}
	}
	if err := errors.Join(loginLog(), CopyApps()); err != nil {
		return err
	}
	if _, err := os.Lstat(p(otherList)); errors.Is(err, fs.ErrNotExist) && !otherReal() {
		if err := write(otherList, []byte(otherText), 0o644); err != nil {
			return err
		}
	}
	if err := TakePackers(); err != nil {
		return err
	}
	setAliases(true)
	sort.Strings(list)
	return write(Marker, []byte(strings.Join(list, "\n")+"\n"), 0o644)
}

// Off removes our files and leaves everything a plugin has put there.
func Off() error {
	list := owned()
	if list == nil {
		return nil
	}
	if err := packers(true); err != nil {
		return err
	}
	otherOff()
	for _, f := range list {
		if err := os.Remove(p(f)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	for _, f := range []string{"/etc/userdomains", "/etc/trueuserdomains", "/etc/trueuserowners", userPlans, userData, resellers, outSuspended, outHold, domainIPs} {
		if b, err := os.ReadFile(p(f)); err == nil && (strings.HasPrefix(string(b), Header) || strings.HasPrefix(string(b), oursLine) || strings.HasPrefix(string(b), ipsHeader)) {
			_ = os.Remove(p(f))
		}
	}
	if b, err := os.ReadFile(p(wwwacct)); err == nil && strings.HasPrefix(string(b), oursHead) {
		_ = os.Remove(p(wwwacct))
	}
	clean(Var+"/users", nil)
	clean(Var+"/suspended", nil)
	if err := writePackages(nil); err != nil {
		return err
	}
	clean(Var+"/userdata", nil)
	cleanMaps(nil)
	if b, err := os.ReadFile(p(cpConfig)); err == nil && strings.HasPrefix(string(b), oursLine) {
		_ = os.Remove(p(cpConfig))
	}
	if err := os.Remove(p(Marker)); err != nil {
		return err
	}
	_ = os.RemoveAll(p(appCopies))
	setAliases(false)
	if t, err := os.Readlink(p(LoginLog)); err == nil && t == LoginFile {
		_ = os.Remove(p(LoginLog))
	}
	cleanDomlogs(nil)
	_ = os.Remove(p(hulkOn))
	l := folders()
	for i := len(l) - 1; i >= 0; i-- {
		_ = os.Remove(p(l[i])) // only when empty
	}
	return nil
}

func owned() []string {
	b, err := os.ReadFile(p(Marker))
	if err != nil {
		return nil
	}
	out := []string{}
	for _, l := range strings.Split(string(b), "\n") {
		if l == "/scripts" || l == Var+"/envtype" || l == "/usr/sbin/whmapi1" || l == "/usr/bin/uapi" || l == "/usr/bin/cpapi2" || strings.HasPrefix(l, Base+"/") && filepath.Clean(l) == l || strings.HasPrefix(l, "/usr/local/bin/") && filepath.Clean(l) == l {
			out = append(out, l)
		}
	}
	return out
}

// write replaces a file in one step.
func write(name string, b []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(p(name)), 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(p(name)), ".xp-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	_, err = f.Write(b)
	if e := f.Chmod(mode); err == nil {
		err = e
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp, p(name))
}

// ---- registered applications ------------------------------------------------------------

// App is a registered plugin page.
type App struct {
	Name    string            `json:"name"`
	Service string            `json:"service"` // whostmgr | cpaneld
	URLs    []string          `json:"urls"`
	User    string            `json:"user"`
	ACLs    []string          `json:"acls"`
	Title   string            `json:"title"`
	Entry   string            `json:"entry"` // path to open
	Icon    string            `json:"icon"`
	Target  string            `json:"target"`
	Group   string            `json:"group,omitempty"`       // jupiter: group of the start page
	InGroup string            `json:"group_title,omitempty"` // name of the group when a plugin brought it
	Feature string            `json:"feature,omitempty"`
	Full    bool              `json:"full,omitempty"` // has a frame of its own: opens in the whole window
	Side    bool              `json:"side,omitempty"` // in the menu at the side, not among the tools
	Raw     map[string]string `json:"-"`
}

var reURLKey = regexp.MustCompile(`^url[0-9]*$`)

var reAppName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)

// ParseApp reads the "key=value" file of a plugin.
func ParseApp(b []byte) (App, error) {
	a := App{Raw: map[string]string{}, User: "root"}
	for _, l := range strings.Split(string(b), "\n") {
		l = strings.TrimSpace(l)
		k, v, ok := strings.Cut(l, "=")
		if !ok || strings.HasPrefix(l, "#") {
			continue
		}
		k, v = strings.ToLower(strings.TrimSpace(k)), strings.TrimSpace(v)
		a.Raw[k] = v
		switch k {
		case "name":
			a.Name = v
		case "service":
			a.Service = v
		case "dynamic_url":
			a.URLs = append(a.URLs, v)
		case "user":
			a.User = v
		case "acls":
			a.ACLs = strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ' ' })
		case "displayname":
			a.Title = v
		case "entryurl":
			a.Entry = v
		case "icon":
			a.Icon = v
		case "target":
			a.Target = v
		default:
			if reURLKey.MatchString(k) { // url, url2 ...
				a.URLs = append(a.URLs, v)
			}
		}
	}
	if a.Service == "cpanel" {
		a.Service = "cpaneld"
	}
	switch {
	case !reAppName.MatchString(a.Name):
		return a, errors.New("the entry \"name\" is missing or not valid")
	case a.Service != "whostmgr" && a.Service != "cpaneld":
		return a, errors.New("the entry \"service\" must be whostmgr or cpaneld")
	case len(a.URLs) == 0:
		return a, errors.New("the entry \"url\" is missing")
	}
	for _, u := range a.URLs {
		if !strings.HasPrefix(u, "/") || strings.Contains(u, "..") {
			return a, fmt.Errorf("the address %q is not valid", u)
		}
	}
	if a.Entry == "" {
		a.Entry = a.URLs[0]
	}
	if a.Service == "whostmgr" && !strings.HasPrefix(a.Entry, "/") {
		a.Entry = "/cgi/" + a.Entry
	}
	if a.Title == "" {
		a.Title = a.Name
	}
	return a, nil
}

// appCopies has what a plugin has registered with a file that only root can
// read; the panel does not run as root.
const appCopies = Apps + "/.xpanel"

// CopyApps renews the copies. Only root can do it.
func CopyApps() error {
	l, _ := filepath.Glob(p(Apps) + "/*.conf")
	keep := []string{}
	for _, f := range l {
		fi, err := os.Stat(f)
		if err != nil || !fi.Mode().IsRegular() || fi.Mode().Perm()&0o004 != 0 || fi.Size() > 64<<10 {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		if a, err := ParseApp(b); err != nil || a.Name+".conf" != filepath.Base(f) {
			continue
		}
		keep = append(keep, filepath.Base(f))
		if old, err := os.ReadFile(p(appCopies + "/" + filepath.Base(f))); err == nil && string(old) == string(b) {
			continue
		}
		if err := write(appCopies+"/"+filepath.Base(f), b, 0o644); err != nil {
			return err
		}
	}
	old, _ := os.ReadDir(p(appCopies)) //nolint:errcheck // not there: nothing to remove
	for _, e := range old {
		if !slices.Contains(keep, e.Name()) {
			if err := os.Remove(p(appCopies + "/" + e.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}

// Registered lists the applications of a service.
func Registered(service string) []App {
	out := []App{}
	l, _ := filepath.Glob(p(Apps) + "/*.conf")
	sort.Strings(l)
	for _, f := range l {
		b, err := os.ReadFile(f)
		if errors.Is(err, fs.ErrPermission) {
			b, err = os.ReadFile(p(appCopies + "/" + filepath.Base(f)))
		}
		if err != nil {
			continue
		}
		if a, err := ParseApp(b); err == nil && a.Service == service {
			out = append(out, a)
		}
	}
	return out
}

// AppFor finds the registration that covers a path like /cgi/name/index.php.
func AppFor(service, path string) (App, bool) {
	for _, a := range Registered(service) {
		for _, u := range a.URLs {
			dir := strings.TrimRight(strings.TrimSuffix(u, "*"), "/")
			if path == dir || strings.HasPrefix(path, dir+"/") || strings.Contains(filepath.Base(dir), ".") && filepath.Dir(dir) != CGIPath && filepath.Dir(dir) != "/" && strings.HasPrefix(path, filepath.Dir(dir)+"/") {
				return a, true
			}
		}
	}
	return App{}, false
}

// CGIPath is the address of the administration plugins.
const CGIPath = "/cgi"

// IconPath is the address of the pictures for the menu, Icons their folder.
const (
	IconPath = "/addon_plugins"
	Icons    = Base + "/whostmgr/docroot/addon_plugins"
)

// Static are the files of a plugin that are sent as they are. Everything else
// in the folder of a plugin (settings, shell scripts) is not for browsers.
func Static(name string) bool {
	if strings.HasPrefix(filepath.Base(name), ".") {
		return false
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".css", ".js", ".map", ".png", ".gif", ".jpg", ".jpeg", ".svg", ".ico", ".webp", ".woff", ".woff2", ".ttf", ".eot", ".otf", ".html", ".htm":
		return true
	}
	return false
}

// TemplatePath is the address of the files next to the templates of a plugin.
const TemplatePath = "/templates"

// TemplateFile gives the file of such an address, "" when it is none.
func TemplateFile(path string) string {
	parts := strings.Split(path, "/")
	if filepath.Clean(path) != path || !strings.HasPrefix(path, TemplatePath+"/") || len(parts) < 4 || parts[2] == "master_templates" || !Static(path) && filepath.Ext(path) != ".json" {
		return ""
	}
	return Root + Templates + strings.TrimPrefix(path, TemplatePath)
}

// ThemePath is the address of the plugins of accounts.
const ThemePath = "/frontend/jupiter"

// ThemeItems lists the entries plugins have added for accounts.
func ThemeItems() []App {
	out, groups := []App{}, map[string]string{}
	l, _ := filepath.Glob(p(Items) + "/dynamicui_*.conf")
	sort.Strings(l)
	for _, f := range l {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(b), "\n") {
			m := map[string]string{}
			for _, kv := range strings.Split(strings.TrimSpace(line), ",") {
				if k, v, ok := strings.Cut(kv, "=>"); ok {
					m[strings.TrimSpace(k)] = strings.TrimSpace(v)
				}
			}
			if m["type"] == "group" {
				groups[m["group"]] = m["groupdesc"]
				continue
			}
			if !reAppName.MatchString(m["file"]) || m["url"] == "" || strings.Contains(m["url"], "..") || strings.Contains(m["url"], ":") {
				continue
			}
			entry := m["url"]
			if !strings.HasPrefix(entry, "/") {
				entry = ThemePath + "/" + entry
			}
			full := strings.Contains(entry, ".live.") && !strings.HasSuffix(entry, ".pl") && !asksFrame(entry) // pages with a frame of their own
			out = append(out, App{Name: m["file"], Full: full, Service: "cpaneld", Title: orS(langText(m["itemdesc"]), m["file"]), Entry: entry, Group: m["group"], Feature: m["feature"], Icon: icon(m["file"]), Target: m["target"]})
		}
	}
	out = append(out, softApps()...)
	for i := range out {
		out[i].InGroup = groups[out[i].Group]
	}
	return out
}

// asksFrame: the page has the panel draw its top and bottom, so it belongs
// inside the panel.
func asksFrame(entry string) bool {
	path, _, _ := strings.Cut(entry, "?")
	f := p(Theme) + strings.TrimPrefix(path, ThemePath)
	fi, err := os.Stat(f)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > 256<<10 {
		return false
	}
	b, err := os.ReadFile(f)
	return err == nil && strings.Contains(string(b), "->header(")
}

var reLangText = regexp.MustCompile(`^\$LANG\{['"]?(.*?)['"]?\}$`)

// langText takes the text out of $LANG{'text'}.
func langText(s string) string {
	if m := reLangText.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	return s
}

func orS(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func icon(id string) string {
	for _, ext := range []string{".svg", ".png", ".gif"} {
		if _, err := os.Stat(p(Theme + "/branding/" + id + ext)); err == nil {
			return ThemePath + "/branding/" + id + ext
		}
	}
	return ""
}

// ServerID names this installation towards plugins that count servers
// (Softaculous asks its licence server with it). It is made from the machine
// id of the system, which itself is not given away, and stays the same.
func ServerID() (string, error) {
	b, err := os.ReadFile(p("/etc/machine-id"))
	if err != nil {
		return "", err
	}
	h := hmac.New(sha256.New, bytes.TrimSpace(b))
	h.Write([]byte("xpanel server id"))
	return hex.EncodeToString(h.Sum(nil))[:32], nil
}

// ---- the tools ----------------------------------------------------------------------------

// Tool runs one of the small commands; handled is false for the others.
func Tool(name string, args []string, out io.Writer) (code int, handled bool) {
	fail := func(err error) (int, bool) { fmt.Fprintln(out, err); return 1, true }
	if f := more[name]; f != nil {
		if err := f(args, out); err != nil {
			return fail(err)
		}
		return 0, true
	}
	switch name {
	case "cpanel":
		if len(args) == 1 && args[0] == "-S" {
			id, err := ServerID()
			if err != nil {
				return fail(err)
			}
			fmt.Fprintln(out, id)
			return 0, true
		}
		// -F asks for the kind of cPanel licence. This server has none, so it
		// is not answered.
		if len(args) != 1 || args[0] != "-V" {
			return fail(errors.New("Usage: cpanel -V|-S"))
		}
		v := strings.Split(Version, ".")
		fmt.Fprintf(out, "%s.%s (build %s)\n", v[1], v[2], v[3])
		return 0, true
	case "register_appconfig":
		if len(args) != 1 {
			return fail(errors.New("Usage: register_appconfig FILE"))
		}
		b, err := os.ReadFile(args[0])
		if err != nil {
			return fail(err)
		}
		a, err := ParseApp(b)
		if err != nil {
			return fail(err)
		}
		if err := os.MkdirAll(p(Apps), 0o755); err != nil {
			return fail(err)
		}
		if err := write(Apps+"/"+a.Name+".conf", b, 0o644); err != nil {
			return fail(err)
		}
		fmt.Fprintln(out, a.Name, "registered")
		return 0, true
	case "unregister_appconfig", "is_registered_with_appconfig":
		svc, n := "", ""
		switch len(args) {
		case 1:
			n = args[0]
		case 2:
			svc, n = args[0], args[1]
		}
		if b, err := os.ReadFile(n); err == nil && strings.Contains(n, "/") { // the file it was registered with
			if a, err := ParseApp(b); err == nil && a.Name != "" {
				n = a.Name
			}
		}
		n = strings.TrimSuffix(filepath.Base(n), ".conf")
		if !reAppName.MatchString(n) {
			return fail(errors.New("Usage: " + name + " [SERVICE] NAME"))
		}
		b, err := os.ReadFile(p(Apps + "/" + n + ".conf"))
		found := err == nil
		if found && svc != "" {
			a, err := ParseApp(b)
			found = err == nil && a.Service == svc
		}
		if name == "is_registered_with_appconfig" {
			fmt.Fprintln(out, map[bool]int{true: 1}[found])
			return map[bool]int{false: 1}[found], true
		}
		if !found {
			return fail(errors.New(n + " is not registered"))
		}
		if err := errors.Join(os.Remove(p(Apps+"/"+n+".conf")), CopyApps()); err != nil {
			return fail(err)
		}
		fmt.Fprintln(out, n, "unregistered")
		return 0, true
	case "show_appconfig":
		for _, s := range []string{"whostmgr", "cpaneld"} {
			for _, a := range Registered(s) {
				fmt.Fprintf(out, "%s\n\tservice: %s\n\tdisplayname: %s\n\turl: %s\n\tuser: %s\n\tacls: %s\n", a.Name, a.Service, a.Title, strings.Join(a.URLs, " "), a.User, strings.Join(a.ACLs, ","))
			}
		}
		return 0, true
	}
	return 0, false
}

// PluginEntry is a line of the install.json of a plugin for accounts.
type PluginEntry struct {
	Type    string `json:"type"`
	ID      string `json:"id"`
	Name    string `json:"name"`
	Group   string `json:"group_id"`
	URI     string `json:"uri"`
	Icon    string `json:"icon"`
	Order   any    `json:"order"`
	Feature any    `json:"featuremanager"`
	Target  string `json:"target"`
}

func readEntries(dir string) ([]PluginEntry, error) {
	b, err := os.ReadFile(filepath.Join(dir, "install.json"))
	if err != nil {
		return nil, err
	}
	var l []PluginEntry
	if err := json.Unmarshal(b, &l); err != nil {
		var one PluginEntry
		if json.Unmarshal(b, &one) != nil {
			return nil, fmt.Errorf("install.json: %w", err)
		}
		l = []PluginEntry{one}
	}
	return l, nil
}

var reLineValue = strings.NewReplacer(",", " ", "\n", " ", "\r", " ", "=>", " ")

// InstallPlugin adds the entries of an unpacked plugin to the start page of
// accounts. The plugin copies its own pages.
func InstallPlugin(dir string) ([]string, error) {
	l, err := readEntries(dir)
	if err != nil {
		return nil, err
	}
	done := []string{}
	for _, e := range l {
		if e.Type == "group" && reAppName.MatchString(e.ID) {
			if err := os.MkdirAll(p(Items), 0o755); err != nil {
				return done, err
			}
			if err := write(Items+"/dynamicui_group_"+e.ID+".conf", fmt.Appendf(nil, "group=>%s,groupdesc=>%s,type=>group\n", e.ID, reLineValue.Replace(orS(e.Name, e.ID))), 0o644); err != nil {
				return done, err
			}
			continue
		}
		if e.Type != "link" {
			continue
		}
		if !reAppName.MatchString(e.ID) || e.URI == "" || strings.Contains(e.URI, "..") || strings.Contains(e.URI, ":") {
			return done, fmt.Errorf("install.json: the entry %q is not valid", e.ID)
		}
		if e.Icon != "" {
			src := filepath.Join(dir, filepath.Base(e.Icon))
			ext := strings.ToLower(filepath.Ext(src))
			if !slices.Contains([]string{".svg", ".png", ".gif"}, ext) {
				return done, fmt.Errorf("the picture %q must be svg, png or gif", e.Icon)
			}
			fi, err := os.Lstat(src)
			if err != nil {
				return done, err
			}
			if !fi.Mode().IsRegular() || fi.Size() > 1<<20 {
				return done, fmt.Errorf("the picture %q is not a file of at most 1 MB", e.Icon)
			}
			b, err := os.ReadFile(src)
			if err != nil {
				return done, err
			}
			if err := os.MkdirAll(p(Theme+"/branding"), 0o755); err != nil {
				return done, err
			}
			if err := write(Theme+"/branding/"+e.ID+ext, b, 0o644); err != nil {
				return done, err
			}
		}
		feature := ""
		if e.Feature == true || e.Feature == "1" || e.Feature == 1.0 || e.Feature == "true" {
			feature = e.ID
		}
		v := reLineValue.Replace
		line := fmt.Sprintf("file=>%s,itemdesc=>%s,group=>%s,url=>%s,feature=>%s,target=>%s,type=>image\n", e.ID, v(orS(e.Name, e.ID)), v(orS(e.Group, "software")), v(e.URI), feature, v(e.Target))
		if err := os.MkdirAll(p(Items), 0o755); err != nil {
			return done, err
		}
		if err := write(Items+"/dynamicui_"+e.ID+".conf", []byte(line), 0o644); err != nil {
			return done, err
		}
		done = append(done, e.ID)
	}
	return done, nil
}

// UninstallPlugin takes the entries away again.
func UninstallPlugin(dir string) ([]string, error) {
	l, err := readEntries(dir)
	if err != nil {
		return nil, err
	}
	done := []string{}
	for _, e := range l {
		if e.Type == "group" && reAppName.MatchString(e.ID) {
			_ = os.Remove(p(Items + "/dynamicui_group_" + e.ID + ".conf"))
		}
		if e.Type != "link" || !reAppName.MatchString(e.ID) {
			continue
		}
		if err := os.Remove(p(Items + "/dynamicui_" + e.ID + ".conf")); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return done, err
		}
		for _, ext := range []string{".svg", ".png", ".gif"} {
			_ = os.Remove(p(Theme + "/branding/" + e.ID + ext))
		}
		done = append(done, e.ID)
	}
	return done, nil
}
