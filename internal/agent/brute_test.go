// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"testing"
)

func TestBruteLines(t *testing.T) {
	for _, c := range []struct{ service, uid, msg, user, ip, auth string }{
		{"sshd", "0", "Failed password for root from 203.0.113.7 port 4711 ssh2", "root", "203.0.113.7", "password"},
		{"sshd", "0", "Failed password for invalid user a from 192.0.2.1 port 1 ssh2 from 203.0.113.7 port 4711 ssh2", "a from 192.0.2.1 port 1 ssh2", "203.0.113.7", "password"},
		{"sshd", "1001", "Failed password for root from 203.0.113.7 port 4711 ssh2", "", "", ""},
		{"dovecot", "0", "imap-login: Disconnected: Connection closed (auth failed, 1 attempts in 2 secs): user=<a@b.test>, method=PLAIN, rip=203.0.113.8, lip=192.0.2.9, TLS, session=<x>", "a@b.test", "203.0.113.8", "imap"},
		{"dovecot", "0", "imap-login: Disconnected (auth failed, 1 attempts in 2 secs): user=<x>, method=PLAIN, rip=192.0.2.1, lip=1.1.1.1>, method=PLAIN, rip=2001:db8::5, lip=192.0.2.9, TLS", "x>, method=PLAIN, rip=192.0.2.1, lip=1.1.1.1", "2001:db8::5", "imap"},
		{"postfix", "89", "warning: unknown[203.0.113.9]: SASL LOGIN authentication failed: authentication failure, sasl_username=info@b.test", "info@b.test", "203.0.113.9", "smtp"},
		{"pure-ftpd", "0", "(?@203.0.113.10) [WARNING] Authentication failed for user [bob]", "bob", "203.0.113.10", "ftp"},
		{"pure-ftpd", "0", "(?@203.0.113.10) [INFO] New connection from 203.0.113.10", "", "", ""},
	} {
		f, ok := bruteLine(c.service, c.uid, c.msg)
		if ok != (c.ip != "") || ok && (f.User != c.user || f.IP != c.ip || f.Auth != c.auth) {
			t.Errorf("%s: %v %+v", c.msg, ok, f)
		}
	}
	b := parseBans("sshd", "203.0.113.7 \t2026-12-24 10:00:00 + 900 = 2026-12-24 10:15:00\nbad\n")
	if len(b) != 1 || b[0].Until-b[0].Since != 900 {
		t.Errorf("%+v", b)
	}
}
