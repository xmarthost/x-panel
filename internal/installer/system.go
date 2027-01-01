package installer

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"

	"github.com/xmarthost/x-panel/internal/distro"
	"github.com/xmarthost/x-panel/internal/sysinfo"
)

func (in *Installer) ensureGroup(ctx context.Context, name string) error {
	if groupExists(name) {
		return nil
	}
	return in.sh(ctx, "groupadd", "--system", name)
}

func groupExists(name string) bool {
	b, _ := os.ReadFile("/etc/group")
	for _, l := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(l, name+":") {
			return true
		}
	}
	return false
}

func userExists(name string) bool {
	b, _ := os.ReadFile("/etc/passwd")
	for _, l := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(l, name+":") {
			return true
		}
	}
	return false
}

// Dir is one directory the installer owns, with its mode and owner.
type Dir struct {
	Path  string
	Mode  os.FileMode
	Owner string
}

// Dirs returns the panel's directories (SYS-3). /var/lib/xpanel is root-owned
// and 0751: every service can traverse into the subdirectory meant for it
// (nginx -> acme, xpanel-apps -> apps, xpanel -> db) but nobody can list it,
// and the unprivileged API cannot rename root's directories (acme/ is written
// by the root agent, so a xpanel-owned parent would let a compromised API
// swap it for a symlink).
func Dirs(l *distro.Layout, profile string) []Dir {
	d := []Dir{
		{"/etc/xpanel", 0o750, "root:xpanel"},
		{"/etc/xpanel/ssl", 0o750, "root:xpanel"},
		{"/etc/xpanel/ssl/panel", 0o750, "root:xpanel"},
		{"/etc/xpanel/acme", 0o700, "root:root"},
		{"/etc/xpanel/secrets", 0o700, "root:root"},
		// agent state (handoff-backend I-1, CODE-27): ownership markers of
		// panel-created accounts, the domain/zone/mail-domain owner registry,
		// restic repository passwords
		{"/etc/xpanel/accounts", 0o700, "root:root"},
		{"/etc/xpanel/owners", 0o700, "root:root"},
		{"/etc/xpanel/restic", 0o700, "root:root"},
		{"/var/lib/xpanel", 0o751, "root:xpanel"},
		{"/var/lib/xpanel/db", 0o700, "xpanel:xpanel"},
		{"/var/lib/xpanel/apps", 0o750, "xpanel-apps:xpanel-apps"},
		{"/var/lib/xpanel/acme", 0o755, "root:root"},
		{"/var/lib/xpanel/acme/.well-known", 0o755, "root:root"},
		{"/var/lib/xpanel/acme/.well-known/acme-challenge", 0o755, "root:root"},
		{"/var/lib/xpanel/disabled", 0o700, "root:root"},
		// root-owned restic restore staging; the agent refuses it unless it is
		// a real root-owned 0711 directory (SEC-3)
		{"/var/lib/xpanel/restore", 0o711, "root:root"},
		{"/var/log/xpanel", 0o750, "root:xpanel"},
		{"/var/log/xpanel/domlogs", 0o750, "root:xpanel"},
		{"/var/log/xpanel/api", 0o750, "xpanel:xpanel"},
		{"/var/backups/xpanel", 0o700, "root:root"},
		{CacheDir, 0o700, "root:root"},
		{"/usr/share/xpanel", 0o755, "root:root"},
		// homes are chroot targets for SFTP (ChrootDirectory /home needs a
		// root-owned /home); 0711 so tenants cannot list other accounts (I-5)
		{"/home", 0o711, "root:root"},
		{l.NginxVhosts, 0o755, "root:root"},
	}
	if profile != "minimal" {
		d = append(d, Dir{l.ApacheVhosts, 0o755, "root:root"})
	}
	if profile == "full" {
		d = append(d, Dir{l.PostfixDir + "/xpanel", 0o755, "root:root"}, Dir{l.DovecotDir + "/xpanel", 0o750, "root:dovecot"})
	}
	return d
}

