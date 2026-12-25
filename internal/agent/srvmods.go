// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/distro"
)

// Module Installers: PEAR and PECL packages, Perl modules and Ruby gems for
// the whole server. An administrator chooses them by name; they come from the
// public archives of each language and are installed as root.

var (
	reGem     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$`)
	reGemRow  = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9._-]*) \((.+)\)$`)
	reExtLine = regexp.MustCompile(`"?((?:zend_)?extension)=([A-Za-z0-9_]+)\.so"?`)
	reExtName = regexp.MustCompile(`^[A-Za-z0-9_]{1,60}$`)

	// srvModRun is replaced in tests.
	srvModRun = srvModExec
)

func init() {
	gateExempt[rpc.MSrvModList] = "server (read-only list of modules)"
	gateExempt[rpc.MSrvModChange] = "server (administrator only; one module by validated name)"
}

func (a *Agent) srvModRoutes() map[string]handler {
	return map[string]handler{rpc.MSrvModList: bind(a.srvModList), rpc.MSrvModChange: bind(a.srvModChange)}
}

// updCombined runs a short program and returns both of its outputs.
func updCombined(ctx context.Context, argv ...string) (string, error) {
	return srvModExec(ctx, 20*time.Second, argv...)
}

func srvModExec(ctx context.Context, limit time.Duration, argv ...string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	cmd := exec.CommandContext(cctx, argv[0], argv[1:]...)
	cmd.Dir = "/"
	cmd.Env = []string{"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL=C", "HOME=/root", "PERL_MM_USE_DEFAULT=1", "NONINTERACTIVE_TESTING=1"}
	cmd.Stdin = strings.NewReader(strings.Repeat("\n", 50)) // the default for every question
	cmd.WaitDelay = 5 * time.Second
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	if cctx.Err() != nil {
		err = errors.New("timed out")
	}
	return out.String(), err
}

// phpTool finds a program (pear, pecl, php-config, php) of one PHP version.
func (a *Agent) phpTool(v, name string) string {
	ph := a.L.PHPFor(v)
	var c []string
	if a.L.Family == distro.Debian {
		c = []string{"/usr/bin/" + name + v}
	}
	if strings.HasPrefix(ph.Binary, "/opt/") {
		c = append(c, filepath.Join(filepath.Dir(filepath.Dir(ph.Binary)), "bin", name))
	} else {
		c = append(c, "/usr/bin/"+name)
	}
	for _, f := range c {
		if fi, err := os.Stat(wp(f)); err == nil && !fi.IsDir() {
			return wp(f)
		}
	}
	return ""
}

// srvModTool returns the program of a kind and the packages that bring it.
func (a *Agent) srvModTool(p rpc.SrvModReq) (string, []string) {
	find := func(f string) string {
		if fi, err := os.Stat(wp(f)); err == nil && !fi.IsDir() {
			return wp(f)
		}
		return ""
	}
	deb := a.L.Family == distro.Debian
	switch p.Kind {
	case rpc.ModPerl:
		if deb {
			return find(cpanmBin), []string{"cpanminus", "gcc", "make"}
		}
		return find(cpanmBin), []string{"perl-App-cpanminus", "perl-devel", "gcc", "make"}
	case rpc.ModGem:
		if deb {
			return find("/usr/bin/gem"), []string{"ruby", "ruby-dev", "gcc", "make"}
		}
		return find("/usr/bin/gem"), []string{"ruby", "ruby-devel", "rubygems", "redhat-rpm-config", "gcc", "make"}
	}
	pre := "php-"
	if ph := a.L.PHPFor(p.PHP); strings.HasPrefix(ph.Binary, "/opt/") {
		pre = "php" + strings.ReplaceAll(p.PHP, ".", "") + "-php-"
		if a.L.EA4 && p.Kind == rpc.ModPEAR {
			pre = distro.EAName(p.PHP) + "-" // ea-php83-pear
		} else if a.L.EA4 {
			pre = distro.EAName(p.PHP) + "-php-"
		}
	}
	pk := []string{pre + "pear"}
	bin := a.phpTool(p.PHP, p.Kind)
	if p.Kind == rpc.ModPECL {
		if deb {
			pk = append(pk, "php"+p.PHP+"-dev", "gcc", "make")
		} else {
			pk = append(pk, pre+"devel", "gcc", "make")
		}
		if a.phpTool(p.PHP, "php-config") == "" /* phpize alone comes without the headers */ {
			bin = ""
		}
	}
	return bin, pk
}

