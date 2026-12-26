// SPDX-License-Identifier: Apache-2.0

package installer

import (
	"context"
	"os"

	"github.com/xmarthost/x-panel/internal/distro"
)

// v0.4 dbx: PostgreSQL is an optional engine (PostgreSQL License, free),
// installed only with --with-postgresql. The panel reaches it through the
// agent as the postgres OS user (peer auth over the local socket); no TCP
// listener is configured beyond the distribution default (localhost).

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
		b, err := os.ReadFile(distro.PgHBA)
		if err != nil {
			return err
		}
		if fixed := distro.PgHBAPasswords(string(b)); fixed != string(b) {
			if err := in.writeFile(distro.PgHBA, fixed, 0o600); err != nil {
				return err
			}
			if err := in.sh(ctx, "chown", "postgres:postgres", distro.PgHBA); err != nil {
				return err
			}
			in.relabel(ctx, distro.PgHBA)
		}
	}
	return in.systemctl(ctx, "enable", "--now", "postgresql")
}
