# Phase 0 handoff (stopped 2026-12-23, NOT finished)

Work was started in a cloud workspace and stopped because the owner is moving it to Claude Code.
No Smart Panel feature exists yet. The code is unmodified BPanel 1.2.1.

## Repository

- First commit: BPanel at `54d8c3c79b8aec0a45b6f08f8480660e3062a97d`, unchanged (same tree hash), tag `upstream-bpanel-1.2.1`.
- Added afterwards: `docs/PLAN.md` (platform table updated by the owner), this file, `test/e2e/Containerfile.almalinux9` and `.almalinux10`.
- Not pushed to GitHub. If the clone has no `upstream` remote: `git remote add upstream https://github.com/cumabozkurt/bpanel`.

## Results

| Check | Result | Evidence / note |
| --- | --- | --- |
| `make vet` | PASS | Go 1.27.5 |
| `make test` as an ordinary user | PASS | 31 packages, 614 tests passed, 8 skipped, 0 failed. A clean git config was used because the workspace forces commit signing |
| `make test` as root | FAIL | 15 tests in `internal/agent`: they use the current uid as the tenant and the agent refuses uid < 1000. Run tests as an ordinary user |
| `make test-installer` | PASS | 21 signature checks, with minisign installed |
| `make web`, `make build`, unsigned amd64 archive | PASS | `bpanel 1.2.1` |
| AlmaLinux 9.9 and 10.3 systemd container images | PASS | systemd reaches `running` |
| Install on AlmaLinux 9.9, container | FAIL | Stage 5/9, `nginx -t`: `socket() [::]:80 failed (97)` |
| Install on AlmaLinux 9.9, QEMU VM, SELinux enforcing | NOT FINISHED | Repositories passed; stopped by us during package installation. No verdict |
| Install on AlmaLinux 10.3, container | FAIL | `install.sh` refuses the OS. With `--allow-unsupported` it stops at stage 1/9: `missing groups or modules: nginx, php, mariadb` |
| End-to-end suites | NOT RUN | |
| Screenshots | NOT RUN | No installed panel to capture |
| CloudLinux 9 / 10 | NOT RUN | Repositories answer. Needs a VPS |

Phase 0 pass condition: NOT met. The list of what works and fails on AlmaLinux 9 is still missing.

## Findings

1. BPanel always writes `listen [::]:...` for Nginx (`internal/installer/render.go`, `templates/nginx/nginx-vhost.conf.tmpl`), so it cannot install where IPv6 is disabled. The workspace kernel has `ipv6.disable=1`. Use a host with IPv6 for the baseline; fix the assumption in phase 1.
2. AlmaLinux 10 has no dnf modules for nginx, php or mariadb, and no `redis` package (`valkey` 8.1 instead). `rspamd` is not in the base or EPEL repositories; the vendor has a centos-10 repository. All other BPanel base packages checked were found. Change `internal/installer/packages.go` and `internal/distro/distro.go`.
3. From reading the code: `install.sh` and `distro.Supported()` do not accept `cloudlinux`. Not tested.
4. The EA4 repo file named in the plan says it is "no longer the principal" one. It points to mirror lists on `httpupdate.cpanel.net`, a host missing from section 6. Repository metadata answered for both 9 and 10.
5. No required host was found blocked. `github.com` git reads and release downloads worked; GitHub web/API access and login were not available in this workspace, so nothing was pushed.
6. BPanel does not install Radicale on AlmaLinux, so the calendar and contacts checks are expected to fail there.
7. Some end-to-end suites use Ubuntu commands (`dpkg`, `/etc/php`). Separate those test failures from product failures.

## Next steps

1. On a machine with IPv6 and cgroup v2: `make release-unsigned ARCHES=amd64`, build `test/e2e/Containerfile.almalinux9`, install with `BPANEL_ALLOW_UNSIGNED=1 ./install.sh --hostname panel.e2e.test --email admin@e2e.test --profile full --php 8.2,8.4 --with-postgresql --yes`.
2. Run `v11.sh`, `v10.sh`, `core.sh`, `extra.sh`, `apps.sh`. Record every failure in `docs/test-report.md`.
3. Take screenshots from the installed panel into `docs/screenshots/phase-0/`.
