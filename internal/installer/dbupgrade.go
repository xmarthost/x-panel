package installer

import (
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/distro"
)

// UpgradeDB replaces the database server with a newer release of the same
// maker ("xpanel db-upgrade", started by the panel). The data stays where it
// is; the new release converts it on its first start.

// DBDumpDir holds the copies made before an upgrade.
const DBDumpDir = "/var/lib/xpanel/db-dumps"

var dbPkgRE = regexp.MustCompile(`^(?i:mariadb)(-(client|client-compat|server|server-compat|server-utils|common|errmsg|backup|gssapi-server|cracklib-password-check|embedded|oqgraph-engine|pam|rocksdb-engine|shared))?$`)

func (in *Installer) UpgradeDB(ctx context.Context, to string, dump bool) error {
	step := func(s string) { fmt.Fprintf(in.out, "== %s\n", s) }
	in.log = io.MultiWriter(in.log, in.out)
	if out, _ := exec.CommandContext(ctx, "rpm", "-qa", "cl-MariaDB*-server", "cl-MySQL*-server", "cl-Percona*-server").Output(); len(strings.TrimSpace(string(out))) > 0 { //nolint:errcheck // no rpm: not such a server
		return errors.New("MySQL Governor looks after the database server; change its version with /usr/share/lve/dbgovernor/mysqlgovernor.py")
	}
	version, err := dbAsk(ctx, "SELECT VERSION()")
	if err != nil {
		return err
	}
	brand := "mariadb"
	if in.L.MySQL {
		brand = "mysql"
	}
	p := strings.SplitN(strings.TrimSpace(version), ".", 3)
	if len(p) < 3 {
		return fmt.Errorf("unknown version %q", version)
	}
	from := brand + "-" + p[0] + "." + p[1]
	if !slices.Contains(agentrpc.DBUpgradePaths(from), to) {
		return fmt.Errorf("no upgrade from %s to %s", from, to)
	}
	c, ok := dbChoice(in.L, to)
	if !ok || c.Own {
		return fmt.Errorf("%s is not available on %s", to, in.L.Pretty)
	}
	if dump {
		step("copy of all databases")
		if err := in.dumpAll(ctx, from); err != nil {
			return err
		}
	}
	old := in.S.DB
	in.S.DB = to
	step("repository of " + c.Label)
	if err := in.swapDB(ctx, from, step); err != nil {
		in.S.DB = old
		in.save()
		return err
	}
	in.save()
	step("start")
	if in.L.MySQL {
		err = in.cfgMySQLFirst(ctx)
	} else {
		err = in.keepIncludeDir()
	}
	if err != nil {
		return err
	}
	for _, a := range [][]string{{"daemon-reload"}, {"enable", in.L.MariaDBUnit}, {"restart", in.L.MariaDBUnit}} {
		if err := in.systemctl(ctx, a...); err != nil {
			return err
		}
	}
	if !in.L.MySQL { // MySQL converts its own tables on the first start
		step("system tables")
		if err := in.sh(ctx, "mariadb-upgrade"); err != nil {
			return err
		}
		if err := in.systemctl(ctx, "restart", in.L.MariaDBUnit); err != nil {
			return err
		}
	}
	now, err := dbAsk(ctx, "SELECT VERSION()")
	if err != nil {
		return err
	}
	if !strings.HasPrefix(strings.TrimSpace(now), strings.TrimPrefix(to, brand+"-")+".") {
		return fmt.Errorf("the server still answers as %s", strings.TrimSpace(now))
	}
	step("done")
	return nil
}

