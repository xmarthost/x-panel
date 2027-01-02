# Changelog

xPanel is based on BPanel 1.2.1. The releases before xPanel are kept below as their authors wrote them.

## 1.11.2 — 2027-01-02 (unsigned test release)

### Changed
- The Transfer Tool no longer asks for the password of this server; being logged in to XHM is enough. Other sensitive pages still ask.
- The File Manager opens the home directory. Another folder to start with can be chosen in its settings.
- Restoring an account is faster: the web server and the mail server load the new sites and certificates once, not once for each of them.

### Tested
- Live Transfer from a real WHM 138 server with CloudLinux: account, website, database, mailbox and certificate arrived; DNS zones, visitors and mail routing of the other server point here, and the logins there are off.

## 1.11.1 — 2027-01-02 (unsigned test release)

### Fixed
- Accounts of WHM servers with CloudLinux, and others whose home directory has links that lead out of it, were refused as "unsafe" after they had been copied. Such links are left out and named in the log; the rest of the account arrives.
- Links to `/home/USER/...` inside an account stay links to the same file, and hard links become files.
- The Transfer Tool says in the form that the other server refused the login, or does not answer at this address and port. It used to say that an archive could not be downloaded.

## 1.11.0 — 2027-01-02 (unsigned test release)

### Added
- Transfer Tool: "Live Transfer". Once an account works here, the other server points its DNS zones to this one, passes visitors and mail on, and turns the logins of the old account off. Mail that arrived there during the copy is fetched.
- Three ways to treat an account that exists: do not overwrite, overwrite, overwrite with delete.
- "Restricted Restore" for accounts of a server you do not trust.
- Resellers keep their privileges.
- All options of an account are in one panel, and can be applied to the other selected accounts. The summary lists every warning.
- DKIM keys come along, under the name they are published with. Mail of domains with DNS elsewhere keeps its valid signature.

### Fixed
- Accounts of resellers could not be packed.
- A transfer with "low priority" or without the home directory was refused.
- An account whose logins are off lost its password in a transfer.
- An account that is a reseller here could not be overwritten. With "Overwrite with Delete" it keeps its accounts and packages.

### Known limits
- Live Transfer from a WHM server has not been tested on a real one yet.

## 1.10.3 — 2027-01-02 (unsigned test release)

### Added
- The Transfer Tool of a WHM server takes accounts from an xPanel server. Choose "DirectAdmin" as the remote server type under "Advanced" there; no cPanel licence is involved. Accounts arrive complete: files, databases, mailboxes, forwarders, cron jobs, DNS records.
- "Live Transfer" of that WHM server: `/scripts/xferpoint` points the DNS zones of the account to the new server, `/scripts/xfertool` passes mail on to it and turns the logins of the old account off. The website stays up for visitors whose DNS still has the old address. `xfertool --allowlogins USER` or unsuspending the account gives the logins back.
- Accounts can be chosen all at once when they are sent to another server, up to 5000, and those that still wait can be stopped.

### Changed
- The server administration panel is called XHM.
- `pkgacct` names the archive and its MD5 checksum.

### Fixed
- Cron jobs with a percent sign stopped working after a full backup was restored on a WHM server.
- `whmapi1 modifyacct` with another main domain said it was done. It now says where the main domain is changed.

### Known limits
- The automatic detection of the remote server type looks for cPanel first, so the type must be chosen by hand.

## 1.10.2 — 2027-01-02 (unsigned test release)

### Fixed
- The commands of cPanel servers were not renewed when a WHM server had scanned this one before: two programs it leaves here stood in the way.

### Removed
- `cpanel -F`, added in 1.10.1. It asks for the kind of cPanel licence, and an xPanel server has none.

### Known limits
- The Transfer Tool of a WHM server cannot copy accounts from an xPanel server: it checks for a cPanel licence on the other server, and without one its selection page stays empty. Use "Send Accounts to Another Server" in the Transfer Tool of the xPanel server, or a full backup that the WHM server restores.

## 1.10.1 — 2027-01-02 (unsigned test release)

### Fixed
- The Transfer Tool of a WHM server showed an empty page after scanning an xPanel server. The commands it runs here now exist and answer as it expects: `bin/pkgacct --get_version`, `analyze_config`, `dump_databases_and_users`, `dumpquotas`, `dumpinodes`, `cpconftool --query-module-info`, `cpanel -F`, and the API functions `list_user_child_nodes` and `list_linked_server_nodes`.
- `list_databases` names PostgreSQL databases too.

### Added
- `/etc/domainips` lists the addresses that belong to one account only.

### Changed
- `pkgacct` shows every step with its time while it works, and `--skiphomedir` leaves the files of the home directory out.

## 1.10.0 — 2027-01-02 (unsigned test release)

### Added
- Transfer Tool in steps, as administrators know it: scan the other server, choose accounts, packages and service configurations, then watch the queue. Two columns show what is transferred and what is restored, with a live log, percentages, Pause Queue and Abort. Every item keeps a transfer log and a restore log, with its warnings on top.
- For every account: another user name, a dedicated IP address, what is taken over, overwriting an account of the same name.
- Login at the other server as root, or as a user who becomes root with `sudo` or `su`. Number of simultaneous transfers and restores, low priority, compression.
- Packages are copied with their limits; missing EasyApache packages and the address lists of the brute-force protection can be taken over.
- `view_transfer SESSION` follows a session in a terminal.

### Changed
- An archive is checked against its SHA-256 checksum and the free disk space before it is fetched.
- Sending accounts to another server has its own page, linked from the Transfer Tool.

### Fixed
- Passwords of accounts that are locked on the other server (suspended, or moved away by its own Transfer Tool) are kept.
- An account that is suspended there is suspended here as well.

## 1.9.1 — 2027-01-01 (unsigned test release)

### Added
- `modsec_get_log` of `whmapi1`. The Hits List of ModSecurity Tools shows what was done and which test matched.

### Fixed
- The Hits List of ModSecurity Tools stayed empty with LiteSpeed: its log numbers the requests in another way than Apache's.
- The logs of the web server in `/var/log/apache2` with EasyApache 4 or LiteSpeed (`error_log`, `modsec_audit.log`, `access_log`) grew without end. They are now rotated at 100 MB, four old files stay. The web server is not restarted for it.
- `check_cpanel_pkgs` reported LiteSpeed's `httpd` and a file of the panel as problems.

## 1.9.0 — 2027-01-01 (unsigned test release)

### Added
- The commands administrators know from `/scripts` and `/usr/local/cpanel/bin`, about 110 of them, each with the output they expect: `restartsrv_*` with status and startup log, `whmlogin`, `wwwacct`, `removeacct`, `addpop`, `delpop`, `editquota`, `autossl_check`, `adddns`, `killdns`, `modsec_vendor`, `upcp` and many more. `service cpanel restart` and `systemctl restart cpanel` restart the panel.
- `whmapi1`: zones and their records, packages, limits of accounts, resellers, services, certificates, bandwidth, disk usage, API tokens. `uapi`: mailboxes, forwarders, FTP accounts, subdomains, certificates.
- Restart Services shows the state of the service and its startup log after the restart.
- Mailbox Conversion: store the mailboxes of accounts as maildir or mdbox. Mail that arrives during the conversion is kept. Backups and transfers carry both formats, also those of WHM servers.

### Fixed
- `listaccts` and `accountsummary` of `whmapi1` showed the limits of the package, not those set for the account itself.
- A mailbox without a chosen quota could not be created in an account with less disk space than the mailbox quota of its package.
- The virus scanner no longer puts a file of an mdbox mailbox into quarantine: it holds many messages.

## 1.8.9 — 2027-01-01 (unsigned test release)

### Fixed
- Applications (Node.js, Python, Ruby) start again after a reboot of the server. Their service could not be enabled, so they stayed down. The upgrade enables those that run at that moment.
- The start of applications after an unsuspend, which 1.8.8 announced, works now: it had the same cause.

## 1.8.8 — 2027-01-01 (unsigned test release)

### Fixed
- Applications (Node.js, Python, Ruby) of a suspended account stay stopped, and those that ran before run again when the account is unsuspended. Before, they stayed down until somebody pressed Start.

## 1.8.7 — 2027-01-01 (unsigned test release)

### Fixed
- CloudLinux: the first visitor of a new account waited about five seconds. Its CageFS is now built together with the account.
- The self-test at the end of an upgrade gave up on a slow first answer and reported the upgrade as failed, although the websites worked.
- Application Manager shows which applications run as soon as it opens, not only after a button was pressed.

