// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"context"
	"database/sql"
	"fmt"
	"maps"
	"os"
	osuser "os/user"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/distro"
)

// The database server as a whole: Database Services of the administrator.

func init() {
	for m, why := range map[string]string{
		rpc.MDBSList:         "server (read-only list of databases and users)",
		rpc.MDBSProcesses:    "server (read-only process list)",
		rpc.MDBSRootPassword: "server (administrator only; one password)",
		rpc.MDBSAdminUser:    "server (administrator only; one fixed login)",
		rpc.MDBSConfGet:      "server (read-only settings from a fixed list)",
		rpc.MDBSConfSet:      "server (administrator only; settings from a fixed list, each value checked)",
		rpc.MDBSUpgrade:      "server (administrator only; one release from a fixed list)",
		rpc.MDBSUpgradeState: "server (read-only)",
	} {
		gateExempt[m] = why
	}
	accountField[rpc.MDBSAdopt] = struct {
		key      string
		optional bool
	}{"owner", false}
}

func (a *Agent) dbAdminRoutes() map[string]handler {
	return map[string]handler{
		rpc.MDBSList: bind(a.dbsList), rpc.MDBSProcesses: bind(a.dbsProcesses), rpc.MDBSRootPassword: bind(a.dbsRootPassword),
		rpc.MDBSAdopt: bind(a.dbsAdopt), rpc.MDBSAdminUser: bind(a.dbsAdminUser), rpc.MDBSConfGet: bind(a.dbsConfGet),
		rpc.MDBSConfSet: bind(a.dbsConfSet), rpc.MDBSUpgrade: bind(a.dbsUpgrade), rpc.MDBSUpgradeState: bind(a.dbsUpgradeState),
	}
}

const systemSchemas = "'mysql','information_schema','performance_schema','sys'"

// systemLogins belong to the server itself or to the panel.
var systemLogins = []string{"", "root", "mysql", "mariadb.sys", "mysql.sys", "mysql.session", "mysql.infoschema", "PUBLIC", rpc.DBSAdminUser}

func (a *Agent) dbsList(ctx context.Context, _ rpc.Empty) (rpc.DBSList, error) {
	out := rpc.DBSList{Engine: a.L.DBName(), Databases: []rpc.DBSDatabase{}, Users: []rpc.DBSUser{}}
	db, err := a.mysql(ctx)
	if err != nil {
		return out, err
	}
	defer db.Close()
	if err := db.QueryRowContext(ctx, "SELECT VERSION()").Scan(&out.Version); err != nil {
		return out, err
	}
	rows, err := db.QueryContext(ctx, `SELECT s.SCHEMA_NAME, COALESCE(SUM(t.DATA_LENGTH+t.INDEX_LENGTH),0), COUNT(t.TABLE_NAME)
		FROM information_schema.SCHEMATA s LEFT JOIN information_schema.TABLES t ON t.TABLE_SCHEMA=s.SCHEMA_NAME
		WHERE s.SCHEMA_NAME NOT IN (`+systemSchemas+`) GROUP BY s.SCHEMA_NAME ORDER BY s.SCHEMA_NAME`)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var d rpc.DBSDatabase
		if err := rows.Scan(&d.Name, &d.Size, &d.Tables); err != nil {
			return out, err
		}
		out.Databases = append(out.Databases, d)
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	rows.Close()
	us, err := db.QueryContext(ctx, "SELECT User, Host FROM mysql.user ORDER BY User, Host")
	if err != nil {
		return out, err
	}
	defer us.Close()
	for us.Next() {
		var u, h string
		if err := us.Scan(&u, &h); err != nil {
			return out, err
		}
		if slices.Contains(systemLogins, u) {
			continue
		}
		if n := len(out.Users); n > 0 && out.Users[n-1].Name == u {
			out.Users[n-1].Hosts = append(out.Users[n-1].Hosts, h)
		} else {
			out.Users = append(out.Users, rpc.DBSUser{Name: u, Hosts: []string{h}})
		}
	}
	return out, us.Err()
}