func (a *Agent) srvModCheck(p *rpc.SrvModReq, name bool) error {
	ok := false
	switch p.Kind {
	case rpc.ModPEAR, rpc.ModPECL:
		if p.PHP == "" {
			p.PHP = a.L.DefaultPHP
		}
		if distro.IsAlt(p.PHP) || !slices.Contains(distro.AllPHP, p.PHP) {
			return errf("invalid_php_version", "%q", p.PHP)
		}
		ok = rePEAR.MatchString(p.Name)
	case rpc.ModPerl:
		ok = rePerlMod.MatchString(p.Name)
	case rpc.ModGem:
		ok = reGem.MatchString(p.Name)
	default:
		return errf("mod_invalid_kind", "%q", p.Kind)
	}
	if name && !ok {
		return errf("mod_invalid_name", "%q", p.Name)
	}
	return nil
}

// perlSite lists only what was added to the server later.
var perlSite = strings.Replace(perlScan, "use strict; use File::Find;", "use strict; use File::Find; use Config; my %d=map{$_=>1}@Config{qw(sitelib sitearch)};", 1)

func init() {
	perlSite = strings.Replace(perlSite, "grep { !ref && -d } @INC", "grep { -d } sort keys %d", 1)
}

func (a *Agent) srvModList(ctx context.Context, p rpc.SrvModReq) (rpc.ModListResult, error) {
	res := rpc.ModListResult{Items: []rpc.ModItem{}}
	if err := a.srvModCheck(&p, false); err != nil {
		return res, err
	}
	bin, _ := a.srvModTool(p)
	res.Tool = bin != ""
	run := func(argv ...string) (string, error) {
		out, err := srvModRun(ctx, 5*time.Minute, argv...)
		if err != nil {
			return "", errf("mod_failed", "%s", strings.TrimSpace(lastLines(out, 12)))
		}
		return out, nil
	}
	switch p.Kind {
	case rpc.ModPerl:
		out, err := run(perlBin, "-MConfig", "-e", "print $Config{sitelib}")
		if err != nil {
			return res, err
		}
		res.Path = strings.TrimSpace(out)
		scan := perlSite
		if p.All {
			scan = perlScan
		}
		if out, err = run(perlBin, "-e", scan); err != nil {
			return res, err
		}
		res.Items = parsePairs(out)
	case rpc.ModGem:
		if bin == "" {
			return res, nil
		}
		out, err := run(bin, "environment", "gemdir")
		if err != nil {
			return res, err
		}
		res.Path = strings.TrimSpace(out)
		if out, err = run(bin, "list", "--local"); err != nil {
			return res, err
		}
		for _, l := range strings.Split(out, "\n") {
			m := reGemRow.FindStringSubmatch(strings.TrimSpace(l))
			if m != nil && (p.All || !strings.HasPrefix(m[2], "default: ") || strings.Contains(m[2], ",")) {
				res.Items = append(res.Items, rpc.ModItem{Name: m[1], Version: strings.TrimPrefix(m[2], "default: ")})
			}
		}
	default:
		if bin == "" {
			return res, nil
		}
		key := map[string]string{rpc.ModPEAR: "php_dir", rpc.ModPECL: "ext_dir"}[p.Kind]
		out, err := run(bin, "config-get", key)
		if err != nil {
			return res, err
		}
		res.Path = strings.TrimSpace(out)
		if out, err = run(bin, "list"); err != nil {
			return res, err
		}
		res.Items = parsePEAR(out)
	}
	return res, nil
}