## 1.8.6 — 2027-01-01 (unsigned test release)

### Added
- Statistics of an account: CPU, entry processes, physical memory, IOPS, disk throughput and processes with the limits of CloudLinux; PostgreSQL databases and their size.
- Application Manager finds the Node.js, Python and Ruby versions of CloudLinux (`/opt/alt`) and EasyApache (`/opt/cpanel`), the newest first. npm and gems run with the version of the application.

### Changed
- A page opens complete: the server puts the data of the page into it, so the browser no longer draws an empty window first. The page before it stays visible until then.
- The last entry of the path above a page (Home / Server Configuration / Terminal) is a link that loads the page afresh.
- The page of a suspended account has a new look. An edited one stays as it is.
- Plugins for accounts have the background and headings of the panel. The search in the menu of the administration stays while pages change; the line at the top also shows the load on narrow windows.

### Fixed
- The home page of an account was wider than a narrow window.

## 1.8.5 — 2026-12-31 (unsigned test release)

### Changed
- phpMyAdmin belongs to the session of the panel: it stays open as long as the panel is logged in, also after a restart of the panel, and closes with the logout. Its address starts with the session, as the rest of the panel.

### Fixed
- "Your phpMyAdmin login has ended" right after opening it: the browser had kept phpMyAdmin's redirect from an earlier login for three hours. Redirects and pages of phpMyAdmin are not kept any more.

## 1.8.4 — 2026-12-31 (unsigned test release)

### Fixed
- phpMyAdmin showed "Invalid token" after a double click, or in a tab that was still open when phpMyAdmin was opened again. Every tab stays signed in now, and a login that has ended says so and leads back to the panel.

## 1.8.3 — 2026-12-31 (unsigned test release)

### Fixed
- The upgrade to 1.8.2 still put the hostname of the installation back, and its self-test failed on the redirects of ports 2082 and 2086. After that upgrade the hostname has to be set once more: `/usr/local/cpanel/bin/set_hostname NAME`.

## 1.8.2 — 2026-12-31 (unsigned test release)

### Added
- `/whm`, `/cpanel` and `/webmail` on every website lead to the panel, as do `/securewhm`, `/securecpanel`, `/controlpanel` and `/securewebmail`.
- `http://` on a port of the panel (2083, 2087, 2096, 2078) leads to `https://`.
- Change Hostname: a button for the certificate. Commands `/usr/local/cpanel/bin/set_hostname` and `/usr/local/cpanel/bin/checkallsslcerts`; WHM API `sethostname`.
- nginx answers on port 443 for the hostname, with the certificate of the server.

### Fixed
- A change of the hostname now reaches all files of the panel, the web server and the mail server, and the panel starts again with the new name by itself.
- The new hostname gets its SSL certificate at once, or within ten minutes after its DNS record exists. Before, it never came.
- An upgrade put the hostname of the installation back.
- `/etc/hosts` has the real address of the server for its hostname, and cloud-init does not bring the old name back at a restart.

## 1.8.1 — 2026-12-27 (unsigned test release)

### Fixed
- LiteSpeed answered requests to names without a website from memory, without the rules of ModSecurity. Security software took this for a firewall that does not work.

## 1.8.0 — 2026-12-27 (unsigned test release)

Security software made for cPanel servers, such as xPGuard, works after its normal installation.

### Added
- `conf.d/modsec2.conf` loads `conf.d/modsec/modsec2.user.conf` and `modsec2.cpanel.conf`: rules of other software work. xPanel does not change those files.
- `/usr/local/cpanel/logs/login_log` with the failed logins of the panel, `/var/cpanel/hulkd/enabled`, and the log of every site as `/etc/apache2/logs/domlogs/DOMAIN`.
- `/scripts/suspendacct` and `/scripts/unsuspendacct`.
- `whmapi1`: the functions for ModSecurity vendors, for the lists of the brute-force protection, and to suspend or hold the outgoing mail of an account.
- `iptables`, `ipset` and `conntrack` are installed with the compatibility layer.

### Changed
- The OWASP rules of the server are left out while other software brings its own copy, or works without them and no site uses them.
- Pages of plugins that ask for the frame of the panel open inside the panel.

### Fixed
- `/scripts/restartsrv_httpd --check` restarted the web server. It checks the configuration now; a restart with a broken configuration is refused.
- Plugins whose registration only root can read were missing in the menu.
- The firewall blocked visitors that security software sends to a page of its own, for example a CAPTCHA.
- After a change of the mail settings xPanel waits until the spam filter answers again.

## 1.7.1 — 2026-12-26 (unsigned test release)

### Fixed
- Terminal: the first lines were sometimes broken into pieces of two letters.

## 1.7.0 — 2026-12-26 (unsigned test release)

### Added
- Transfer Tool in both directions: accounts are copied from another server or sent to it. The other server runs WHM or xPanel.
- Servers can be linked: their password or key is kept encrypted and the server is chosen from a list.
- Full backups in the layout that WHM restores: Transfer or Restore an Account, and Full Backup in the panel of the accounts.
- Restores take over mail filters, autoresponders, mailing lists, default addresses, PostgreSQL databases and users with their passwords.
- `/scripts/pkgacct` and `/scripts/restorepkg`.
- Manage Database Profiles: the databases of the accounts on another MySQL or MariaDB server.

### Changed
- A restore keeps the dates of files and messages.
- An autoresponder of an address without a mailbox makes the mailbox.

### Fixed
- Mailboxes and their passwords were missing after the restore of a backup made by WHM.
- PostgreSQL databases of a newer server could not be restored on an older one.
- Mailing lists of a deleted account or domain stayed on the server.
- Deleting a package left its limits in CloudLinux.
- CloudLinux Manager is listed under Server Configuration. The first line of the terminal was sometimes too short.

## 1.6.0 — 2026-12-26 (unsigned test release)

### Added
- Manage Team: people sign in to an account with a login and a password of their own (`name@domain`) and use the functions of
  their roles: Administrator, Database, Email, Web. With an end date and suspension. Packages limit how many there are.
- Manage Account Enhancements: functions that single accounts get on top of the feature list of their package.
- Configuration Cluster: copy settings of this server to other xPanel servers.
- PostgreSQL like MySQL: several users per database, a wizard, rights, renaming; "Configure PostgreSQL" installs it. Restart page.
- LVE Settings in the packages of a CloudLinux server.
- Configure ClamAV Scanner: which scans accounts may start.
- Digest Authentication for the Web Disk, for programs that cannot use SSL (port 2077). Off until a login switches it on.
- Raw NGINX logs of an account. The API documentation is divided into administrators and accounts.

### Changed
- The login page shows its messages above the logo: green after signing in, red for errors.
- The bar with user, host name, system, version and load stays visible while scrolling.

### Fixed
- Ruby Selector of CloudLinux did not open.
- Calendars showed an error when they were opened for the first time.
- Deleting a PostgreSQL database that is gone already is no error.
- Transfer or Restore an Account listed downloaded releases of xPanel as accounts.

## 1.5.1 — 2026-12-26 (unsigned test release)

### Fixed
- EasyApache 4 on CloudLinux: a change ended with "The EasyApache package source could not be read".

## 1.5.0 — 2026-12-26 (unsigned test release)

### Added
- CloudLinux's PHP versions (`alt-php52` to `alt-php86`) next to those of EasyApache 4 (`ea-phpNN`): in EasyApache 4 with their
  extensions, in MultiPHP Manager of the server and of the accounts, in the MultiPHP INI Editor and for plugins.
- EasyApache 4 shows the profiles of CloudLinux. On a CloudLinux server xPanel installs their package (`ea-profiles-cloudlinux`)
  by itself. A profile tells which of its packages this server does not have.
- MultiPHP Manager: the handler of every PHP version can be changed (`none` = PHP-FPM, `lsapi`, `cgi`, `suphp`). Only handlers that
  work on the server are offered. Also as `whmapi1 php_set_handler` and `PUT /api/v1/admin/php/{version}/handler`.
- EasyApache 4 offers `mod_suphp`, and `mod_lsapi` on CloudLinux.
- MultiPHP Manager warns accounts of PHP versions without security updates.

### Changed
- MultiPHP Manager names a version with its package: `PHP 8.3 (ea-php83)`.
- Accounts from another panel keep their `alt-phpNN` version, or get the same version of EasyApache.

### Fixed
- With LiteSpeed every website ran the default PHP version, whatever version was chosen for it.
- The SELinux policy lets PHP run as CGI.

## 1.4.12 — 2026-12-25 (unsigned test release)