func (a *Agent) dbsProcesses(ctx context.Context, _ rpc.Empty) (rpc.DBXProcList, error) {
	out := rpc.DBXProcList{Processes: []rpc.DBXProcess{}, MariaDB: rpc.DBXEngineStatus{Status: "ok", Name: a.L.DBName()}}
	db, err := a.mysql(ctx)
	if err != nil {
		return out, err
	}
	defer db.Close()
	rows, err := db.QueryContext(ctx, `SELECT ID, USER, COALESCE(HOST,''), COALESCE(DB,''), COALESCE(COMMAND,''), COALESCE(TIME,0),
		COALESCE(STATE,''), COALESCE(LEFT(INFO,1000),'') FROM information_schema.PROCESSLIST ORDER BY ID LIMIT 1000`)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		x := rpc.DBXProcess{Engine: "mariadb"}
		if err := rows.Scan(&x.ID, &x.User, &x.Host, &x.DB, &x.Command, &x.Seconds, &x.State, &x.Query); err != nil {
			return out, err
		}
		out.Processes = append(out.Processes, x)
	}
	return out, rows.Err()
}

// dbsRootPassword sets a password for root next to the login over the local
// socket, which the panel itself needs and which stays. MySQL knows only one
// way to log in for a user, so there it is refused.
func (a *Agent) dbsRootPassword(ctx context.Context, p rpc.DBSPassword) (rpc.Empty, error) {
	if len(p.Password) < 8 || len(p.Password) > 128 || strings.ContainsAny(p.Password, "\x00\r\n") {
		return rpc.Empty{}, errf("weak_password", "8 to 128 characters")
	}
	if dbRemote() != nil {
		return rpc.Empty{}, errf("db_remote", "the databases are on another server")
	}
	if a.L.MySQL {
		return rpc.Empty{}, errf("db_root_socket_only", "MySQL keeps root on the local socket")
	}
	db, err := a.mysql(ctx)
	if err != nil {
		return rpc.Empty{}, err
	}
	defer db.Close()
	_, err = db.ExecContext(ctx, "ALTER USER 'root'@'localhost' IDENTIFIED VIA unix_socket OR mysql_native_password USING PASSWORD(?)", p.Password)
	return rpc.Empty{}, err
}

func (a *Agent) dbsAdminUser(ctx context.Context, p rpc.DBSPassword) (rpc.Empty, error) {
	db, err := a.mysql(ctx)
	if err != nil {
		return rpc.Empty{}, err
	}
	defer db.Close()
	hosts, err := dbHosts("")
	if err != nil {
		return rpc.Empty{}, err
	}
	for _, h := range hosts {
		if _, err := db.ExecContext(ctx, "DROP USER IF EXISTS ?@?", rpc.DBSAdminUser, h); err != nil {
			return rpc.Empty{}, err
		}
		if p.Password == "" {
			continue
		}
		if len(p.Password) < 16 {
			return rpc.Empty{}, errf("weak_password", "too short")
		}
		if _, err := db.ExecContext(ctx, "CREATE USER ?@? IDENTIFIED BY ?", rpc.DBSAdminUser, h, p.Password); err != nil {
			return rpc.Empty{}, err
		}
		if _, err := db.ExecContext(ctx, "GRANT ALL PRIVILEGES ON *.* TO ?@? WITH GRANT OPTION", rpc.DBSAdminUser, h); err != nil {
			return rpc.Empty{}, err
		}
	}
	return rpc.Empty{}, nil
}

var foreignDBRE = regexp.MustCompile(`^[A-Za-z0-9_$.-]{1,64}$`)