func (in *Installer) system(ctx context.Context) error {
	for _, g := range []string{"xpanel-web", "xpanel-users", "xpanel-sftp"} {
		if err := in.ensureGroup(ctx, g); err != nil {
			return err
		}
	}
	nologin := "/usr/sbin/nologin"
	if _, err := os.Stat(nologin); err != nil {
		nologin = "/sbin/nologin"
	}
	for _, u := range []struct{ name, home string }{{"xpanel", "/var/lib/xpanel/db"}, {"xpanel-apps", "/var/lib/xpanel/apps"}} {
		if !userExists(u.name) {
			if err := in.sh(ctx, "useradd", "--system", "--user-group", "--no-create-home", "--home-dir", u.home, "--shell", nologin, u.name); err != nil {
				return err
			}
		}
	}
	// web servers read docroots through the xpanel-web group
	for _, u := range []string{in.L.ApacheUser, "nginx", "www-data", "apache"} {
		if userExists(u) {
			if err := in.sh(ctx, "usermod", "-aG", "xpanel-web", u); err != nil {
				return err
			}
		}
	}
	for _, d := range Dirs(in.L, in.O.Profile) {
		if d.Owner == "root:dovecot" && !groupExists("dovecot") {
			d.Owner = "root:root"
		}
		if err := os.MkdirAll(d.Path, d.Mode); err != nil {
			return err
		}
		if err := os.Chmod(d.Path, d.Mode); err != nil {
			return err
		}
		if err := in.sh(ctx, "chown", d.Owner, d.Path); err != nil {
			return err
		}
	}
	in.setupQuota(ctx)
	in.setupSwap(ctx)
	if err := in.cronPAMSystemd(); err != nil {
		in.warn("cron pam_systemd: " + err.Error())
	}
	for p, c := range map[string]string{
		"/etc/systemd/journald.conf.d/50-xpanel.conf": JournaldDropIn,
		"/etc/tmpfiles.d/xpanel.conf":                 Tmpfiles,
	} {
		if err := in.writeFile(p, c, 0o644); err != nil {
			return err
		}
	}
	apache := ""
	if in.web() {
		apache = in.L.ApacheUnit
	}
	if err := in.writeFile("/etc/logrotate.d/xpanel", Logrotate(apache), 0o644); err != nil {
		return err
	}
	if have("logrotate") {
		if err := in.sh(ctx, "logrotate", "-d", "/etc/logrotate.d/xpanel"); err != nil {
			return err
		}
	}
	if err := in.step("system:hidepid", func() error { return in.hidepid(ctx) }); err != nil { // isolation
		return err
	}
	in.watchLimit(ctx)
	return in.setupSELinux(ctx)
}

// selinuxEnabled reports whether SELinux is enforcing or permissive.
func selinuxEnabled() bool {
	return have("selinuxenabled") && exec.Command("selinuxenabled").Run() == nil
}

const sysctlFile = "/etc/sysctl.d/60-xpanel.conf"

// watchesFor is the limit of file watches for a server with this memory: 4 %
// of it when all of them are used. The kernel's own limit is 1 %.
func watchesFor(memKB int) int { return min(max(memKB*4/100, 65536), 1<<20) }

// watchLimit raises the limit of file watches. The file monitoring takes one
// per folder of the websites, and systemd needs free ones to start a service.
func (in *Installer) watchLimit(ctx context.Context) {
	const key = "fs.inotify.max_user_watches"
	var now int
	b, _ := os.ReadFile("/proc/sys/fs/inotify/max_user_watches")
	_, _ = fmt.Sscanf(string(b), "%d", &now)
	want := watchesFor(memMB() * 1024)
	if now >= want || in.O.NoSystemd {
		return
	}
	if err := in.writeFile(sysctlFile, fmt.Sprintf("# xPanel: file watches for the monitoring of website folders\n%s = %d\n", key, want), 0o644); err != nil {
		in.warn(sysctlFile + ": " + err.Error())
		return
	}
	if err := in.sh(ctx, "sysctl", "-q", "-p", sysctlFile); err != nil { // a container has the limit of its host
		in.warn(key + ": " + err.Error())
	}
}

