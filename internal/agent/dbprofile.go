// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"golang.org/x/crypto/ssh"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/validate"
)

// The database server can be another machine. The file below holds the
// logins of those servers (root only); while one is active, every part of the
// agent that talks to the database server uses it.

var dbProfilesPath = "/etc/xpanel/database-profiles.json"

type dbProfile struct {
	Name     string `json:"name"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	User     string `json:"user"`
	Password string `json:"password"`
	Client   string `json:"client"` // the name under which that server sees this one
	MySQL    bool   `json:"mysql"`
	Version  string `json:"version"`
}

type dbProfileFile struct {
	Active   string      `json:"active,omitempty"`
	Profiles []dbProfile `json:"profiles"`
}

func init() {
	for m, why := range map[string]string{
		rpc.MDBPList:     "server (read-only; without passwords)",
		rpc.MDBPActive:   "server (read-only address)",
		rpc.MDBPSave:     "server (administrator only; the login is tried before it is kept)",
		rpc.MDBPValidate: "server (administrator only)",
		rpc.MDBPActivate: "server (administrator only; one of the saved profiles)",
		rpc.MDBPDelete:   "server (administrator only; one of the saved profiles)",
	} {
		gateExempt[m] = why
	}
}

func (a *Agent) dbProfileRoutes() map[string]handler {
	return map[string]handler{rpc.MDBPList: bind(a.dbpList), rpc.MDBPActive: bind(a.dbpActive), rpc.MDBPSave: bind(a.dbpSave),
		rpc.MDBPValidate: bind(a.dbpValidate), rpc.MDBPActivate: bind(a.dbpActivate), rpc.MDBPDelete: bind(a.dbpDelete)}
}

func readDBProfiles() (dbProfileFile, error) {
	var f dbProfileFile
	b, err := os.ReadFile(dbProfilesPath)
	if errors.Is(err, os.ErrNotExist) {
		return f, nil
	}
	if err == nil {
		err = json.Unmarshal(b, &f)
	}
	return f, err
}

func writeDBProfiles(f dbProfileFile) error {
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(dbProfilesPath, append(b, '\n'), 0o600, -1, -1)
}

// dbRemote returns the active server when it is not this one. A file that
// cannot be read never leads to the local server by accident: the profile
// returned then reaches nothing.
func dbRemote() *dbProfile {
	f, err := readDBProfiles()
	if err != nil {
		return &dbProfile{Name: "?", Client: "localhost"}
	}
	if f.Active == "" {
		return nil
	}
	for _, p := range f.Profiles {
		if p.Name == f.Active {
			return &p
		}
	}
	return &dbProfile{Name: f.Active, Client: "localhost"}
}

func (p *dbProfile) open(ctx context.Context) (*sql.DB, error) {
	if p.Host == "" {
		return nil, errf("mariadb_unreachable", "the profile of the database server cannot be read")
	}
	cfg := mysql.NewConfig()
	cfg.User, cfg.Passwd = p.User, p.Password
	cfg.Net, cfg.Addr = "tcp", net.JoinHostPort(p.Host, strconv.Itoa(p.Port))
	cfg.TLSConfig = "preferred"
	cfg.InterpolateParams = true
	cfg.Timeout = 10 * time.Second
	return openDB(ctx, cfg)
}

// dbMain is the host part of the logins for the sites of this server.
func dbMain() string {
	if r := dbRemote(); r != nil {
		return r.Client
	}
	return "localhost"
}

func (a *Agent) isMySQL() bool {
	if r := dbRemote(); r != nil {
		return r.MySQL
	}
	return a.L != nil && a.L.MySQL
}

// dbClientArgs are the options of the command line clients for the server.
func dbClientArgs() []string {
	if r := dbRemote(); r != nil {
		return []string{"--host=" + r.Host, "--port=" + strconv.Itoa(r.Port), "--protocol=tcp", "--loose-skip-ssl-verify-server-cert"}
	}
	return []string{"--host=localhost"}
}

// dbRootDump lets a dump that runs as root reach the active server.
func dbRootDump(cmd *exec.Cmd) *exec.Cmd {
	if r := dbRemote(); r != nil {
		cmd.Args = slices.Insert(cmd.Args, 1, append(dbClientArgs(), "--user="+r.User)...)
		cmd.Env = append(cmd.Env, "MYSQL_PWD="+r.Password)
	}
	return cmd
}

var reDBProfile = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

func (a *Agent) dbpList(ctx context.Context, _ rpc.Empty) (rpc.DBProfiles, error) {
	f, err := readDBProfiles()
	if err != nil {
		return rpc.DBProfiles{}, errf("io_error", "%v", err)
	}
	local := rpc.DBProfile{Name: rpc.DBProfileLocal, Host: "localhost", User: "root", Port: 3306, Active: f.Active == ""}
	if db, err := a.localMySQL(ctx); err == nil {
		_ = db.QueryRowContext(ctx, "SELECT VERSION()").Scan(&local.Version)
		_ = db.QueryRowContext(ctx, "SELECT @@port").Scan(&local.Port)
		db.Close()
	}
	out := rpc.DBProfiles{Profiles: []rpc.DBProfile{local}}
	for _, p := range f.Profiles {
		out.Profiles = append(out.Profiles, rpc.DBProfile{Name: p.Name, Host: p.Host, Port: p.Port, User: p.User, Version: p.Version, Active: p.Name == f.Active})
	}
	return out, nil
}

func (a *Agent) dbpActive(context.Context, rpc.Empty) (rpc.DBServer, error) {
	if r := dbRemote(); r != nil {
		return rpc.DBServer{Host: r.Host, Port: r.Port, Remote: true}, nil
	}
	return rpc.DBServer{Host: "localhost", Port: 3306}, nil
}

// check signs in and looks for everything the panel needs there.
func (p *dbProfile) check(ctx context.Context) error {
	db, err := p.open(ctx)
	if err != nil {
		return err
	}
	defer db.Close()
	var me string
	if err := db.QueryRowContext(ctx, "SELECT VERSION(), SUBSTRING_INDEX(USER(),'@',-1)").Scan(&p.Version, &me); err != nil {
		return errf("mariadb_unreachable", "%v", err)
	}
	p.MySQL = !strings.Contains(strings.ToLower(p.Version), "mariadb")
	if _, err := dbHost(me); err != nil || me == "" {
		return errf("mariadb_unreachable", "the server does not say from where it sees this one")
	}
	p.Client = me
	rows, err := db.QueryContext(ctx, "SHOW GRANTS")
	if err != nil {
		return errf("db_profile_rights", "%v", err)
	}
	defer rows.Close()
	var all []string
	for rows.Next() {
		var g string
		if err := rows.Scan(&g); err != nil {
			return err
		}
		all = append(all, g)
	}
	if !superGrants(all) {
		return errf("db_profile_rights", "%s@%s needs all privileges on *.* WITH GRANT OPTION", p.User, me)
	}
	return nil
}

// superGrants: MySQL 8 lists the single privileges in place of ALL.
func superGrants(grants []string) bool {
	have, grant := map[string]bool{}, false
	for _, g := range grants {
		u := strings.ToUpper(g)
		list, rest, ok := strings.Cut(strings.TrimPrefix(u, "GRANT "), " ON *.* TO ")
		if !ok {
			continue
		}
		grant = grant || strings.Contains(rest, "WITH GRANT OPTION")
		for _, x := range strings.Split(list, ",") {
			have[strings.TrimSpace(x)] = true
		}
	}
	if !grant {
		return false
	}
	if have["ALL PRIVILEGES"] || have["ALL"] {
		return true
	}
	for _, x := range []string{"SELECT", "INSERT", "UPDATE", "DELETE", "CREATE", "DROP", "ALTER", "INDEX", "CREATE USER", "RELOAD", "PROCESS", "LOCK TABLES", "TRIGGER", "EVENT", "EXECUTE", "SHOW VIEW", "CREATE VIEW", "CREATE ROUTINE", "ALTER ROUTINE", "CREATE TEMPORARY TABLES", "REFERENCES"} {
		if !have[x] {
			return false
		}
	}
	return true
}

func (a *Agent) dbpSave(ctx context.Context, in rpc.DBProfileSave) (rpc.DBProfile, error) {
	var out rpc.DBProfile
	if !reDBProfile.MatchString(in.Name) || in.Name == rpc.DBProfileLocal {
		return out, errf("invalid_name", "profile name")
	}
	host := strings.ToLower(strings.TrimSpace(in.Host))
	if net.ParseIP(host) == nil && validate.Domain(host) != nil {
		return out, errf("invalid_host", "%q", in.Host)
	}
	if in.Port == 0 {
		in.Port = 3306
	}
	if in.Port < 1 || in.Port > 65535 {
		return out, errf("invalid_port", "%d", in.Port)
	}
	if !reDBLogin.MatchString(in.User) || strings.ContainsAny(in.Password, "\x00\r\n") {
		return out, errf("invalid_db_user", "%q", in.User)
	}
	defer a.lock("dbprofiles")()
	f, err := readDBProfiles()
	if err != nil {
		return out, errf("io_error", "%v", err)
	}
	if slices.ContainsFunc(f.Profiles, func(p dbProfile) bool { return p.Name == in.Name }) {
		return out, errf("already_exists", "%s", in.Name)
	}
	if in.SSH != nil {
		b := make([]byte, 18)
		if _, err := rand.Read(b); err != nil {
			return out, err
		}
		in.Password = "X" + hex.EncodeToString(b) + "!7"
		if err := remoteSuperuser(ctx, host, in.SSH, in.User, in.Password); err != nil {
			return out, err
		}
	}
	p := dbProfile{Name: in.Name, Host: host, Port: in.Port, User: in.User, Password: in.Password}
	if err := p.check(ctx); err != nil {
		return out, err
	}
	f.Profiles = append(f.Profiles, p)
	if err := writeDBProfiles(f); err != nil {
		return out, errf("io_error", "%v", err)
	}
	return rpc.DBProfile{Name: p.Name, Host: p.Host, Port: p.Port, User: p.User, Version: p.Version}, nil
}

var reDBLogin = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,32}$`)

