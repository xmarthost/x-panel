// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/distro"
	"github.com/xmarthost/x-panel/internal/ea4"
	"github.com/xmarthost/x-panel/internal/svcconf"
	"github.com/xmarthost/x-panel/internal/validate"
)

// The pages below "Service Configuration": internal/svcconf renders, this
// file writes, lets the service check the result and goes back on refusal.

func init() {
	for _, m := range []string{rpc.MSvcWeb, rpc.MSvcLogs, rpc.MSvcFTP, rpc.MSvcDovecot, rpc.MSvcUnit, rpc.MSvcCertSet} {
		gateExempt[m] = "server (typed service settings; admin-only API, checked and rolled back)"
	}
	gateExempt[rpc.MSvcInclude] = "server (Apache include files; full administrators only, checked and rolled back)"
	gateExempt[rpc.MSvcLogList] = "server (read-only)"
	gateExempt[rpc.MSvcCerts] = "server (read-only)"
}

func (a *Agent) svcRoutes() map[string]handler {
	return map[string]handler{rpc.MSvcWeb: bind(a.svcWeb), rpc.MSvcInclude: bind(a.svcInclude), rpc.MSvcLogs: bind(a.svcLogs), rpc.MSvcLogList: bind(a.svcLogList),
		rpc.MSvcFTP: bind(a.svcFTP), rpc.MSvcDovecot: bind(a.svcDovecot), rpc.MSvcUnit: bind(a.svcUnit), rpc.MSvcCerts: bind(a.svcCerts), rpc.MSvcCertSet: bind(a.svcCertSet)}
}

// svcFiles collects changed files so that all of them can be taken back.
type svcFiles struct {
	old     []kept
	changed bool
}

func (s *svcFiles) put(path string, body []byte, mode os.FileMode) error {
	k, err := keep(path)
	if err != nil {
		return err
	}
	if k.had && bytes.Equal(k.body, body) && k.mode == mode {
		return nil
	}
	s.old, s.changed = append(s.old, k), true
	return writeAtomic(path, body, mode, -1, -1)
}

func (s *svcFiles) drop(path string) error {
	k, err := keep(path)
	if err != nil || !k.had {
		return err
	}
	s.old, s.changed = append(s.old, k), true
	return os.Remove(path)
}

func (s *svcFiles) back() {
	for _, k := range slices.Backward(s.old) {
		k.back()
	}
}

func confErr(err error) error {
	var f *svcconf.FieldError
	if errors.As(err, &f) {
		return errf("svc_"+f.Field, "%v", err)
	}
	return errf("bad_params", "%v", err)
}

func (a *Agent) svcStateFile(name string) string {
	return filepath.Join(filepath.Dir(a.mailStateFile()), "svc-"+name+".json")
}

// ---- web servers ----------------------------------------------------------------------

const nginxTuning = "/etc/nginx/conf.d/xpanel-tuning.conf"

// apacheConfDir is where Apache reads additional files, in the order of their names.
func (a *Agent) apacheConfDir() string {
	if a.L.Family == distro.RHEL {
		return filepath.Join(a.L.ApacheDir, "conf.d")
	}
	return "/etc/apache2/conf-enabled"
}

func (a *Agent) apacheIncludeDir() string {
	return filepath.Join(filepath.Dir(a.apacheConfDir()), "conf.d", "includes")
}

// webListen are the addresses the web server is limited to; nil = all.
func (a *Agent) webListen() (ips []string) {
	if b, err := os.ReadFile(a.svcStateFile("listen")); err == nil {
		_ = json.Unmarshal(b, &ips)
	}
	return ips
}

func systemResolver() string {
	b, _ := os.ReadFile("/etc/resolv.conf")
	for _, l := range strings.Split(string(b), "\n") {
		if f := strings.Fields(l); len(f) > 1 && f[0] == "nameserver" {
			if ip, err := netip.ParseAddr(f[1]); err == nil && ip.Zone() == "" {
				if ip.Is6() {
					return "[" + ip.String() + "]"
				}
				return ip.String()
			}
		}
	}
	return ""
}

