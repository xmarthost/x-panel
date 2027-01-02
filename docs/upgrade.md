# Upgrading

## 1.3.0 → 1.10.1

New tables are added to the database of the panel; nothing is changed in the accounts. On servers with SELinux the upgrade loads a small policy module, which takes a minute or two.

```sh
cd /root && curl -fsSLo latest https://github.com/xmarthost/x-panel/releases/download/v1.10.1/install.sh && XPANEL_ALLOW_UNSIGNED=1 bash latest upgrade --yes
```

## 1.2.1 → 1.3.0

Existing servers keep the Apache and PHP packages of the distribution. EasyApache 4, its paths and full support for
plugins of other hosting software need a new installation on an empty AlmaLinux 9 server. The database is migrated
once and cannot go back: take a snapshot first. The release is not signed yet, so check the SHA-256:

```sh
tar -xzf xpanel-1.3.0-linux-amd64.tar.gz && cd xpanel-1.3.0-linux-amd64
XPANEL_ALLOW_UNSIGNED=1 ./install.sh upgrade --yes
```

## v1.2.0 → v1.2.1

v1.2.1 changes no code path on the server: same binaries as v1.2.0 apart from the version string, no
migration, no new package. It is the first **signed** release, so the upgrade can use the one-liner:

```sh
curl -fsSL https://github.com/xmarthost/x-panel/releases/latest/download/install.sh | sudo bash -s -- upgrade
# or, from the unpacked, signed v1.2.1 archive:
sudo ./install.sh upgrade
```

## v1.0.0 → v1.1.0

v1.1.0 adds one database migration (`0022_v11.sql`: mail routing, BoxTrapper, DAV logins, account
IPs, Cloudflare links; additive, no existing table changes), new optional packages and several
configuration fixes. Sites and mail stay online; Postfix, Dovecot, PowerDNS, nginx and Apache are
reloaded or restarted once.

```sh
V=1.1.0; A=amd64            # A=arm64 on ARM servers
curl -fLO https://github.com/xmarthost/x-panel/releases/download/v$V/xpanel-$V-linux-$A.tar.gz
curl -fLO https://github.com/xmarthost/x-panel/releases/download/v$V/xpanel-$V-linux-$A.tar.gz.sha256
sha256sum -c xpanel-$V-linux-$A.tar.gz.sha256
tar -xzf xpanel-$V-linux-$A.tar.gz && cd xpanel-$V-linux-$A
sudo XPANEL_ALLOW_UNSIGNED=1 ./install.sh upgrade --yes   # archives are unsigned: check the SHA-256
```

Steps are recorded as `upgrade-1.1.0:<step>` (a re-run skips finished steps; `--force` repeats
them). The pre-upgrade backup goes to `/var/backups/xpanel/upgrade-1.0.0-to-1.1.0-<UTC time>/`.
What changes on the server:

- **Packages (profile `full`, optional, installed when available):** gnupg, radicale,
  python3-bcrypt, ruby, ruby-bundler, postgresql-client (AlmaLinux: gnupg2, ruby, rubygem-bundler,
  postgresql). A missing package only turns its page into `not_installed`.
- **Secret key moved** from `/etc/xpanel/secret.key` (which the sandboxed API could not create) to
  `/var/lib/xpanel/keys/secret.key` (0600, `xpanel`). An existing key is copied, so stored secrets
  stay readable; `panel.json` `secret_key_file` is updated.
- **Dovecot:** the Sieve active link becomes `~/dovecot.sieve` (was `~/.dovecot.sieve`) and
  Dovecot's home becomes `<mailbox>/xpanel-home` (the Maildir stays where it is). The upgrade renames
  the links and moves `.dovecot.lda-dupes*` out of every Maildir root under `/home/*/mail/`.
  Mail clients that showed folders called `dovecot` / `dovecot.lda-dupes` stop showing them.
- **PowerDNS:** `gsqlite3-dnssec=yes` is added (needed for DNSSEC; the schema already has the tables).
- **Postfix:** `transport_maps` now points at `/etc/postfix/xpanel/xpanel_mlmmj_transport` (the
  file the agent writes), which activates Email Routing and mailing-list transports.