// remoteSuperuser makes a login on another server over SSH. Its key has to
// be confirmed first: the password must not go to a stranger.
func remoteSuperuser(ctx context.Context, host string, s *rpc.DBProfileSSH, user, pw string) error {
	if user == "root" {
		return errf("invalid_db_user", "choose another name than root: its password on that server would be changed")
	}
	if s.Port == 0 {
		s.Port = 22
	}
	var seen string
	cfg := &ssh.ClientConfig{User: s.User, Timeout: 15 * time.Second, Auth: []ssh.AuthMethod{ssh.Password(s.Password), ssh.KeyboardInteractive(func(_, _ string, q []string, _ []bool) ([]string, error) {
		a := make([]string, len(q))
		for i := range a {
			a[i] = s.Password
		}
		return a, nil
	})}, HostKeyCallback: func(_ string, _ net.Addr, k ssh.PublicKey) error {
		if seen = ssh.FingerprintSHA256(k); seen != s.Fingerprint {
			return errors.New("host key not confirmed")
		}
		return nil
	}}
	c, err := ssh.Dial("tcp", net.JoinHostPort(host, strconv.Itoa(s.Port)), cfg)
	if err != nil {
		if seen != "" && seen != s.Fingerprint {
			return errf("ssh_fingerprint", "%s", seen)
		}
		return errf("ssh_failed", "%v", err)
	}
	defer c.Close()
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	ses, err := c.NewSession()
	if err != nil {
		return errf("ssh_failed", "%v", err)
	}
	defer ses.Close()
	// '%' and not the address of this server: behind NAT the other side sees another one
	q := "CREATE USER IF NOT EXISTS " + sqlString(user) + "@'%' IDENTIFIED BY " + sqlString(pw) + ";\nALTER USER " + sqlString(user) + "@'%' IDENTIFIED BY " + sqlString(pw) +
		";\nGRANT ALL PRIVILEGES ON *.* TO " + sqlString(user) + "@'%' WITH GRANT OPTION;\n"
	ses.Stdin = strings.NewReader(q) // not on the command line, where others could read it
	out, err := ses.CombinedOutput("if command -v mariadb >/dev/null 2>&1; then mariadb -uroot; else mysql -uroot; fi")
	if err != nil {
		return errf("ssh_failed", "%s", strings.ReplaceAll(lastLines(string(out), 3), pw, "***"))
	}
	return nil
}

