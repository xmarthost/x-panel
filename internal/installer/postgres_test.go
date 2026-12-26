// SPDX-License-Identifier: Apache-2.0

package installer

import (
	"strings"
	"testing"

	"github.com/xmarthost/x-panel/internal/distro"
)

func TestPostgresPackagesOptional(t *testing.T) {
	u := ubuntu(t)
	if strings.Contains(strings.Join(PackageList(u, "full", nil), " "), "postgresql") {
		t.Error("PostgreSQL must not be in any default profile")
	}
	if got := strings.Join(distro.PostgresPackages(u), " "); got != "postgresql postgresql-client" {
		t.Errorf("debian: %s", got)
	}
}

func TestPgHBAPasswords(t *testing.T) {
	in := "# host all all 0.0.0.0/0 ident\nlocal   all   all   peer\nhost    all             all             127.0.0.1/32            ident\nhost    all  all  ::1/128  ident  \nhost all all 10.0.0.0/8 md5\n"
	want := "# host all all 0.0.0.0/0 ident\nlocal   all   all   peer\nhost    all             all             127.0.0.1/32            scram-sha-256\nhost    all  all  ::1/128  scram-sha-256\nhost all all 10.0.0.0/8 md5\n"
	if got := distro.PgHBAPasswords(in); got != want {
		t.Fatalf("got %q", got)
	}
}