func (a *Agent) svcWeb(ctx context.Context, w svcconf.Web) (rpc.Empty, error) {
	if err := w.Check(); err != nil {
		return rpc.Empty{}, confErr(err)
	}
	defer a.lock("web")()
	ng, ap := &svcFiles{}, &svcFiles{}
	undo := func() { ng.back(); ap.back() }
	before := a.webListen()
	err := func() error {
		for _, f := range []struct {
			path  string
			depth int
		}{{"/etc/nginx/nginx.conf", 1}, {"/etc/nginx/conf.d/xpanel.conf", 0}} {
			b, err := os.ReadFile(f.path)
			if os.IsNotExist(err) && !a.nginxFront() {
				continue
			}
			if err != nil {
				return err
			}
			n := svcconf.Disown(string(b), svcconf.NginxNames, f.depth)
			if f.depth == 0 {
				n = svcconf.Relisten(n, w.Listen)
			}
			if err := ng.put(f.path, []byte(n), 0o644); err != nil {
				return err
			}
		}
		if err := ng.put(nginxTuning, []byte(w.Nginx(systemResolver())), 0o644); err != nil {
			return err
		}
		if !slices.Equal(before, w.Listen) {
			sites, _ := filepath.Glob(filepath.Join(a.L.NginxVhosts, "*.conf"))
			for _, f := range sites {
				b, err := os.ReadFile(f)
				if err != nil {
					return err
				}
				if err := ng.put(f, []byte(svcconf.Relisten(string(b), w.Listen)), 0o644); err != nil {
					return err
				}
			}
			j, _ := json.Marshal(w.Listen)
			if err := ng.put(a.svcStateFile("listen"), j, 0o644); err != nil {
				return err
			}
		}
		if a.nginxFront() {
			if err := a.configTest(ctx, a.L.NginxUnit); err != nil {
				return errf("nginx_config_invalid", "%s", lastLines(err.Error(), 3))
			}
		} else if !slices.Equal(before, w.Listen) { // Apache has the addresses itself
			k, err := keep(ea4.HTTPConf)
			if err != nil {
				return err
			}
			ap.old, ap.changed = append(ap.old, k), true
			if err := ea4.Configure(); err != nil {
				return err
			}
		}
		if !a.apacheEnabled() {
			return nil
		}
		dir, inc := a.apacheConfDir(), a.apacheIncludeDir()
		if err := os.MkdirAll(inc, 0o755); err != nil {
			return err
		}
		for _, f := range []struct{ name, body string }{
			{"00-xpanel-pre.conf", "# Managed by xPanel\n" + includeLines(inc, "pre_main")},
			{"x-xpanel-tuning.conf", w.Apache() + includeLines(inc, "pre_virtualhost")}, // sorts before xpanel.conf with the sites
			{"zz-xpanel-post.conf", "# Managed by xPanel\n" + includeLines(inc, "post_virtualhost")},
		} {
			if err := ap.put(filepath.Join(dir, f.name), []byte(f.body), 0o644); err != nil {
				return err
			}
		}
		if err := a.configTest(ctx, a.L.ApacheUnit); err != nil {
			return errf("apache_config_invalid", "%s", lastLines(err.Error(), 3))
		}
		return nil
	}()
	if err != nil {
		undo()
		return rpc.Empty{}, err
	}
	if ng.changed && a.nginxFront() {
		action := "reload"
		if !slices.Equal(before, w.Listen) {
			action = "restart" // the old sockets have to go before others can use the addresses
		}
		if err := a.systemctl(ctx, action, a.L.NginxUnit); err != nil {
			undo()
			_ = a.systemctl(ctx, "restart", a.L.NginxUnit)
			return rpc.Empty{}, errf("nginx_config_invalid", "%s", lastLines(err.Error(), 3))
		}
	}
	if ap.changed { // limits of the workers are read at the start only
		if err := a.systemctl(ctx, "restart", a.L.ApacheUnit); err != nil {
			undo()
			_ = a.systemctl(ctx, "restart", a.L.ApacheUnit)
			if a.nginxFront() {
				_ = a.systemctl(ctx, "reload", a.L.NginxUnit)
			}
			return rpc.Empty{}, errf("apache_config_invalid", "%s", lastLines(err.Error(), 3))
		}
	}
	return rpc.Empty{}, a.webMemory(ctx, w)
}

func includeLines(dir, place string) string {
	return "IncludeOptional " + dir + "/" + place + "_global.conf\nIncludeOptional " + dir + "/" + place + "_2.conf\n"
}