### Fixed
- The second scroll bar came back on a plugin page that became too wide, such as with the list of CloudLinux's setup wizard open.

## 1.4.11 — 2026-12-25 (unsigned test release)

### Added
- MySQL Governor of CloudLinux installs, also from the setup wizard: the Perl modules, commands and files it asks a panel for, among
  them the version of the database server (`/var/cpanel/cpanel.config`) and the account of every database user (`/var/cpanel/databases`).
- Plugins hear about new, renamed and removed databases and database users.

### Fixed
- `whmapi1 configureservice` switches the monitoring of a service off and on; it refused to before.
- An upgrade leaves a database server of another maker alone (MySQL, or CloudLinux's with MySQL Governor).
- A test measured the speed of the machine.

## 1.4.10 — 2026-12-25 (unsigned test release)

### Fixed
- The second scroll bar came back on a plugin page when a part of it opened slowly, such as the notices on the Dashboard of
  CloudLinux Manager.

## 1.4.9 — 2026-12-25 (unsigned test release)

### Fixed
- Installations that a plugin starts in the background, such as those of CloudLinux's setup wizard, ended with the page that started
  them. They go on now. The same for background work of hooks.
- Pages of plugins, such as CloudLinux Manager, had a second scroll bar, and the first turn of the wheel did nothing.

## 1.4.8 — 2026-12-25 (unsigned test release)

### Fixed
- The agent used about 10 % of a processor without any work: the idle workers of the malware scanner woke up 200 times a second.
  They sleep now until a file changes.

## 1.4.7 — 2026-12-25 (unsigned test release)

### Added
- Passenger (`ea-apache24-mod-passenger` of CloudLinux) can be installed: the Node.js and Python selectors need it. Our package
  `xpanel-ea4-config` 1.1 stands in for `ea-passenger-runtime`, which is licensed for another panel. Upgrades install it.

### Fixed
- Sites under LiteSpeed were shown to plugins as sites with PHP-FPM; the PHP Selector said that it does not apply to them.

## 1.4.6 — 2026-12-25 (unsigned test release)

### Added
- `/var/cpanel/packages/NAME` for every package; lines that plugins add (the limits of CloudLinux) stay.
- `/etc/cpanel/ea4/php.conf` lists the installed PHP versions: CageFS needs them.

### Changed
- "Resource Usage" of CloudLinux takes the place of our own where it is installed.

### Fixed
- `unregister_appconfig` with the file of a plugin: CloudLinux Manager could stay in the menu without its page after an update.
- Pages of plugins for accounts: texts that they ask for without the token of the session led to the login page. The pages of
  CloudLinux said that the session had expired.
- The parent of a subdomain in `/etc/userdatadomains`.

## 1.4.5 — 2026-12-25 (unsigned test release)

### Added
- CloudLinux 9: installing and upgrading works there, and its CloudLinux Manager appears under Plugins of xPanel WHM and in the
  panel of the accounts as soon as CloudLinux is installed. xPanel gives it the lists of accounts, plans, resellers and websites,
  the commands and the Perl modules of its own that it asks for.
- Plugins: hooks with a weight, `manage_hooks list --output=JSON`, hooks before an account is changed or removed, after a restore
  and for new, moved and removed websites; pages that end in `.html.tt`; programs in `/3rdparty/<name>/` for accounts.
- `whmapi1 listsuspended`, `getpkginfo`, `php_get_handlers`; `cpapi2 Locale get_user_locale`; options as `--output json`.

### Changed
- Where CloudLinux limits the accounts, xPanel's own limits step back.
- The EasyApache 4 repository of CloudLinux does not bring back the packages that xPanel replaces.

## 1.4.4 — 2026-12-25 (unsigned test release)

### Added
- File Manager: a sign of loading in the list and in the folder tree while a folder opens, and a menu for the right mouse button,
  which also leads to Directory Privacy, Leech Protection and Indexes of the folder.

### Changed
- File Manager: larger options, icons, rows and folder tree; folders without folders in them have no plus; links come last and
  carry a chain; sizes in bytes are written out.

## 1.4.3 — 2026-12-25 (unsigned test release)

### Fixed
- Webmail and plugins: a login from before the upgrade could not open them and showed no logo of X Mail.

## 1.4.2 — 2026-12-25 (unsigned test release)

### Added
- Webmail programs of others: they register in `/var/cpanel/webmail`, appear on the webmail page and run as the account that owns
  the mailbox. X Mail installs with its own installer. An installed program is the default; "Default webmail" in Tweak Settings
  changes that.
- `/var/cpanel/suspended`, `/etc/outgoing_mail_suspended_users` and `/etc/outgoing_mail_hold_users` for jobs of plugins.

### Changed
- Softaculous on the start page: its scripts and categories in two rows that scroll, read from Softaculous itself, so the choice
  of the administrator there counts.
- Hosting panel: larger icons on the start page, the WordPress mark at the side, colours of links.
- Webmail page: the logo of each program.

### Fixed
- Webmail page: "Configure Mail Client" had no icon.

## 1.4.1 — 2026-12-25 (unsigned test release)

### Added
- Softaculous: its applications are shown with their pictures on the start page of accounts, and
  "WordPress Manager by Softaculous" is in the menu at the side.

### Changed
- Plugins with a frame of their own (Softaculous, Backuply) open in the whole window; their buttons for the way back and for
  the logout lead to the panel.
- Menu at the side of the hosting panel: larger pictures, "WordPress Management", "User Manager".

### Fixed
- LiteSpeed: `/~user` offered a file named "download" instead of the list of files, and ran PHP as the web server instead of the
  account.

## 1.4.0 — 2026-12-25 (unsigned test release)

### Added
- NGINX Manager installs and removes NGINX on AlmaLinux, with a live log; also `xpanel web-front nginx|apache`. When the
  web server does not start or a site does not answer, the change is taken back.
- CGI programs in `cgi-bin`, run as the account.
- LiteSpeed: PHP runs as the account with the PHP settings of the account.
- Web Template Editor: the pages can name the provider and link to its support page (Customization).

### Changed
- New servers with AlmaLinux get Apache on ports 80 and 443, without NGINX. Existing servers keep NGINX until it is removed.
- A website without files shows the list of its folder ("Index of /") instead of a page of the panel. The old page is
  removed on the upgrade where nobody changed it.
- New design of the pages for suspended accounts, used up traffic and domains without a website. Changed pages stay.
- The entries of the menus are links: Ctrl+click opens a new tab, a click on the open page or the logo loads it again.
- "Rebuild Config for All Users" and upgrades load the web server once at the end instead of once per domain.

### Fixed
- phpMyAdmin and webmail answered "415 Unsupported Media Type" to every form, also to SQL queries.
- Softaculous found no licence: `cpanel -S` did not answer with the number of the server.

## 1.3.3 — 2026-12-25 (unsigned test release)

### Added
- List Accounts: the IP address of an account opens its website as `http://ADDRESS/~user/`, also before the domain points here.
- `whmapi1`: `--input=json`, `listresellers`, `configureservice`.
- Plugins that bring functions for accounts (`Cpanel/API/*.pm`), a part that needs root (`bin/admin/VENDOR/PROGRAM`) or
  Template Toolkit pages for accounts work. The functions and pages run as the account.
- Files next to the templates of a plugin are served; plugins get the number of the user who is logged in.

### Changed
- `/~user` works on the server's own address for every account unless it was set otherwise in "Apache mod_userdir".
  On the domains of other accounts it stays off.
- The Terminal of the server administration does not ask for the root password again after a login with it. The proof stays in the browser that
  logged in, ends with the login or a new root password, and the panel keeps no copy. Logins without the root password are still asked.
- Pages of plugins are as high as their content, so only the browser scrolls. The Terminal stays inside its box.

### Fixed
- LiteSpeed could not take the place of Apache: a setting of the panel for the service `httpd` started Apache again,
  and the command `service` was missing. Changes of EasyApache 4 work while LiteSpeed is active,
  and the service ends an Apache that was left running outside of it.
- JetBackup 5: "exit status 203" instead of its page (SELinux), and its service ended every few seconds.

## 1.3.2 — 2026-12-25 (unsigned test release)

### Added
- Plugins of the server administration that are written in Perl with the Template Toolkit open (LiteSpeed). The package
  `perl-Template-Toolkit` is installed with `xpanel compat on` and with an upgrade.
- `manage_hooks` accepts `--manual 1` and `--action`; the action is given to the command.

### Fixed
- Pictures, styles and scripts of plugins whose files only root can read were "not found".
- Pictures of plugins in the menu (`addon_plugins`) were missing.
- Messages of PHP were shown inside the pages of plugins; they go to the log now.

## 1.3.1 — 2026-12-25 (unsigned test release)

### Added
- The installer shows every command and what it prints, with the time, and says when a silent step is still running.
  `--quiet` shows only the stages. One command installs a server: `install.sh` is part of the release and downloads the rest.
- EasyApache 4: a new version of PHP asks whether to install its extensions too, with a list to choose from. The page has
  a new layout, and the packages of a profile open in a window.

### Changed
- The installer no longer asks "Install xPanel on this server?"; `--yes` also skips the question about the database.

### Fixed
- Terminal of the server administration: browsers could not connect to it, and each try left a shell open until
  "too many terminals" appeared; with SELinux on, the shell ended at once, also in the hosting panel. A shell that no browser picks up now ends after 30 seconds.
- With SELinux on, pages and hooks of plugins (Softaculous), the installation of gems and the quota setup did not start.
- The file monitoring could use up all file watches of a server with many website folders; services then failed to start
  or restart ("No space left on device"). It leaves a quarter free now, and the installer raises the limit.
- With SELinux on, PHP could not compile regular expressions.
- Email Deliverability and other DNS checks said "lookup failed" and took long on servers whose own domain has slow name
  servers.
- The server report of the support page had no messages of the panel.

## 1.3.0 — 2026-12-24 (first xPanel release, unsigned test release)

### Added
- Server administration: account functions, transfers from other servers, backup destinations and restoration, bandwidth
  limits, feature lists, mail server settings with an advanced editor, ModSecurity rule sets, security policies, external
  logins, API tokens and reseller privileges, database, IP and SSL functions, service configuration and restarts.
- NGINX caching per account, module installers for PEAR, PECL, Perl and Ruby, system and service updates.
- Languages: copies of a language, changed texts, XML and XLIFF files, text from right to left.
- Own logo, colours, links and default theme for the hosting panel; upgrade of the panel from its own page.
- Brute-force protection with lists, countries and reports; root SSH keys; server information; bandwidth and domain lists.
- Modify an Account: a new primary domain, language, start date, mailbox sizes, and DKIM, SPF and DMARC on or off.
- EasyApache 4: Apache and PHP packages with profiles, a review before each change and an automatic way back when the
  new configuration does not work. Used on new AlmaLinux installations (docs/easyapache.md).
- DNS: zones an account may edit without hosting the domain, three zone templates, a chosen address for the hostname.
  Mail queue: reports by sender, recipient, message and time.
- Compatibility layer (`xpanel compat on`): paths, commands and API functions other hosting software expects, plugins in both
  panels and hooks. Softaculous installs and runs with it (docs/compat.md).
- Support: a request by e-mail, a server report without secrets, and root access by SSH key that ends by itself.
  Development: API documentation, registered plugins, hooks and a plugin file generator. Server profiles and disk quota setup.
- Hosting panel: file manager, mail, databases, domains, metrics and security tools in the same places as people know them.

### Fixed
- phpMyAdmin and one-click webmail did not open on servers with EasyApache 4 packages.
- Visitors could get a 503 page for a moment when PHP-FPM was reloaded for another account.
- With SELinux on, mail of accounts on another home partition stopped when the disk behind it had been replaced.
- New servers with EasyApache 4 had no `mod_env` and no fileinfo, exif, sodium, gettext, calendar and gmp for PHP.

### Changed
- The administrator is root and logs in with the root password of the server.
- New AlmaLinux installations use the EasyApache 4 packages and their paths; existing servers keep theirs.
- The installer asks which database server and version to install.
- The installer leaves download mirrors that are too slow instead of waiting for them.
- Park a Domain and Email Routing Configuration start with the domain, not with the account.

## v1.2.1 — 2026-10-11 (signed releases, one-command install)

v1.2.1 is the first **signed** release. The panel code is the same as v1.2.0; only the version
string, the installer's release key and the documentation change.

### Added
- **Release signing key** (minisign / Ed25519, key ID `11E6AA5090A83658`), generated with
  `make release-keygen`. Public key `RWRYNqiQUKrmEa/dZKHRQ5gTv0kDzO3ftQbvQS4RyllwlLS0C/vbPMWx` is embedded in
  `installer/install.sh` (`BPANEL_RELEASE_PUBKEY`) and published as `docs/release-key.pub`, in the
  README, `SECURITY.md` and on the website. The private key is kept offline, outside the repository.
- Every archive ships with `bpanel-<v>-linux-<arch>.tar.gz.minisig` (trusted comment names the
  file and version), `….tar.gz.sha256`, and an in-archive `SHA256SUMS` + `SHA256SUMS.minisig`.
- `install.sh` is attached to each release, so `curl -fsSL https://github.com/cumabozkurt/bpanel/releases/latest/download/install.sh | sudo bash`
  works today (until `get.bozkurtpanel.com` is online) and verifies every download.

### Changed
- README (EN/TR), `docs/installation.md`, `docs/upgrade.md`, `SECURITY.md` and the website (EN/TR):
  the "unsigned / `BPANEL_ALLOW_UNSIGNED=1`" instructions are replaced by the signed one-command
  install and a manual verification recipe. v1.0.0–v1.2.0 stay unsigned.

### Verified
- `make release VERSION=1.2.1` + `make verify-release` (install.sh's own verifier, OpenSSL path) for
  amd64 and arm64; `minisign -V` against `docs/release-key.pub`; `installer/test/test-install-sh.sh`
  and the installer Go tests pass with the real key; `go vet`, `go test ./...`.
- Signed `curl | bash` upgrade 1.2.0 → 1.2.1 from the published release on the Ubuntu 24.04 E2E
  server: signature verified, all upgrade steps and the self-test passed.

## v1.2.0 — 2026-10-11 (App Installer catalogue, no unfinished surfaces, UI polish)

v1.2.0 removes every "coming soon" surface from the panel, grows the App Installer from 4 to 16
free applications with pinned, verified checksums, implements Change Primary Domain (the last
"not supported yet" message in WHM) and polishes the UI. Archives are still **unsigned**.

### Added
- **App Installer: 12 new applications** — Matomo 5.14.1, phpBB 3.3.19, MediaWiki 1.46.2,
  DokuWiki 2026-07-14c, Grav 2.2.6 (+Admin), Backdrop CMS 1.35.1, WonderCMS 3.6.0, MyBB 1.8.41,
  OpenCart 4.1.0.4, Mautic 7.2.1, Omeka S 4.2.1 and FOSSBilling 0.8.8 (Matomo was listed but
  disabled in v1.1.0). Every archive was downloaded and hashed; the SHA-256 matches the value the
  project publishes (phpBB `.sha256`, GitHub release asset digests) or the file's upstream GPG
  signature was verified first (Matomo, MediaWiki). Sources are documented in
  `internal/appx/catalog.go`.
- **zip archives** in the installer (Grav, Backdrop, WonderCMS, MyBB, OpenCart, Mautic, Omeka S,
  FOSSBilling), with the same containment rules as tar: no absolute or `..` names, no links or
  special files, entry and size limits counted on the bytes actually written.
- `StripOnly` catalogue option (skip READMEs next to the application directory instead of refusing
  the archive) and post-extract `Renames` (OpenCart `config-dist.php` → `config.php`).
- Installer page redesign: search, category filter (CMS, wiki, forum, e-commerce, analytics,
  marketing, files), per-app EN/TR description, PHP/database badges, "Installed" badge,
  translated next steps and a clear credentials box after an install.
- **Change Primary Domain** (WHM › Modify Account): an addon domain of the account becomes the
  primary domain and the old primary becomes an addon domain, in one transaction; vhosts, DNS
  zones, mail domains, SSL certificates and document roots stay untouched. New error code
  `primary_domain_not_addon`, audit action `account.primary_domain`, webhook/billing event
  `account.primary_domain_changed`.
- `make release-unsigned` builds the unsigned tarballs + `.sha256` files the GitHub releases use.
- i18n check: every catalogue app needs `appx.desc_<id>` / `appx.post_<id>` and every category a
  name, in EN and TR.

### Fixed
- **Nextcloud could not be installed**: its 35.0.1 tarball ships 121 relative symlinks
  (`*.js.map.license` → `*.js.license`), which the extractor refused. Links are still never
  created; a link whose target is a regular file of the same archive is now written as a copy
  (absolute, escaping, dangling, directory and cyclic links are refused).
- The user dashboard always showed an empty "Planned tools (0)" box; removed with the whole
  "coming soon" machinery (`/tool/:id` route, `Soon` page, `soon` badges in the sidebar, the
  command palette and both dashboards, `common.soon` / `soon.*` / `dash.planned*` strings).
- 26 pages used `card pad`, and others `right`, `nowrap`, `tabs`, `grid`, `check`, `h3`,
  `tablewrap` and `badge ok|warn|err` classes that no stylesheet defined: content touched card
  borders, tab bars and status badges were unstyled. They are now shared utilities in `app.css`.
- **Mailbox logins and password changes could lag behind** (found by the E2E): Dovecot's
  passwd-file driver re-reads the file only when its whole-second mtime or size changes, so an
  edit in the same second as a lookup stayed invisible — a new mailbox failed to log in for up to
  a second, and a same-length password change could leave the old password valid until the next
  unrelated edit. The agent now waits for the next second and touches the file after every edit.
- **BPanel Shield showed "COMMAND UNAVAILABLE" as the ClamAV version** next to an "OK" status
  (ClamAV 1.5 can disable clamd's `VERSION` command). The version and signature age now come from
  `clamscan --version` in that case; without it the engine is reported as degraded with a reason.
- Shield: the built-in engine's version was printed twice; section headings that follow a table
  or card (Shield "Coverage" and similar) had no top margin.
- Site Publisher: the template formerly labelled "Coming soon" is now called "Launch page"
  ("Lansman sayfası"); the generated page itself is unchanged.
- `account.primary_domain_changed` is listed among the billing events (WHM › Billing, WHMCS docs).

### Changed
- README and the project site use only new screenshots of the 1.2.0 build (EN + TR, taken from the
  E2E server, `docs/screenshots/v12/`); the outdated v0.x / v1.0 PNGs (which still showed the old
  "planned tools" boxes) were removed. The site has a "New in v1.2.0" section.
- `test/e2e/core.sh` checks the OpenAPI version against the installed build instead of a fixed value.

### Verified
- Final 1.2.0 build on the Ubuntu 24.04 E2E container: `core.sh` 129 / 129 passed, `apps.sh` 81 / 81 passed,
  UI smoke 176 / 176 page loads (every user and admin route, EN and TR: no JS errors, no API 5xx, no
  untranslated keys, no "coming soon" text).
- `go test ./...`, `go test -race ./...`, `go vet`, i18n parity (EN/TR, 3068 keys), `TestCatalogArchives` against all 16 real
  upstream archives (checksum + full extraction), and every catalogue app installed through the
  API on the Ubuntu 24.04 E2E container and served by nginx/PHP-FPM
  (`test/e2e/apps.sh`, evidence in `docs/evidence/e2e-v1/`).

## v1.1.0 — 2026-10-11 (cPanel/WHM parity + container E2E)

v1.1.0 closes the cPanel/WHM rows that v1.0.0 listed as **not planned** or **partial**, and runs
every feature row end to end in an Ubuntu 24.04 container with systemd as PID 1 and the real
services (Postfix, Dovecot, Rspamd, PowerDNS, MariaDB, PostgreSQL, nginx + Apache, ModSecurity +
CRS, ClamAV, YARA, nftables, fail2ban, Radicale, mlmmj). The E2E found real bugs, fixed below.
Evidence: `docs/evidence/e2e-v1/SUMMARY.md`. Archives are still **unsigned** (no release key).

### Added (user panel)
- **Email Routing** (local / backup MX / remote, Postfix transport maps), **BoxTrapper**
  (Sieve-based challenge/allow-list), **Email Encryption** (per-account GnuPG keyring: import,
  generate, export public keys, delete).
- **Calendars & Contacts**: CalDAV/CardDAV with Radicale (bcrypt logins, per-account collections).
- **SSH Access › Manage SSH Keys** (import, generate, authorise, delete).
- **Visitors** (per-domain access-log viewer with filters), **Leech Protection** (per-user login
  limits for protected directories), **Indexes** (per-directory listing mode), **Apache Handlers**.
- **Site Publisher** (templates written into a docroot), **Images** (thumbnailer, scaler,
  converter), **PostgreSQL** read-only table browser, **Cloudflare** DNS sync (API token
  in the secret store; dry-run diff before apply).
### Added (admin panel)
- **Mail Queue Manager** (list, inspect, queue actions), **Mail Troubleshooter** (route
  trace + MX/SPF lookups), **IP Functions** (add/remove IPs, assign to accounts), **Change
  Hostname**, **Tweak Settings**, **PHP extensions** per version (distribution packages),
  **billing events + WHMCS-style hooks** (signed `account.*` webhooks and a reference PHP module).
- Migration `0022_v11.sql` (mail routing, BoxTrapper, DAV logins, account IPs, Cloudflare links).
- Installer (profile `full`): optional packages gnupg, radicale, python3-bcrypt, ruby, bundler,
  postgresql client (EL: gnupg2, ruby, rubygem-bundler, postgresql).
- UI: 377 new strings, EN = TR (3 016 keys); every page reachable from `tools.js`.

### Fixed (found by the container E2E)
- **Secret store unusable since v0.4**: the API (read-only `/etc` under `ProtectSystem=strict`)
  could not create `/etc/bpanel/secret.key`, so webhooks, Cloudflare and the Transfer Tool failed
  with `secrets_unavailable`. The key now lives in `/var/lib/bpanel/keys/secret.key` (0600,
  bpanel); upgrade copies an existing legacy key.
- **Mail**: the Sieve activation link `~/.dovecot.sieve` and Dovecot's duplicate database
  `~/.dovecot.lda-dupes` sat in the Maildir++ root, which listed them as folders and made
  `fileinto` into a new folder fail after any vacation reply. The link is now `~/dovecot.sieve` and
  Dovecot's home is `<mailbox>/bpanel-home` (2.3 `override_fields`, 2.4 `fields`, both tested);
  upgrade migrates existing mailboxes.
- **Rspamd allow/deny lists** written as `*@domain` never matched; entries are normalised to
  `@domain` (deny-listed senders are now rejected with 554).
- **Email routing / mailing lists**: Postfix `transport_maps` pointed at
  `/etc/postfix/bpanel_mlmmj_transport` while the agent wrote `/etc/postfix/bpanel/…`; mlmmj
  tools were run by bare name and refused ("must be invoked with full path").
- **DNSSEC** could not be enabled: PowerDNS needs `gsqlite3-dnssec=yes`; disabling DNSSEC on an
  unsigned zone is now a no-op instead of an error.
- **Hotlink protection** could never be enabled on nginx ("conflicting parameter"): the own
  domain was rendered after `server_names`, which already contains it; server names and
  duplicate allowed domains are no longer repeated.
- **Mailing lists** never received mail: Postfix rejected the list address ("User unknown in
  virtual mailbox table") before reading the transport map; the list address is now an identity
  alias (removed with the list).
- **DNSSEC**: signed answers appeared only after the PowerDNS cache expired; the zone is now
  purged from the cache (`pdns_control purge`) on enable/disable.
- **Git Version Control**: pushing to a panel-created repository was refused (checked-out branch
  of a non-bare repository); new repositories set `receive.denyCurrentBranch=updateInstead`.
- **WAF on Debian/Ubuntu Apache** had no audit log and no request-body inspection, because only
  `modsecurity.conf-recommended` exists; the first WAF apply installs it as `modsecurity.conf`
  with the engine Off globally (each domain's include switches it on) and
  `SecRequestBodyLimitAction ProcessPartial`. An existing `modsecurity.conf` is never touched.
- **Brute-force allowlist** entries were lost whenever fail2ban restarted (runtime `ignoreip`
  only); the API re-pushes the allowlist to every jail every 5 minutes.
- **Suspended accounts could still read and send mail**: suspension locked only the system
  account, while IMAP/POP3 and SMTP AUTH authenticate against the Dovecot passwd-file. Suspend now
  locks every mailbox of the account (`{CRYPT}!` prefix, original hash kept); unsuspend restores
  it; mailboxes created or re-passworded while suspended stay locked.
- **Shell access** granted in Isolation / SSH never gave the user a login shell (accounts are
  created with `nologin`), so the Terminal and SSH were unusable; applying the SSH policy now
  sets `/bin/bash` for shell users and `nologin` for SFTP-jailed users, and rejects a user that is
  both jailed and given a shell.
- **Package change** failed on filesystems without quota support (`setquota: ... has no quota
  enabled`, overlay/containers); the disk quota is skipped there like on other unsupported
  filesystems, the other limits still apply.
- **Directory privacy / error pages** returned 500: `/var/lib/bpanel/webx` was 0700, nginx could
  not read the htpasswd files (now 0711).
- **BPanel Shield** quarantined 19 WordPress core files (`php_backtick_input` matched Markdown
  backticks in docblocks); the rule now only fires on code lines. Regression test runs every
  heuristic over the WordPress tree (1 512 PHP files, 0 hits).
- **E-mail alerts** always failed (`obsx_smtp_unavailable`): Go's `smtp.SendMail` upgraded to
  STARTTLS and rejected the host certificate for `127.0.0.1`; loopback delivery is now plaintext.
- **Transfer Tool**: imported zone files were applied empty (zone text dropped over RPC), and
  mailbox passwords were reset; cPanel crypt hashes (`$6$`, `$5$`, `$2y$`, `$1$`) are now kept.
- **Radicale** storage was root-owned (permission denied); **hostname** change failed in
  containers (`/etc/hostname` bind mount: EBUSY); agent validation errors answered 502 instead of
  409/422.
- **Preferences** accepted any well-formed language tag (`"xx"`), leaving the UI without a
  translation; the account language (preferences and account creation) must now be a shipped UI
  language (`en`, `tr`, optionally with a region such as `tr-TR`).

### Changed
- Version **1.1.0** everywhere (`internal/version`, `Makefile`, `install.sh`, `web/package.json`,
  `docs/openapi.json`).
- `docs/feature-matrix.md` is now generated from the E2E results (`test/e2e/tools/matrix.py`):
  **97 / 97 cPanel/WHM rows implemented (100 %) and 97 / 97 verified end to end in the container
  (100 %)**; 521 checks, 520 passed, 0 failed, 1 skipped (environment). "not planned" and "partial"
  are gone.
- The E2E suites are published in `test/e2e/` (`v11.sh`, `v10.sh`, `core.sh`, `extra.sh`) with
  the results, logs and UI smoke run in `docs/evidence/e2e-v1/`.
- GitHub Pages site fully bilingual (EN/TR) with automatic language detection and a persistent
  switcher.

## v1.0.0 — 2026-10-10 (first public open-source release)

v1.0.0 is the first public release of BOZKURT PANEL on GitHub
(<https://github.com/cumabozkurt/bpanel>), with a project site on GitHub Pages
(<https://cumabozkurt.github.io/bpanel/>). It is the v0.4 feature set (≈82 % of the cPanel/WHM
feature list, see `docs/feature-matrix.md`) after a full release audit: every automated test was
re-run, the failures it found were fixed and the version strings were brought into line. **No
feature was added or removed** and the database schema is unchanged (no new migration), so an
upgrade from v0.4.0 only replaces binaries and re-applies the configuration.

**Honest status:** the code, its unit/race/fuzz/regression tests and the installer's signature
checks pass, but BPANEL has **still not been run on a real Ubuntu 24.04 or AlmaLinux 9 server with
systemd as PID 1** (see "Known limitations" in `README.md`). Use a disposable VPS first.

### Fixed
- **Archive path canonicalisation (`internal/xfer`, Transfer Tool).** `CleanName` accepted entry
  names such as `./\x` or `./C:x` that only look absolute after `path.Clean` removes the `./`
  prefix, so the canonical name was not stable (a second call rejected it). The cleaned name is now
  checked again and refused as `xfer_archive_unsafe`. Found by the existing `FuzzCleanName` target;
  the crashing input is kept as a regression corpus (`internal/xfer/testdata/fuzz/FuzzCleanName/`).
- **Data races in API tests.** `TestObsxAlertDedupCooldownAndIncidents` and the webhook retry test
  changed a captured `now` variable while event deliveries read `Server.Now` on background
  goroutines; `go test -race ./...` failed. A goroutine-safe fake clock (`internal/api/testclock_test.go`)
  replaces it. Production code was not affected (`Server.Now` is `time.Now` outside tests).
- **`installer/test/test-install-sh.sh` (root mode).** The end-to-end check still expected the
  installer to run from the unpacked archive; since R2-SYS-17 `install.sh` copies the verified
  binaries to `/usr/local/lib/bpanel` and runs them from there. The expectation was updated and a
  check that the binaries are really copied was added.
- **Node join instructions pointed at port 8443.** The end of a `--node` install, the agent's
  `join` help comment and `docs/installation.md` told the admin to run
  `bpanel-agent join --panel https://<main-panel>:8443`, but BPANEL never listens on 8443: the
  one-time join endpoint `/msrv/join` is served on the user-panel port **2083**. All three now say 2083.
- **`bpanel-installer render --out DIR`** failed with "no such file or directory" (profile `full`)
  unless `DIR` already existed, although the README shows it with a fresh `/tmp/cfg`. The output
  directory is now created first. Verified for `--distro ubuntu` and `--distro almalinux`.
- **Dev mode (`make dev`).** The secret store tried to create `/etc/bpanel/secret.key` and failed
  for the non-root developer ("secret store unavailable"). Dev runs now keep the key in `--dev-dir`.
- **`.gitignore`.** `dist/` also matched `internal/webui/dist`, so a fresh clone had no embedded web
  UI and `go build` failed (`pattern all:dist: no matching files`). Patterns are now anchored
  (`/dist/`, `/bin/`) and the built SPA is committed.

### Changed
- Version **1.0.0** everywhere: `internal/version`, the agent's default, `Makefile` `VERSION`,
  `installer/install.sh` `BPANEL_DEFAULT_VERSION` (was still `0.3.0`, which made `make release-check`
  fail), `web/package.json`, `docs/openapi.json` (regenerated; was stamped `0.3.0`) and the docs.
- `gofmt` applied to the 19 Go files that were not formatted (whitespace only).
- Web UI rebuilt and re-embedded (`make web embed`).

### Added
- GitHub Pages project site in `docs/` (`docs/index.html`, static, no build step) with features,
  ports, install steps, screenshots and links.
- New v1.0 screenshots in `docs/screenshots/v1-*.png` (Shield, Firewall, Monitoring, Servers,
  Transfer Tool, App Installer, Resource Usage, …) captured from `make dev`.
- `CONTRIBUTING.md`, `SECURITY.md`, a GitHub Actions CI workflow (`.github/workflows/ci.yml`: vet,
  tests, i18n check, web build, install.sh signature tests) and issue templates.
- Release notes: `docs/release-notes/v1.0.0.md`.

### Verification (2026-10-10, Go 1.27.2, Node 20, pnpm 10, Debian 13 amd64 build host)
| Check | Result |
|---|---|
| `go build ./...`, `go build -tags dev ./...`, `go vet ./...` | pass |
| `go test ./...` | 28 packages ok, 9 without tests, 0 failures |
| `go test -race ./...` | 0 races, 0 failures (after the test-clock fix) |
| 16 fuzz targets × 15 s (+ `FuzzCleanName` 45 s after the fix) | 1 finding (fixed above), then all pass |
| `govulncheck ./...` | 0 vulnerabilities reached by the code (1 in a required module, not called) |
| `pnpm audit --prod` | no known vulnerabilities |
| `pnpm run i18n:check` | 2639 keys, EN = TR |
| `svelte-check` | 0 errors (2 a11y warnings) |
| `pnpm run build` | pass |
| `installer/test/test-install-sh.sh` (minisign + OpenSSL, as root in a private mount namespace) | all checks pass |
| `make dev` smoke test + headless Chrome screenshots of 11 pages | pass |
| `make validate-configs`, real Ubuntu 24.04 / AlmaLinux 9 install | **not run** for this release (no scratch VM/container available) |

### Upgrade
`sudo bpanel-installer upgrade` with the v1.0.0 binaries (see `docs/upgrade.md`). No database
migration; the pre-upgrade backup in `/var/backups/bpanel/upgrade-0.4.0-to-1.0.0-*` is still taken.

## v0.4.0 — 2026-10-10 (preview, cPanel/WHM parity + security platform)

v0.4 extends v0.3 (nothing rewritten) with the security platform from the master spec and the
remaining cPanel/WHM tools. Every tool that was marked "Soon" now opens a real page; anything that
needs a program the server lacks answers `not_installed` / `unsupported` with a reason instead of a
fake success. **Everything is free software** (FREE-ONLY rule): no paid component, licence or API is
used or required (`docs/architecture.md` §3). Per-module detail: `docs/*.md`; evidence:
`work/v04/<module>/REPORT.md`. **Still not run on a real Ubuntu 24.04 / AlmaLinux 9 VM with systemd
as PID 1.** Parity: ≈82 % of the cPanel/WHM feature set implemented, ≈34 % verified end to end in a
container (`docs/feature-matrix.md`).

### Security foundation (waves 1–2)
- Fine-grained RBAC (`internal/rbac`, permission guard on every route), step-up re-authentication,
  idempotency keys, jobs queue, central security events with HMAC-signed admin webhooks
  (`/events`, `/webhooks`), log redaction, encrypted secrets at rest (AES-256-GCM envelope, optional
  OpenBao). Migrations 0005–0008.

### Isolation (CloudLinux-style, free)
- Per-account cgroup v2 slices (CPU, memory, IO, tasks), bubblewrap cage for shell/cron, hardened
  per-user PHP-FPM units, limit profiles on packages (`/limits`) and per-account usage (`/usage`).
  Kernel tests ran in a disposable child cgroup (OOM kill, pids.max); not under systemd PID 1.

### BPanel Shield (malware protection)
- Real-time watcher → scan queue → ClamAV / YARA (embedded rules) / native heuristics → fail-closed
  policy → AES-GCM quarantine and restore; safe upload pipeline; admin `/shield`, user `/malware-scans`.
  Engines were not installed in the sandbox: they report `not_installed`.

### Network security
- nftables firewall confined to `table inet bpanel` with lockout guard and confirm-or-rollback
  (`/firewall`), fail2ban brute-force management with allowlists (`/brute-force`), optional CrowdSec
  (CAPI off), per-domain ModSecurity + OWASP CRS (`/modsecurity`).

### cPanel tools (waves 3–7)
- Mail: autoresponders, filters (Sieve), spam filters (Rspamd), delivery tracking, mailing lists (mlmmj).
- Web: directory privacy, hotlink protection, error pages, MIME types, IP blocker.
- Usage: bandwidth accounting, MultiPHP INI editor, API tokens.
- Databases: remote MySQL hosts, PostgreSQL databases/users, process list, admin SQL settings.
- DNS: DNSSEC, BIND zone import/export, zone history and revert, Dynamic DNS.
- Developer: Git version control with deploy, browser terminal (in the account cage), Track DNS.
- Applications: checksum-pinned App Installer (WordPress, Joomla, Drupal, Nextcloud), WordPress
  Toolkit (WP-CLI), Node.js/Python Application Manager (`bpanel-app@` units).
- Admin: modify account, edit reseller privileges (reseller ACL), update preferences, contact e-mail,
  user manager.

### WHM / platform (waves 7–9)
- Backups: SFTP and S3-compatible restic targets, retention, restore verification (real restic e2e).
- Transfer Tool: import cPanel `cpmove` archives and BPANEL/remote transfers with unsafe-archive checks.
- Multi-server: panel CA, per-node mTLS certificates, `bpanel-agent join`, `/servers`.
- DNS cluster (PowerDNS AXFR/NOTIFY) and ed25519-signed plugins (`/plugins`).
- Monitoring: OS health, SMART, time sync, `/metrics` (Prometheus format), alerts to e-mail /
  Telegram / Slack / Discord, file-integrity monitoring; Grafana/Prometheus examples in `examples/`.
- Installer: v0.4 packages and directories, `--with-crowdsec`, `--with-smart`, v0.3 → v0.4 upgrade
  (`docs/installation.md`, `docs/upgrade.md`).
- QA: fuzz tests for parsers (dnsx, mailx, webx, xfer, clusterx), race runs, govulncheck.

### Docs
- `docs/index.md`, cPanel/WHM feature matrix with honest parity, "Free software only" section,
  licence table completed for every v0.4 component.

### Known gaps
- Not planned in v0.4: Email Routing, BoxTrapper, Email Encryption, Calendars & Contacts, Leech
  Protection, Indexes, Site Publisher, Mail Queue Manager, WHMCS hooks (see feature matrix).
- Services the sandbox could not run (Postfix/Dovecot/Rspamd live, nf_tables, ModSecurity, ClamAV,
  pdnsutil, systemd PID 1) leave most v0.4 features "working-unverified-on-real-host".

## v0.3.0 — 2026-10-09 (preview, round-2 audit fixes)

v0.3 closes the round-2 audit (`audit/round2/`: UX, functional E2E with the real agent,
performance/chaos, distro installs, white-box). Per-area detail: `audit/round2/fixlog-backend.md`,
`audit/round2/fixlog-installer.md`, `audit/round2/fixlog-ui.md`; evidence:
`audit/verification-v0.3.md`. **Still not run on a real Ubuntu 24.04 / AlmaLinux 9 VM with
systemd as PID 1**, and `curl | bash` stays blocked until a release key exists. Use a disposable server.

### Security (white-box, R2-WB)
- **R2-WB-1 (critical):** every tenant action of the root agent now requires a panel-managed account (ownership marker or `bpanel-users`); a central gate in `Dispatch` checks the account named by each of the 42 tenant methods before the handler runs, and every method must be classified (tenant or exempt) or the build's tests fail. Unmanaged accounts such as the cloud image's uid-1000 user get `not_managed`.
- **R2-WB-2:** `ssl.selfsigned` checks domain ownership. **R2-WB-3:** `mail.usage` no longer follows symlinks in `~/mail`. **R2-WB-4:** public suffixes (`com.tr`, …) cannot be claimed. **R2-WB-5:** a tenant owning the parent domain no longer blocks the panel hostname certificate.
- **R2-WB-6:** agent request memory is bounded (64 connections, 1 MiB lines free, 2 slots for large lines). **R2-WB-7:** strict request decoding (unknown fields, trailing data refused).
- **R2-WB-8:** database restore runs as a temporary MariaDB user limited to the one database. **R2-WB-12:** PHP INI values cannot contain separators/newlines. **R2-WB-13:** mailbox passwords use SHA512-CRYPT. **R2-WB-14:** critical units can be restarted but never stopped from the panel.
- **R2-WB-15:** installer validates hostname and e-mail. **R2-WB-16:** third-party repository keys are pinned by fingerprint. **R2-WB-18:** reproducible archives and `make release-check` (version strings, embedded UI, clean tree). **R2-WB-20:** fail2ban filters anchored.

### Functional fixes found with the real agent (R2-E2E)
- **R2-E2E-1 / R2-SYS-6:** restic lives in `/usr/local/lib/bpanel/bin/restic`, the cache in its own directory: backups work on a fresh install.
- **R2-E2E-2:** `default_php` is seeded from the detected distribution PHP (8.4 on Debian 13).
- **R2-E2E-3:** Dovecot 2.4 configuration syntax; **v0.3:** the agent writes `userdb_quota_storage_size` on Dovecot 2.4 (`dovecot_syntax` from `agent.json`, `capabilities.json` or `dovecot --version`) and keeps `userdb_quota_rule` on 2.3.
- **R2-E2E-4 / R2-SYS-2:** `openssh-server` is installed. **R2-E2E-5 / R2-SYS-12:** Postfix `myhostname` before `postmap`; Roundcube schema step idempotent.
- **R2-E2E-6:** zone reset keeps subdomain and addon records. **R2-E2E-7:** a mailbox quota change no longer corrupts the passwd-file extra field. **R2-E2E-8:** phpMyAdmin sign-on uses the configured port. **R2-E2E-9:** in-place mailbox restore is an atomic swap; a DB restore from a files snapshot is a 422 `snapshot_kind_mismatch`.
- **R2-E2E-10:** homes are `user:<web group> 0710`, skeleton files 0600 (no cross-tenant reads).

### Installer / system (R2-SYS)
- **R2-SYS-1** EL9 `curl-minimal` conflict; **R2-SYS-3/4/7/9** SSH host keys, `/run/sshd`, socket-activated `ssh` on Ubuntu, sshd enabled; **R2-SYS-5** selftest site check fixed so installs complete; **R2-SYS-8** cron started; **R2-SYS-10** `bpanel-installer upgrade` path from v0.1/v0.2; **R2-SYS-13** rspamd on `127.0.0.1`; **R2-SYS-14** `uninstall --purge` removes secrets/debris; **R2-SYS-17** installer copy kept on the system; **R2-SYS-18** disk-space message.
- **R2-SYS-15 (v0.3):** database users are mirrored to `'user'@'127.0.0.1'` and `'user'@'::1'` (same password and grants, every change applied to all), and MariaDB runs without `skip-name-resolve`; apps configured with DB host `127.0.0.1` work.
- **R2-SYS-16 (v0.3):** the API gates DNS, FTP (write), mail and webmail endpoints on the install-profile flags (`409 feature_disabled`, `field` = the feature), refuses an explicit Apache web mode when Apache is not installed, and reports `apache/dns/ftp/mail/webmail` in `/auth/me`; the UI hides those tools (dashboard, sidebar, palette, search). See `docs/capabilities.md`.

### Performance and resilience (R2-PERF)
- **R2-PERF-1** argon2 concurrency cap (503 when full); **R2-PERF-2** read-only SQLite pool, FTS5 audit search, cached counts; **R2-PERF-3** upload buffers; **R2-PERF-4** `BEGIN IMMEDIATE`, busy/disk-full → 503; **R2-PERF-5** stale provisioning rows rolled back at start; **R2-PERF-6** agent circuit breaker; **R2-PERF-7** compression + code splitting; **R2-PERF-8** server-side paging for accounts, audit and (v0.3, now also in the UI) DNS zones; **R2-PERF-9** quota batch; **R2-PERF-10** indexes; **R2-PERF-11** sampled 429 logging; **R2-PERF-12** `quick_check`, missing-DB and downgrade guards; **R2-PERF-13** `disk_full`; **R2-PERF-14** restic unlock; **R2-PERF-15** adoption of own interrupted accounts (also R2-SYS-11) and optimistic locking (ETag / `version`); **R2-PERF-16** cached sysinfo.

### UI (R2-UX)
- Roles: **R2-UX-01…05** reseller sees no admin-only tools, scoped packages, prefixed package names; **R2-UX-06** wrong-panel link.
- Forms: **R2-UX-10…23, 39, 40** no silent truncation, IDN/emoji domain rules, docroot/FTP dir rules, cron textarea, file-name rules, DB-wizard confirmation, DNS FQDN semantics and per-type validation, path bar, `wrong_current_password` (now also returned by `/account/password`), TOTP paste.
- **R2-UX-15 (v0.3):** a mailbox quota is pre-filled with, and capped at, the package mailbox quota (`package_quota_mb` in `GET /user/email/accounts`; the API refuses larger or unlimited quotas when the package sets one).
- Accessibility and visuals: **R2-UX-07, 08, 09, 24–32, 41** focus management, label-in-name, table headers, contrast, page titles, forced colours, print, plurals.
- Discoverability: **R2-UX-33…37** planned tools collapsed, deep links with intent, `.bpanel` hidden, system theme follow, notifications.
- `GET /admin/packages` is scoped for resellers server-side (R2-UX-03).

### Tests
- `TestR2AuditSearch` fixed (the audit row is written by the HTTP handler, so the test now creates the account through the API).
- New: `TestR3FeatureGates`, `TestR3ApacheGate`, `TestR3MailboxQuotaCap`, `TestR3DovecotQuotaSyntax`, `TestR3DBHosts`; UI checks in `work/r3-integrate/r3ui-tests.mjs`.

### Known limitations
See `audit/SUMMARY.md` → "Open items". In short: no real systemd VM run yet; no release key
(`make release-keygen`); DB users created before v0.3 get their `127.0.0.1`/`::1` twins on the
next password change; R2-WB-9/10/11/17/19/21/22 (low/info) are documented but not all fixed;
parity with cPanel/WHM is still partial.

## v0.2.0 — 2026-10-09 (preview, security/code/system/UX hardening)

v0.2 is a hardening release on top of the v0.1 preview. It closes the audit findings
listed in `audit/SUMMARY.md`; per-area detail is in `audit/fixlog-backend.md`,
`audit/fixlog-installer.md` and `audit/fixlog-ui.md`, and the verification evidence is in
`audit/verification-v0.2.md`. **It has still not been run on a real Ubuntu 24.04 or
AlmaLinux 9 server with systemd as PID 1.** Use a disposable VPS.

### Security
- **SEC-1 / SEC-9:** docroot, FTP dir and redirect values can no longer inject nginx/Apache/Pure-FTPd configuration (strict `RelPath`/`DocRoot`, agent re-validation, quoted templates that refuse unsafe values).
- **SEC-2 / SEC-3:** the root agent no longer follows tenant symlinks (`os.Root` + `O_NOFOLLOW` everywhere it touches a home); backup restores are staged in a root-only directory and copied in as the account.
- **SEC-4:** nginx `disable_symlinks if_not_owner`, Apache `SymLinksIfOwnerMatch`, no `AllowOverride All`.
- **SEC-5:** account creation refuses existing system users and homes; root-owned ownership markers in `/etc/bpanel/accounts`; cloud-image usernames reserved.
- **SEC-6 / SEC-7:** cross-account domain takeover and claiming the panel hostname/nameservers are refused (API, in the insert transaction) and mirrored by a new **agent-side ownership registry** (`internal/agent/owners.go`, CODE-27) for vhosts, zones and mail domains.
- **SEC-8:** the phpMyAdmin SSO password is sealed at rest; the token is single use and loopback only.
- **SEC-10:** `install.sh` verifies a minisign signature (with an OpenSSL fallback) from a second origin and fails closed while no release key is embedded.
- **SEC-12:** forwarders are removed with their domain; `:fail:` forwarders go to a Postfix `vreject` map (`check_recipient_access hash:/etc/postfix/bpanel/vreject`).
- **SEC-17 / SEC-18:** TOTP codes are single use; login lockout is per IP and per account+IP (no username lockout DoS).
- Login CSRF protection (JSON-only unauthenticated POSTs, `Sec-Fetch-Site`/`Origin` checks); right-most-untrusted `X-Forwarded-For`; no open redirect; real-byte zip-bomb budget.

### Backend
- Provisioning is a saga with recorded steps and compensation; termination is idempotent and retried.
- Real HTTP status codes, request IDs, no internal error text in 5xx; panic recoverer.
- Streaming upload/download (256 MiB per file, 1 GiB per request).
- AutoSSL renewal in the API housekeeping loop.
- Transactional quota checks; reseller limits and disk pool.
- New endpoints: atomic **Database Wizard** (`POST /user/db-wizard`), **activity feed** (`GET /account/activity`), **server-side dashboard favorites** (`PUT /account/preferences`), `limits` in `/meta`; generated error-code catalogue (`internal/api/errcodes.go`).
- Dev mode (mock agent + demo data) is compiled only with `-tags dev`; production binaries refuse `--dev`.
- Migrations are checksummed; `0002_hardening.sql`.

### Installer / system
- nginx base config generated from the stock config (no duplicate `gzip`), systemd-resolved stub handling, minimal profile is nginx-only.
- `/var/lib/bpanel` `root:bpanel 0751`; DB in `/var/lib/bpanel/db`; **`/home` is set to `root:root 0711`** so tenants cannot list other homes (the SFTP chroot stays `ChrootDirectory /home`).
- `pam_systemd` added to the cron PAM stack so cron jobs land in `user-<uid>.slice`; PHP-FPM runs in a new **`bpanel-php.slice`** (CPU/IO weight, `MemoryHigh`/`MemoryMax`, `TasksMax`) with `PrivateTmp=yes`.
- fail2ban jails (`sshd`, `bpanel`, and on full `roundcube-auth`, `dovecot`, `postfix-sasl`), logrotate fix, Postfix root alias, SELinux setup for AlmaLinux (not yet run on a real host), Ubuntu `ssh.socket` handling, apt lock waiting and resumable package stage.
- Uninstall leaves a working server (configs kept, firewall never left open).
- Agent unit exposure 9.0 → 5.4, API unit 4.3 → 1.2 (`systemd-analyze security`).
- Release signing: `make release-keygen`, `make release`, `make verify-release`.

### UI
- 25 UX fixes: mobile layout at 390 px, drawer, table overflow, sorting and paging, focus traps, skip link, contrast ≥ 4.5:1, File Manager keyboard support, unsaved-changes guard, cron validation, Turkish-insensitive search, IDN/punycode, translated errors.
- i18n: 997 keys, EN/TR parity enforced by `make web` (also every backend error code and audit action).

### Known limitations
See README → "Known limitations" and `audit/SUMMARY.md`. In short: no real Ubuntu 24.04 /
AlmaLinux 9 systemd VM run yet; `curl | bash` install is blocked until a release key is
generated (`make release-keygen`); CODE-21, 23, 25 and 26 remainders are deferred; the agent
ownership registry cannot stop a fully compromised API from naming the right owner; feature
parity with cPanel/WHM is about 13% end-to-end.

## v0.1.0 — 2026-10-09 (preview)
First preview: Go API + typed-action root agent + staged installer + SvelteKit UI (EN/TR).
