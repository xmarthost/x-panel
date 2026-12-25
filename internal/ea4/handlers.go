// SPDX-License-Identifier: Apache-2.0

package ea4

// The PHP handler of every installed version, as MultiPHP Manager shows it.
// php.conf keeps the choice, where other software reads it too; HandlerConf
// tells Apache. LiteSpeed always runs PHP itself (LSAPI).

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/xmarthost/x-panel/internal/distro"
)

const (
	HandlerNone  = "none" // PHP-FPM
	HandlerLSAPI = "lsapi"
	HandlerCGI   = "cgi"
	HandlerSuPHP = "suphp"

	HandlerConf = "/etc/apache2/conf.d/00-xpanel-php.conf"
	// the only folder outside of a website from which suexec of EasyApache 4 runs programs
	cgiDir = "/usr/local/cpanel/cgi-sys"
	wheel  = 10 // suexec wants root:wheel for that folder and its programs
	// INIDir has the PHP settings of the accounts for cgi and suphp: <user>-<83|alt-83>/xpanel.ini
	INIDir     = "/etc/apache2/xpanel-php.d/ini"
	suphpConf  = "/etc/suphp.conf"
	moduleDir  = "/usr/lib64/apache2/modules/"
	altPkgDir  = Dir + "/additional-pkg-prefixes"
	vendorDir  = Dir + "/profiles/vendor"
	suphpStart = "; xPanel: begin"
	suphpEnd   = "; xPanel: end"
)

func have(p string) bool { _, err := os.Stat(root + p); return err == nil }

// AltInstalled lists the installed PHP versions of CloudLinux, "alt-php83" ...
func AltInstalled() (out []string) {
	m, _ := filepath.Glob(root + "/opt/alt/php[0-9][0-9]/usr/bin/lsphp") //nolint:errcheck
	for _, f := range m {
		out = append(out, "alt-"+strings.Split(strings.TrimPrefix(f, root), "/")[3])
	}
	return out
}

func allInstalled() []string { return append(PHPInstalled(), AltInstalled()...) }

func phpBin(name, prog string) string {
	if n := strings.TrimPrefix(name, "alt-"); n != name {
		return "/opt/alt/" + n + "/usr/bin/" + prog
	}
	return "/opt/cpanel/" + name + "/root/usr/bin/" + prog
}

// Available are the handlers that work for a version on this server.
func Available(name string) []string {
	alt := strings.HasPrefix(name, "alt-")
	fpm := "/opt/cpanel/" + name + "/root/usr/sbin/php-fpm"
	if alt {
		fpm = "/opt/alt/" + name[4:] + "/usr/sbin/php-fpm"
	}
	if Replaced() {
		return []string{HandlerLSAPI, HandlerNone}
	}
	out := []string{}
	cgi := have(filepath.Dir(cgiDir)) && have(phpBin(name, "php-cgi"))
	if cgi && have("/usr/sbin/suexec") && have(moduleDir+"mod_suexec.so") {
		out = append(out, HandlerCGI)
	}
	if have(moduleDir+"mod_lsapi.so") && have(phpBin(name, "lsphp")) {
		out = append(out, HandlerLSAPI)
	}
	if have(fpm) {
		out = append(out, HandlerNone)
	}
	if cgi && have(moduleDir+"mod_suphp.so") {
		out = append(out, HandlerSuPHP)
	}
	return out
}

func parsePHPConf(s string) (def string, m map[string]string) {
	def, m = "ea-php83", map[string]string{}
	for _, l := range strings.Split(s, "\n") {
		k, v, ok := strings.Cut(l, ":")
		if k, v = strings.TrimSpace(k), strings.Trim(v, " '\"\t\r"); !ok || v == "" {
			continue
		} else if k == "default" {
			def = v
		} else {
			m[k] = v
		}
	}
	return def, m
}

