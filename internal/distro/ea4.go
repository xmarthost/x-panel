package distro

import (
	"os"
	"path/filepath"
	"regexp"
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
func EAName(v string) string { return "ea-php" + nodot(v) }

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
	for _, p := range []string{"/usr/bin/php" + v, "/opt/cpanel/" + EAName(v) + "/root/usr/bin/php", "/opt/remi/php" + strings.ReplaceAll(v, ".", "") + "/root/usr/bin/php"} {
		if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() {
			return p
		}
	}
	return ""
}
