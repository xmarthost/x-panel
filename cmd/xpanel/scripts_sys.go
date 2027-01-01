package main

// Commands that work on the system itself: databases, packages, services,
// files of the accounts.

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/miekg/dns"

	"github.com/xmarthost/x-panel/internal/distro"
	"github.com/xmarthost/x-panel/internal/ea4"
)

// ---- databases ---------------------------------------------------------------------

func dbClient(sql string) (string, error) {
	bin := "mysql"
	if _, err := exec.LookPath(bin); err != nil {
		bin = "mariadb"
	}
	c := exec.Command(bin, "-N", "-B")
	c.Env = append(os.Environ(), "HOME=/root")
	c.Stdin = strings.NewReader(sql)
	var out, bad bytes.Buffer
	c.Stdout, c.Stderr = &out, &bad
	if err := c.Run(); err != nil {
		return "", errors.New(strOr(strings.TrimSpace(bad.String()), err.Error()))
	}
	return out.String(), nil
}

func sqlStr(s string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(s) + "'"
}

// secureActions are in the order they run in.
var secureActions = []string{"chowndatadir", "removeanon", "removeremoteroot", "removetestdb", "removelockntmp", "removepublicgrants"}

func secureMySQL(o scriptArgs) error {
	if !o.has("a") && !o.has("F") && !o.has("q") {
		return errUsage
	}
	want := secureActions
	if l := strings.FieldsFunc(strings.Join(append([]string{o.get("a")}, o.words...), ","), func(r rune) bool { return r == ',' || r == ' ' }); len(l) > 0 {
		want = l
	}
	say := func(a ...any) {
		if !o.has("q") {
			fmt.Println(a...)
		}
	}
	// each line of find is a statement to run
	each := func(find string) error {
		out, err := dbClient(find)
		if err != nil {
			return err
		}
		if strings.TrimSpace(out) == "" {
			return nil
		}
		_, err = dbClient(strings.ReplaceAll(out, `\\`, `\`))
		return err
	}
	for _, a := range want {
		var err error
		switch a {
		case "chowndatadir":
			var dir string
			if dir, err = dbClient("SELECT @@datadir;"); err == nil {
				if dir = filepath.Clean(strings.TrimSpace(dir)); len(strings.Split(dir, "/")) < 3 {
					err = fmt.Errorf("unexpected data folder %s", dir)
				} else {
					err = exec.Command("chown", "-R", "-h", "mysql:mysql", dir).Run()
				}
			}
		case "removeanon":
			err = each("SELECT CONCAT('DROP USER ', QUOTE(User), '@', QUOTE(Host), ';') FROM mysql.user WHERE User='';")
		case "removeremoteroot":
			err = each("SELECT CONCAT('DROP USER ', QUOTE(User), '@', QUOTE(Host), ';') FROM mysql.user WHERE User='root' AND Host NOT IN ('localhost','127.0.0.1','::1'," + sqlStr(hostName()) + ");")
		case "removetestdb":
			_, err = dbClient("DROP DATABASE IF EXISTS test; DELETE FROM mysql.db WHERE Db IN ('test','test\\\\_%','test_%'); FLUSH PRIVILEGES;")
		case "removelockntmp":
			err = each("SELECT CONCAT('REVOKE LOCK TABLES, CREATE TEMPORARY TABLES ON *.* FROM ', QUOTE(User), '@', QUOTE(Host), ';') FROM mysql.user WHERE (Lock_tables_priv='Y' OR Create_tmp_table_priv='Y') AND Super_priv<>'Y' AND User NOT IN ('root','mysql','mariadb.sys','mysql.sys','mysql.session','');")
		case "removepublicgrants":
			_, err = dbClient("DELETE FROM mysql.db WHERE User IN ('','PUBLIC') AND Db LIKE 'test%'; FLUSH PRIVILEGES;")
		case "removehordeallhosts", "removehordeblankpass":
			say(a + ": this server has no Horde databases")
			continue
		default:
			return fmt.Errorf("the action “%s” is not known", a)
		}
		if err != nil {
			return fmt.Errorf("%s: %w", a, err)
		}
		say(a, "...Done")
	}
	return nil
}

func installPostgres(scriptArgs) error {
	var d struct {
		Installed bool `json:"installed"`
		Running   bool `json:"running"`
	}
	if exec.Command("systemctl", "is-active", "--quiet", "postgresql").Run() == nil {
		d.Installed, d.Running = true, true
	}
	if d.Running {
		fmt.Println("PostgreSQL is installed and running.")
		return nil
	}
	if !ask("This installs the PostgreSQL server. Continue? [y/N]: ") {
		return errors.New("nothing was installed")
	}
	if err := panel("POST", "/admin/postgresql", map[string]string{"op": "install"}, nil); err != nil {
		return err
	}
	fmt.Println("PostgreSQL is installed.")
	return nil
}

// ---- packages -----------------------------------------------------------------------

func updatePackages(scriptArgs) error {
	l, err := distro.Detect()
	if err != nil {
		return err
	}
	if l.Family == distro.RHEL {
		return sh("dnf", "-y", "upgrade", "--refresh")
	}
	os.Setenv("DEBIAN_FRONTEND", "noninteractive")
	if err := sh("apt-get", "update"); err != nil {
		return err
	}
	return sh("apt-get", "-y", "-o", "Dpkg::Options::=--force-confold", "upgrade")
}

// checkPkgs compares installed files of the packages the panel needs with
// what their makers shipped; changed configuration files are normal.
func checkPkgs(scriptArgs) error {
	if _, err := exec.LookPath("rpm"); err != nil {
		return sh("dpkg", "--verify")
	}
	out, err := exec.Command("rpm", "-qa", "--qf", "%{NAME}\n").Output()
	if err != nil {
		return err
	}
	var pk []string
	for _, n := range strings.Fields(string(out)) {
		for _, p := range []string{"ea-", "postfix", "dovecot", "rspamd", "pdns", "mariadb", "MariaDB", "mysql-community", "pure-ftpd", "redis", "valkey", "openssh"} {
			if strings.HasPrefix(n, p) {
				pk = append(pk, n)
				break
			}
		}
	}
	bad := 0
	if len(pk) > 0 {
		out, _ = exec.Command("rpm", append([]string{"-V", "--nomtime"}, pk...)...).Output() // its exit code only says that something differs
		for _, l := range strings.Split(string(out), "\n") {
			f := strings.Fields(l)
			if p := f[max(0, len(f)-1):]; len(p) == 1 && (p[0] == ea4.ModSecChain || p[0] == "/usr/sbin/httpd" && ea4.Replaced()) {
				continue // written by the panel; replaced by LiteSpeed
			}
			if len(f) >= 2 && !slices.Contains([]string{"c", "g", "d"}, f[1]) && (strings.HasPrefix(l, "missing") || len(l) > 2 && (l[0] == 'S' || l[2] == '5')) {
				fmt.Println(l)
				bad++
			}
		}
	}
	if err := sh("/usr/local/bin/xpanel", "doctor"); err != nil {
		bad++
	}
	if bad > 0 {
		return fmt.Errorf("%d problems found", bad)
	}
	fmt.Printf("%d packages checked, no problem found.\n", len(pk))
	return nil
}

func rpmIssues(o scriptArgs) error {
	if _, err := exec.LookPath("rpm"); err != nil {
		if o.has("findonly") {
			return sh("dpkg", "--audit")
		}
		return errors.Join(sh("dpkg", "--configure", "-a"), sh("apt-get", "-y", "-f", "install"))
	}
	if !o.has("findonly") {
		fmt.Println("Rebuilding the package database ...")
		if err := sh("rpm", "--rebuilddb"); err != nil {
			return err
		}
		if o.has("rebuildonly") {
			fmt.Println("Done")
			return nil
		}
	}
	fmt.Println("Looking for broken requirements and packages installed twice ...")
	out, err := exec.Command("dnf", "-q", "check").CombinedOutput()
	if s := strings.TrimSpace(string(out)); s != "" {
		fmt.Println(s)
	}
	if err == nil {
		fmt.Println("No problem found.")
		return nil
	}
	if o.has("findonly") {
		return errors.New("problems found")
	}
	if err := sh("dnf", "-y", "remove", "--duplicates"); err != nil {
		fmt.Fprintln(os.Stderr, "nothing installed twice could be removed")
	}
	if exec.Command("dnf", "-q", "check").Run() != nil {
		return errors.New("the problems above are still there; they need a decision by hand")
	}
	fmt.Println("Fixed.")
	return nil
}

// outdated finds services that still run a program or library whose file was
// replaced by an update.
func outdated(o scriptArgs) error {
	dirs, _ := filepath.Glob("/proc/[0-9]*")
	units := map[string]bool{}
	for _, d := range dirs {
		b, err := os.ReadFile(d + "/maps")
		if err != nil || !hasDeletedCode(string(b)) {
			continue
		}
		cg, err := os.ReadFile(d + "/cgroup")
		if err != nil {
			continue
		}
		if m := reCgroupUnit.FindStringSubmatch(string(cg)); m != nil {
			units[m[1]] = true
		}
	}
	l := sortedBy(units)
	if len(l) == 0 {
		fmt.Println("No service runs an outdated program.")
		return nil
	}
	fmt.Println("These services still run the programs from before an update:")
	for _, u := range l {
		fmt.Println("\t" + u)
	}
	if !o.has("auto") && !o.has("always-restart") || o.has("never-restart") {
		return nil
	}
	var all []error
	for _, u := range l {
		if strings.HasPrefix(u, "dbus") || strings.HasPrefix(u, "user@") || strings.HasPrefix(u, "systemd-logind") || strings.HasPrefix(u, "getty@") {
			fmt.Println(u, "needs a restart of the server")
			continue
		}
		err := exec.Command("systemctl", "try-restart", u).Run()
		fmt.Println(u, map[bool]string{true: "restarted", false: "could not be restarted"}[err == nil])
		if err != nil {
			all = append(all, errors.New(u))
		}
	}
	return errors.Join(all...)
}

var reCgroupUnit = regexp.MustCompile(`/system\.slice/(?:[^/\n]+\.slice/)?([^/\n]+\.service)`)

func hasDeletedCode(maps string) bool {
	for _, l := range strings.Split(maps, "\n") {
		f := strings.Fields(l)
		if len(f) >= 7 && f[len(f)-1] == "(deleted)" && strings.Contains(f[1], "x") && (strings.HasPrefix(f[5], "/usr/") || strings.HasPrefix(f[5], "/opt/") || strings.HasPrefix(f[5], "/lib")) {
			return true
		}
	}
	return false
}

var rePerlMod = regexp.MustCompile(`^[A-Za-z_]\w*(::\w+)*$`)

func perlModules(o scriptArgs) error {
	if len(o.words) == 0 {
		return errUsage
	}
	l, err := distro.Detect()
	if err != nil {
		return err
	}
	var all []error
	for _, m := range o.words {
		if !rePerlMod.MatchString(m) {
			all = append(all, fmt.Errorf("“%s” is not the name of a module", m))
			continue
		}
		have := func() bool { return exec.Command("perl", "-M"+m, "-e", "1").Run() == nil }
		if have() && !o.has("force") {
			fmt.Println(m, "is installed")
			continue
		}
		if l.Family == distro.RHEL {
			_ = sh("dnf", "-y", "install", "perl("+m+")")
		} else {
			_ = sh("apt-get", "-y", "install", "lib"+strings.ToLower(strings.ReplaceAll(m, "::", "-"))+"-perl")
		}
		if !have() { // not in the repositories of the system
			if _, err := exec.LookPath("cpan"); err != nil {
				all = append(all, fmt.Errorf("%s is in no repository of this server, and the program cpan is not installed", m))
				continue
			}
			os.Setenv("PERL_MM_USE_DEFAULT", "1")
			_ = sh("cpan", "-T", "-i", m)
		}
		if !have() {
			all = append(all, fmt.Errorf("%s could not be installed", m))
			continue
		}
		fmt.Println(m, "is installed")
	}
	return errors.Join(all...)
}

func onBoot(scriptArgs) error {
	var all []error
	for _, n := range []string{"cpsrvd", "httpd", "mysql", "exim", "dovecot", "named", "ftpd", "crond", "sshd"} {
		us, err := serviceUnits(n)
		if err != nil {
			return err
		}
		for _, u := range us {
			if exec.Command("systemctl", "is-active", "--quiet", u).Run() == nil || exec.Command("systemctl", "is-enabled", "--quiet", u).Run() != nil {
				continue // it runs, or the administrator switched it off
			}
			fmt.Println("Starting", u)
			if err := exec.Command("systemctl", "start", u).Run(); err != nil {
				all = append(all, fmt.Errorf("%s: %w", u, err))
			}
		}
	}
	if len(all) == 0 {
		fmt.Println("Every service of the panel is running.")
	}
	return errors.Join(all...)
}

// ---- files of the accounts ------------------------------------------------------------

func usersMyCnf(o scriptArgs) error {
	l, err := chosen(o.opt["user"], !o.has("user"))
	return each(l, err, func(a scriptAcct) error {
		root, uid, err := homeRoot(a.Username)
		if err != nil {
			return err
		}
		defer root.Close()
		fi, err := root.Lstat(".my.cnf")
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		st, _ := fi.Sys().(*syscall.Stat_t)
		why := ""
		switch {
		case !fi.Mode().IsRegular():
			why = "is not a file"
		case st == nil || int(st.Uid) != uid:
			why = "belongs to somebody else"
		case fi.Mode().Perm()&0o077 != 0:
			why = "can be read by others"
		case !o.has("perm-only"):
			// the account itself reads the file, root never does
			out, err := exec.Command("runuser", "-u", a.Username, "--", "sh", "-c", `exec "$(command -v mysql || command -v mariadb)" --defaults-file="$HOME/.my.cnf" -e 'SELECT 1'`).CombinedOutput()
			if s := string(out); err != nil && (strings.Contains(s, "Access denied") || strings.Contains(s, "unknown variable") || strings.Contains(s, "unknown option") || strings.Contains(s, "Found option without preceding group")) {
				why = "does not work: " + strings.TrimSpace(s)
			}
		}
		if why == "" {
			if o.has("verbose") {
				fmt.Println(a.Username, "OK")
			}
			return nil
		}
		fmt.Printf("%s: ~/.my.cnf %s\n", a.Username, why)
		if o.has("dryrun") {
			return nil
		}
		to := ".my.cnf.invalid." + strconv.FormatInt(time.Now().Unix(), 10)
		if err := root.Rename(".my.cnf", to); err != nil {
			return err
		}
		fmt.Printf("%s: renamed to ~/%s\n", a.Username, to)
		return nil
	})
}

func cleanPHPSessions(o scriptArgs) error {
	re := regexp.MustCompile(`^sess_`)
	if len(o.words) == 1 {
		x, err := regexp.Compile(strings.NewReplacer(`\{`, `{`, `\}`, `}`).Replace(o.words[0]))
		if err != nil {
			return err
		}
		re = x
	} else if len(o.words) > 1 {
		return errUsage
	}
	bins, _ := filepath.Glob("/opt/cpanel/ea-php*/root/usr/bin/php")
	l, _ := filepath.Glob("/opt/alt/php*/usr/bin/php")
	bins = append(bins, l...)
	if p, err := exec.LookPath("php"); err == nil {
		bins = append(bins, p)
	}
	dirs := map[string]int64{}
	for _, b := range bins {
		out, err := exec.Command(b, "-r", `echo ini_get("session.gc_maxlifetime"),"\n",ini_get("session.save_path");`).Output()
		if err != nil {
			continue
		}
		life, path, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
		if i := strings.LastIndex(path, ";"); i >= 0 {
			path = path[i+1:]
		}
		n, err := strconv.ParseInt(strings.TrimSpace(life), 10, 64)
		if path = filepath.Clean(strings.TrimSpace(path)); err != nil || n < 60 || !strings.HasPrefix(path, "/") || path == "/" {
			continue
		}
		if old, ok := dirs[path]; !ok || n < old {
			dirs[path] = n
		}
	}
	total := 0
	for _, d := range sortedBy(dirs) {
		root, err := os.OpenRoot(d)
		if err != nil {
			continue
		}
		f, err := root.Open(".")
		if err != nil {
			root.Close()
			continue
		}
		ents, _ := f.Readdir(-1)
		f.Close()
		n := 0
		for _, fi := range ents {
			if fi.Mode().IsRegular() && re.MatchString(fi.Name()) && time.Since(fi.ModTime()) > time.Duration(dirs[d])*time.Second && root.Remove(fi.Name()) == nil {
				n++
			}
		}
		root.Close()
		total += n
		fmt.Printf("%s: %d expired sessions removed (older than %d seconds)\n", d, n, dirs[d])
	}
	fmt.Println(total, "session files removed")
	return nil
}

func emptyTrash(o scriptArgs) error {
	days, err := strconv.Atoi(o.get("days"))
	if err != nil || days < 0 {
		return errUsage
	}
	l, err := scriptAccts()
	return each(l, err, func(a scriptAcct) error {
		root, uid, err := homeRoot(a.Username)
		if err != nil {
			return err
		}
		defer root.Close()
		n, old := 0, time.Now().Add(-time.Duration(days)*24*time.Hour)
		err = walkRoot(root, ".trash", uid, func(p string, fi os.FileInfo) error {
			st, _ := fi.Sys().(*syscall.Stat_t)
			if p == ".trash/.origins.json" || st == nil || time.Unix(st.Ctim.Sec, 0).After(old) {
				return nil
			}
			if fi.IsDir() { // only an empty one goes
				_ = root.Remove(p)
				return nil
			}
			n++
			return root.Remove(p)
		})
		if n > 0 {
			fmt.Printf("%s: %d files removed from the trash\n", a.Username, n)
		}
		return err
	})
}

// ---- helpers for cron jobs ---------------------------------------------------------------

func parseSpan(s string) (time.Duration, error) {
	if s == "" {
		return 0, errUsage
	}
	unit := time.Second
	if m := map[byte]time.Duration{'s': time.Second, 'm': time.Minute, 'h': time.Hour, 'd': 24 * time.Hour}[s[len(s)-1]]; m > 0 {
		unit, s = m, s[:len(s)-1]
	}
	n, err := strconv.ParseInt(s, 10, 32)
	if err != nil || n < 1 {
		return 0, errUsage
	}
	return time.Duration(n) * unit, nil
}

func stuck(o scriptArgs) error {
	file := o.get("script")
	most, err := parseSpan(o.get("time"))
	if err != nil || !strings.HasPrefix(file, "/") {
		return errUsage
	}
	out, err := exec.Command("ps", "-eo", "pid=,etimes=,args=", "-ww").Output()
	if err != nil {
		return err
	}
	found, late := 0, []string{}
	for _, l := range strings.Split(string(out), "\n") {
		f := strings.Fields(l)
		if len(f) < 3 || f[0] == strconv.Itoa(os.Getpid()) || slices.ContainsFunc(f[2:], func(a string) bool { return strings.HasSuffix(a, "is_script_stuck") }) {
			continue
		}
		if !slices.Contains(f[2:min(len(f), 5)], file) { // the script itself, or the argument of its interpreter
			continue
		}
		found++
		sec, _ := strconv.ParseInt(f[1], 10, 64)
		if run := time.Duration(sec) * time.Second; run > most {
			text := fmt.Sprintf("%s (PID %s) has been running for %s", file, f[0], run)
			if o.has("kill") {
				pid, _ := strconv.Atoi(f[0])
				if err := syscall.Kill(pid, syscall.SIGTERM); err != nil {
					text += "; it could not be stopped: " + err.Error()
				} else {
					text += "; it was stopped"
				}
			}
			late = append(late, text)
			fmt.Println(text)
		}
	}
	if len(late) == 0 {
		fmt.Println(map[bool]string{true: file + " is not running", false: file + " is not stuck"}[found == 0])
		return nil
	}
	if to := o.get("notify"); to != "" {
		if !regexp.MustCompile(`^[a-z0-9_.-]+$`).MatchString(to) {
			return errUsage
		}
		c := exec.Command("/usr/sbin/sendmail", "-t")
		c.Stdin = strings.NewReader("To: " + to + "\nSubject: [" + hostName() + "] A script is stuck\n\n" + strings.Join(late, "\n") + "\n")
		if err := c.Run(); err != nil {
			return err
		}
	}
	return exitCode(1)
}

func tryLater(o scriptArgs) error {
	act, check := o.get("action"), o.get("check")
	if act == "" || check == "" {
		return errUsage
	}
	if o.has("at") {
		return errors.New("--at is not supported; start the command from a cron job at that time")
	}
	num := func(name string, def int) (int, error) {
		if !o.has(name) {
			return def, nil
		}
		n, err := strconv.Atoi(o.get(name))
		if err != nil || n < 0 {
			return 0, errUsage
		}
		return n, nil
	}
	delay, err1 := num("delay", 5)
	most, err2 := num("max-retries", 24)
	final, err3 := num("act-finally", 0)
	if err := errors.Join(err1, err2, err3); err != nil {
		return errUsage
	}
	for i := 0; ; i++ {
		if i > 0 || o.has("skip-first") {
			time.Sleep(time.Duration(delay) * time.Minute)
		}
		if exec.Command("/bin/sh", "-c", check).Run() == nil {
			return sh("/bin/sh", "-c", act)
		}
		if i >= most {
			if final != 0 {
				return sh("/bin/sh", "-c", act)
			}
			return fmt.Errorf("the check failed %d times", i+1)
		}
	}
}

// techReport packs what support needs: versions, states and the ends of logs.
func techReport(o scriptArgs) error {
	lines := 2000
	if o.has("lines") {
		n, err := strconv.Atoi(o.get("lines"))
		if err != nil || n < 1 {
			return errUsage
		}
		lines = n
	}
	dir, err := os.MkdirTemp("/root", "technical-report-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	save := func(name string, argv ...string) {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, argv[0], argv[1:]...).CombinedOutput()
		if err != nil {
			out = append(out, "\n["+err.Error()+"]\n"...)
		}
		_ = os.WriteFile(filepath.Join(dir, name), out, 0o600)
	}
	n := strconv.Itoa(lines)
	save("version.txt", "/usr/local/bin/xpanel", "version")
	save("system.txt", "sh", "-c", "cat /etc/os-release; uname -a; uptime; free -m; df -h; df -i")
	save("processes.txt", "ps", "auxww")
	save("services.txt", "systemctl", "--no-pager", "--failed", "list-units", "--type=service", "--all")
	save("doctor.txt", "/usr/local/bin/xpanel", "doctor")
	save("network.txt", "sh", "-c", "ip addr; ss -lntup")
	for _, u := range []string{"xpanel-api", "xpanel-agent", "postfix", "dovecot", "pdns", httpdUnit(), "mariadb", "sshd"} {
		if haveUnit(u) {
			save("log-"+u+".txt", "journalctl", "--no-pager", "-n", n, "-u", u)
		}
	}
	logs := []string{"/var/log/maillog", "/var/log/messages", "/etc/apache2/logs/error_log", "/var/log/apache2/error_log"}
	if u := o.get("user"); u != "" {
		if _, err := acctNamed(u); err != nil {
			return err
		}
		ds, err := scriptDomains()
		if err != nil {
			return err
		}
		for _, d := range ds {
			if d.Username == u {
				logs = append(logs, "/etc/apache2/logs/domlogs/"+d.Name, "/var/log/apache2/domlogs/"+d.Name)
			}
		}
	}
	for _, f := range logs {
		if fi, err := os.Stat(f); err == nil && fi.Mode().IsRegular() {
			save("file-"+strings.ReplaceAll(strings.Trim(f, "/"), "/", "_")+".txt", "tail", "-n", n, f)
		}
	}
	to := dir + ".tar.gz"
	if out, err := exec.Command("tar", "-C", "/root", "-czf", to, filepath.Base(dir)).CombinedOutput(); err != nil {
		return fmt.Errorf("%w: %s", err, out)
	}
	if err := os.Chmod(to, 0o600); err != nil {
		return err
	}
	fmt.Println("The report is saved as", to)
	fmt.Println("It contains names of accounts and addresses: give it only to people you trust.")
	return nil
}

func convertBoxes(o scriptArgs, format string) error {
	if !o.has("user") && !o.has("email") {
		return errUsage
	}
	in := map[string]any{"format": format, "delete_old": o.has("delete-old-format")}
	var a scriptAcct
	var err error
	if m := o.get("email"); strings.Contains(m, "@") {
		a, _, err = boxNamed(m)
		in["emails"] = []string{m}
	} else {
		a, err = acctNamed(strOr(o.get("user"), m))
	}
	if err != nil {
		return err
	}
	in["users"] = []int64{a.ID}
	res, err := panelJob("POST", "/admin/mailbox-conversion", in)
	var d struct {
		Boxes []struct{ Email, Error, State string }
	}
	_ = json.Unmarshal(res, &d)
	bad := 0
	for _, b := range d.Boxes {
		if b.Error != "" {
			bad++
			fmt.Println(b.Email, "...Failed:", b.Error)
			continue
		}
		fmt.Println(b.Email, "..."+strOr(b.State, "Done"))
	}
	if err == nil && bad > 0 {
		err = fmt.Errorf("%d mailboxes were not converted", bad)
	}
	return err
}

// ---- lookups ----------------------------------------------------------------------------

// traceDNS asks from the root servers downwards, without any cache.
func traceDNS(name, typ string) ([]string, error) {
	qt, ok := dns.StringToType[typ]
	if !ok {
		return nil, fmt.Errorf("the record type “%s” is not known", typ)
	}
	name = dns.Fqdn(strings.ToLower(name))
	if _, ok := dns.IsDomainName(name); !ok {
		return nil, fmt.Errorf("“%s” is not a name", name)
	}
	var out []string
	budget := 60
	l, err := resolveFromRoot(name, qt, 0, &budget)
	for _, r := range l {
		out = append(out, r.String())
	}
	if err == nil && len(out) == 0 {
		err = errors.New("no answer")
	}
	return out, err
}

// The addresses of the root servers A, E, F, J, K and L (IANA root hints).
var rootServers = []string{"198.41.0.4", "192.203.230.10", "192.5.5.241", "192.58.128.30", "193.0.14.129", "199.7.83.42"}

func askDNS(server, name string, qt uint16) (*dns.Msg, error) {
	m := new(dns.Msg)
	m.SetQuestion(name, qt)
	m.RecursionDesired = false
	m.SetEdns0(1232, false)
	c := dns.Client{Timeout: 3 * time.Second}
	at := net.JoinHostPort(server, "53")
	r, _, err := c.Exchange(m, at)
	if err == nil && r.Truncated {
		c.Net = "tcp"
		r, _, err = c.Exchange(m, at)
	}
	return r, err
}

func resolveFromRoot(name string, qt uint16, depth int, budget *int) ([]dns.RR, error) {
	if depth > 8 {
		return nil, errors.New("too many steps")
	}
	servers := rootServers
	for hop := 0; hop < 20; hop++ {
		var r *dns.Msg
		var err error
		for _, s := range servers {
			if *budget--; *budget < 0 {
				return nil, errors.New("too many questions without an answer")
			}
			if r, err = askDNS(s, name, qt); err == nil && (r.Rcode == dns.RcodeSuccess || r.Rcode == dns.RcodeNameError) {
				break
			}
			if err == nil {
				err = fmt.Errorf("%s answers %s", s, dns.RcodeToString[r.Rcode])
			}
		}
		if err != nil {
			return nil, err
		}
		if r.Rcode == dns.RcodeNameError {
			return nil, errors.New("the name does not exist")
		}
		if len(r.Answer) > 0 {
			out := r.Answer
			last, done := name, false
			for _, a := range r.Answer {
				if a.Header().Rrtype == qt {
					done = true
				} else if c, ok := a.(*dns.CNAME); ok {
					last = c.Target
				}
			}
			if done || last == name || qt == dns.TypeCNAME {
				return out, nil
			}
			more, err := resolveFromRoot(last, qt, depth+1, budget)
			return append(out, more...), err
		}
		glue, hosts := []string{}, []string{}
		for _, a := range r.Ns {
			if n, ok := a.(*dns.NS); ok && !r.Authoritative {
				hosts = append(hosts, n.Ns)
			}
		}
		for _, a := range r.Extra {
			if x, ok := a.(*dns.A); ok && slices.ContainsFunc(hosts, func(h string) bool { return strings.EqualFold(h, x.Hdr.Name) }) {
				glue = append(glue, x.A.String())
			}
		}
		if len(hosts) == 0 {
			return nil, nil // the server in charge knows no such record
		}
		for i := 0; len(glue) == 0 && i < len(hosts); i++ {
			l, err := resolveFromRoot(dns.Fqdn(strings.ToLower(hosts[i])), dns.TypeA, depth+1, budget)
			for _, a := range l {
				if x, ok := a.(*dns.A); ok && err == nil {
					glue = append(glue, x.A.String())
				}
			}
		}
		if len(glue) == 0 {
			return nil, errors.New("the name servers have no address")
		}
		servers = glue
	}
	return nil, errors.New("too many steps")
}

// readCDB reads a "constant database" file (cr.yp.to/cdb/cdb.txt).
func readCDB(file string) ([][2]string, error) {
	fi, err := os.Stat(file)
	if err != nil {
		return nil, err
	}
	if fi.Size() > 1<<30 {
		return nil, errors.New("the file is too large")
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	bad := fmt.Errorf("%s is not a CDB file", file)
	if len(b) < 2048 {
		return nil, bad
	}
	u32 := func(i uint64) uint64 { return uint64(binary.LittleEndian.Uint32(b[i:])) }
	end := uint64(len(b))
	for i := uint64(0); i < 256; i++ { // the first hash table starts where the records end
		if p := u32(i * 8); p < end {
			end = p
		}
	}
	if end < 2048 {
		return nil, bad
	}
	out := [][2]string{}
	for at := uint64(2048); at < end; {
		if at+8 > end {
			return nil, bad
		}
		k, v := u32(at), u32(at+4)
		if at+8+k+v > end {
			return nil, bad
		}
		out = append(out, [2]string{string(b[at+8 : at+8+k]), string(b[at+8+k : at+8+k+v])})
		at += 8 + k + v
	}
	return out, nil
}

func withCDB(files []string, n int, f func([][][2]string) error) error {
	if len(files) != n {
		return errUsage
	}
	var l [][][2]string
	for _, x := range files {
		d, err := readCDB(x)
		if err != nil {
			return err
		}
		l = append(l, d)
	}
	return f(l)
}

func dumpCDB(l [][][2]string) error {
	for _, kv := range l[0] {
		fmt.Printf("%q => %q\n", kv[0], kv[1])
	}
	return nil
}

func compareCDB(l [][][2]string) error {
	m := [2]map[string]string{{}, {}}
	for i := range m {
		for _, kv := range l[i] {
			m[i][kv[0]] += kv[1] + "\x00"
		}
	}
	diff := 0
	for _, k := range sortedBy(m[0]) {
		v, ok := m[1][k]
		switch {
		case !ok:
			fmt.Printf("only in the first: %q\n", k)
		case v != m[0][k]:
			fmt.Printf("different: %q\n", k)
		default:
			continue
		}
		diff++
	}
	for _, k := range sortedBy(m[1]) {
		if _, ok := m[0][k]; !ok {
			fmt.Printf("only in the second: %q\n", k)
			diff++
		}
	}
	if diff > 0 {
		return exitCode(1)
	}
	fmt.Println("The files have the same content.")
	return nil
}