// pickHandler is the handler in use: the chosen one if it works here. The
// versions of CloudLinux start with lsapi, like CloudLinux sets them up.
func pickHandler(name, chosen string, can []string) string {
	if slices.Contains(can, chosen) {
		return chosen
	}
	want := HandlerNone
	if chosen == "" && strings.HasPrefix(name, "alt-") {
		want = HandlerLSAPI
	}
	for _, h := range []string{want, HandlerNone} {
		if slices.Contains(can, h) {
			return h
		}
	}
	if len(can) > 0 {
		return can[0]
	}
	return HandlerNone
}

// HandlersInUse maps every installed version to its handler.
func HandlersInUse() map[string]string {
	b, _ := os.ReadFile(root + distro.EA4PHP) //nolint:errcheck // not there on a new server
	_, m := parsePHPConf(string(b))
	out := map[string]string{}
	for _, n := range allInstalled() {
		out[n] = pickHandler(n, m[n], Available(n))
	}
	return out
}

// HandlerVar is the name of the Apache variable that holds the handler of a version.
func HandlerVar(name string) string {
	return "XP_" + strings.ToUpper(strings.ReplaceAll(name, "-", ""))
}

// handlerText is HandlerConf. The sites use PHP-FPM for a version that has no
// variable here, so another handler needs no change to the files of the sites.
func handlerText(use map[string]string) string {
	names := []string{}
	kinds := map[string]bool{}
	for n, h := range use {
		if h != HandlerNone {
			names = append(names, n)
			kinds[h] = true
		}
	}
	slices.Sort(names)
	b := "# Managed by xPanel: the PHP handlers of MultiPHP Manager. LiteSpeed runs PHP itself.\n<IfModule !LiteSpeed>\n"
	if kinds[HandlerLSAPI] {
		b += "    <IfModule lsapi_module>\n        lsapi_engine On\n    </IfModule>\n"
	}
	if kinds[HandlerSuPHP] {
		b += "    <IfModule suphp_module>\n        suPHP_Engine On\n    </IfModule>\n"
	}
	if kinds[HandlerCGI] {
		b += "    ScriptAlias /xpanel-php-cgi/ \"" + cgiDir + "/\"\n    <Directory \"" + cgiDir + "\">\n        Options +ExecCGI\n        AllowOverride None\n" +
			"        Require env REDIRECT_STATUS\n    </Directory>\n"
	}
	for _, n := range names {
		switch use[n] {
		case HandlerLSAPI:
			b += "    Define " + HandlerVar(n) + " application/x-httpd-" + n + "___lsphp\n"
		case HandlerCGI:
			b += "    Define " + HandlerVar(n) + " application/x-httpd-" + n + "\n    Action application/x-httpd-" + n + " /xpanel-php-cgi/" + n + "\n"
		case HandlerSuPHP:
			b += "    Define " + HandlerVar(n) + " application/x-suphp-" + n + "\n    <IfModule suphp_module>\n        suPHP_AddHandler application/x-suphp-" + n + "\n    </IfModule>\n"
		}
	}
	return b + "</IfModule>\n"
}

// cgiScript starts PHP as the account, with the settings from its pool.
func cgiScript(name string) string {
	v := strings.Replace(strings.TrimPrefix(name, "ea-php"), "alt-php", "alt-", 1)
	return "#!/bin/sh\n# Managed by xPanel: PHP as CGI\nd=" + INIDir + "/$(/usr/bin/id -un)-" + v + "\n" +
		"[ ! -d \"$d\" ] || export PHP_INI_SCAN_DIR=\":$d\"\nexec " + phpBin(name, "php-cgi") + "\n"
}

var reSuPHPOwn = regexp.MustCompile(`(?s)` + suphpStart + `.*?` + suphpEnd + `\n`)

