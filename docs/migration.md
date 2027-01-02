# Account transfer and migration

Admin group **Transfers** (perms `xfer.read` / `xfer.write`, ServerAdmin role by default). Everything is free/open-source
(stdlib Go, OpenSSH, optional `sshpass` [GPL, external process only], MariaDB client tools).

| Page | What it does |
|---|---|
| Transfer Tool (`/transfer`) | Lists the accounts of another server (cPanel & WHM or xPanel) over SSH (root), packs the chosen ones there with that server's own `pkgacct`, fetches and imports them. Or packs accounts here, copies them there and runs that server's `/scripts/restorepkg`. One job per account; temporary files there are removed. Linked servers keep their credential in the SecretStore. |
| Transfer sessions (`/transfer-selection`, `/transfer-session`, `/transfer-log`) | `POST /admin/xfer/sessions` scans the other server (accounts, packages, EasyApache packages, brute-force lists) and keeps its login in the SecretStore until the session ends, or for 24 hours when it is never started. `…/start` queues items; the job `xfer.session` fetches and restores them with separate workers. `…/pause`, `…/resume`, `…/abort`; `…/log?item=&phase=&after=` is the log of an item. After a restart of the panel a transfer or restore that was running begins again; the archive stays until its restore is complete. Without Live Transfer the other server is not changed: DNS and logins there stay as they are. |
| Transfer or Restore an Account (`/transfer-restore`) | Imports one archive: on this server, uploaded in parts of 8 MiB, or fetched over SFTP. Can replace an existing account. Exports accounts. |
| Review Transfers and Restores (`/transfer-review`) | Every run with the result of each part. |
| Convert Addon Domain to Account (`/convert-addon`) | An addon domain with its files, mailboxes, forwarders, FTP accounts, zone, certificate and chosen databases becomes an account. |

## Sources
- **Archive on this server**: any `*.tar.gz|*.tgz|*.tar` in the agent's transfer directory `/var/lib/xpanel/xfer`
  (root, 0700). Names are basenames only (`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}\.(tar\.gz|tgz|tar)$`); symlinked archives are refused.
  Archives named `cpmove-*`, `backup-*`, `xpanel-*` or `account-*` that belong to root are also found in `/home` and `/root`.
- **Remote pull** (`POST /admin/xfer/fetch`, job `xfer.fetch`): host/port/user/remote path + private key or password.
  The credential is written to the SecretStore (`xfer.fetch.<random>`) and deleted when the job ends (success or failure).
  The agent re-validates, resolves the host and refuses loopback, link-local (incl. 169.254.169.254), unspecified, multicast,
  0/8 and — unless "allow private" is ticked — RFC1918/ULA/CGNAT; it pins the checked IP and runs
  `scp -s -P <port> -o StrictHostKeyChecking=accept-new -o UserKnownHostsFile=/var/lib/xpanel/xfer/.known_hosts -o ConnectTimeout=20 -o HostKeyAlias=<host> [-o BatchMode=yes -i <0600 keyfile>] -- user@IP:/path dest`
  (argv, SFTP mode so the remote side never shell-expands the path; password via `sshpass -e`, env only). Max 100 GiB, 2 h timeout.
- **Upload**: `POST /admin/xfer/archives?name=&offset=&done=1`, parts of at most 8 MiB, never over an existing archive.

## Sending accounts and linked servers
- `GET|POST /admin/xfer/servers`, `DELETE /admin/xfer/servers/{id}`: a server is saved only after its accounts could be listed.
  A request to the Transfer Tool names it with `server_id`; the credential never leaves the server again.
- `POST /admin/xfer/remote/push` (job `xfer.push`): refuses a server without `restorepkg`, an existing account (unless `overwrite`)
  and a full disk before anything is copied. The output of `restorepkg` goes into the report.
- `/scripts/pkgacct [options] USER [FOLDER]` and `/scripts/restorepkg [--force] FILE|USER` do the same for root on this server.

## Formats
- **WHM layout** (export with `?format=whm`, Full Backup of an account, sent accounts): the public cPanel layout below, written by
  `internal/xfer/cpexport.go`. Mailing lists are in `meta/xpanel-lists.json`, which only xPanel reads.
- **XPanel archive** (export): tar.gz with `homedir/…`, `mysql/<db>.sql` (mariadb-dump without `--databases`, so no
  `CREATE DATABASE`/`USE`), `dnszones/<domain>.zone` (dnsx BIND export), `mail/mailboxes.json` (addresses/quotas),
  `secrets/secrets.json` (password hashes and certificates with their keys: keep archives as safe as a backup),
  and `manifest.json` last: `{format:"xpanel-xfer", version:1, account, domains, databases, zones, forwarders, certs, files:[{path,size,sha256}]}`.
  On analyse every member must be listed with matching size + SHA-256; missing or extra members → `xfer_checksum_mismatch`.
  Export skips `.ssh/`, symlinks that leave the home, special files, and (as root) files not owned by the account (hard-link guard).
