// SPDX-License-Identifier: Apache-2.0

package ea4

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
)

var (
	rePkg   = regexp.MustCompile(`^(ea-[a-z0-9][a-zA-Z0-9_.+-]{0,80}|alt-php\d\d(-[a-zA-Z0-9_.+-]{1,80})?)$`)
	rePHP   = regexp.MustCompile(`^(ea|alt)-php(\d)(\d+)(-.+)?$`)
	reNever = regexp.MustCompile(`^ea-(apache24-config(-runtime)?|cpanel-tools|php-cli.*|apache24-mod_bwlimited|apache24-mod_cpanel.*|nginx.*|profiles-cpanel|passenger.*|apache24-mod-passenger|php\d\d-php|php\d\d-scldevel)$`)
	reExtra = regexp.MustCompile(`^ea-(nodejs\d+|modsec2-rules-owasp-crs|apache24-manual)$`)
	reID    = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,60}$`)
	reTag   = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N} ./®_+-]{0,40}$`)
)

// ValidPackage reports whether a name can be given to the package helper.
func ValidPackage(n string) bool { return rePkg.MatchString(n) }

// Kind sorts a package into a step of the screen. "other" are libraries that
// only come along with something else, and packages that do not work here.
func Kind(n string) (kind, php string) {
	if m := rePHP.FindStringSubmatch(n); m != nil {
		v := m[2] + "." + m[3]
		if m[1] == "alt" {
			v = "alt-" + v
		}
		switch {
		case m[4] == "":
			return "php", v
		case m[1] == "ea" && (m[4] == "-php" || m[4] == "-scldevel"):
			return "other", v // mod_php: every site would run as the web server
		}
		return "ext", v
	}
	switch {
	case strings.HasPrefix(n, "ea-apache24-mod_mpm_"):
		return "mpm", ""
	case n == "ea-apache24-mod_ruid2", strings.HasPrefix(n, "ea-apache24-mod-passenger"):
		return "other", ""
	case n == "ea-apache24-mod_lsapi" && !CloudLinux(): // works on CloudLinux only
		return "other", ""
	case strings.HasPrefix(n, "ea-apache24-mod"):
		return "module", ""
	case reExtra.MatchString(n):
		return "extra", ""
	}
	return "other", ""
}

func php(v string, more ...string) (out []string) {
	out = append(out, "ea-php"+v)
	l := []string{"php-cli", "php-fpm", "php-bcmath", "php-calendar", "php-curl", "php-exif", "php-fileinfo", "php-ftp", "php-gd", "php-gettext", "php-gmp", "php-iconv", "php-intl", "php-mbstring", "php-mysqlnd", "php-pdo", "php-posix", "php-soap", "php-sockets", "php-sodium", "php-xml", "php-zip"}
	if v < "85" {
		l = append(l, "php-opcache")
	}
	for _, e := range append(l, more...) {
		out = append(out, "ea-php"+v+"-"+e)
	}
	return out
}

var allExt = []string{"php-bz2", "php-dba", "php-enchant", "php-imap", "php-ldap",
	"php-memcached", "php-odbc", "php-pgsql", "php-process", "php-pspell", "php-snmp", "php-tidy"}

func apache(mpm string, more ...string) []string {
	out := []string{}
	for _, p := range append(Packages(), more...) {
		if p == "ea-apache24-mod_mpm_event" {
			p = "ea-apache24-mod_mpm_" + mpm
		}
		out = append(out, p)
	}
	return append(out, "ea-apache24-tools", "ea-apache24-mod_security2", "ea-modsec2-rules-owasp-crs")
}

// builtin are the profiles that come with xPanel.
func builtin() []rpc.EA4Profile {
	all := apache("event", "ea-apache24-mod_brotli", "ea-apache24-mod_http2")
	for _, v := range []string{"81", "82", "83", "84", "85"} {
		m := allExt
		if v >= "84" {
			m = slices.DeleteFunc(slices.Clone(allExt), func(e string) bool { return e == "php-imap" || e == "php-pspell" })
		}
		all = append(all, php(v, m...)...)
	}
	return []rpc.EA4Profile{
		{ID: "allphp", Name: "All PHP Options", Desc: "Every supported PHP version with the common extensions.", Tags: []string{"Apache 2.4", "PHP 8.1", "PHP 8.2", "PHP 8.3", "PHP 8.4", "PHP 8.5"}, Pkgs: all},
		{ID: "default", Name: "Default", Desc: "The packages of a new xPanel server.", Tags: []string{"Apache 2.4", "PHP 8.3"}, Pkgs: append(apache("event"), php("83")...)},
		{ID: "current", Name: "Current PHP", Desc: "The two newest supported PHP versions next to the default one.", Tags: []string{"Apache 2.4", "PHP 8.3", "PHP 8.4", "PHP 8.5"}, Pkgs: slices.Concat(apache("event"), php("83"), php("84"), php("85"))},
		{ID: "itk", Name: "Default and MPM ITK", Desc: "Apache answers every site as the user who owns it. Slower than the other choices.", Tags: []string{"Apache 2.4", "PHP 8.3", "MPM ITK"}, Pkgs: append(apache("itk"), php("83")...)},
		{ID: "worker", Name: "Worker MPM", Desc: "The default packages with the threaded worker module.", Tags: []string{"Apache 2.4", "PHP 8.3", "MPM Worker"}, Pkgs: append(apache("worker"), php("83")...)},
	}
}