// suphpText adds our handlers to the section [handlers] of suphp.conf.
func suphpText(old string, names []string) string {
	s := reSuPHPOwn.ReplaceAllString(old, "")
	if len(names) == 0 {
		return s
	}
	own := suphpStart + "\n"
	for _, n := range names {
		own += "application/x-suphp-" + n + "=\"php:" + cgiDir + "/" + n + "\"\n"
	}
	return strings.Replace(s, "[handlers]\n", "[handlers]\n"+own+suphpEnd+"\n", 1)
}

// writeHandlers brings php.conf and the files for Apache in line with the
// installed versions; changed tells whether Apache has to read them again.
func writeHandlers() (changed bool, err error) {
	old, _ := os.ReadFile(root + distro.EA4PHP) //nolint:errcheck // not there on a new server
	if _, err := write(root+distro.EA4PHP, phpConf(string(old), allInstalled(), Available)); err != nil {
		return false, err
	}
	use := HandlersInUse()
	// for every version that can use them: a request that runs while the handler changes still finds its program
	names, su := []string{}, []string{}
	for _, n := range allInstalled() {
		can := Available(n)
		if slices.Contains(can, HandlerCGI) || slices.Contains(can, HandlerSuPHP) {
			names = append(names, n)
		}
		if slices.Contains(can, HandlerSuPHP) {
			su = append(su, n)
		}
	}
	for _, n := range names {
		f := root + cgiDir + "/" + n
		if _, err := write(f, cgiScript(n)); err != nil {
			return false, err
		}
		if err := os.Chmod(f, 0o755); err != nil { // #nosec G302 -- a program for the accounts
			return false, err
		}
		if os.Getuid() == 0 { // not in the tests
			for _, p := range []string{root + cgiDir, f} {
				if err := os.Chown(p, 0, wheel); err != nil {
					return false, err
				}
			}
		}
	}
	if b, err := os.ReadFile(root + suphpConf); err == nil {
		if _, err := write(root+suphpConf, suphpText(string(b), su)); err != nil {
			return false, err
		}
	}
	return write(root+HandlerConf, handlerText(use))
}

var ErrHandler = errors.New("not a handler for this version")

// SetHandler writes the handler of one version; undo takes the change back.
func SetHandler(name, handler string) (undo func(), err error) {
	if !slices.Contains(allInstalled(), name) || !slices.Contains(Available(name), handler) {
		return nil, ErrHandler
	}
	old, err := os.ReadFile(root + distro.EA4PHP)
	if err != nil {
		return nil, err
	}
	def, m := parsePHPConf(string(old))
	m[name] = handler
	s := "default: " + def + "\n"
	for _, n := range allInstalled() {
		s += n + ": " + m[n] + "\n"
	}
	undo = func() {
		if _, err := write(root+distro.EA4PHP, string(old)); err == nil {
			_, _ = writeHandlers() //nolint:errcheck // the old files worked
		}
	}
	if _, err = write(root+distro.EA4PHP, s); err == nil {
		_, err = writeHandlers()
	}
	if err != nil {
		undo()
		return nil, err
	}
	return undo, nil
}

// Sync runs after a change of CloudLinux's PHP packages. Apache reads its
// files again only when a handler is concerned.
func Sync(ctx context.Context) error {
	changed, err := writeHandlers()
	if err != nil || !changed || Replaced() {
		return err
	}
	if out, err := run(ctx, "/usr/sbin/httpd", "-t"); err != nil {
		return errors.New(out)
	}
	if out, err := run(ctx, "systemctl", "reload", "httpd"); err != nil {
		return errors.New(out)
	}
	return nil
}

// CloudLinux reports whether the server runs CloudLinux.
func CloudLinux() bool { return have("/etc/cloudlinux-release") }

// VendorProfiles is the package with the profiles of CloudLinux.
const VendorProfiles = "ea-profiles-cloudlinux"

// WantVendorProfiles: a server that was converted to CloudLinux has no
// profiles of CloudLinux until this package is there.
func WantVendorProfiles() bool {
	return CloudLinux() && !have(vendorDir+"/cloudlinux/default.json")
}
