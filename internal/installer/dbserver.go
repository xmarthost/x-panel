package installer

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/xmarthost/x-panel/internal/distro"
)

// The database server is chosen once, at install time: the package of the
// distribution, or a release from the vendor's own repository.
const (
	MariaDBKeyURL = "https://supplychain.mariadb.com/MariaDB-Server-GPG-KEY"
	MariaDBKeyFPR = "177F4010FE56CA3336300305F1656F24C74CD1D8"
	MySQLKeyURL   = "https://repo.mysql.com/RPM-GPG-KEY-mysql-2025"
	MySQLKeyFPR   = "BCA43417C3B485DD128EC6D4B7B3B788A8D3785C"
)

// DBChoice is one database server the installer can set up.
type DBChoice struct {
	ID    string // mariadb-11.4, mysql-8.4
	Label string
	Own   bool // the distribution's own package, no extra repository
}

// DBChoices lists what can be installed on l; the first one is the default.
func DBChoices(l *distro.Layout) []DBChoice {
	c := []DBChoice{{"mariadb-10.11", "MariaDB 10.11", true}, {"mariadb-11.4", "MariaDB 11.4", false}, {"mariadb-11.8", "MariaDB 11.8", false}}
	if l.ID == "debian" {
		c = []DBChoice{{"mariadb-11.8", "MariaDB 11.8", true}}
	}
	c = append(c, DBChoice{"mysql-8.4", "MySQL 8.4", false})
	if l.ID != "debian" {
		c = append(c, DBChoice{"mysql-8.0", "MySQL 8.0 (no longer updated by its maker)", false})
	}
	return c
}

func dbChoice(l *distro.Layout, id string) (DBChoice, bool) {
	for _, c := range DBChoices(l) {
		if c.ID == id || id == "" {
			return c, true
		}
	}
	return DBChoice{}, false
}

// NeedsDB reports whether the database server is still to be chosen.
func (in *Installer) NeedsDB() bool { return in.O.DB == "" && in.S.DB == "" && !in.done("packages") }

// AskDB shows the choices on tty; Enter takes the default.
func (in *Installer) AskDB(tty io.ReadWriter) {
	list := DBChoices(in.L)
	fmt.Fprintln(tty, T(in.O.Lang, "db_ask"))
	for i, c := range list {
		fmt.Fprintf(tty, "  %d) %s\n", i+1, c.Label)
	}
	sc := bufio.NewScanner(tty)
	for {
		fmt.Fprintf(tty, "%s [1]: ", T(in.O.Lang, "db_choice"))
		if !sc.Scan() {
			return
		}
		s := strings.TrimSpace(sc.Text())
		if s == "" {
			s = "1"
		}
		if n, err := strconv.Atoi(s); err == nil && n >= 1 && n <= len(list) {
			in.O.DB = list[n-1].ID
			return
		}
	}
}

// settleDB fixes the choice in the state file. A server that has its packages keeps what it has.
func (in *Installer) settleDB() error {
	if in.S.DB != "" && in.O.DB != "" && in.O.DB != in.S.DB && in.done("packages") {
		return fmt.Errorf("this server was installed with %s; --db cannot change it", in.S.DB)
	}
	id := in.O.DB
	if id == "" {
		id = in.S.DB
	}
	c, ok := dbChoice(in.L, id)
	if !ok {
		var ids []string
		for _, x := range DBChoices(in.L) {
			ids = append(ids, x.ID)
		}
		return fmt.Errorf("--db %s is not available on %s; choose one of: %s", id, in.L.Pretty, strings.Join(ids, ", "))
	}
	if !in.done("packages") {
		in.S.DB = c.ID
	}
	return nil
}

func (in *Installer) dbParts() (c DBChoice, mysql bool, ver string) {
	c, _ = dbChoice(in.L, in.S.DB)
	brand, ver, _ := strings.Cut(c.ID, "-")
	return c, brand == "mysql", ver
}

// dbPackages puts the packages of the chosen server in place of the distribution's.
func (in *Installer) dbPackages(pkgs []string) []string {
	c, mysql, _ := in.dbParts()
	if c.Own || in.O.SkipRepos {
		return pkgs
	}
	server, client := "mariadb-server", "mariadb-client"
	switch {
	case mysql:
		server, client = "mysql-community-server", "mysql-community-client"
	case in.L.Family == distro.RHEL:
		server, client = "MariaDB-server", "MariaDB-client"
	}
	out := make([]string, 0, len(pkgs))
	for _, p := range pkgs {
		switch p {
		case "mariadb-server":
			p = server
		case "mariadb-client", "mariadb":
			p = client
		}
		out = append(out, p)
	}
	return out
}

