// SPDX-License-Identifier: Apache-2.0

package distro

import "strings"

// PostgresPackages returns the distribution packages of the PostgreSQL server and client.
func PostgresPackages(l *Layout) []string {
	if l.Family == Debian {
		return []string{"postgresql", "postgresql-client"}
	}
	return []string{"postgresql-server", "postgresql"}
}

// PgHBA is the access file of the server on RHEL-family systems.
const PgHBA = "/var/lib/pgsql/data/pg_hba.conf"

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
