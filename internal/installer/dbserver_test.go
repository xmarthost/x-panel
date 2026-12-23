package installer

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

type fakeTTY struct {
	io.Reader
	io.Writer
}

func TestDatabaseChoice(t *testing.T) {
	for _, c := range []struct{ typed, want, server string }{
		{"\n", "mariadb-10.11", "mariadb-server mariadb"},
		{"9\nx\n3\n", "mariadb-11.8", "MariaDB-server MariaDB-client"},
		{"4\n", "mysql-8.4", "mysql-community-server mysql-community-client"},
		{"", "mariadb-10.11", "mariadb-server mariadb"}, // terminal closed: the default
	} {
		in := &Installer{L: alma(t), O: Options{Lang: "en"}, S: &State{}}
		if !in.NeedsDB() {
			t.Fatal("a fresh server must ask")
		}
		var out bytes.Buffer
		in.AskDB(fakeTTY{strings.NewReader(c.typed), &out})
		if err := in.settleDB(); err != nil || in.S.DB != c.want {
			t.Fatalf("%q: %q %v", c.typed, in.S.DB, err)
		}
		if got := strings.Join(in.dbPackages([]string{"nginx", "mariadb-server", "mariadb", "php"}), " "); got != "nginx "+c.server+" php" {
			t.Fatalf("%q: %s", c.typed, got)
		}
		if in.NeedsDB() {
			t.Fatal("asked twice")
		}
	}
	in := &Installer{L: alma(t), O: Options{DB: "mysql-5.7"}, S: &State{}}
	if err := in.settleDB(); err == nil || !strings.Contains(err.Error(), "mysql-8.4") {
		t.Fatalf("unknown server accepted: %v", err)
	}
	in = &Installer{L: alma(t), O: Options{DB: "mysql-8.4"}, S: &State{DB: "mariadb-11.4", Done: []string{"packages"}}}
	if err := in.settleDB(); err == nil {
		t.Fatal("an installed server changed its database server")
	}
}