// setupSELinux labels the panel's paths and enables the booleans the stack
// needs on AlmaLinux/Rocky (SYS-7). The previous value of every boolean is
// recorded so uninstall can restore it.
func (in *Installer) setupSELinux(ctx context.Context) error {
	if in.L.Family != distro.RHEL || !selinuxEnabled() {
		return nil
	}
	if !have("semanage") {
		return fmt.Errorf("SELinux is enabled but semanage is missing (install policycoreutils-python-utils)")
	}
	plan := SELinux(in.full(), in.web())
	if in.L.EA4 {
		plan = SELinuxEA4(plan)
	}
	var set []string
	for _, b := range plan.Booleans {
		out, err := in.shOut(ctx, nil, "getsebool", b)
		if err != nil {
			in.warn("SELinux boolean " + b + ": " + err.Error())
			continue
		}
		if _, ok := in.S.Prev["sebool:"+b]; !ok {
			v := "off"
			if strings.Contains(out, "--> on") {
				v = "on"
			}
			in.S.Prev["sebool:"+b] = v
		}
		set = append(set, b+"=1")
	}
	in.save()
	if len(set) > 0 {
		if err := in.sh(ctx, append([]string{"setsebool", "-P"}, set...)...); err != nil {
			return err
		}
	}
	if err := in.selinuxModule(ctx); err != nil {
		in.warn("SELinux module: " + err.Error())
	}
	listed, _ := in.shOut(ctx, nil, "semanage", "fcontext", "-l", "-C", "-n")
	if todo := missingContexts(plan.FContexts, listed); len(todo) > 0 {
		// one transaction: each one writes the policy again, which takes seconds
		if _, err := in.shOut(ctx, []byte(contextImport(todo)), "semanage", "import"); err != nil {
			for _, fc := range todo {
				if err := in.sh(ctx, "semanage", "fcontext", "-a", "-t", fc.Type, fc.Spec); err != nil {
					if err := in.sh(ctx, "semanage", "fcontext", "-m", "-t", fc.Type, fc.Spec); err != nil {
						return err
					}
				}
			}
		}
	}
	listed, _ = in.shOut(ctx, nil, "semanage", "port", "-l", "-C", "-n")
	if todo := missingPorts(plan.Ports, listed); len(todo) > 0 {
		var lines strings.Builder
		for _, p := range todo {
			fmt.Fprintf(&lines, "port -a -t http_port_t -p tcp %s\n", p)
		}
		if _, err := in.shOut(ctx, []byte(lines.String()), "semanage", "import"); err != nil {
			for _, p := range todo {
				if err := in.sh(ctx, "semanage", "port", "-a", "-t", "http_port_t", "-p", "tcp", p); err != nil {
					// already defined (8080 is http_cache_port_t): modify instead
					if err := in.sh(ctx, "semanage", "port", "-m", "-t", "http_port_t", "-p", "tcp", p); err != nil {
						return err
					}
				}
			}
		}
	}
	for _, p := range plan.Relabel {
		if _, err := os.Stat(p); err == nil {
			if err := in.sh(ctx, "restorecon", "-RF", p); err != nil {
				in.warn("restorecon " + p + ": " + err.Error())
			}
		}
	}
	return nil
}

// missingContexts leaves out what `semanage fcontext -l -C -n` already lists
// with the same type.
func missingContexts(want []FContext, listed string) []FContext {
	is := map[string]string{}
	for _, l := range strings.Split(listed, "\n") {
		f := strings.Fields(l)
		if len(f) < 3 {
			continue
		}
		if c := strings.Split(f[len(f)-1], ":"); len(c) >= 3 {
			is[f[0]] = c[2]
		}
	}
	out := []FContext{}
	for _, fc := range want {
		if is[fc.Spec] != fc.Type {
			out = append(out, fc)
		}
	}
	return out
}

// missingPorts leaves out the ports `semanage port -l -C -n` lists for the web server.
func missingPorts(want []string, listed string) []string {
	is := map[string]bool{}
	for _, l := range strings.Split(listed, "\n") {
		if f := strings.Fields(strings.ReplaceAll(l, ",", " ")); len(f) > 2 && f[0] == "http_port_t" && f[1] == "tcp" {
			for _, p := range f[2:] {
				is[p] = true
			}
		}
	}
	out := []string{}
	for _, p := range want {
		if !is[p] {
			out = append(out, p)
		}
	}
	return out
}

// contextImport is the input of `semanage import`.
func contextImport(l []FContext) string {
	var b strings.Builder
	for _, fc := range l {
		fmt.Fprintf(&b, "fcontext -a -t %s '%s'\n", fc.Type, fc.Spec)
	}
	return b.String()
}

// selinuxModule loads the panel's own policy rules when they are new.
func (in *Installer) selinuxModule(ctx context.Context) error {
	const file = "/etc/xpanel/selinux/xpanel.cil"
	if b, err := os.ReadFile(file); err == nil && string(b) == SELinuxModule {
		if out, err := in.shOut(ctx, nil, "semodule", "-l"); err == nil && strings.Contains("\n"+out, "\nxpanel\n") {
			return nil
		}
	}
	if err := in.writeFile(file, SELinuxModule, 0o644); err != nil {
		return err
	}
	return in.sh(ctx, "semodule", "-i", file)
}