// webMemory sets the limits of the PHP processes of all accounts together and of Apache.
func (a *Agent) webMemory(ctx context.Context, w svcconf.Web) error {
	if a.Cfg.NoSystemd {
		return nil
	}
	pc := func(n int) string {
		if n == 0 {
			return "infinity"
		}
		return strconv.Itoa(n) + "%"
	}
	sum := pc(w.PHPSoft) + " " + pc(w.PHPMax) + " " + pc(w.ApacheMax)
	f := a.svcStateFile("memory")
	if b, err := os.ReadFile(f); err == nil && string(b) == sum {
		return nil
	}
	if _, err := run(ctx, nil, "systemctl", "set-property", "xpanel-php.slice", "MemoryHigh="+pc(w.PHPSoft), "MemoryMax="+pc(w.PHPMax)); err != nil {
		return err
	}
	if a.apacheEnabled() {
		if _, err := run(ctx, nil, "systemctl", "set-property", a.L.ApacheUnit+".service", "MemoryMax="+pc(w.ApacheMax)); err != nil {
			return err
		}
	}
	return writeAtomic(f, []byte(sum), 0o644, -1, -1)
}

func (a *Agent) svcInclude(ctx context.Context, p rpc.SvcInclude) (rpc.SvcIncludes, error) {
	dir := a.apacheIncludeDir()
	out := rpc.SvcIncludes{Dir: dir, Files: map[string]string{}}
	if !a.apacheEnabled() {
		return out, errf("not_installed", "apache is not installed")
	}
	if p.Name != "" {
		if !slices.Contains(svcconf.Includes, p.Name) || len(p.Text) > 256<<10 || strings.ContainsRune(p.Text, 0) {
			return out, errf("bad_params", "include")
		}
		defer a.lock("web")()
		f := &svcFiles{}
		text := strings.ReplaceAll(p.Text, "\r\n", "\n")
		if text != "" && !strings.HasSuffix(text, "\n") {
			text += "\n"
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return out, err
		}
		if err := f.put(filepath.Join(dir, p.Name+".conf"), []byte(text), 0o644); err != nil {
			return out, err
		}
		if err := a.configTest(ctx, a.L.ApacheUnit); err != nil {
			f.back()
			return out, errf("apache_config_invalid", "%s", lastLines(err.Error(), 4))
		}
		if f.changed {
			if err := a.systemctl(ctx, "restart", a.L.ApacheUnit); err != nil {
				f.back()
				_ = a.systemctl(ctx, "restart", a.L.ApacheUnit)
				return out, errf("apache_config_invalid", "%s", lastLines(err.Error(), 4))
			}
		}
	}
	for _, n := range svcconf.Includes {
		b, err := os.ReadFile(filepath.Join(dir, n+".conf"))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return out, err
		}
		out.Files[n] = string(b)
	}
	for _, bin := range []string{"httpd", "apache2"} {
		if lookPathFn(bin) {
			if v, err := run(ctx, nil, bin, "-v"); err == nil {
				if _, x, ok := strings.Cut(v, "Apache/"); ok {
					out.Version, _, _ = strings.Cut(x, " ")
				}
			}
			break
		}
	}
	return out, nil
}

// ---- log rotation ----------------------------------------------------------------------

const panelLogDir = "/var/log/xpanel"

