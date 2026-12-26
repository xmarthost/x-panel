// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

func TestSuperGrants(t *testing.T) {
	for _, c := range []struct {
		want   bool
		grants []string
	}{
		{true, []string{"GRANT ALL PRIVILEGES ON *.* TO `adm`@`%` IDENTIFIED BY PASSWORD '*X' WITH GRANT OPTION"}},
		{false, []string{"GRANT ALL PRIVILEGES ON *.* TO `adm`@`%`"}},
		{false, []string{"GRANT USAGE ON *.* TO `adm`@`%`", "GRANT ALL PRIVILEGES ON `a`.* TO `adm`@`%` WITH GRANT OPTION"}},
		{false, []string{"GRANT SELECT, INSERT ON *.* TO `adm`@`%` WITH GRANT OPTION"}},
		{true, []string{"GRANT SELECT, INSERT, UPDATE, DELETE, CREATE, DROP, RELOAD, SHUTDOWN, PROCESS, FILE, REFERENCES, INDEX, ALTER, SHOW DATABASES, SUPER, CREATE TEMPORARY TABLES, LOCK TABLES, EXECUTE, REPLICATION SLAVE, REPLICATION CLIENT, CREATE VIEW, SHOW VIEW, CREATE ROUTINE, ALTER ROUTINE, CREATE USER, EVENT, TRIGGER, CREATE TABLESPACE, CREATE ROLE, DROP ROLE ON *.* TO `adm`@`%` WITH GRANT OPTION",
			"GRANT BACKUP_ADMIN,ROLE_ADMIN ON *.* TO `adm`@`%` WITH GRANT OPTION"}},
	} {
		if got := superGrants(c.grants); got != c.want {
			t.Errorf("%v: %v", c.grants, got)
		}
	}
}

func TestDBProfileActive(t *testing.T) {
	old := dbProfilesPath
	dbProfilesPath = filepath.Join(t.TempDir(), "p.json")
	t.Cleanup(func() { dbProfilesPath = old })
	local := []string{"localhost", "127.0.0.1", "::1"}
	if h, _ := dbHosts("localhost"); dbRemote() != nil || !slices.Equal(h, local) {
		t.Fatalf("no file: %v", h)
	}
	if err := writeDBProfiles(dbProfileFile{Active: "far", Profiles: []dbProfile{{Name: "far", Host: "db.e2e.test", Port: 3307, User: "adm", Password: "pw", Client: "192.0.2.7"}}}); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(dbProfilesPath); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode: %v %v", fi, err)
	}
	for _, in := range []string{"", "localhost"} {
		if h, _ := dbHosts(in); !slices.Equal(h, []string{"192.0.2.7"}) {
			t.Errorf("%q: %v", in, h)
		}
	}
	if h, _ := dbHosts("198.51.100.4"); !slices.Equal(h, []string{"198.51.100.4"}) {
		t.Errorf("a remote host: %v", h)
	}
	if !isLocalDBHost("192.0.2.7") || isLocalDBHost("198.51.100.4") {
		t.Error("local hosts")
	}
	c := dbRootDump(&exec.Cmd{Args: []string{"mariadb-dump", "--quick", "--", "a_b"}})
	if c.Args[1] != "--host=db.e2e.test" || !slices.Contains(c.Args, "--user=adm") || c.Args[len(c.Args)-1] != "a_b" || !slices.Contains(c.Env, "MYSQL_PWD=pw") {
		t.Errorf("%v %v", c.Args, c.Env)
	}
	for _, a := range c.Args {
		if a == "pw" {
			t.Error("the password stands on the command line")
		}
	}
	// a damaged file must not send the databases to the local server
	if err := os.WriteFile(dbProfilesPath, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if r := dbRemote(); r == nil || r.Host != "" {
		t.Errorf("damaged: %+v", r)
	}
}