// relabel applies the SELinux file contexts to folders created after
// setupSELinux ran. No-op without SELinux.
func (in *Installer) relabel(ctx context.Context, paths ...string) {
	if in.L.Family != distro.RHEL || !selinuxEnabled() {
		return
	}
	for _, p := range paths {
		if _, err := os.Stat(p); err != nil {
			continue
		}
		if err := in.sh(ctx, "restorecon", "-RF", p); err != nil {
			in.warn("restorecon " + p + ": " + err.Error())
		}
	}
}

// setupQuota enables user quotas on the filesystem holding /home (best effort).
func (in *Installer) setupQuota(ctx context.Context) {
	if in.O.NoSystemd {
		in.warn("quota: not configured in --no-systemd test mode")
		return
	}
	in.S.Reboot = false // decided again below; the state file may hold the answer of an earlier run
	mnt, fstype := mountOf("/home")
	in.setupQuotaOn(ctx, mnt, fstype)
	for _, m := range extraHomeMounts() { // /home2, /home3: accounts can be moved there
		in.setupQuotaOn(ctx, m[0], m[1])
	}
}

// extraHomeMounts lists the filesystems mounted at /home2, /home3, ...
func extraHomeMounts() [][2]string {
	b, err := os.ReadFile("/proc/mounts")
	if err != nil {
		return nil
	}
	return parseHomeMounts(string(b))
}

func parseHomeMounts(mounts string) (out [][2]string) {
	for _, l := range strings.Split(mounts, "\n") {
		if f := strings.Fields(l); len(f) >= 3 && reHomeMount.MatchString(f[1]) {
			out = append(out, [2]string{f[1], f[2]})
		}
	}
	return out
}

var reHomeMount = regexp.MustCompile(`^/home[1-9][0-9]?$`)

func (in *Installer) setupQuotaOn(ctx context.Context, mnt, fstype string) {
	switch fstype {
	case "ext4":
		if err := addFstabOption(mnt, "usrquota"); err != nil {
			in.warn("quota: " + err.Error())
			return
		}
		in.sh(ctx, "modprobe", "quota_v2")
		if err := in.sh(ctx, "mount", "-o", "remount", mnt); err != nil {
			in.warn("quota: remount failed; reboot to activate")
			in.S.Reboot = true
			return
		}
		if err := in.sh(ctx, "quotacheck", "-cum", mnt); err != nil {
			in.warn("quota: quotacheck failed (kernel module missing? install linux-modules-extra): " + err.Error())
			return
		}
		if err := in.sh(ctx, "quotaon", mnt); err != nil {
			in.warn("quota: quotaon failed: " + err.Error())
		}
	case "xfs":
		if mnt == "/" {
			if have("grubby") {
				if err := in.sh(ctx, "grubby", "--update-kernel=ALL", "--args=rootflags=uquota"); err != nil {
					in.warn("quota: " + err.Error())
					return
				}
				in.S.Reboot = !quotaActive(mnt)
			} else {
				in.warn("quota: add rootflags=uquota to the kernel command line to enable XFS quotas on /")
			}
		} else {
			if err := addFstabOption(mnt, "uquota"); err != nil {
				in.warn("quota: " + err.Error())
				return
			}
			in.S.Reboot = in.S.Reboot || !quotaActive(mnt)
		}
	default:
		in.warn("quota: filesystem " + fstype + " on " + mnt + " is not supported; disk limits are reported but not enforced")
	}
}

// quotaActive reports whether an XFS filesystem is mounted with user quotas,
// which only happens at mount time (for / that means after a reboot).
func quotaActive(mnt string) bool {
	b, _ := os.ReadFile("/proc/mounts")
	return parseQuotaActive(string(b), mnt)
}

func parseQuotaActive(mounts, mnt string) bool {
	active := false
	for _, l := range strings.Split(mounts, "\n") {
		if f := strings.Fields(l); len(f) >= 4 && f[1] == mnt {
			o := strings.Split(f[3], ",") // the last mount on a path is the visible one
			active = slices.Contains(o, "usrquota") || slices.Contains(o, "uquota")
		}
	}
	return active
}