// dbAsk returns only the answer: newer clients also print warnings.
func dbAsk(ctx context.Context, q string) (string, error) {
	out, err := exec.CommandContext(ctx, "mysql", "-Nse", q).Output()
	if err != nil {
		return "", fmt.Errorf("database server: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

// swapDB changes the packages. Everything is downloaded before the running
// server is touched; when the new packages do not install, the old ones come back.
func (in *Installer) swapDB(ctx context.Context, from string, step func(string)) error {
	if in.L.Family == distro.Debian {
		cn, err := in.shOut(ctx, nil, "sh", "-c", ". /etc/os-release && echo $VERSION_CODENAME")
		if err != nil {
			return err
		}
		if err := in.dbRepo(ctx, strings.TrimSpace(cn)); err != nil {
			return err
		}
		if err := in.apt(ctx, "update"); err != nil {
			return err
		}
		pk := in.dbPackages([]string{"mariadb-server", "mariadb-client"})
		if err := in.apt(ctx, append([]string{"--download-only", "install"}, pk...)...); err != nil {
			return err
		}
		if err := in.nativePasswords(ctx); err != nil {
			return err
		}
		step("new packages")
		return in.apt(ctx, append([]string{"install"}, pk...)...)
	}
	repo := "/etc/yum.repos.d/xpanel-mariadb.repo"
	if in.L.MySQL {
		repo = "/etc/yum.repos.d/xpanel-mysql.repo"
	}
	before, _ := os.ReadFile(repo)
	undoRepo := func() {
		if before != nil {
			_ = in.writeFile(repo, string(before), 0o644)
		} else {
			_ = os.Remove(repo)
		}
	}
	if err := in.dbRepo(ctx, ""); err != nil {
		undoRepo()
		return err
	}
	_, mysql, _ := in.dbParts()
	pk := []string{"mysql-community-server", "mysql-community-client"}
	if !mysql {
		pk = []string{"MariaDB-server", "MariaDB-client", "MariaDB-backup"}
		// from 11 on the old command names (mysql, mysqldump) are packages of their own
		pk = append(pk, "MariaDB-server-compat", "MariaDB-client-compat")
		if before == nil {
			if err := in.sh(ctx, "dnf", "-y", "module", "disable", "mariadb", "mysql"); err != nil {
				undoRepo()
				return err
			}
		}
	}
	back := func() {
		undoRepo()
		if before == nil && !mysql {
			_ = in.sh(ctx, "dnf", "-y", "module", "enable", strings.Replace(from, "-", ":", 1))
		}
	}
	step("download")
	if err := in.sh(ctx, append([]string{"dnf", "-y", "install", "--allowerasing", "--downloadonly"}, pk...)...); err != nil {
		back()
		return err
	}
	if err := in.nativePasswords(ctx); err != nil {
		back()
		return err
	}
	if mysql {
		step("new packages")
		return in.sh(ctx, append([]string{"dnf", "-y", "upgrade"}, pk...)...)
	}
	all, err := in.shOut(ctx, nil, "rpm", "-qa", "--qf", `%{NAME}\n`)
	if err != nil {
		back()
		return err
	}
	var gone []string
	for _, n := range strings.Fields(all) {
		if dbPkgRE.MatchString(n) {
			gone = append(gone, n)
		}
	}
	cnf, _ := os.ReadFile("/etc/my.cnf")
	step("stop")
	if err := in.systemctl(ctx, "stop", in.L.MariaDBUnit); err != nil {
		back()
		return err
	}
	step("new packages")
	// the packages refuse to replace another release, so the old ones go first
	err = in.sh(ctx, append([]string{"rpm", "-e", "--nodeps"}, gone...)...)
	if err == nil {
		err = in.sh(ctx, append([]string{"dnf", "-y", "install", "--allowerasing"}, pk...)...)
	}
	if err == nil {
		return nil
	}
	step("the new packages do not install; the old ones come back")
	back()
	if e := in.sh(ctx, append([]string{"dnf", "-y", "install", "--allowerasing"}, gone...)...); e != nil {
		return fmt.Errorf("%w; and the old packages: %v", err, e)
	}
	if len(cnf) > 0 {
		_ = in.writeFile("/etc/my.cnf", string(cnf), 0o644)
	}
	_ = in.systemctl(ctx, "daemon-reload")
	_ = in.systemctl(ctx, "enable", in.L.MariaDBUnit)
	if e := in.systemctl(ctx, "start", in.L.MariaDBUnit); e != nil {
		return fmt.Errorf("%w; and the old server: %v", err, e)
	}
	return err
}

// keepIncludeDir: the panel's settings are drop-in files.
func (in *Installer) keepIncludeDir() error {
	if in.L.Family != distro.RHEL {
		return nil
	}
	b, err := os.ReadFile("/etc/my.cnf")
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if strings.Contains(string(b), "!includedir /etc/my.cnf.d") {
		return nil
	}
	return in.writeFile("/etc/my.cnf", strings.TrimRight(string(b), "\n")+"\n\n!includedir /etc/my.cnf.d\n", 0o644)
}

// nativePasswords: MySQL 8.4 no longer accepts the old password method unless
// told to. Logins that still use it would be locked out.
func (in *Installer) nativePasswords(ctx context.Context) error {
	if !in.L.MySQL {
		return nil
	}
	n, err := dbAsk(ctx, "SELECT COUNT(*) FROM mysql.user WHERE plugin='mysql_native_password'")
	if err != nil || strings.TrimSpace(n) == "0" {
		return err
	}
	path := "/etc/my.cnf.d/xpanel-native.cnf"
	if in.L.Family == distro.Debian {
		path = "/etc/mysql/mysql.conf.d/zz-xpanel-native.cnf"
	}
	return in.writeFile(path, "# Managed by xPanel: some logins still use this method\n[mysqld]\nloose_mysql_native_password = ON\n", 0o644)
}

func (in *Installer) dumpAll(ctx context.Context, from string) error {
	if err := os.MkdirAll(DBDumpDir, 0o700); err != nil {
		return err
	}
	name := filepath.Join(DBDumpDir, from+"-"+time.Now().UTC().Format("20060102-150405")+".sql.gz")
	f, err := os.OpenFile(name+".part", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	z := gzip.NewWriter(f)
	cmd := exec.CommandContext(ctx, "mysqldump", "--all-databases", "--single-transaction", "--quick", "--routines", "--events", "--triggers")
	cmd.Stdout, cmd.Stderr = z, in.log
	err = cmd.Run()
	if err == nil {
		err = z.Close()
	}
	if err == nil {
		err = f.Sync()
	}
	if err == nil {
		err = os.Rename(name+".part", name)
	}
	if err != nil {
		_ = os.Remove(name + ".part")
		return fmt.Errorf("copy of the databases: %w", err)
	}
	fmt.Fprintln(in.out, name)
	return nil
}