// dbRepo adds the vendor's repository when the choice is not the distribution's own package.
func (in *Installer) dbRepo(ctx context.Context, codename string) error {
	c, mysql, ver := in.dbParts()
	if c.Own {
		return nil
	}
	keyURL, fpr, name := MariaDBKeyURL, MariaDBKeyFPR, "mariadb"
	if mysql {
		keyURL, fpr, name = MySQLKeyURL, MySQLKeyFPR, "mysql"
	}
	if in.L.Family == distro.Debian {
		key := "/etc/apt/keyrings/" + name + ".gpg"
		if err := in.importKey(ctx, keyURL, fpr, key); err != nil {
			return err
		}
		src := fmt.Sprintf("https://dlm.mariadb.com/repo/mariadb-server/%s/repo/%s %s main", ver, in.L.ID, codename)
		if mysql {
			comp := "mysql-" + ver
			if ver != "8.0" {
				comp += "-lts"
			}
			src = fmt.Sprintf("http://repo.mysql.com/apt/%s %s %s", in.L.ID, codename, comp)
		}
		if err := in.writeFile("/etc/apt/sources.list.d/xpanel-"+name+".list", fmt.Sprintf("deb [signed-by=%s] %s\n", key, src), 0o644); err != nil {
			return err
		}
	} else {
		key := "/etc/pki/rpm-gpg/RPM-GPG-KEY-" + name
		if err := in.importKey(ctx, keyURL, fpr, key); err != nil {
			return err
		}
		base := "https://dlm.mariadb.com/repo/mariadb-server/" + ver + "/yum/rhel/$releasever/$basearch"
		if mysql {
			base = "https://repo.mysql.com/yum/mysql-" + ver + "-community/el/$releasever/$basearch"
		}
		// $releasever is 9 on AlmaLinux and Rocky; a full "9.x" would not exist upstream
		base = strings.Replace(base, "$releasever", "9", 1)
		if err := in.writeFile("/etc/yum.repos.d/xpanel-"+name+".repo", fmt.Sprintf(`[xpanel-%s]
name=%s (xPanel)
baseurl=%s
gpgkey=file://%s
gpgcheck=1
enabled=1
module_hotfixes=1
`, c.ID, c.Label, base, key), 0o644); err != nil {
			return err
		}
	}
	in.S.Repos = appendUnique(in.S.Repos, c.ID)
	return nil
}

// cfgMySQLFirst prepares MySQL the way MariaDB comes: an initialised data
// directory and a root login that only the system user root can use, over the
// local socket and without a password.
func (in *Installer) cfgMySQLFirst(ctx context.Context) error {
	if in.L.Family == distro.RHEL {
		// MySQL's own my.cnf reads no drop-in directory
		b, err := os.ReadFile("/etc/my.cnf")
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		if !strings.Contains(string(b), "!includedir /etc/my.cnf.d") {
			if err := in.writeFile("/etc/my.cnf", strings.TrimRight(string(b), "\n")+"\n\n!includedir /etc/my.cnf.d\n", 0o644); err != nil {
				return err
			}
		}
		if err := os.MkdirAll("/etc/my.cnf.d", 0o755); err != nil {
			return err
		}
	}
	if _, err := os.Stat("/var/lib/mysql/mysql.ibd"); os.IsNotExist(err) {
		// without this the first start makes a random root password and logs it
		if err := in.sh(ctx, "mysqld", "--initialize-insecure", "--user=mysql"); err != nil {
			return err
		}
	}
	return nil
}

func (in *Installer) cfgMySQLRoot(ctx context.Context) error {
	if in.O.NoSystemd {
		return nil
	}
	out, err := in.shOut(ctx, nil, "mysql", "--no-defaults", "--socket="+in.L.MySQLSocket, "-uroot", "-Nse", "SELECT plugin FROM mysql.user WHERE User='root' AND Host='localhost'")
	if err != nil {
		return fmt.Errorf("MySQL root login over the local socket: %w", err)
	}
	if strings.TrimSpace(out) == "auth_socket" {
		return nil
	}
	return in.sh(ctx, "mysql", "--no-defaults", "--socket="+in.L.MySQLSocket, "-uroot", "-e",
		"INSTALL PLUGIN auth_socket SONAME 'auth_socket.so'; ALTER USER 'root'@'localhost' IDENTIFIED WITH auth_socket;")
}