func (a *Agent) srvModChange(ctx context.Context, p rpc.SrvModReq) (rpc.ModOutput, error) {
	var res rpc.ModOutput
	if err := a.srvModCheck(&p, true); err != nil {
		return res, err
	}
	defer a.lock("mods-server")()
	bin, pkgs := a.srvModTool(p)
	if bin == "" {
		if p.Remove {
			return res, errf("mod_tool_missing", "%s", p.Kind)
		}
		r, err := a.pkgInstall(ctx, rpc.PkgInstallParams{Names: pkgs})
		if err != nil {
			return res, err
		}
		if bin, _ = a.srvModTool(p); bin == "" {
			return res, errf("mod_tool_missing", "%s: %s", strings.Join(pkgs, " "), r.Output)
		}
	}
	argv := []string{bin}
	switch p.Kind {
	case rpc.ModPerl:
		if p.Remove {
			argv = append(argv, "--uninstall", "--force", p.Name)
		} else {
			argv = append(argv, "--from", "https://www.cpan.org", "--no-lwp", "--reinstall", "--notest", "--no-man-pages", p.Name)
		}
	case rpc.ModGem:
		if p.Remove {
			argv = append(argv, "uninstall", "--all", "--executables", "--ignore-dependencies", p.Name)
		} else {
			argv = append(argv, "install", "--no-document", p.Name)
		}
	default:
		if p.Remove {
			argv = append(argv, "uninstall", p.Name)
			break
		}
		proxy, stop, err := startPearRelay()
		if err != nil {
			return res, err
		}
		defer stop()
		argv = append(argv, "-d", "http_proxy="+proxy, "-d", "cache_ttl=0", "install", "--force")
		if p.Kind == rpc.ModPEAR {
			argv = append(argv, "--alldeps")
		}
		argv = append(argv, p.Name)
	}
	out, err := srvModRun(ctx, 25*time.Minute, argv...)
	res.Output = tail(out)
	// pear and pecl leave with 0 although nothing was installed
	if err == nil && (p.Kind == rpc.ModPEAR || p.Kind == rpc.ModPECL) && !p.Remove && !strings.Contains(out, "install ok:") {
		err = errors.New("not installed")
	}
	if err != nil {
		return res, errf("mod_failed", "%s", strings.TrimSpace(lastLines(out, 12)))
	}
	if p.Kind == rpc.ModPECL {
		if err := a.peclSwitch(ctx, p, out); err != nil {
			return res, err
		}
	}
	a.Log.Info("audit", "action", map[bool]string{false: "mods.server.install", true: "mods.server.remove"}[p.Remove], "kind", p.Kind, "name", p.Name, "php", p.PHP)
	return res, nil
}

// peclIniDirs are the folders PHP reads for one version.
func (a *Agent) peclIniDirs(v string) []string {
	ph := a.L.PHPFor(v)
	switch {
	case a.L.Family == distro.Debian:
		return []string{"/etc/php/" + v + "/fpm/conf.d", "/etc/php/" + v + "/cli/conf.d"}
	case strings.HasPrefix(ph.Binary, "/opt/"):
		return []string{filepath.Join(filepath.Dir(ph.PoolDir), "php.d")}
	}
	return []string{"/etc/php.d"}
}

// peclSwitch makes PHP load a new extension, or forget a removed one. When PHP
// does not start with it, the extension stays on disk but is not loaded.
func (a *Agent) peclSwitch(ctx context.Context, p rpc.SrvModReq, out string) error {
	ph := a.L.PHPFor(p.PHP)
	name, _, _ := strings.Cut(p.Name, "-")
	kind, so := "extension", strings.ToLower(name)
	if m := reExtLine.FindStringSubmatch(out); m != nil {
		kind, so = m[1], m[2]
	}
	if !reExtName.MatchString(so) {
		return nil
	}
	tx := newTx()
	for _, d := range a.peclIniDirs(p.PHP) {
		f := filepath.Join(wp(d), "60-xpanel-pecl-"+so+".ini")
		var err error
		if p.Remove {
			err = tx.remove(f)
		} else {
			err = tx.write(f, []byte("; Managed by xPanel (Module Installers)\n"+kind+"="+so+".so\n"), 0o644)
		}
		if err != nil {
			tx.rollback()
			return err
		}
	}
	cli := a.phpTool(p.PHP, "php")
	if cli == "" {
		cli = wp(ph.Binary)
	}
	if test, err := srvModRun(ctx, 30*time.Second, cli, "-d", "display_startup_errors=1", "-d", "display_errors=1", "-v"); err != nil || strings.Contains(test, "Unable to load dynamic library") {
		tx.rollback()
		return errf("mod_not_loaded", "%s", strings.TrimSpace(lastLines(test, 6)))
	}
	return a.systemctl(ctx, "restart", ph.Unit)
}
