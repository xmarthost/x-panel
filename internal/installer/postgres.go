// SPDX-License-Identifier: Apache-2.0

package installer

import (
	"context"
	"os"
	"strings"

	"github.com/xmarthost/x-panel/internal/distro"
)

// v0.4 dbx: PostgreSQL is an optional engine (PostgreSQL License, free),
// installed only with --with-postgresql. The panel reaches it through the
// agent as the postgres OS user (peer auth over the local socket); no TCP
// listener is configured beyond the distribution default (localhost).

// PostgresPackages returns the distribution packages of the PostgreSQL server and client.
func PostgresPackages(l *distro.Layout) []string {
	if l.Family == distro.Debian {
		return []string{"postgresql", "postgresql-client"}
	}
	return []string{"postgresql-server", "postgresql"}
}

const pgHBA = "/var/lib/pgsql/data/pg_hba.conf"

// PgHBAPasswords switches the TCP lines that use ident to SCRAM passwords.
// Local (socket) lines and everything an administrator set stay as they are.
func PgHBAPasswords(conf string) string {
	lines := strings.Split(conf, "\n")
	for i, l := range lines {
		if f := strings.Fields(l); len(f) >= 5 && strings.HasPrefix(f[0], "host") && f[len(f)-1] == "ident" {
			lines[i] = strings.TrimSuffix(strings.TrimRight(l, " \t\r"), "ident") + "scram-sha-256"
		}
	}
	return strings.Join(lines, "\n")
}

// postgresSetup initialises the cluster on RHEL-family systems (Debian's
// package creates and starts one itself) and enables the service.
func (in *Installer) postgresSetup(ctx context.Context) error {
	if !in.O.PostgreSQL {
		return nil
	}
	if in.L.Family != distro.Debian {
		if _, err := os.Stat("/var/lib/pgsql/data/PG_VERSION"); err != nil {
			if err := in.sh(ctx, "postgresql-setup", "--initdb"); err != nil {
				return err
			}
		}
		// AlmaLinux ships "ident" for TCP, which refuses every password login
		b, err := os.ReadFile(pgHBA)
		if err != nil {
			return err
		}
		if fixed := PgHBAPasswords(string(b)); fixed != string(b) {
			if err := in.writeFile(pgHBA, fixed, 0o600); err != nil {
				return err
			}
			if err := in.sh(ctx, "chown", "postgres:postgres", pgHBA); err != nil {
				return err
			}
			in.relabel(ctx, pgHBA)
		}
	}
	return in.systemctl(ctx, "enable", "--now", "postgresql")
}