// dbsAdopt gives a database or a login that belongs to nobody to an account.
// Names carry the account's prefix here, so it gets a new name.
func (a *Agent) dbsAdopt(ctx context.Context, p rpc.DBSAdopt) (rpc.Empty, error) {
	if !foreignDBRE.MatchString(p.Name) || slices.Contains(systemLogins, p.Name) || strings.Contains(systemSchemas, "'"+strings.ToLower(p.Name)+"'") {
		return rpc.Empty{}, errf("invalid_db_name", "%s", p.Name)
	}
	if pre, _, ok := strings.Cut(p.Name, "_"); ok && pre != p.Owner {
		if u, err := osuser.Lookup(pre); err == nil {
			if id, _ := strconv.Atoi(u.Uid); id >= 1000 {
				return rpc.Empty{}, errf("owned_by_another_account", "%s belongs to %s", p.Name, pre)
			}
		}
	}
	if err := ownedDB(p.Owner, p.NewName); err != nil {
		return rpc.Empty{}, err
	}
	if p.User && len(p.NewName) > 32 {
		return rpc.Empty{}, errf("invalid_db_user", "%s", p.NewName)
	}
	if p.Name == p.NewName {
		return rpc.Empty{}, nil
	}
	db, err := a.mysql(ctx)
	if err != nil {
		return rpc.Empty{}, err
	}
	defer db.Close()
	if p.User {
		return rpc.Empty{}, renameLogin(ctx, db, p.Name, p.NewName)
	}
	return rpc.Empty{}, a.renameSchema(ctx, db, p.Name, p.NewName)
}

// ---- Edit Database Configuration ---------------------------------------------------

// tuningFile is read after xpanel.cnf, whatever that is called.
func (a *Agent) tuningFile() string {
	switch {
	case a.L.Family == distro.RHEL:
		return "/etc/my.cnf.d/zzz-xpanel-tuning.cnf"
	case a.L.MySQL:
		return "/etc/mysql/mysql.conf.d/zzz-xpanel-tuning.cnf"
	}
	return "/etc/mysql/mariadb.conf.d/zzz-xpanel-tuning.cnf"
}

func readTuning(path string) map[string]string {
	out := map[string]string{}
	b, _ := os.ReadFile(path)
	for _, l := range strings.Split(string(b), "\n") {
		k, v, ok := strings.Cut(l, " = ")
		if ok && slices.ContainsFunc(rpc.DBVars, func(x rpc.DBVar) bool { return x.Name == k }) {
			out[k] = strings.Trim(v, `"`)
		}
	}
	return out
}

func tuningText(m map[string]string) string {
	var b strings.Builder
	b.WriteString("# Written by xPanel: Edit Database Configuration\n[mysqld]\n")
	for _, k := range slices.Sorted(maps.Keys(m)) {
		v := m[k]
		if k == "sql_mode" {
			v = `"` + v + `"`
		}
		fmt.Fprintf(&b, "%s = %s\n", k, v)
	}
	return b.String()
}

var (
	dbLogFileRE = regexp.MustCompile(`^(/var/lib/mysql/|/var/log/mariadb/|/var/log/mysql/|/var/log/)?[A-Za-z0-9][A-Za-z0-9._-]{0,80}\.(log|err)$`)
	dbModeRE    = regexp.MustCompile(`^[A-Z0-9_]+(,[A-Z0-9_]+)*$`)
	dbSizeRE    = regexp.MustCompile(`^([0-9]{1,15})([KMG]?)$`)
)

// cleanVar checks one value and returns it as it goes into the file.
func cleanVar(d rpc.DBVar, v string) (string, bool) {
	v = strings.TrimSpace(v)
	switch d.Kind {
	case rpc.DBVarInt, rpc.DBVarSize:
		m := dbSizeRE.FindStringSubmatch(strings.ToUpper(v))
		if m == nil || d.Kind == rpc.DBVarInt && m[2] != "" {
			return "", false
		}
		n, err := strconv.ParseInt(m[1], 10, 64)
		if err != nil || n > 1<<50 {
			return "", false
		}
		n <<= map[string]uint{"": 0, "K": 10, "M": 20, "G": 30}[m[2]]
		return strconv.FormatInt(n, 10), n >= d.Min && n <= d.Max
	case rpc.DBVarFloat:
		f, err := strconv.ParseFloat(v, 64)
		return strconv.FormatFloat(f, 'f', -1, 64), err == nil && f >= float64(d.Min) && f <= float64(d.Max)
	case rpc.DBVarSwitch:
		switch strings.ToUpper(v) {
		case "ON", "1":
			return "ON", true
		case "OFF", "0":
			return "OFF", true
		}
		return "", false
	case rpc.DBVarChoice:
		return v, slices.Contains(d.Choices, v)
	case rpc.DBVarFile:
		return v, dbLogFileRE.MatchString(v)
	case rpc.DBVarModes:
		v = strings.ToUpper(strings.ReplaceAll(v, " ", ""))
		return v, v == "" || len(v) <= 1000 && dbModeRE.MatchString(v)
	}
	return "", false
}