var ErrProfile = errors.New("not a profile")

// CleanProfile checks a profile made here or brought from another server.
// Packages this server does not take are left out.
func CleanProfile(p *rpc.EA4Profile) error {
	if err := cleanProfile(p); err != nil {
		return err
	}
	p.Vendor, p.Skipped, p.Custom = "", nil, true
	return nil
}

func cleanProfile(p *rpc.EA4Profile) error {
	p.Name, p.Desc = strings.TrimSpace(p.Name), strings.TrimSpace(p.Desc)
	if !reID.MatchString(p.ID) || p.Name == "" || len(p.Name) > 100 || len(p.Desc) > 1000 || len(p.Pkgs) > 5000 || strings.ContainsAny(p.Name+p.Version, "\n\r\x00") || len(p.Version) > 20 {
		return ErrProfile
	}
	tags := []string{}
	for _, t := range p.Tags {
		if t = strings.TrimSpace(t); reTag.MatchString(t) && !slices.Contains(tags, t) && len(tags) < 30 {
			tags = append(tags, t)
		}
	}
	seen := []string{}
	for _, n := range p.Pkgs {
		if !ValidPackage(n) {
			return ErrProfile
		}
		if reNever.MatchString(n) {
			p.Skipped = append(p.Skipped, n)
			continue
		}
		seen = append(seen, n)
	}
	slices.Sort(seen)
	p.Tags, p.Pkgs = tags, slices.Compact(seen)
	if len(p.Pkgs) == 0 {
		return ErrProfile
	}
	return nil
}

// Profiles lists the built-in profiles and the ones in the custom folder.
func Profiles() []rpc.EA4Profile {
	out := []rpc.EA4Profile{}
	m, _ := filepath.Glob(filepath.Join(CustomDir, "*.json")) //nolint:errcheck
	sort.Strings(m)
	for _, f := range m {
		var p rpc.EA4Profile
		b, err := os.ReadFile(f)
		if err != nil || len(b) > 1<<20 || json.Unmarshal(b, &p) != nil {
			continue
		}
		p.ID = strings.TrimSuffix(filepath.Base(f), ".json")
		if CleanProfile(&p) == nil {
			out = append(out, p)
		}
	}
	return append(append(out, vendorProfiles()...), builtin()...)
}

// vendorProfiles reads the profiles that packages bring, such as
// ea-profiles-cloudlinux: profiles/vendor/<vendor>/<id>.json.
func vendorProfiles() (out []rpc.EA4Profile) {
	m, _ := filepath.Glob(root + vendorDir + "/*/*.json") //nolint:errcheck
	for _, f := range m {
		vendor := filepath.Base(filepath.Dir(f))
		var p rpc.EA4Profile
		b, err := os.ReadFile(f)
		if err != nil || !reID.MatchString(vendor) || len(b) > 1<<20 || json.Unmarshal(b, &p) != nil {
			continue
		}
		p.ID, p.Skipped = strings.TrimSuffix(filepath.Base(f), ".json"), nil
		p.Name, p.Desc = neutral.Replace(p.Name), neutral.Replace(p.Desc)
		if cleanProfile(&p) == nil {
			p.Vendor, p.Custom = vendor, false
			out = append(out, p)
		}
	}
	slices.SortStableFunc(out, func(a, b rpc.EA4Profile) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// The profiles name the panel they were written for.
var neutral = strings.NewReplacer("cPanel + ", "", "cPanel ", "", "cPanel", "xPanel")

// CustomDir holds the administrator's own profiles.
var CustomDir = Dir + "/profiles/custom"

// SaveProfile writes one; fs.ErrExist when the file is there already.
func SaveProfile(p rpc.EA4Profile, overwrite bool) error {
	if err := CleanProfile(&p); err != nil {
		return err
	}
	f := filepath.Join(CustomDir, p.ID+".json")
	if _, err := os.Lstat(f); err == nil && !overwrite {
		return os.ErrExist
	}
	b, err := json.MarshalIndent(map[string]any{"name": p.Name, "desc": p.Desc, "version": p.Version, "tags": p.Tags, "pkgs": p.Pkgs}, "", "   ")
	if err != nil {
		return err
	}
	_, err = write(f, string(b)+"\n")
	return err
}

// DeleteProfile removes one of the administrator's own profiles.
func DeleteProfile(id string) error {
	if !reID.MatchString(id) {
		return ErrProfile
	}
	return os.Remove(filepath.Join(CustomDir, id+".json"))
}
