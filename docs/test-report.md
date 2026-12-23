# Test report

Results are PASS, FAIL, BLOCKED or NOT RUN.

## Phase 0: unmodified BPanel 1.2.1

Test machine: AlmaLinux 9.9 cloud image in a QEMU VM (software emulation, 4 vCPU, 8 GB RAM),
SELinux enforcing, IPv6 on, cgroup v2. Outbound HTTPS goes through a proxy, so the dnf
repositories point to their primary servers instead of mirror lists.

| Check | Result | Evidence |
| --- | --- | --- |
| Import equals upstream `54d8c3c` | PASS | Same tree hash, `f43da173` |
| `make vet`, unit tests as an ordinary user | PASS | 614 passed, 8 skipped, 0 failed |
| `installer/test/test-install-sh.sh` | PASS | Run without root, so its local archive checks were skipped |
| `make web`, unsigned amd64 archive | PASS | |
| Install, AlmaLinux 9.9, full profile, PHP 8.2 + 8.4, PostgreSQL | FAIL | Stage 5/9, findings 1 and 2. Reproduced on two fresh VMs |
| Same install with the two workarounds below | PASS | Installer self-test: all checks passed. Panels answer on 2083 and 2087, webmail on 2096 |
| End-to-end suites | NOT RUN | |
| Screenshots | NOT RUN | |

### Findings

1. **Install stops when SELinux is enforcing.** `nginx: [emerg] bind() to 127.0.0.1:8999 failed
   (13: Permission denied)`. `internal/installer/configs.go:145` moves the distribution's default
   server to port 8999, but `SELinux()` in `internal/installer/render.go` does not list 8999 as an
   `http_port_t` port. Workaround used to continue the baseline, in the VM only:
   `semanage port -a -t http_port_t -p tcp 8999`. Fix in phase 1.
2. **PowerDNS does not start when SELinux is enforcing.** `Could not connect to the SQLite database
   '/var/lib/powerdns/pdns.sqlite3'`. The installer uses the Debian path. The AlmaLinux policy labels
   only `/var/lib/pdns`, so the database gets the type `var_lib_t`. Workaround, in the VM only:
   `semanage fcontext -a -t pdns_var_lib_t '/var/lib/powerdns(/.*)?'` and `restorecon`. Fix in phase 1.
3. **A restrictive umask breaks the web apps.** With `umask 077` in the shell that runs the installer,
   webmail answers 403, because the Roundcube and phpMyAdmin folders become private to root. Found by
   accident on the first VM; the results above come from a second VM with the default umask.

Earlier findings (IPv6, AlmaLinux 10, CloudLinux) are in `phase-0-handoff.md`.