- **WAF (Debian/Ubuntu Apache):** if `/etc/modsecurity/modsecurity.conf` does not exist, the
  next WAF apply creates it from `modsecurity.conf-recommended` with `SecRuleEngine Off` (each
  domain's include sets its own mode) and `SecRequestBodyLimitAction ProcessPartial`. This
  enables the audit log `/var/log/apache2/modsec_audit.log` and request-body inspection.
- **Brute-force allowlist:** re-pushed to fail2ban every 5 minutes (it used to vanish when
  fail2ban restarted).
- **Web extras:** `/var/lib/xpanel/webx` becomes 0711 so nginx can read htpasswd files and custom
  error pages. Radicale's storage is owned by the `radicale` user.
- **New RBAC permissions:** `mailqueue.read|write` (Mail Queue Manager, Mail Troubleshooter),
  `network.read|write` (IP Functions, hostname) and `software.read|write` (PHP extensions), granted
  to `super_admin` and `server_admin`; `security_admin` gets the `.read` ones. User pages use the
  existing `hosting.read` / `hosting.write`. Custom staff roles must be granted them explicitly.

**Rollback to v1.0.0:** migration 0022 only adds tables, so the v1.0.0 binaries run on the new
database. Stop `xpanel-api` and `xpanel-agent`, put the v1.0.0 binaries back into
`/usr/local/lib/xpanel`, start them and run `xpanel selftest`. The Dovecot/PowerDNS/Postfix changes
are compatible with v1.0.0 and can stay.

## v0.4.0 → v1.0.0

v1.0.0 is a release-audit version of v0.4.0: **no new database migration, no new package, no new
service**. The upgrade replaces the binaries and units, re-applies the configuration of the release
and runs the self-test. Websites, mail and data stay online.

```sh
# from the unpacked v1.0.0 archive (unsigned, check the published SHA-256 first):
sudo XPANEL_ALLOW_UNSIGNED=1 ./install.sh upgrade
# or, after copying the new xpanel-installer to the server:
sudo xpanel-installer upgrade
```

The steps are the same as below and are recorded as `upgrade-1.0.0:<step>`; the pre-upgrade backup
goes to `/var/backups/xpanel/upgrade-0.4.0-to-1.0.0-<UTC time>/`. Behaviour changes to know about:

- The `--node` join hint now names port **2083** (where `/msrv/join` is served); `8443` was wrong.
- Nothing else visible changes; see `CHANGELOG.md` (v1.0.0) for the fixed tests and tooling.

**Rollback to v0.4.0:** the database schema is identical, so stop `xpanel-api` and `xpanel-agent`, put
the v0.4.0 binaries back into `/usr/local/lib/xpanel` and start the services again (`xpanel selftest`).

## v0.3 → v0.4

```sh
curl -fsSL https://github.com/xmarthost/x-panel/releases/latest/download/install.sh | sudo bash -s -- upgrade
# or, with the new installer binary on the server:
sudo xpanel-installer upgrade
```

## What happens, in order

Each step is recorded as `upgrade-0.4.0:<step>` in `/var/lib/xpanel/install-state.json`, so an interrupted upgrade
resumes and a repeated one changes nothing (`--force` re-applies every step).

1. **preflight** – root, supported OS.
2. **backup** – before anything changes: a consistent `VACUUM INTO` copy of `/var/lib/xpanel/db/xpanel.db` (safe while
   the API runs) and `etc-xpanel.tar.gz` of `/etc/xpanel`, in
   `/var/backups/xpanel/upgrade-<from>-to-<to>-<UTC time>/` (directory 0700, files 0600; contains secrets – keep it
   root-only). Every run creates a new directory; nothing is overwritten.
3. **packages** – only *missing* packages of the profile plus the v0.4 ones (chrony, traceroute, git; mlmmj on `full`,
   optional ones as warnings). Installed packages are not upgraded.
4. **restic**, **system**, **configs** (now including the v0.4 step: directories, `xpanel-app@.service`, mlmmj
   transport, chrony), **panel** (new binaries + units).
5. **Database migrations** run when the new API starts (`store.Open`): every migration not yet in
   `schema_migrations` is applied in name order – for v0.3 that is `0005_security` … `0021_obsx` (including the `b`
   files such as `0008b_netsec_waf`, `0009b_backup_runs`). Each runs in its own transaction; already applied ones are
   checksum-verified and skipped. All v0.4 migrations are additive (CREATE TABLE/INDEX, ADD COLUMN).
6. **selftest** + summary.

Tested: `internal/store/upgrade_v04_test.go` builds a v0.3 database (0001–0004 with v0.3 bookkeeping and data), opens it
with the v0.4 store and checks every migration is applied and the data is kept; a fresh database and a second open
(idempotent re-run) are tested too. `internal/installer/v04_test.go` tests the backup (DB copy readable, tar contents).

## Rollback

v0.4 migrations are additive, so the v0.3 binaries keep working on a v0.4 database **except** that the v0.3 store
refuses a database with unknown migrations (`ErrSchemaTooNew`). Roll back like this:

```sh
B=/var/backups/xpanel/upgrade-0.3.0-to-0.4.0-<time>
systemctl stop xpanel-api xpanel-agent
cp /var/lib/xpanel/db/xpanel.db /var/lib/xpanel/db/xpanel.db.v04       # keep the v0.4 state
install -o xpanel -g xpanel -m 0600 $B/xpanel.db /var/lib/xpanel/db/xpanel.db
rm -f /var/lib/xpanel/db/xpanel.db-wal /var/lib/xpanel/db/xpanel.db-shm
tar -C /etc -xzf $B/etc-xpanel.tar.gz                                    # restores /etc/xpanel
# reinstall the v0.3 binaries (dist/xPanel-v0.3.zip or the v0.3 release) into /usr/local/lib/xpanel
systemctl start xpanel-agent xpanel-api && xpanel selftest
```

Changes made in the panel after the upgrade are lost by a rollback (they live in the v0.4 database). Packages added
by the upgrade (chrony, mlmmj, …) are harmless to v0.3 and can stay. The Postfix `transport_maps`/mlmmj entries may
stay as well; remove them with `postconf -X transport_maps; postconf -MX mlmmj/unix` if you want a clean v0.3 config.
