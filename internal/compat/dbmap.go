// SPDX-License-Identifier: Apache-2.0

package compat

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// What software that works on the database server reads: MySQL Governor of
// CloudLinux takes the version of the server and the account of every
// database user from here.

const (
	dbMaps      = Var + "/databases"      // USER.json
	cpConfig    = Var + "/cpanel.config"  // settings, KEY=VALUE
	rpmVersions = Var + "/rpm.versions.d" // who looks after which packages
	rpmLocal    = rpmVersions + "/local.versions"
	mapFormat   = 1
)

type dbUser struct {
	DBs    map[string]string `json:"dbs"`
	Server string            `json:"server"`
}

type dbMap struct {
	Owner   string            `json:"owner"`
	Server  string            `json:"server"`
	DBs     map[string]string `json:"dbs"`
	DBUsers map[string]dbUser `json:"dbusers"`
}

func writeMap(a Account) error {
	const at = "localhost"
	m := dbMap{Owner: a.User, Server: at, DBs: map[string]string{}, DBUsers: map[string]dbUser{}}
	for _, d := range a.DBs {
		m.DBs[d] = at
	}
	for u, l := range a.DBUsers {
		x := dbUser{DBs: map[string]string{}, Server: at}
		for _, d := range l {
			x.DBs[d] = at
		}
		m.DBUsers[u] = x
	}
	b, err := json.Marshal(map[string]any{"MYSQL": m, "version": mapFormat, "xpanel": 1})
	if err != nil {
		return err
	}
	return writeFor(dbMaps+"/"+a.User+".json", append(b, '\n'), a.User)
}

// cleanMaps removes our lists of accounts that have no databases any more.
func cleanMaps(keep []string) {
	l, _ := os.ReadDir(p(dbMaps)) //nolint:errcheck // not there: nothing to remove
	for _, e := range l {
		n := e.Name()
		if slices.Contains(keep, n) || !strings.HasSuffix(n, ".json") || !reUser.MatchString(strings.TrimSuffix(n, ".json")) {
			continue
		}
		if b, err := os.ReadFile(p(dbMaps + "/" + n)); err != nil || !strings.Contains(string(b), `"xpanel":1`) {
			continue
		}
		if err := os.Remove(p(dbMaps + "/" + n)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			fmt.Fprintln(os.Stderr, err)
		}
	}
}

var reDBVersion = regexp.MustCompile(`^[0-9]{1,2}\.[0-9]{1,2}$`)

// writeConfig names the parts this server uses. A file of somebody else stays.
func writeConfig(db string) error {
	b, err := os.ReadFile(p(cpConfig))
	if err == nil && !strings.HasPrefix(string(b), oursLine) || !reDBVersion.MatchString(db) {
		return nil
	}
	return writeFor(cpConfig, []byte(oursLine+"ftpserver=pure-ftpd\nlocal_nameserver_type=powerdns\nmailserver=dovecot\nmysql-version="+db+"\nroundcube_db=sqlite\n"), "root")
}

func registerHooks(args []string, _ io.Writer) error {
	if len(args) == 0 {
		return errors.New("Usage: register_hooks MODULE")
	}
	return errors.New("only commands can be registered here, no Perl modules; use manage_hooks add script")
}

var (
	reTarget      = regexp.MustCompile(`^target_settings\.([A-Za-z0-9_.-]{1,60})$`)
	reTargetState = regexp.MustCompile(`^[a-z]{1,20}$`)
	reTargetLine  = regexp.MustCompile(`^  ([A-Za-z0-9_.-]{1,60}): ([a-z]{1,20})$`)
)

// rpmTargets keeps the notes of plugins about packages they look after. The
// panel itself updates packages only through the package manager.
func rpmTargets(args []string, out io.Writer) error {
	usage := errors.New("Usage: update_local_rpm_versions --edit target_settings.NAME STATE | --del target_settings.NAME")
	if len(args) < 2 {
		return usage
	}
	m := reTarget.FindStringSubmatch(args[1])
	if m == nil {
		return usage
	}
	set := map[string]string{}
	b, err := os.ReadFile(p(rpmLocal))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	for _, l := range strings.Split(string(b), "\n") {
		if x := reTargetLine.FindStringSubmatch(l); x != nil {
			set[x[1]] = x[2]
		}
	}
	switch {
	case args[0] == "--edit" && len(args) == 3 && reTargetState.MatchString(args[2]):
		set[m[1]] = args[2]
	case args[0] == "--del" && len(args) == 2:
		delete(set, m[1])
	default:
		return usage
	}
	names := []string{}
	for k := range set {
		names = append(names, k)
	}
	sort.Strings(names)
	t := "---\nfile_format:\n  version: 2\ntarget_settings:\n"
	if len(names) == 0 {
		t = strings.TrimSuffix(t, "\n") + " {}\n"
	}
	for _, k := range names {
		t += "  " + k + ": " + set[k] + "\n"
	}
	if err := write(rpmLocal, []byte(t), 0o644); err != nil {
		return err
	}
	fmt.Fprintln(out, m[1], orS(set[m[1]], "removed"))
	return nil
}