func mountOf(path string) (string, string) {
	f, err := os.Open("/proc/mounts")
	if err != nil {
		return "/", ""
	}
	defer f.Close()
	best, typ := "/", ""
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fl := strings.Fields(sc.Text())
		if len(fl) < 3 {
			continue
		}
		m := fl[1]
		if (path == m || strings.HasPrefix(path, strings.TrimSuffix(m, "/")+"/")) && len(m) >= len(best) {
			best, typ = m, fl[2]
		}
	}
	return best, typ
}

// addFstabOption adds a mount option to the fstab line of mountpoint (idempotent).
func addFstabOption(mountpoint, opt string) error {
	b, err := os.ReadFile("/etc/fstab")
	if err != nil {
		return err
	}
	lines := strings.Split(string(b), "\n")
	found := false
	for i, l := range lines {
		fl := strings.Fields(l)
		if len(fl) >= 4 && !strings.HasPrefix(fl[0], "#") && fl[1] == mountpoint {
			found = true
			if !strings.Contains(fl[3], opt) {
				fl[3] += "," + opt
				lines[i] = strings.Join(fl, "\t")
			}
		}
	}
	if !found {
		return fmt.Errorf("no fstab entry for %s", mountpoint)
	}
	if _, err := os.Stat("/etc/fstab.xpanel-orig"); os.IsNotExist(err) {
		if err := os.WriteFile("/etc/fstab.xpanel-orig", b, 0o644); err != nil {
			return err
		}
	}
	if err := os.WriteFile("/etc/fstab.xpanel-new", []byte(strings.Join(lines, "\n")), 0o644); err != nil {
		return err
	}
	return os.Rename("/etc/fstab.xpanel-new", "/etc/fstab")
}

func (in *Installer) setupSwap(ctx context.Context) {
	si := sysinfo.Collect()
	if si.SwapTotal > 0 || si.MemTotal > 2200<<20 || in.O.NoSystemd {
		return
	}
	if _, err := os.Stat("/swapfile-xpanel"); err == nil {
		return
	}
	for _, c := range [][]string{{"fallocate", "-l", "1G", "/swapfile-xpanel"}, {"chmod", "600", "/swapfile-xpanel"}, {"mkswap", "/swapfile-xpanel"}, {"swapon", "/swapfile-xpanel"}} {
		if err := in.sh(ctx, c...); err != nil {
			in.warn("swap: " + err.Error())
			return
		}
	}
	f, err := os.OpenFile("/etc/fstab", os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		in.warn("swap: " + err.Error())
		return
	}
	if _, err := f.WriteString("/swapfile-xpanel none swap sw 0 0\n"); err != nil {
		in.warn("swap: " + err.Error())
	}
	_ = f.Close()
}

// cronPAMFile is the PAM stack of the cron daemon per family.
func cronPAMFile(l *distro.Layout) string {
	if l.Family == distro.RHEL {
		return "/etc/pam.d/crond"
	}
	return "/etc/pam.d/cron"
}

// CronPAMWithSystemd adds "session optional pam_systemd.so" to a cron PAM
// stack so cron jobs run in user-<uid>.slice and get the account's CPU,
// memory and task limits (handoff-backend I-4a). Idempotent.
func CronPAMWithSystemd(orig string) string {
	for _, l := range strings.Split(orig, "\n") {
		f := strings.Fields(l)
		if len(f) >= 3 && f[0] == "session" && strings.Contains(l, "pam_systemd.so") && !strings.HasPrefix(strings.TrimSpace(l), "#") {
			return orig
		}
	}
	if orig != "" && !strings.HasSuffix(orig, "\n") {
		orig += "\n"
	}
	return orig + "# xPanel: cron jobs run in the account's user slice (resource limits)\nsession    optional   pam_systemd.so\n"
}

func (in *Installer) cronPAMSystemd() error {
	p := cronPAMFile(in.L)
	orig, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return nil // no cron PAM stack (cron not installed yet)
		}
		return err
	}
	if next := CronPAMWithSystemd(string(orig)); next != string(orig) {
		return in.writeFile(p, next, 0o644)
	}
	return nil
}

// QuotaSetup is the quota step of the installation on its own.
func QuotaSetup(ctx context.Context, out io.Writer) error {
	in := &Installer{S: &State{}, out: out, log: io.Discard}
	in.setupQuota(ctx)
	if in.S.Reboot {
		fmt.Fprintln(out, "Restart the server: quotas start to work with the next boot.")
	}
	return nil
}
