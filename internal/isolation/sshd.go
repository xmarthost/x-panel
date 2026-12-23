// SPDX-License-Identifier: Apache-2.0

package isolation

import (
	"fmt"
	"sort"
	"strings"
)

// SSH jail for accounts with shell access.
//
//	SSHModeSFTP: ChrootDirectory /var/lib/xpanel/jail/%u + ForceCommand internal-sftp
//	            (sshd requires the chroot path root-owned and not group/world writable).
//	SSHModeCage: ForceCommand CageShellBin, which runs the session (or
//	            $SSH_ORIGINAL_COMMAND) inside bwrap with only the account home writable.
const (
	SSHModeSFTP  = "sftp"
	SSHModeCage  = "cage"
	CageShellBin = "/usr/local/lib/xpanel/xpanel-cage-shell"
	JailRoot     = "/var/lib/xpanel/jail"
	SSHJailConf  = "/etc/ssh/sshd_config.d/60-xpanel-jail.conf"
)

// RenderSSHJail renders one Match User block per jailed account (sorted,
// de-duplicated). An empty list renders a header-only file (no jail).
// cage lists more accounts that always get SSHModeCage (a jailed shell).
func RenderSSHJail(users []string, mode string, cage ...string) (string, error) {
	if mode != SSHModeSFTP && mode != SSHModeCage {
		return "", fmt.Errorf("invalid ssh jail mode %q", mode)
	}
	seen, caged := map[string]bool{}, map[string]bool{}
	for _, u := range cage {
		caged[u] = true
	}
	var us []string
	for _, u := range append(append([]string{}, users...), cage...) {
		if !UserRe.MatchString(u) {
			return "", fmt.Errorf("invalid user %q", u)
		}
		if !seen[u] {
			seen[u] = true
			us = append(us, u)
		}
	}
	sort.Strings(us)
	var b strings.Builder
	b.WriteString("# Managed by xPanel (isolation). Validated with sshd -t before use.\n")
	for _, u := range us {
		fmt.Fprintf(&b, "Match User %s\n", u)
		b.WriteString("    AllowTcpForwarding no\n    AllowStreamLocalForwarding no\n    X11Forwarding no\n    AllowAgentForwarding no\n    PermitTunnel no\n    PermitTTY ")
		if mode == SSHModeSFTP && !caged[u] {
			b.WriteString("no\n")
			fmt.Fprintf(&b, "    ChrootDirectory %s/%%u\n    ForceCommand internal-sftp -d /home\n", JailRoot)
		} else {
			b.WriteString("yes\n")
			fmt.Fprintf(&b, "    ForceCommand %s\n", CageShellBin)
		}
	}
	if len(us) > 0 {
		b.WriteString("Match all\n")
	}
	return b.String(), nil
}

// RenderCageShell is the ForceCommand script. It runs as the account user;
// bwrap needs unprivileged user namespaces. The command interpreted is the
// user's own ($SSH_ORIGINAL_COMMAND), as that user. Without bwrap it fails
// closed rather than giving an unjailed shell.
func RenderCageShell() string {
	return `#!/bin/sh
# Managed by xPanel. Jailed shell: SSH ForceCommand and browser terminal of an
# account. Only the account's own home is there, no other account and no process
# of anybody else can be seen.
set -eu
BW=/usr/bin/bwrap
[ -x "$BW" ] || { echo "xpanel: shell jail unavailable (bubblewrap not installed)" >&2; exit 126; }
H="$HOME"
case "$H" in /home/*|/home[1-9]/*|/home[1-9][0-9]/*) ;; *) echo "xpanel: refusing home $H" >&2; exit 126;; esac
U=$(id -u) G=$(id -g)
exec 8<<EOP 9<<EOG
root:x:0:0:root:/root:/usr/sbin/nologin
$(getent passwd "$U")
nobody:x:65534:65534:nobody:/:/usr/sbin/nologin
EOP
root:x:0:
$(getent group "$G")
nobody:x:65534:
EOG
set -- --die-with-parent --unshare-pid --unshare-ipc --unshare-uts \
  --ro-bind /usr /usr --ro-bind /etc /etc --ro-bind-data 8 /etc/passwd --ro-bind-data 9 /etc/group \
  --symlink usr/bin /bin --symlink usr/lib /lib --symlink usr/lib64 /lib64 --symlink usr/sbin /sbin \
  --ro-bind-try /opt /opt --ro-bind-try /var/lib/mysql/mysql.sock /var/lib/mysql/mysql.sock \
  --ro-bind-try /run/mysqld /run/mysqld --ro-bind-try /run/systemd/resolve /run/systemd/resolve \
  --proc /proc --dev /dev --tmpfs /tmp --tmpfs "${H%/*}" --bind "$H" "$H" --chdir "$H" --setenv HOME "$H"
if [ -n "${SSH_ORIGINAL_COMMAND:-}" ]; then
  case "$SSH_ORIGINAL_COMMAND" in internal-sftp*|*/sftp-server*)
    for s in /usr/libexec/openssh/sftp-server /usr/lib/openssh/sftp-server; do
      [ ! -x "$s" ] || exec "$BW" "$@" "$s"
    done;;
  esac
  exec "$BW" "$@" --new-session /bin/sh -c "$SSH_ORIGINAL_COMMAND"
fi
exec "$BW" "$@" /bin/bash -l
`
}