func pairs(ctx context.Context, db *sql.DB, q string) (map[string]string, error) {
	rows, err := db.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[strings.ToLower(k)] = v
	}
	return out, rows.Err()
}

func (a *Agent) dbsConfGet(ctx context.Context, _ rpc.Empty) (rpc.DBSConf, error) {
	out := rpc.DBSConf{Engine: a.L.DBName(), Vars: []rpc.DBSVar{}}
	db, err := a.localMySQL(ctx)
	if err != nil {
		return out, err
	}
	defer db.Close()
	vars, err := pairs(ctx, db, "SHOW GLOBAL VARIABLES")
	if err != nil {
		return out, err
	}
	stat, err := pairs(ctx, db, "SHOW GLOBAL STATUS")
	if err != nil {
		return out, err
	}
	var innodb, keys sql.NullInt64
	if err := db.QueryRowContext(ctx, `SELECT SUM(IF(ENGINE='InnoDB',DATA_LENGTH+INDEX_LENGTH,0)), SUM(IF(ENGINE IN ('MyISAM','Aria'),INDEX_LENGTH,0)) FROM information_schema.TABLES`).Scan(&innodb, &keys); err != nil {
		return out, err
	}
	out.Version = vars["version"]
	hints := dbHints(vars, stat, innodb.Int64, keys.Int64, memTotal())
	set := readTuning(a.tuningFile())
	for _, d := range rpc.DBVars {
		v, ok := vars[d.Name]
		if !ok {
			continue // not known to this release
		}
		x := rpc.DBSVar{DBVar: d, Value: v}
		if d.Kind == rpc.DBVarFloat {
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				x.Value = strconv.FormatFloat(f, 'f', -1, 64)
			}
		}
		if n, ok := map[string]string{"OFF": "0", "ON": "1", "DEMAND": "2"}[v]; ok && d.Name == "query_cache_type" {
			x.Value = n
		}
		_, x.Changed = set[d.Name]
		if h, ok := hints[d.Name]; ok {
			x.Suggest, x.Why = h[0], h[1]
		}
		out.Vars = append(out.Vars, x)
	}
	return out, nil
}

func memTotal() int64 {
	var si syscall.Sysinfo_t
	if syscall.Sysinfo(&si) != nil {
		return 0
	}
	return int64(si.Totalram) * int64(si.Unit)
}

// dbHints proposes values from what the server has seen since its start.
func dbHints(vars, stat map[string]string, innodb, keys, mem int64) map[string][2]string {
	num := func(m map[string]string, k string) int64 { n, _ := strconv.ParseInt(m[k], 10, 64); return n }
	out := map[string][2]string{}
	add := func(k, why string, n int64) {
		if n > num(vars, k) {
			out[k] = [2]string{strconv.FormatInt(n, 10), why}
		}
	}
	if c := num(vars, "max_connections"); num(stat, "max_used_connections")*100 > c*85 {
		add("max_connections", "connections", c*3/2)
	}
	const step = 128 << 20
	if want := min(innodb*6/5, mem/2); want > num(vars, "innodb_buffer_pool_size") {
		add("innodb_buffer_pool_size", "pool", want/step*step)
	}
	add("key_buffer_size", "keys", min(keys, mem/8)>>20<<20)
	if t := num(stat, "created_tmp_tables"); t > 100 && num(stat, "created_tmp_disk_tables")*4 > t {
		n := min(num(vars, "tmp_table_size")*2, 256<<20)
		add("tmp_table_size", "tmp", n)
		add("max_heap_table_size", "tmp", n)
	}
	return out
}

