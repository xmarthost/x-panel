# Compatibility layer

Software made for servers with cPanel finds here the paths, commands and API functions it needs. xPanel answers with its
own code: every function goes through the same permission checks and the same root agent as the panel's own pages.

    xpanel compat on       # write the files, install PHP 8.3 with the ionCube loader, wget, unzip and zip
    xpanel compat status   # what is active and which plugins are registered
    xpanel compat off      # remove the files again; folders of plugins stay

It is off by default. It refuses to start when another control panel owns `/usr/local/cpanel`. The ionCube loader comes
with the EasyApache 4 packages, so plugins that need it require a server with EasyApache 4 (docs/easyapache.md).

## What is there

| Place | Purpose |
| --- | --- |
| `/usr/local/cpanel/version` | A compatibility level that installers compare. It is not a version of cPanel |
| `/usr/local/cpanel/3rdparty/bin/php`, `php-cgi`, `perl` | What plugins are run with. `$_ENV` is filled; websites keep their own settings |
| `/usr/local/cpanel/php/cpanel.php`, `WHM.php` | Our classes for pages of plugins |
| `bin/register_appconfig`, `unregister_appconfig`, `show_appconfig`, `is_registered_with_appconfig` | Plugins of the server administration |
| `scripts/install_plugin`, `uninstall_plugin`, `bin/register_cpanelplugin`, `unregister_cpanelplugin` | Entries on the tools page of the accounts, with their own groups |
| `Cpanel/API/NAME.pm` of a plugin | Called for `NAME::function` of the account API. It runs as the account; `bin/xpanel-module.pl` holds our answers to the few modules it may use |
| `bin/admin/VENDOR/PROGRAM` of a plugin | The part that needs root. Started by the agent with the number of the account that asks; only files root alone can change |
| `/templates/PLUGIN/...` | Pictures, scripts and texts next to the templates of a registered plugin |
| `bin/manage_hooks` | Commands that run when something happens (below) |
| `scripts/rebuildhttpdconf`, `restartsrv_httpd`, `restartsrv_apache_php_fpm`, `update_apachectl`, `bin/rebuild_phpconf` | Our own generator and service actions |
| `scripts/restartsrv_httpd --check`, `--status`, `--graceful` | Checks the configuration only; state; reload |
| `bin/set_hostname`, `bin/checkallsslcerts` | Change the hostname; get its certificate now |
| `scripts/suspendacct USER [REASON] [1]`, `unsuspendacct USER` | The same as in the panel |
| `whmapi1`, `uapi`, `cpapi2` | API functions on the command line, YAML or JSON |
| `:2087/json-api/FUNCTION`, `:2083/execute/MODULE/FUNCTION` | The same over HTTPS with an API token |
| `/etc/userdomains`, `/etc/trueuserdomains`, `/etc/trueuserowners`, `/etc/wwwacct.conf`, `/var/cpanel/users`, `/var/cpanel/userdata` | Written from the panel's database, never read back. Accounts cannot read the lists of the server |

## Webmail programs

A webmail program such as X Mail puts its pages into `/usr/local/cpanel/base/3rdparty/NAME` and names itself in
`/var/cpanel/webmail/webmail_NAME.yaml` (`displayname`, `icon`, `url`). It then appears on the webmail page and is the
default; Tweak Settings, Mail, "Default webmail" goes back to Roundcube. Its pages are at `/cpsessN/3rdparty/NAME/` on the
webmail port. They run as the account that owns the mailbox, with the address in `REMOTE_USER` and a login in
`REMOTE_PASSWORD` that the mail server accepts only from this server. The agent makes that login; neither the API nor the
browser sees it. `/var/cpanel/suspended`, `/etc/outgoing_mail_suspended_users` and `/etc/outgoing_mail_hold_users` tell their
background jobs which accounts and mailboxes to leave alone.

## Who runs what

- An administration plugin runs as root, and only when root registered it and its files belong to root. Resellers see it when
  its `acls` line has `any`.
- A page of an account's plugin runs as that account. The panel's login cookie is never passed to a plugin.
- An API function that does not exist answers with an error that names it. It never reports success.
- Every call is in `/var/log/xpanel/api/compat.log`: time, caller, function, arguments without secrets, result.

## Hooks

    /usr/local/cpanel/bin/manage_hooks add script "COMMAND" --manual --category Whostmgr --event Accounts::Create --stage post
    /usr/local/cpanel/bin/manage_hooks list
    /usr/local/cpanel/bin/manage_hooks delete script "COMMAND"

The command runs as root and gets the event as JSON on standard input. These events are sent; for others the command says
that they never come:

- `Whostmgr`, after the change: `Accounts::Create`, `Accounts::Modify`, `Accounts::Remove`, `Accounts::suspendacct`,
  `Accounts::unsuspendacct`, `Accounts::change_package`
- `System`, `upcp`, before and after the nightly maintenance (04:00)

Perl modules as hooks are not supported.

## Tested

Softaculous 6.5.2 with its own, unchanged installer on AlmaLinux 9: administration page, account page, and WordPress
installed, opened, logged in, backed up, updated from 7.1.5 to 7.2 and removed by an ordinary account. Its second product
Backuply installs; its page for accounts is not offered, because it wants to run as a user of its own.

## Security software

| Path | What it is |
|---|---|
| `/etc/apache2/conf.d/modsec2.conf` | Written by xPanel. Loads `/etc/apache2/xpanel-modsec.conf` (our base settings), then the next two files |
| `/etc/apache2/conf.d/modsec/modsec2.user.conf`, `modsec2.cpanel.conf` | Belong to the administrator and to other software. xPanel makes the first one empty and never changes it |
| `/etc/apache2/conf.d/x-xpanel-modsec.conf` | Settings chosen in ModSecurity Configuration. Read last, so they count |
| `/usr/local/cpanel/logs/login_log` | Failed logins of the panel; written to `/var/log/xpanel/api/login_log`, a new file at 20 MB |
| `/etc/apache2/logs/domlogs/DOMAIN` | Link to the access log of the site |
| `/var/cpanel/hulkd/enabled` | There while the brute-force protection is on |

The OWASP rules of the server are not loaded while `modsec2.user.conf` leads to another copy of them: the same rule twice stops
Apache. They are also left out while other software has rules there, no site uses the ones of the server and nothing was chosen in
the panel. This is looked at before every `restartsrv_httpd` and once an hour.

Rules in `iptables` and `ipset` belong to the software that made them; xPanel uses its own nftables table (`inet xpanel`). A connection
redirected from an open port to another local port is let through.

`suspend_outgoing_email` refuses mail of the account's domains and programs, `hold_outgoing_email` keeps it in the queue until
`release_outgoing_email`.
