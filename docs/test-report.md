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
| Install, AlmaLinux 9.9, full profile, PHP 8.2 + 8.4, PostgreSQL | FAIL | Stage 5/9, finding 1. Stages 0 to 4 passed |
| End-to-end suites | NOT RUN | |
| Screenshots | NOT RUN | |

### Findings

1. **Install stops when SELinux is enforcing.** `nginx: [emerg] bind() to 127.0.0.1:8999 failed
   (13: Permission denied)`. `internal/installer/configs.go:145` moves the distribution's default
   server to port 8999, but `SELinux()` in `internal/installer/render.go` does not list 8999 as an
   `http_port_t` port. Workaround used to continue the baseline, in the VM only:
   `semanage port -a -t http_port_t -p tcp 8999`. Fix in phase 1.

Earlier findings (IPv6, AlmaLinux 10, CloudLinux) are in `phase-0-handoff.md`.