- **cPanel** `cpmove-USER.tar.gz` / `backup-DATE_USER.tar.gz` (public layout): `cp/USER`, `userdata/main` + `userdata/<domain>`,
  `homedir/`, `mysql/*.sql`, `dnszones/*.db`, `va/<domain>` forwarders (pipes, files and `:fail:` targets dropped),
  `etc/<domain>/passwd|shadow|quota`. Also `userdata` document roots and PHP versions,
  package limits, `shadow`, `quota`, `mysql.sql` users with grants and hashes, `proftpdpasswd`, `cron/USER`, `apache_tls/`.
  Mail logins also in `homedir/etc/`, `homedir/.autorespond/`, `filter.yaml`, `mm/*/config.pck` (Mailman), `psql/*.tar`,
  `psql_users.sql`, `psql_grants.sql`. A PostgreSQL dump that `pg_restore` here is too old for is loaded from its `restore.sql`.
  Listed as *not imported* with a reason: `vf/` (generated from the filters), nested `homedir.tar`, team users, other internals.
- **HestiaCP**: recognised (`hestia/`, `pam/passwd`) → `xfer_format_unsupported`. Import is a follow-up (nested tar.zst payloads).

## Safety of archive handling (internal/xfer)
Parse only, never execute. Each entry name is canonicalised (no absolute paths, `..`, NUL, drive letters); devices, FIFOs and
symlinks whose target leaves the home are never created, and named in the log (absolute links into the own home become relative); a hard
link to another file of the home becomes a copy; `.ssh`, `.cagefs` and `access-logs` are left out; limits on entry count, entry
size and total size (`xfer_archive_too_large`). Extraction goes through `os.Root` (no escape even via links created earlier),
never writes through an existing symlink, refuses symlinked parent dirs, strips setuid/setgid, chowns to the account.

## Live Transfer and overwriting (`accounts[].options` of `…/sessions/{id}/start`)
- `live`: once the account works here, agent action `xfer.live` runs these on the other server: A records and name servers of its
  zones to this server (`xferpoint` of xPanel, `xfertool --swapip` and `--changenameservers` of WHM), mail routing to "secondary",
  the service proxy of WHM for web and mail, logins off. Then mail that arrived there since the packing is fetched, once each.
  Not done when the restore failed. The log names the commands that undo it.
- `overwrite` with `merge`: the account here stays, files and settings of the archive are written over it; without `merge` it is
  deleted and made again.
- `restricted` (Restricted Restore): alias and addon domains with their mail, FTP accounts and certificates, cron jobs and reseller privileges are left out.
- Resellers keep their privileges, except "all features" (root): that one becomes the standard set, with a note.

## Import job (`POST /admin/xfer/import`, job `xfer.import`)
1. Agent `xfer.analyse` again; conflicts (username exists/reserved, domain exists, target DB exists) → `xfer_conflict`, nothing created.
   With `overwrite` the account of the same name is terminated first, unless a domain belongs to somebody else.
2. Package: chosen, or the name of the source plan (created with its limits when `make_package` is set), else `default`.
3. `CreateAccount`; the account keeps its password when the archive has a SHA-crypt or panel hash (`xfer.password`).
4. Domains with document root and PHP version (missing versions → *action required*).
5. DNS: records of the archive are merged; the old address becomes the one of the account here, in A records and SPF
   (`a_records`: `all`, or `basic` = only names the new zone has). Nameservers of this server stay. The DKIM key of a domain comes along under the name it is published with:
   `default._domainkey` from WHM, `xpanel._domainkey` from xPanel. `/var/lib/rspamd/dkim/selectors.map` lists domains that sign with `default`.
   An old CNAME replaces other records of its name and the other way round.
6. Home (`.ssh/` never imported), databases (mysql client runs **as the account's Unix user** with a temporary login granted only
   on that database), database users with grants and hashes, FTP accounts, mailboxes with hashes, forwarders, certificates, cron jobs.

Every part goes into the report (`ok | failed | skipped | action_required`), stored in `xfer_runs.report`.

## Export (`POST /admin/accounts/{id}/export`, job `xfer.export`) → archive in the transfer directory.

## Tested
On an AlmaLinux 9 container with self-made archives (`*.e2e.test`), 2026-12-24: import, copy from a second host, conversion of an
addon domain, export, replacement of an account; afterwards panel login, website, database login, FTP, IMAP password, mail and cron
were checked with the old passwords. Archives of a real WHM server in both directions: see 1.7.0 in `docs/test-report.md`.

## Follow-ups
HestiaCP import; per-step resume of a failed import.

## A WHM server takes accounts from here
In its Transfer Tool: address of this server, root login, and under "Advanced" the remote server type **DirectAdmin**. The automatic
detection finds the cPanel commands here first and then asks for a licence this server does not have.

- The scan recognizes `/usr/local/directadmin/custombuild/versions.txt`, which `xpanel compat on` writes (not where DirectAdmin is
  really installed). It brings its own `/scripts/pkgacct.HOSTNAME`; our `pkgacct` takes that name, as the other one needs files of
  DirectAdmin and leaves DNS records out.
- With "Live Transfer" it runs these here afterwards, and they can be run by hand too:
  - `/scripts/xferpoint USER -1 NEW-ADDRESS DOMAIN [NAME-SERVER ...]`: all zones of the account get the new address (A, SPF), lose the
    IPv6 address of this server and get the name servers. A zone signed with DNSSEC keeps its name servers. The zone history has the old records.
  - `/scripts/xfertool --setupmaildest USER secondary`: mail that still arrives here goes on to the new server.
  - `/scripts/xfertool --disallowlogins USER`: no login to the panel, mailboxes and FTP, and none with the shell password.
    `--allowlogins` ends it, and so does unsuspending the account.