// PanelLogs are the panel's own log files.
func PanelLogs() []string {
	out := []string{"db-upgrade.log", "install.log"}
	l, _ := filepath.Glob(panelLogDir + "/*.log")
	for _, f := range l {
		if n := filepath.Base(f); svcconf.LogName(n) && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return out
}

func (a *Agent) svcLogs(_ context.Context, l svcconf.Logs) (rpc.Empty, error) {
	if err := l.Check(); err != nil {
		return rpc.Empty{}, confErr(err)
	}
	unit := a.L.ApacheUnit
	if !a.apacheEnabled() {
		unit = ""
	}
	return rpc.Empty{}, writeAtomic("/etc/logrotate.d/xpanel", []byte(l.Render(unit, PanelLogs())), 0o644, 0, 0)
}

func (a *Agent) svcLogList(context.Context, rpc.Empty) (rpc.SvcLogList, error) {
	size := func(name string, globs ...string) rpc.SvcLog {
		x := rpc.SvcLog{Name: name}
		for i, g := range globs {
			l, _ := filepath.Glob(g)
			for _, f := range l {
				if fi, err := os.Lstat(f); err == nil && fi.Mode().IsRegular() {
					if x.Bytes += fi.Size(); i > 0 {
						x.Rotated++
					}
				}
			}
		}
		return x
	}
	out := rpc.SvcLogList{Panel: []rpc.SvcLog{}, Sites: []rpc.SvcLog{}}
	for _, n := range PanelLogs() {
		out.Panel = append(out.Panel, size(n, panelLogDir+"/"+n, panelLogDir+"/"+n+"[-.]*"))
	}
	for _, x := range [][2]string{{"access", "*.access.log"}, {"error", "*.error.log"}, {"apache_error", "*.apache-error.log"}} {
		out.Sites = append(out.Sites, size(x[0], a.domlogDir+"/"+x[1], a.domlogDir+"/"+x[1]+"[-.]*"))
	}
	return out, nil
}

// ---- FTP -------------------------------------------------------------------------------

// cipherList refuses a list that leaves no cipher: the mail and FTP servers
// start with it, but no program can connect any more.
func cipherList(ctx context.Context, l string) error {
	if l == "" {
		return nil
	}
	if o, err := run(ctx, nil, "openssl", "ciphers", "--", l); err != nil {
		if o, err = run(ctx, nil, "openssl", "ciphers", l); err != nil {
			return errf("svc_ciphers", "%s", lastLines(o, 1))
		}
	}
	return nil
}

func (a *Agent) svcFTP(ctx context.Context, f svcconf.FTP) (rpc.Empty, error) {
	if err := f.Check(); err != nil {
		return rpc.Empty{}, confErr(err)
	}
	if !fileExists("/etc/pure-ftpd") {
		return rpc.Empty{}, errf("not_installed", "pure-ftpd is not installed")
	}
	if err := cipherList(ctx, f.Ciphers); err != nil {
		return rpc.Empty{}, err
	}
	defer a.lock("ftpconf")()
	old, set := &svcFiles{}, f.Options()
	err := func() error {
		if a.L.Family == distro.Debian {
			for k, v := range set {
				p := filepath.Join("/etc/pure-ftpd/conf", k)
				if v == "" {
					if err := old.drop(p); err != nil {
						return err
					}
				} else if err := old.put(p, []byte(v+"\n"), 0o644); err != nil {
					return err
				}
			}
			return nil
		}
		const p = "/etc/pure-ftpd/pure-ftpd.conf"
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return old.put(p, []byte(svcconf.SetOptions(string(b), set)), 0o644)
	}()
	if err == nil {
		err = a.extAuthLink()
	}
	if err == nil {
		b, _ := json.Marshal(ftpServerState{Anonymous: f.Anonymous, Uploads: f.Uploads, IPs: f.IPs})
		err = writeAtomic(a.ftpServerFile(), b, 0o600, -1, -1)
	}
	if err != nil {
		old.back()
		return rpc.Empty{}, err
	}
	if !old.changed || !a.unitEnabled(ctx, a.L.FTPUnit) {
		return rpc.Empty{}, nil
	}
	err = a.systemctl(ctx, "restart", a.L.FTPUnit)
	if err == nil && !a.Cfg.NoSystemd { // a refused option ends the server a moment after its start
		time.Sleep(700 * time.Millisecond)
		_, err = run(ctx, nil, "systemctl", "is-active", a.L.FTPUnit)
	}
	if err != nil {
		old.back()
		_ = a.extAuthLink()
		_ = a.systemctl(ctx, "restart", a.L.FTPUnit)
		return rpc.Empty{}, errf("ftp_config_invalid", "%s", lastLines(err.Error(), 3))
	}
	return rpc.Empty{}, nil
}

// extAuthLink makes Debian's start script use the external login, last.
func (a *Agent) extAuthLink() error {
	const link = "/etc/pure-ftpd/auth/80xpanel"
	if a.L.Family != distro.Debian {
		return nil
	}
	if fileExists("/etc/pure-ftpd/conf/ExtAuth") {
		if _, err := os.Lstat(link); err == nil {
			return nil
		}
		return os.Symlink("../conf/ExtAuth", link)
	}
	if err := os.Remove(link); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (a *Agent) unitEnabled(ctx context.Context, unit string) bool {
	if a.Cfg.NoSystemd {
		return true
	}
	out, _ := run(ctx, nil, "systemctl", "is-enabled", unit)
	return strings.TrimSpace(out) == "enabled"
}

func (a *Agent) svcUnit(ctx context.Context, p rpc.SvcUnit) (rpc.Empty, error) {
	unit := map[string]string{"ftp": a.L.FTPUnit, "dns": a.L.PDNSUnit}[p.Service]
	if _, ok := a.allowedUnits()[unit]; !ok || unit == "" {
		return rpc.Empty{}, errf("unit_not_allowed", "%s", p.Service)
	}
	if a.Cfg.NoSystemd {
		return rpc.Empty{}, nil
	}
	if p.On && a.unitEnabled(ctx, unit) {
		return rpc.Empty{}, nil
	}
	verb := "disable"
	if p.On {
		verb = "enable"
	}
	_, err := run(ctx, nil, "systemctl", verb, "--now", unit)
	return rpc.Empty{}, err
}

// ---- mailbox server --------------------------------------------------------------------

func (a *Agent) dovecotSettings() string {
	return filepath.Join(a.L.DovecotDir, "conf.d", "99-zz-xpanel-settings.conf") // read after 99-xpanel.conf
}

func (a *Agent) svcDovecot(ctx context.Context, d svcconf.Dovecot) (rpc.Empty, error) {
	if err := d.Check(); err != nil {
		return rpc.Empty{}, confErr(err)
	}
	if !lookPathFn("doveconf") {
		return rpc.Empty{}, errf("not_installed", "dovecot is not installed")
	}
	if err := cipherList(ctx, d.Ciphers); err != nil {
		return rpc.Empty{}, err
	}
	defer a.lock("dovecot-conf")()
	return rpc.Empty{}, a.writeDovecot(ctx, d)
}

func (a *Agent) writeDovecot(ctx context.Context, d svcconf.Dovecot) error {
	var before svcconf.Dovecot
	state := a.svcStateFile("dovecot")
	had := false
	if b, err := os.ReadFile(state); err == nil {
		had = json.Unmarshal(b, &before) == nil
	}
	own := svcconf.Cert{}
	own.Chain, own.Key = a.serviceCert("dovecot")
	f := &svcFiles{}
	j, _ := json.Marshal(d)
	err := f.put(a.dovecotSettings(), []byte(d.Render(a.dovecotV24(), own, a.siteCerts())), 0o644)
	if err == nil && !a.dovecotV24() {
		err = f.put(filepath.Join(filepath.Dir(a.dovecotSettings()), "98-xpanel-first.conf"), []byte(svcconf.DovecotFirst), 0o644)
	}
	conf := f.changed
	if err == nil {
		err = f.put(state, j, 0o644)
	}
	if err == nil {
		if o, e := run(ctx, nil, "doveconf", "-n"); e != nil {
			err = errf("dovecot_config_invalid", "%s", strings.TrimSpace(lastLines(o+"\n"+e.Error(), 3)))
		}
	}
	if err != nil {
		f.back()
		return err
	}
	if conf {
		if err := a.systemctl(ctx, "restart", "dovecot"); err != nil {
			f.back()
			_ = a.systemctl(ctx, "restart", "dovecot")
			return errf("dovecot_config_invalid", "%s", lastLines(err.Error(), 3))
		}
	}
	if had && before.TrashCounts != d.TrashCounts && !a.Cfg.NoSystemd {
		go func() { // counted again mailbox by mailbox; mail works meanwhile
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
			defer cancel()
			if o, err := run(ctx, nil, "doveadm", "quota", "recalc", "-A"); err != nil {
				a.Log.Warn("mailbox sizes were not counted again", "err", err, "out", lastLines(o, 2))
			}
		}()
	}
	return a.writeSNI(ctx, d.SNI)
}

// siteCerts are the installed certificates of the hosted domains that are
// valid for a name mail programs use.
func (a *Agent) siteCerts() []svcconf.Cert {
	out, seen := []svcconf.Cert{}, map[string]bool{}
	dirs, _ := filepath.Glob(filepath.Join(a.Cfg.SSLDir, "*.*"))
	for _, dir := range dirs {
		if validate.Domain(filepath.Base(dir)) != nil || filepath.Base(dir) == a.Cfg.Hostname {
			continue
		}
		c := svcconf.Cert{Chain: filepath.Join(dir, "fullchain.pem"), Key: filepath.Join(dir, "privkey.pem")}
		pair, err := tls.LoadX509KeyPair(c.Chain, c.Key)
		if err != nil {
			continue
		}
		leaf, err := x509.ParseCertificate(pair.Certificate[0])
		if err != nil || time.Now().After(leaf.NotAfter) {
			continue
		}
		for _, n := range leaf.DNSNames {
			if n = strings.ToLower(n); validate.Domain(n) == nil && !seen[n] && n != a.Cfg.Hostname {
				seen[n], c.Names = true, append(c.Names, n)
			}
		}
		if len(c.Names) > 0 {
			slices.Sort(c.Names)
			out = append(out, c)
		}
	}
	return out
}

// writeSNI gives Postfix the same certificates. The table holds the keys
// themselves, so only root may read it.
func (a *Agent) writeSNI(ctx context.Context, on bool) error {
	if !lookPathFn("postconf") || !lookPathFn("postmap") {
		return nil
	}
	path := filepath.Join(a.postfixDir(), "sni")
	table := a.mapType() + ":" + path
	lines := []string{}
	if on {
		for _, c := range a.siteCerts() {
			for _, n := range c.Names {
				lines = append(lines, n+" "+c.Key+" "+c.Chain)
			}
		}
	}
	slices.Sort(lines)
	want := ""
	if len(lines) > 0 {
		want = table
		if err := writeAtomic(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600, -1, -1); err != nil {
			return err
		}
		if o, err := run(ctx, nil, "postmap", "-F", table); err != nil {
			return errf("mail_config_invalid", "%s", strings.TrimSpace(lastLines(o+err.Error(), 2)))
		}
	}
	have, err := run(ctx, nil, "postconf", "-h", "tls_server_sni_maps")
	if err != nil {
		return err
	}
	if strings.TrimSpace(have) == want {
		return nil
	}
	if _, err := run(ctx, nil, "postconf", "-e", "tls_server_sni_maps="+want); err != nil {
		return err
	}
	return a.reloadPostfix(ctx)
}

// mailCertsSoon follows a new certificate of a hosted domain.
func (a *Agent) mailCertsSoon(ctx context.Context) {
	b, err := os.ReadFile(a.svcStateFile("dovecot"))
	var d svcconf.Dovecot
	if err != nil || json.Unmarshal(b, &d) != nil || !d.SNI || !lookPathFn("doveconf") {
		return
	}
	defer a.lock("dovecot-conf")()
	if err := a.writeDovecot(ctx, d); err != nil {
		a.Log.Warn("certificates of the mail servers", "err", err)
		return
	}
	if err := a.systemctl(ctx, "reload", "dovecot"); err != nil { // same names, renewed files
		a.Log.Warn("certificates of the mail servers", "err", err)
	}
}

// ---- certificates of the services --------------------------------------------------------

func (a *Agent) serviceCertDir(svc string) string { return filepath.Join(a.Cfg.SSLDir, "svc-"+svc) }

// serviceCert returns the files a service uses: its own or the hostname's.
func (a *Agent) serviceCert(svc string) (chain, key string) {
	d := a.serviceCertDir(svc)
	if chain, key = filepath.Join(d, "fullchain.pem"), filepath.Join(d, "privkey.pem"); fileExists(chain) && fileExists(key) {
		return chain, key
	}
	return a.certPaths("panel")
}

func (a *Agent) svcCerts(context.Context, rpc.Empty) (rpc.SvcCerts, error) {
	out := rpc.SvcCerts{Certs: []rpc.SvcCert{}}
	for _, s := range a.certServices() {
		c, _ := a.serviceCert(s)
		b, err := os.ReadFile(c)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return out, err
		}
		out.Certs = append(out.Certs, rpc.SvcCert{Service: s, Own: strings.HasPrefix(c, a.serviceCertDir(s)+"/"), Chain: string(b)})
	}
	return out, nil
}

// certServices leaves out what the install profile does not have.
func (a *Agent) certServices() []string {
	return slices.DeleteFunc(slices.Clone(rpc.SvcServices), func(s string) bool {
		full := a.Cfg.Profile == "full" || a.Cfg.Profile == ""
		return (s == "dovecot" || s == "smtp") && !full || s == "ftp" && a.Cfg.Profile == "minimal"
	})
}

func (a *Agent) svcCertSet(ctx context.Context, p rpc.SvcCertSet) (rpc.Empty, error) {
	if len(p.Services) == 0 {
		return rpc.Empty{}, errf("bad_params", "no service")
	}
	for _, s := range p.Services {
		if !slices.Contains(a.certServices(), s) {
			return rpc.Empty{}, errf("bad_params", "unknown service")
		}
	}
	if p.Chain != "" {
		if _, err := tls.X509KeyPair([]byte(p.Chain), []byte(p.Key)); err != nil {
			return rpc.Empty{}, errf("ssl_key_mismatch", "the certificate and the key do not belong together")
		}
		for rest := []byte(p.Chain); ; { // nothing but certificates goes into the file
			var b *pem.Block
			if b, rest = pem.Decode(rest); b == nil {
				break
			}
			if b.Type != "CERTIFICATE" {
				return rpc.Empty{}, errf("bad_params", "chain")
			}
		}
	}
	defer a.lock("svc-certs")()
	for _, s := range p.Services {
		dir, old := a.serviceCertDir(s), &svcFiles{}
		var err error
		if p.Chain == "" {
			if err = old.drop(filepath.Join(dir, "fullchain.pem")); err == nil {
				err = old.drop(filepath.Join(dir, "privkey.pem"))
			}
		} else {
			if err = os.MkdirAll(dir, 0o750); err == nil {
				if err = old.put(filepath.Join(dir, "privkey.pem"), []byte(p.Key), 0o600); err == nil {
					err = old.put(filepath.Join(dir, "fullchain.pem"), []byte(p.Chain), 0o644)
				}
			}
			if err == nil && s == "panel" { // the panel itself runs without rights
				err = a.panelMayRead(dir)
			}
		}
		if err == nil && old.changed {
			err = a.useServiceCert(ctx, s)
		}
		if err != nil {
			old.back()
			_ = a.useServiceCert(ctx, s)
			return rpc.Empty{}, err
		}
	}
	return rpc.Empty{}, nil
}

func (a *Agent) panelMayRead(dir string) error {
	g, err := groupID("xpanel")
	if err != nil {
		return nil
	}
	for _, f := range []string{dir, filepath.Join(dir, "privkey.pem"), filepath.Join(dir, "fullchain.pem")} {
		if err := os.Chown(f, 0, g); err != nil {
			return err
		}
	}
	if err := os.Chmod(dir, 0o750); err != nil {
		return err
	}
	return os.Chmod(filepath.Join(dir, "privkey.pem"), 0o640)
}

// useServiceCert points a service at its certificate and has it read again.
func (a *Agent) useServiceCert(ctx context.Context, svc string) error {
	chain, key := a.serviceCert(svc)
	switch svc {
	case "panel":
		return nil // the panel looks at the files itself
	case "dovecot":
		b, err := os.ReadFile(a.svcStateFile("dovecot"))
		var d svcconf.Dovecot
		if err != nil || json.Unmarshal(b, &d) != nil {
			return errf("dovecot_config_invalid", "the settings of the mailbox server were not written yet")
		}
		defer a.lock("dovecot-conf")()
		if err := a.writeDovecot(ctx, d); err != nil {
			return err
		}
		return a.systemctl(ctx, "reload", "dovecot")
	case "smtp":
		if !lookPathFn("postconf") {
			return errf("not_installed", "postfix")
		}
		defer a.lock("mailconf")()
		if _, err := run(ctx, nil, "postconf", "-e", "smtpd_tls_cert_file="+chain, "smtpd_tls_key_file="+key); err != nil {
			return err
		}
		return a.reloadPostfix(ctx)
	case "ftp":
		if err := a.writeFTPPEM(); err != nil {
			return err
		}
		return a.systemctl(ctx, "try-restart", a.L.FTPUnit)
	}
	return nil
}

// writeFTPPEM joins key and chain into the one file Pure-FTPd reads.
func (a *Agent) writeFTPPEM() error {
	c, k := a.serviceCert("ftp")
	chain, err := os.ReadFile(c)
	if err != nil {
		return err
	}
	key, err := os.ReadFile(k)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(a.ftpPEMPath()), 0o700); err != nil {
		return err
	}
	return writeAtomic(a.ftpPEMPath(), append(append(bytes.TrimRight(key, "\n"), '\n'), chain...), 0o600, 0, 0)
}