// dbsConfSet writes the changed settings, restarts the server and waits for
// it. When it does not come up the previous file is put back.
func (a *Agent) dbsConfSet(ctx context.Context, p rpc.DBSConfSet) (rpc.DBSConf, error) {
	defer a.lock("dbserver")()
	if a.dbUpgrading(ctx) {
		return rpc.DBSConf{}, errf("db_upgrade_running", "an upgrade is running")
	}
	path := a.tuningFile()
	set := readTuning(path)
	if p.Reset {
		set = map[string]string{}
	}
	for k, v := range p.Values {
		i := slices.IndexFunc(rpc.DBVars, func(d rpc.DBVar) bool { return d.Name == k })
		if i < 0 {
			return rpc.DBSConf{}, errf("invalid_db_setting", "%s", k)
		}
		if v == "" && k != "sql_mode" {
			delete(set, k)
			continue
		}
		c, ok := cleanVar(rpc.DBVars[i], v)
		if !ok {
			return rpc.DBSConf{}, errf("invalid_db_setting", "%s", k)
		}
		if n, _ := strconv.ParseInt(c, 10, 64); rpc.DBVars[i].Kind == rpc.DBVarSize && !fitsMemory(k, n, memTotal()) {
			return rpc.DBSConf{}, errf("db_setting_memory", "%s", k)
		}
		if k == "innodb_log_file_size" { // the file is written in full on the next start
			var fs syscall.Statfs_t
			n, _ := strconv.ParseInt(c, 10, 64)
			if syscall.Statfs("/var/lib", &fs) == nil && n > int64(fs.Bavail)*fs.Bsize/4 {
				return rpc.DBSConf{}, errf("disk_full", "%s", k)
			}
		}
		set[k] = c
	}
	old, rerr := os.ReadFile(path)
	if rerr != nil && !os.IsNotExist(rerr) {
		return rpc.DBSConf{}, rerr
	}
	if err := writeAtomic(path, []byte(tuningText(set)), 0o644, 0, 0); err != nil {
		return rpc.DBSConf{}, err
	}
	if err := a.restartDB(ctx); err != nil {
		why := a.dbWhy(ctx)
		if rerr == nil {
			_ = writeAtomic(path, old, 0o644, 0, 0)
		} else {
			_ = os.Remove(path)
		}
		if err2 := a.restartDB(context.WithoutCancel(ctx)); err2 != nil {
			return rpc.DBSConf{}, errf("mariadb_unreachable", "%s", why)
		}
		return rpc.DBSConf{}, errf("db_setting_refused", "%s", why)
	}
	return a.dbsConfGet(ctx, rpc.Empty{})
}

// fitsMemory keeps a value from taking the whole server down: a buffer pool
// larger than the memory does not fail, it swaps until nothing answers.
func fitsMemory(name string, n, mem int64) bool {
	switch {
	case mem <= 0 || name == "innodb_log_file_size":
		return true
	case name == "innodb_buffer_pool_size":
		return n <= mem/100*75
	}
	return n <= mem/4
}

func (a *Agent) restartDB(ctx context.Context) error {
	if err := a.systemctl(ctx, "restart", a.L.MariaDBUnit); err != nil {
		return err
	}
	var err error
	for range 30 {
		var db *sql.DB
		if db, err = a.localMySQL(ctx); err == nil {
			return db.Close()
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
	return err
}

// dbWhy finds the error line of the last start.
func (a *Agent) dbWhy(ctx context.Context) string {
	out, _ := run(ctx, nil, "journalctl", "-u", a.L.MariaDBUnit, "-n", "60", "-o", "cat", "--no-pager")
	for _, f := range []string{"/var/log/mariadb/mariadb.log", "/var/log/mysqld.log", "/var/log/mysql/error.log"} {
		if b, err := os.ReadFile(f); err == nil {
			out += "\n" + string(b[max(0, len(b)-8192):])
		}
	}
	var hit []string
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "[ERROR]") {
			hit = append(hit, strings.TrimSpace(l))
		}
	}
	return tail(strings.Join(hit[max(0, len(hit)-3):], "\n"))
}

