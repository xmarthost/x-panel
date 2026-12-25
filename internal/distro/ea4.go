package distro

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// EasyApache 4 on AlmaLinux: Apache and PHP come from the ea-* packages, in
// the folders that software for hosting servers expects.
const (
	EA4Paths  = "/etc/cpanel/ea4/paths.conf"
	EA4PHP    = "/etc/cpanel/ea4/php.conf" // "default: ea-php83"
	EA4Mark   = "/etc/cpanel/ea4/is_ea4"   // other software looks for this empty file
	eaDefault = "8.3"
)

var reEADefault = regexp.MustCompile(`(?m)^default:\s*'?ea-php(\d)(\d+)'?\s*$`)

// DetectEA4 switches the layout to EasyApache 4 where the installer set it up.
func (l *Layout) DetectEA4(root string) {
	if l.Family != RHEL {
		return
	}
	if _, err := os.Stat(filepath.Join(root, EA4Paths)); err != nil {
		return
	}
	def := eaDefault
	if b, err := os.ReadFile(filepath.Join(root, EA4PHP)); err == nil {
		if m := reEADefault.FindSubmatch(b); m != nil {
			def = string(m[1]) + "." + string(m[2])
		}
	}
	l.UseEA4(def)
}

// UseEA4 sets the paths of the EasyApache 4 packages.
func (l *Layout) UseEA4(defaultPHP string) {
	l.EA4, l.DefaultPHP = true, defaultPHP
	l.ApacheDir, l.ApacheVhosts, l.ApacheUser = "/etc/apache2", "/etc/apache2/xpanel.d", "nobody"
}

// EAName is the package prefix of a PHP version: 8.3 -> ea-php83.
func EAName(v string) string {
	if IsAlt(v) {
		return "alt-php" + nodot(v[len(altPrefix):])
	}
	return "ea-php" + nodot(v)
}

// altPrefix marks the PHP versions of CloudLinux: "alt-8.3" is alt-php83.
const altPrefix = "alt-"

// IsAlt reports whether a version is one of CloudLinux (/opt/alt/phpNN).
func IsAlt(v string) bool { return strings.HasPrefix(v, altPrefix) }

var reName = regexp.MustCompile(`^(ea|alt)-php(\d)(\d)$`)

// PHPVersionOf turns ea-php83 into 8.3 and alt-php83 into alt-8.3, "" for other names.
func PHPVersionOf(name string) string {
	m := reName.FindStringSubmatch(name)
	if m == nil {
		return ""
	}
	if m[1] == "alt" {
		return altPrefix + m[2] + "." + m[3]
	}
	return m[2] + "." + m[3]
}

// AllPHP are all versions a site can have: the ones the panel offers, older
// ones that CloudLinux still keeps for EasyApache 4, and its own (alt).
var AllPHP = func() []string {
	old := []string{"5.6", "7.0", "7.1", "7.2", "7.3", "7.4"}
	out := append(old, KnownPHP...)
	for _, v := range slices.Concat([]string{"5.2", "5.3", "5.4", "5.5"}, out) {
		out = append(out, altPrefix+v)
	}
	return out
}()

// Installed reports whether the version is on this server.
func (p PHP) Installed() bool {
	f := p.Binary
	if p.LSPHP != "" { // alt-php52 has no PHP-FPM
		f = p.LSPHP
	}
	_, err := os.Stat(f)
	return err == nil
}

// HasFPM reports whether the version can run as PHP-FPM.
func (p PHP) HasFPM() bool { _, err := os.Stat(p.Binary); return err == nil }

func altPHP(v string) PHP {
	n := EAName(v)
	r := "/opt/alt/" + strings.TrimPrefix(n, "alt-")
	return PHP{Version: v, Unit: n + "-fpm", Binary: r + "/usr/sbin/php-fpm", LSPHP: r + "/usr/bin/lsphp", PoolDir: r + "/etc/php-fpm.d",
		Socket: func(u string) string { return r + "/var/run/xpanel-" + u + ".sock" }}
}

func eaPHP(v string) PHP {
	n := EAName(v)
	r := "/opt/cpanel/" + n + "/root"
	return PHP{Version: v, Unit: n + "-php-fpm", Binary: r + "/usr/sbin/php-fpm", PoolDir: r + "/etc/php-fpm.d",
		Socket: func(u string) string { return r + "/usr/var/run/php-fpm/xpanel-" + u + ".sock" }}
}

// eaExt names the packages whose suffix differs from the extension.
var eaExt = map[string]string{"mysql": "php-mysqlnd", "apcu": "php-apcu", "igbinary": "php-igbinary", "imagick": "php-imagick",
	"memcached": "php-memcached", "redis": "php-redis", "sqlite3": "php-pdo", "xsl": "php-xml", "bz2": "php-bz2"}

func eaPackage(v, ext string) string {
	s := "php-" + ext
	if x, ok := eaExt[ext]; ok {
		s = x
	}
	return EAName(v) + "-" + s
}

func eaPHPPackages(v string) []string {
	out := []string{EAName(v)}
	for _, e := range []string{"cli", "fpm", "bcmath", "calendar", "curl", "exif", "fileinfo", "ftp", "gd", "gettext", "gmp", "iconv", "intl", "mbstring", "mysqlnd", "opcache", "pdo", "posix", "soap", "sockets", "sodium", "xml", "zip"} {
		if e == "opcache" && phpAtLeast(v, 8, 5) {
			continue
		}
		out = append(out, EAName(v)+"-php-"+e)
	}
	return out
}

// PHPCLI returns the command line PHP of a version, "" when it is not installed.
func PHPCLI(v string) string {
	if IsAlt(v) {
		p := "/opt/alt/" + strings.TrimPrefix(EAName(v), "alt-") + "/usr/bin/php"
		if _, err := os.Stat(p); err != nil {
			return ""
		}
		return p
	}
	for _, p := range []string{"/usr/bin/php" + v, "/opt/cpanel/" + EAName(v) + "/root/usr/bin/php", "/opt/remi/php" + strings.ReplaceAll(v, ".", "") + "/root/usr/bin/php"} {
		if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() {
			return p
		}
	}
	return ""
}