func (a *Agent) dbpFind(name string) (dbProfileFile, int, error) {
	f, err := readDBProfiles()
	if err != nil {
		return f, 0, errf("io_error", "%v", err)
	}
	i := slices.IndexFunc(f.Profiles, func(p dbProfile) bool { return p.Name == name })
	if i < 0 {
		return f, 0, errf("not_found", "%s", name)
	}
	return f, i, nil
}

func (a *Agent) dbpValidate(ctx context.Context, in rpc.DBProfileRef) (rpc.Empty, error) {
	if in.Name == rpc.DBProfileLocal {
		db, err := a.localMySQL(ctx)
		if err == nil {
			db.Close()
		}
		return rpc.Empty{}, err
	}
	f, i, err := a.dbpFind(in.Name)
	if err != nil {
		return rpc.Empty{}, err
	}
	return rpc.Empty{}, f.Profiles[i].check(ctx)
}

func (a *Agent) dbpActivate(ctx context.Context, in rpc.DBProfileRef) (rpc.Empty, error) {
	defer a.lock("dbprofiles")()
	if _, err := a.dbpValidate(ctx, in); err != nil {
		return rpc.Empty{}, err
	}
	f, err := readDBProfiles()
	if err != nil {
		return rpc.Empty{}, errf("io_error", "%v", err)
	}
	f.Active = ""
	if in.Name != rpc.DBProfileLocal {
		var i int
		if f, i, err = a.dbpFind(in.Name); err != nil {
			return rpc.Empty{}, err
		}
		if err := f.Profiles[i].check(ctx); err != nil { // also learns how it sees this server today
			return rpc.Empty{}, err
		}
		f.Active = in.Name
	}
	if err := writeDBProfiles(f); err != nil {
		return rpc.Empty{}, errf("io_error", "%v", err)
	}
	return rpc.Empty{}, nil
}

func (a *Agent) dbpDelete(_ context.Context, in rpc.DBProfileRef) (rpc.Empty, error) {
	defer a.lock("dbprofiles")()
	f, i, err := a.dbpFind(in.Name)
	if err != nil {
		return rpc.Empty{}, err
	}
	if f.Active == in.Name {
		return rpc.Empty{}, errf("db_profile_active", "%s", in.Name)
	}
	f.Profiles = slices.Delete(f.Profiles, i, i+1)
	if err := writeDBProfiles(f); err != nil {
		return rpc.Empty{}, errf("io_error", "%v", err)
	}
	return rpc.Empty{}, nil
}