// ---- Upgrade Database Version --------------------------------------------------------

const (
	dbUpgradeUnit = "xpanel-db-upgrade"
	dbUpgradeLog  = "/var/log/xpanel/db-upgrade.log"
)

func (a *Agent) dbUpgrading(ctx context.Context) bool {
	if a.Cfg.NoSystemd {
		return false
	}
	out, _ := run(ctx, nil, "systemctl", "show", dbUpgradeUnit, "-p", "ActiveState", "--value")
	s := strings.TrimSpace(out)
	return s == "active" || s == "activating"
}

func dbRelease(engine, version string) string {
	p := strings.SplitN(version, ".", 3)
	if len(p) < 3 {
		return ""
	}
	return strings.ToLower(engine) + "-" + p[0] + "." + p[1]
}

func (a *Agent) dbsUpgradeState(ctx context.Context, _ rpc.Empty) (rpc.DBSUpgradeState, error) {
	out := rpc.DBSUpgradeState{Engine: a.L.DBName(), Choices: []string{}, Running: a.dbUpgrading(ctx)}
	if b, err := os.ReadFile(dbUpgradeLog); err == nil {
		out.Log = string(b[max(0, len(b)-60000):])
		switch s := strings.TrimSpace(out.Log); {
		case out.Running:
		case strings.HasSuffix(s, "== done"):
			out.Result = "ok"
		default:
			out.Result = "failed"
		}
	}
	db, err := a.mysql(ctx)
	if err != nil {
		if out.Running || out.Result == "failed" { // stopped for the moment, or for good
			return out, nil
		}
		return out, err
	}
	defer db.Close()
	if err := db.QueryRowContext(ctx, "SELECT VERSION(), (SELECT COALESCE(SUM(DATA_LENGTH),0) FROM information_schema.TABLES)").Scan(&out.Version, &out.DumpBytes); err != nil {
		return out, err
	}
	out.Current = dbRelease(out.Engine, out.Version)
	out.Choices = rpc.DBUpgradePaths(out.Current)
	var fs syscall.Statfs_t
	if syscall.Statfs("/var/lib", &fs) == nil {
		out.FreeBytes = int64(fs.Bavail) * fs.Bsize
	}
	return out, nil
}

// dbsUpgrade hands the work to "xpanel db-upgrade" in a unit of its own, so
// neither a restart of the agent nor a closed page can interrupt it.
func (a *Agent) dbsUpgrade(ctx context.Context, p rpc.DBSUpgradeReq) (rpc.Empty, error) {
	defer a.lock("dbserver")()
	st, err := a.dbsUpgradeState(ctx, rpc.Empty{})
	if err != nil {
		return rpc.Empty{}, err
	}
	if st.Running {
		return rpc.Empty{}, errf("db_upgrade_running", "an upgrade is running")
	}
	if !slices.Contains(st.Choices, p.To) {
		return rpc.Empty{}, errf("invalid_db_version", "%s", p.To)
	}
	if p.Dump && st.FreeBytes < st.DumpBytes+(1<<30) {
		return rpc.Empty{}, errf("disk_full", "%d bytes needed", st.DumpBytes+(1<<30))
	}
	if a.Cfg.NoSystemd {
		return rpc.Empty{}, errf("not_available", "needs systemd")
	}
	bin, err := os.Executable()
	if err != nil {
		return rpc.Empty{}, err
	}
	_ = os.Remove(dbUpgradeLog)
	argv := []string{"systemd-run", "--quiet", "--collect", "--unit=" + dbUpgradeUnit, "--property=StandardOutput=append:" + dbUpgradeLog, "--property=StandardError=append:" + dbUpgradeLog,
		filepath.Join(filepath.Dir(bin), "xpanel"), "db-upgrade", "--to", p.To}
	if p.Dump {
		argv = append(argv, "--dump")
	}
	if out, err := run(ctx, nil, argv...); err != nil {
		return rpc.Empty{}, errf("action_failed", "%s", tail(out))
	}
	return rpc.Empty{}, nil
}
