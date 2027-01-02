# Test report

Results are PASS, FAIL, BLOCKED or NOT RUN.

## 1.11.2

| Check | Result | Notes |
|---|---|---|
| Live Transfer from a WHM 138 server with CloudLinux (one test account, with 1.11.1) | PASS | No warning. Files, database, mailbox and both websites work here. There: DNS zones, visitors and mail routing point to this server, logins off |
| Mail sent on by that server arrives here | BLOCKED | It sends through an outside relay, and the name of the test account is not in public DNS |
| Transfer Tool an hour after the login, without the password of this server | PASS | Unit test |
| An account with four sites and their certificates, made here by a transfer | PASS | VM; each site shows its own certificate. The web server was loaded once after the sites and once after the certificates; before, for every one of them |

## 1.11.1

| Check | Result | Notes |
|---|---|---|
| Archive with links that leave the home, `.cagefs`, a hard link, a link to `/home/USER/...` | PASS | VM and unit tests; the account arrives, the first are left out |
| Wrong password and wrong port in the Transfer Tool | PASS | Each has its own message |
| Live Transfer from a WHM server with this version | PASS | See 1.11.2 |

## 1.11.0

Two xPanel servers: a container as the other server, a VM that takes the accounts.

| Check | Result | Notes |
|---|---|---|
| Transfer Tool of XHM next to the one of WHM: form, selection, options of an account, progress, summary | PASS | Compared by looking at both |
| Live Transfer of three accounts at work: DNS, mail routing, logins off on the other server | PASS | |
| Mail that arrives there while the account is copied | PASS | One message a second; fetched afterwards, 161 of 161 and none twice |
| Overwrite (the account stays) twice in a row | PASS | |
| A reseller | PASS | With 30 privileges. Failed before: accounts of resellers could not be packed |
| Restricted Restore, Overwrite with Delete | PASS | An addon domain was left out; the account was made again |
| DKIM key under `default` and under `xpanel`; the signature Rspamd makes | PASS | |
| Transfer from a WHM 138 server with CloudLinux | FAIL | Scan and copy passed; the restore refused the archive because of links in `.cagefs`. The other server was not changed. Fixed in 1.11.1 |

## 1.10.3

"WHM" is a WHM 138 server; the account was made for the test.

| Check | Result | Notes |
|---|---|---|
| WHM's Transfer Tool, type "DirectAdmin": scan of this server | PASS | Test VPS, under 20 s; no question about a licence |
| WHM copies and restores an account | PASS | Website, MySQL with Urdu text, mailbox with a message, forwarder, subdomain, cron job and DNS zone were there; the packing took a second. With this code installed by hand |
| The first copies | FAIL | WHM's own packing program needs files of DirectAdmin; then the MD5 checksum was missing. Both fixed |
| `xferpoint`, `xfertool` with the arguments WHM uses: addresses, SPF and name servers of the zone, mail routing, logins off and on; the website keeps running | PASS | VM and unit tests |
| Live Transfer from WHM with these two | PASS | Test VPS: zone, mail routing and logins changed there |
| Cron job with a percent sign in an archive for WHM | PASS | Unit test |

## 1.10.2

| Check | Result | Notes |
|---|---|---|
| A WHM 138 server scans this one: accounts, sizes, numbers of files, databases and their owners | PASS | Test VPS, with the code of 1.10.1 |
| The selection page of that WHM server | BLOCKED | By its check for a cPanel licence on the other server; it leaves the version empty. Not to be worked around |
| Scan programs left by a WHM server are replaced | PASS | Unit test |

## 1.10.0

"VM" is an AlmaLinux 9 test machine that was its own "other server"; "Test VPS" has CloudLinux and LiteSpeed.

| Check | Result | Notes |
|---|---|---|
| Scan as root, as a user with `sudo`, as a user with `su`; a wrong root password is refused | PASS | VM, with an SSH key |
| Selection page: accounts, packages, service configurations, options of an account | PASS | VM, in the browser |
| Transfer of an account over an existing one of the same name: files, MySQL, PostgreSQL, FTP, mailboxes, filters, mailing list, cron, passwords | PASS | VM |
| Transfer under another user name | PASS | VM; databases get the new prefix, the log says which name to change in the site |
| An account whose domain is already here | PASS | VM: reported as failed, nothing was overwritten |
| Live log and percentages, Pause Queue, Resume Queue, Abort; no files left behind | PASS | VM |
| Address lists of the brute-force protection | PASS | VM |
| Restart of the panel during a transfer: the session goes on by itself | PASS | VM and unit test; the first build stopped there |
| Upgrade 1.9.1 → 1.10.0 | PASS | Test VPS |
| Scan with an SSH key, then transfer of an account over itself: archive, copy, checksum, restore | PASS | Test VPS, its own "other server", 72 s; the account had no database and no mailbox |
| `pkgacct` with a line for every step, `--skiphomedir` | PASS | VM, after 1.10.0 |
| Restart of the panel during a restore: it begins again from the archive | PASS | VM and unit test; the first build lost the archive |
| `view_transfer SESSION` | PASS | VM |
| Copy of a package with its limits | PASS | Unit test only |
| Missing EasyApache packages of the other server | NOT RUN | |
| Transfer from a real WHM server with the new pages | NOT RUN | Needs the root password of that server, which only the owner enters |
| WHM's own Transfer Tool taking accounts from xPanel | FAIL | Its scan of the Test VPS found nothing with 1.9.1; works since 1.10.3 |

## 1.9.1

| Check | Result | Notes |
|---|---|---|
| Hits List of ModSecurity Tools with entries of LiteSpeed and of Apache, "More" | PASS | VM, with an entry in LiteSpeed's format; unit tests |
| Hits after the log was rotated | PASS | VM and unit test; the first build did not find the rotated file |
| Rotation of the web server's logs without a restart of Apache | PASS | VM, with a lower size limit |
| `modsec_get_log` of `whmapi1` | PASS | VM and test VPS |
| Hits List on a server with LiteSpeed and xPGuard: 2000 hits; a test attack gets 403 and is at the top of the list | PASS | Test VPS |
| Rotation of a 106 MB `error_log` while LiteSpeed runs, which goes on writing into the new file | PASS | Test VPS |
| `check_cpanel_pkgs` with LiteSpeed | PASS | Test VPS |

## 1.9.0

"VM" is an AlmaLinux 9 test machine, "Test VPS" has CloudLinux and LiteSpeed.

| Check | Result | Notes |
|---|---|---|
| Upgrade from 1.8.9 with its self-test | PASS | Test VPS |
| `restartsrv_` httpd, exim, dovecot, mysql, named, ftpd, crond, sshd, spamd: status, startup log, exit code | PASS | Test VPS |
| `service cpanel status`, `systemctl restart cpanel` | PASS | Test VPS |
| show_php_settings, ipusage, autossl_check, runweblogs, modsec_vendor list, php_fpm_config, cleandns, find_outdated_services, find_and_fix_rpm_issues --findonly, check_security_advice_changes, whmlogin, upcp-running, suspendacct, unsuspendacct, pkgacct | PASS | Test VPS |
| wwwacct, chpass, removeacct, addpop, delpop, mailperm, setup*server --current, restorepkg, adddns, killdns, editquota and others | PASS | VM |
| `check_cpanel_pkgs` | FAIL | Test VPS: reports LiteSpeed's `httpd` and the panel's own `modsec2.conf` as problems. Corrected in 1.9.1 |
| `addpop` without a quota in an account with little disk space | PASS | Unit test; it failed in the VM before the correction |
| `whmapi1` zone records, packages, restartservice, servicestatus, showbw, get_disk_usage, API tokens; `uapi` mail, FTP, subdomain, certificates | PASS | VM and unit tests |
| `installssl`, `fetchsslinfo`, `reboot`, `setsiteip` of `whmapi1` | NOT RUN | |
| `backup --force`, `upcp`, `update-packages`, `dbmaptool` with databases, switching with setup*server | NOT RUN | |
| Restart Services page with status and log | PASS | Test VPS (HTTP), VM (SSH) |
| Mailbox to mdbox and back while mail arrives: no message lost | PASS | Test VPS (8 messages), VM (307 messages) |
| mdbox mailbox in a full backup, restored on the same server | PASS | VM |
| mdbox mailbox of a real WHM backup | NOT RUN | No such backup at hand |
| Mailbox Conversion started from the page | PASS | VM; on the test VPS the page opens, the conversion there was started with the command |

## 1.8.9

| Check | Result | Notes |
|---|---|---|
| A Node.js application of an account that is suspended and unsuspended | PASS | Test VPS, with the new service template: stopped, then running again |
| Upgrade from 1.8.8 with its self-test | PASS | Test VPS |
| The upgrade enables an application that runs but is not enabled | PASS | Test VPS: `disabled` before, `enabled` after |
| An application runs again after a reboot of the server | PASS | Test VPS |
| Panel, LiteSpeed, MariaDB, mail, FTP, SSH, cron after the reboot; the changed hostname stays | PASS | Test VPS: panel answers after 83 s; LiteSpeed, SSH and cron wait for CageFS (16 s). The first request of a website took 18.5 s |
| `irqbalance` after the reboot | FAIL | Status 217/USER. A service of the system that xPanel does not touch; cause not examined |

## 1.8.8

| Check | Result | Notes |
|---|---|---|
| Upgrade from 1.8.7 with its self-test | PASS | Test VPS (CloudLinux, LiteSpeed) |
| A Node.js application of an account that is suspended and unsuspended | FAIL | Its service could not be enabled (no `[Install]`), so it was not started again. Fixed in 1.8.9 |

## 1.8.7

| Check | Result | Notes |
|---|---|---|
| Upgrade from 1.8.6 with its self-test | PASS | Test VPS (CloudLinux, LiteSpeed) |
| First answer of the website of a new account | PASS | Test VPS: 0.25 s and 0.21 s, before 5.3 s and 4.5 s |
| Application Manager shows the state when it opens | PASS | Test VPS |
| Application of an account after suspend and unsuspend | FAIL | It stayed stopped. Fixed in 1.8.8 |

## 1.8.6

| Check | Result | Notes |
|---|---|---|
| All 95 pages of an account and 215 of the administration opened one after the other | PASS | VM; no page without contents, no address that does not exist |
| A page carries its data, nothing is asked afterwards: home, Email Accounts, Domains, List Accounts, a group page, login | PASS | VM, in the browser; on a busy server a late answer is asked for separately, as before |
| The data belongs to the visitor: other account, ended session, not signed in | PASS | Test of the API |
| Last entry of the path loads the page afresh | PASS | VM |
| Page of a suspended account: replaced on upgrade | PASS | VM |
| Home page of an account complete after 0.5 s without a further request; before 1.1 s with four | PASS | Test VPS, in the browser |
| Statistics with the limits of CloudLinux, in the order of the reference | PASS | Test VPS |
| Application Manager: Node.js 10 to 26, Python, Ruby; a Node.js 26 application runs | PASS | Test VPS; state only shown after a button, fixed in 1.8.7 |
| Plugin of a security program inside the frame of the panel | PASS | Test VPS |
| Suspend and unsuspend an account, its page | PASS | Test VPS |
| Self-test at the end of the upgrade | FAIL | Test VPS: no answer of a new website within 5 s (CageFS starts with the first request: 5.3 s and 4.5 s, prepared 0.4 s and 0.1 s). Fixed in 1.8.7 |

## 1.8.5

| Check | Result | Notes |
|---|---|---|
| phpMyAdmin in the session of the panel: open, reload, two sessions, restart of the panel, logout, new login, login dropped in MariaDB | PASS | VM |
| The same after a logout and login in a browser, and phpMyAdmin of the administrator | PASS | Test VPS, after the upgrade from 1.8.4 |
| phpMyAdmin with a remote database server | NOT RUN | |

## 1.8.4

| Check | Result | Notes |
|---|---|---|
| phpMyAdmin after a double click, in an old tab, in two browsers | PASS | VM; before: "Invalid token" for all but the newest |
| The same on the test VPS (CloudLinux), and the page of an ended login | PASS | After the upgrade from 1.8.3 |

## 1.8.3

| Check | Result | Notes |
|---|---|---|
| Upgrade from 1.8.2, the record of the installation has another hostname | PASS | Test VPS: the name in use stays, in all files; self-test and certificate good |
| Restart of the server after a change of the hostname (cloud-init) | NOT RUN | The setting for it is written |

## 1.8.2

| Check | Result | Notes |
|---|---|---|
| Change of the hostname: system, `/etc/hosts`, panel, web server, Postfix, Dovecot | PASS | VM, `set_hostname`; no file has the old name afterwards |
| `/whm`, `/cpanel`, `/webmail` with Apache on the hostname, a website and an unknown name | PASS | VM, HTTP and HTTPS |
| The same behind nginx | PASS | VM, HTTP and HTTPS |
| `http://` on ports 2083, 2087, 2096 and 2078 | PASS | VM |
| Certificate for the new hostname | PASS | Test VPS: Let's Encrypt, seconds after `set_hostname`; panel, web and mail ports |
| The addresses above under LiteSpeed | PASS | Test VPS, from outside |
| Upgrade from 1.8.1 with a changed hostname | FAIL | It put the old name back, and the self-test expected 301 on ports 2082 and 2086. Fixed in 1.8.3 |

## 1.8.1

| Check | Result | Notes |
|---|---|---|
| Rules on names without a website under LiteSpeed, after the page was sent | PASS | Test VPS, the same configuration by hand: 403 in 12 of 12 requests, 1 of 12 before |
| Upgrade 1.8.0 to 1.8.1 there; xPGuard's self-test | PASS | 24 of 24 requests refused, over HTTP and HTTPS, also after its own reload of the web server |
| xPGuard in the menu and its pages, for the server and for an account | PASS | Its registration is readable by root only |
| xPGuard reads `login_log` | PASS | Seen in its open files |
| Its report after two minutes | PASS | Four modules OK, no alert; one real request with a false browser name refused |
| Its CAPTCHA seen by a visitor from outside | NOT RUN | The same redirect was tested in the VM |
| Its watch on outgoing spam | BLOCKED | It reads the log of Exim; xPanel sends mail with Postfix |

## 1.8.0

The cause was looked for on the test VPS, where xPGuard was installed on 1.7.1 and its web rules, CAPTCHA and page did not work.

| Check | Result | Notes |
|---|---|---|
| Rules in `modsec/modsec2.user.conf` work on a site | PASS | VM with Apache: attack 406, normal page 200 |
| A second copy of the OWASP rules | PASS | VM: ours are left out, `httpd -t` is fine, and they come back afterwards |
| `/scripts/restartsrv_httpd --check` | PASS | VM: nothing restarts. A broken file is refused and the web server stays up |
| Registration of a plugin that only root can read | PASS | VM |
| Visitor redirected from an open port to a page on another port | PASS | VM: no answer with the rules of 1.7.1, the page with the new ones |
| `login_log`, logs of the sites by name, `iptables`, `ipset`, `conntrack` | PASS | VM |
| `/scripts/suspendacct`, `unsuspendacct` | PASS | VM |
| Outgoing mail of an account held, released, suspended, allowed; other accounts not touched | PASS | VM, mail of programs and over SMTP |
| ModSecurity vendors and brute-force lists with `whmapi1` | PASS | Automatic tests; reading the vendors also in the VM. A new vendor from its address: NOT RUN |
| Upgrade 1.7.1 to 1.8.0 on the test VPS with LiteSpeed and CloudLinux | PASS | The old files of 1.7.1 were taken over |
| xPGuard there: attack on a site, its page, its modules | PASS | 403; scanner, firewall, address lists and web firewall report OK |
| Its self-test on the address of the server | FAIL | 403 after a restart, 200 after LiteSpeed had sent the page once. Fixed in 1.8.1 |

## 1.7.1

| Check | Result | Notes |
|---|---|---|
| Upgrade 1.6.0 to 1.7.0 with CloudLinux and LiteSpeed | PASS | Test VPS: services of the panel, web, mail and databases active |
| CloudLinux Manager under Server Configuration | PASS | Test VPS |
| `/scripts/pkgacct` with CloudLinux and LiteSpeed | PASS | Test VPS |
| `/scripts/restorepkg --force` there | PASS | Test VPS; checked after the release |
| First line of the terminal | PASS | VM, also when the page is only 20 pixels wide for a moment. FAIL with 1.7.0 on the test VPS |

## 1.7.0

| Check | Result | Notes |
|---|---|---|
| Backup made by WHM (11.138), restored in xPanel | PASS | VM: account and FTP password, files, MySQL with users, mailbox with old mail and password, forwarder, autoresponder, filter, cron, website |
| PostgreSQL database in it, dumped by a newer server | PASS | VM with PostgreSQL 13; also a dump of PostgreSQL 17 with 500 rows, a view and a function |
| Backup made by xPanel, restored in WHM with its upload form | PASS | Own test account on the reference server: "1 completed, 0 failed". Seen there: mailbox, forwarder, autoresponder, filter, FTP account, cron job, MySQL database and user |
| PostgreSQL database of that backup in WHM | BLOCKED | WHM could not sign in to its own PostgreSQL ("password authentication failed for user postgres"). Not checked with another archive |
| Zone file of that backup in WHM | PASS | First refused because the SOA record was missing; fixed |
| Backup of xPanel restored in xPanel; `/scripts/pkgacct`, `/scripts/restorepkg` with and without `--force` | PASS | VM |
| Linked server, accounts sent to it over SSH, existing account refused, overwritten when chosen, mailing list | PASS | VM, sent to itself. Between two machines: NOT RUN |
| Accounts sent to WHM over SSH, copied from WHM over SSH, WHM's own Transfer Tool taking accounts from xPanel | NOT RUN | Need the root password of the WHM server |
| Database Profiles with a second MariaDB server | PASS | VM and container |
| Mailing lists gone after the account was deleted | PASS | VM |

## 1.6.0

| Check | Result | Notes |
|---|---|---|
| All unit tests, `go vet`, texts, icons | PASS | |
| Login page: red for a wrong password, green after signing in; bar stays at the top | PASS | VM |
| Team users: create, sign in, databases open, mail, files, team page and tokens closed, deleting ends the session | PASS | VM |
| Account Enhancements, Configuration Cluster between two servers | PASS | Unit tests with two panels; not tried between two real servers |
| Digest Authentication on port 2077 with `curl`: list, upload; wrong password and plain password refused | PASS | VM. Windows itself: NOT RUN |
| PostgreSQL 13 installed from the panel, users, rights, renaming, foreign database refused | PASS | VM; the scripts also on PostgreSQL 16 |
| Every page of the panel of the accounts opened (86) | PASS | VM: no error of a script; calendars gave 503 while their service started, fixed |
| LVE Settings, Ruby Selector | NOT RUN | Need CloudLinux: see the next version |

## 1.5.1

| Check | Result | Notes |
|---|---|---|
| Upgrade to 1.5.0 with CloudLinux and LiteSpeed | PASS | Test VPS: `php.conf` lists 3 `ea` and 17 `alt` versions, self-test passes, no new failed service |
| Profiles of CloudLinux | PASS | Test VPS: their package installed by itself when EasyApache 4 was opened; 10 profiles with the packages that are left out |
| EasyApache 4 wizard: 30 PHP versions, 3316 extensions | PASS | Test VPS |
| PHP version of a website through `whmapi1 php_set_vhost_versions` | PASS | Test VPS, LiteSpeed: `alt-php52`, `56`, `74`, `84`, `85` and `ea-php85` |
| MultiPHP Manager of the account, handler changed in the one of the server | PASS | Test VPS |
| Review of a change in EasyApache 4 on CloudLinux, with 1.5.0 | FAIL | Variables of the package sources were not read. Fixed in 1.5.1 |
| The same with the script of 1.5.1 | PASS | Test VPS: 7 seconds |
| Upgrade to 1.5.1; `alt-php84-phpiredis` installed through the wizard, Review to Provision | PASS | Test VPS: only this package, configuration tested and loaded, MariaDB of CloudLinux stays |
| A whole profile of CloudLinux provisioned, `mod_lsapi` with Apache, a new server with CloudLinux | NOT RUN | |

## 1.5.0

| Check | Result | Notes |
|---|---|---|
| Handlers `none`, `cgi`, `suphp` with Apache | PASS | VM, SELinux enforcing: PHP runs as the account with its memory limit; form data, path after the script, database, network, files and sessions work; a missing script gives 404 |
| `cgi` with the SELinux policy of 1.4.12 | FAIL | 500: PHP could not read its settings. Fixed in 1.5.0 |
| Handler `lsapi` with Apache (`mod_lsapi`) | NOT RUN | |
| PHP version of a website under LiteSpeed, with 1.4.12 | FAIL | Test VPS: every version chosen gave 8.3. Fixed in 1.5.0 |
| Versions under LiteSpeed with the configuration of 1.5.0 | PASS | Test VPS, own test site: `ea-php83`, `85`, `86`, `alt-php52`, `56`, `74`, `84`, `86`, each as the account |
| MultiPHP Manager of the server | PASS | VM: both tabs, names with the package |
| CloudLinux's setup wizard, all parts, and upgrade to 1.4.12 with MySQL Governor | PASS | Test VPS: Node.js, PHP, Python and Ruby completed; CloudLinux's MariaDB stays |

## 1.4.12

| Check | Result | Notes |
|---|---|---|
| Second scroll bar with the list of the setup wizard open, with 1.4.11 | FAIL | Test VPS: the page is 15 pixels too wide, and its bar at the bottom was not counted. Fixed in 1.4.12 |
| The same height as 1.4.12 calculates it | PASS | Test VPS, set by hand on the open page: the bar at the side is gone |

## 1.4.11

| Check | Result | Notes |
|---|---|---|
| MySQL Governor through the wizard, with 1.4.10 | FAIL | Test VPS: `Cpanel/CleanINC.pm` is missing; also the version of the server was given as MySQL 5.5. Fixed in 1.4.11 |
| Hooks for a new and a removed database user, map of database users | PASS | VM: both commands ran, the user is in the account's file and gone again |
| `configureservice` with `monitored=0` and `1` | PASS | VM: MariaDB is taken off the list of the Service Manager and put back |
| Address of an installed package | PASS | VM: x86_64 and noarch; the first form gave the i686 package |
| MySQL Governor through the wizard, "retry" after the upgrade to 1.4.11 | PASS | Test VPS: MariaDB 10.11.19 became 10.11.20-cll-lve in about 14 minutes, the database server was away for 4 of them; tables and users are the same as before, all tables OK, sites answer 200 |
| Direct download of CloudLinux's own packages from the address given | FAIL, no effect | Their mirror answers 403 without the licence; the installer then takes the same packages with `yum` |

## 1.4.10

| Check | Result | Notes |
|---|---|---|
| Setup wizard of CloudLinux installs Ruby 2.7, with 1.4.9 | PASS | Test VPS, from the page: "Installing", then "Completed"; `alt-ruby27` is there, `cldiag --all` 0 errors |
| MySQL Governor, CageFS options, Node.js, Python and PHP versions through the wizard | NOT RUN | |
| Height of plugin pages with a box that opens slowly, with 1.4.9 | FAIL | Second scroll bar. Fixed in 1.4.10 |
| The same with 1.4.10 | PASS | Test VPS: the frame follows from 1516 to 1846 and back to 1605 pixels, one scroll bar |
| `go test` in CI | FAIL twice | `TestR2PERF16SysInfoCache` measured the speed of the machine, 2.02 s with a limit of 2 s; it measures the cache now |

## 1.4.9

| Check | Result | Notes |
|---|---|---|
| Setup wizard of CloudLinux opens on the first visit | PASS | It had been skipped during the tests of 1.4.5 |
| Setup wizard installs what is chosen, with 1.4.8 | FAIL | "crashed": systemd ended the installation together with the page. Fixed in 1.4.9 |
| Background work of a page goes on, the answer does not wait for it | PASS | VM: with the old setting it is gone, with the new one it finishes |
| Dashboard of CloudLinux Manager without "Collecting this information was failed" | PASS | The red marks came from numbers collected before 1.4.5; collected again without errors |

## 1.4.8

| Check | Result | Notes |
|---|---|---|
| Agent without work | PASS | VM: 865 ticks in 20 s before, 94 after. VPS before: about 10 % of a processor |
| Malware scanner still sees new files at once | PASS | VM: test string and a PHP backdoor quarantined 2 s after they were written |
| CloudLinux Manager: Packages, Options, Statistics | PASS | On the VPS with 1.4.7; the packages of the panel are in the list |
| Python Selector: app made on the page of the account, opened as website | PASS | LiteSpeed needs `alt-python311-wsgi-lsapi` for it |
| Agent without work, VPS with 1.4.8 | PASS | 22 ticks in 40 s, about 0.5 % of a processor; 65 more in the programs it starts for its checks |
| Sites of an account while the panel is upgraded | PASS | 144 requests to PHP, Node.js and Python: all 200, slowest 0.27 s |
| First request after the disk cache is empty, limit of 1 MB/s (default of CloudLinux) | FAIL | Node.js: no answer in 60 s; PHP: 31 s. With 10 MB/s: 6.7 s and 2.5 s. It is the limit of the package, not the panel |
| Node.js and Python apps, PHP Selector under Apache instead of LiteSpeed | NOT RUN | |
| `go test` in CI | FAIL once in 1.4.7 | Not seen again in 13 runs of the API tests and 4 of the others here; CI now names the failed test |

## 1.4.7

On the same VPS, after the upgrade to 1.4.6.

| Check | Result | Notes |
|---|---|---|
| Plugin of CloudLinux: unregister and register with its own script | PASS | Entry and page are back |
| Account pages of CloudLinux: PHP Selector, Resource Usage | PASS | In the browser |
| Node.js Selector: app made on the page of the account, opened as website | PASS | Needs Passenger. Found and fixed: it could not be installed without a package that is licensed for another panel |
| PHP Selector says "PHP-FPM is on" under LiteSpeed | FAIL in 1.4.6 | Fixed in this version |

## 1.4.6

Test VPS: CloudLinux 9.9 Shared Pro (converted from AlmaLinux 9.9) with LiteSpeed, JetBackup 5 and Softaculous. Two test accounts.

| Check | Result | Notes |
|---|---|---|
| CloudLinux Manager in xPanel WHM: wizard, Dashboard, Users with their limits | PASS | In the browser. Found and fixed: the page was missing after an update of the package |
| `cldiag --all` | PASS | 0 errors |
| New accounts get limits by themselves | PASS | `lvectl list-user` |
| CPU limit: three busy PHP processes under LiteSpeed share one core; memory limit: a script that wants 1.3 GB with 1 GB is stopped | PASS | |
| CageFS: an account sees only its own folder in `/home` and cannot open a file of the other, in the shell and as PHP of its website | PASS | Found and fixed: `php.conf` had no list of the PHP versions, so the first setup failed |
| PHP Selector: one account from 8.3 to 7.4, the other stays | PASS | With `selectorctl` |
| Pages of CloudLinux for accounts | FAIL in 1.4.5 | "Session expired"; fixed in this version |

## 1.4.5

Test VPS: AlmaLinux 9.9 with LiteSpeed, EasyApache 4 packages, JetBackup 5 and Softaculous. Virtual machine: AlmaLinux 9.9.

| Check | Result | Notes |
|---|---|---|
| Conversion of the VPS to CloudLinux 9 Shared Pro with its own script, licence, restart | PASS | Kernel module loaded; websites, mail, DNS, databases and the panel run as before |
| The Perl modules, hooks with a weight, account lists, `--output json` | PASS | Virtual machine |
| A plugin with `.html.tt`, `.live.pl`, shared files and a CGI program for accounts; webmail programs and paths outside stay closed | PASS | Virtual machine |
| CloudLinux Manager in xPanel WHM and for accounts, LVE limits, CageFS, PHP Selector | See 1.4.6 | |

## 1.4.4

Virtual machine: AlmaLinux 9.9, in the browser at 1440 by 800.

| Check | Result | Notes |
|---|---|---|
| File Manager: height of bars, rows and tree, sizes of text and icons, widths of columns | PASS | Measured in the browser and compared with the reference |
| A folder opened in the list and in the tree shows the sign of loading, then its contents | PASS | |
| New folder, delete to the trash, restore, Back, search | PASS | After a change the rows stay while the list is read again |
| Menu of the right mouse button for a file and for a folder; Leech Protection opens for that folder | PASS | |
| Dark mode; File Manager for an account inside the administration panel | PASS | |

## 1.4.3

| Check | Result | Notes |
|---|---|---|
| A login without the cookie for plugins gets it with the next page | PASS | Go test |

## 1.4.2

Virtual machine: AlmaLinux 9.9, SELinux enforcing, EasyApache 4 packages, software emulation.

| Check | Result | Notes |
|---|---|---|
| X Mail 1.0.4 with its own, unchanged installer; `xmail status` | PASS | Every line "ok" |
| X Mail is the default on the webmail page, opens, lists the mailbox, sends and receives with a 12 MB file | PASS | In the browser |
| Attachment of 24 MB downloaded in X Mail, checksum compared | PASS | Sent in parts by the agent |
| "webmail tools" and "Sign out" of X Mail lead to the webmail page and to the login page | PASS | In the browser |
| Scheduled and snoozed mail of X Mail | NOT RUN | The cron job is installed |
| Webmail page with the logos of X Mail and Roundcube, all icons | PASS | In the browser |
| Softaculous on the start page: scripts and categories in two rows | PASS | Compared with screenshots |
| CloudLinux | NOT RUN | Needs the key of the owner |

## 1.4.1

| Check | Result | Notes |
|---|---|---|
| LiteSpeed 6 as the web server: `/~user/` shows the list of files, PHP there runs as the account with its limits | PASS | Test server, settings tried by hand before the release; not on the domain of another account (404) |
| LiteSpeed: PHP of a website over HTTP and HTTPS runs as the account | PASS | Test server |
| Softaculous in the whole window, for accounts and in the administration, and the way back | PASS | Virtual machine, in the browser |
| Applications of Softaculous on the start page, with pictures; "WordPress Manager by Softaculous" at the side | PASS | In the browser |
| Pages of LiteSpeed and JetBackup 5 after the change of the host name plugins get | PASS | Answered with their page |
| CloudLinux | NOT RUN | Needs the key of the owner |

## 1.4.0

Virtual machine: AlmaLinux 9.9, SELinux enforcing, EasyApache 4 packages, software emulation. Fresh installation: container.

| Check | Result | Notes |
|---|---|---|
| Fresh installation: Apache alone on 80 and 443, no NGINX package | PASS | Every self-test, exit code 0 |
| Upgrade in the virtual machine with Apache alone | PASS | Local build |
| NGINX Manager: uninstall, install again | PASS | In the browser, with the live log; sites tested after each change |
| Apache alone: PHP as the account, HTTPS with the certificate of the panel, HTTP/2, `.htaccess`, hidden files, ACME, mail autoconfiguration, forged proxy headers | PASS | |
| List of files of a website without an index page | PASS | |
| CGI in `cgi-bin` as the account, SELinux enforcing | PASS | Can write in the website, not elsewhere in the home |
| phpMyAdmin: forms are accepted, forms from other websites are refused (403) | PASS | Ports 2083 and 2087 |
| Webmail: forms no longer end with 415 | PASS | Login page; sending mail was not repeated |
| Suspended website over HTTP and HTTPS, back after unsuspending | PASS | Apache alone |
| Menu: click on the open entry and on the logo loads the page again | PASS | In the browser |
| Menu: Ctrl+click | NOT RUN | The entries are normal links |
| Softaculous fetches its licence | PASS | |
| HTTPS with NGINX in front for a website without a certificate | NOT RUN | Port 443 opens with the first certificate, as before |
| PHP of LiteSpeed as the account | NOT RUN | Follows on the test server |
| CloudLinux | NOT RUN | Needs the key of the owner |

## 1.3.3

Virtual machine: AlmaLinux 9.9, SELinux enforcing, EasyApache 4 packages, software emulation.

| Check | Result | Notes |
|---|---|---|
| Root terminal after a login with the root password, also after a restart of both services | PASS | A login without the ticket is still asked (409) |
| Website of an account on the address of the server (`/~user/`) | PASS | Static page, PHP with the number of the account, unknown account 404, not on the domain of another account |
| Page of a plugin as high as its content | PASS | Real browser, LiteSpeed and JetBackup 5 pages |
| JetBackup 5.4.3: service, page of the administration | PASS | Up to its licence agreement, which the owner has to accept |
| JetBackup 5.4.3: page and API of an account | PASS | Requests like those of a browser |
| Backups and restores with JetBackup | NOT RUN | Needs the accepted agreement and a licence |
| Another web server takes the place of Apache and gives it back | PASS | With a stand-in service, in the steps of LiteSpeed's own script; EasyApache 4 rebuild in between |
| Apache that runs outside of its service | PASS | The service ends it and takes over |
| LiteSpeed itself switched on | NOT RUN | Follows on the test server |
| CloudLinux | NOT RUN | Needs the key of the owner |

## 1.3.2

| Check | Result | Notes |
|---|---|---|
| Fresh installation of 1.3.1 from the release with one command | PASS | AlmaLinux 9 container, EasyApache 4 profile, exit code 0, every self-test |
| LiteSpeed plugin 5.3.6 for the server administration | PASS | Virtual machine with SELinux: its own installer, menu picture, page, styles, scripts, installation form |
| Installation of the LiteSpeed web server, trial licence, switching from Apache | NOT RUN | The licence agreement has to be accepted by the owner first |
| CloudLinux | NOT RUN | Needs the key of the owner |

## 1.3.1

Virtual machine: AlmaLinux 9.9, SELinux enforcing, EasyApache 4 packages, software emulation.

| Check | Result | Notes |
|---|---|---|
| Upgrade 1.3.0 → 1.3.1 with live output | PASS | The first try failed: the file monitoring had used up all inotify watches, so Pure-FTPd did not restart. Fixed, then repeated |
| Terminal in both panels, requests like those of a browser | PASS | Suite `v10.sh`, section `terminal` |
| Softaculous page opens | PASS | It was refused before by SELinux |
| Softaculous licence | NOT RUN | No licence for the address of this machine |
| New EasyApache 4 page and the box for PHP extensions | PASS | Development mode; the installation of a chosen set on a server: NOT RUN |
| One-command installation from the release | PASS | See 1.3.2 |
| LiteSpeed, CloudLinux | NOT RUN | |

## 1.3.0

Test machine: AlmaLinux 9.9 in a systemd container on Docker (SELinux off, overlay file system), EasyApache 4 packages,
PHP 8.3 and 8.4, MariaDB 10.11. Then again in a virtual machine (AlmaLinux 9 cloud image in QEMU, software emulation) with SELinux enforcing
and an XFS root.

| Check | Result | Notes |
| --- | --- | --- |
| Unit tests, vet, translations | PASS | |
| New installation, full profile, self-test | PASS | Let's Encrypt for the host name cannot work there |
| Upgrade of an installed server | PASS | |
| End-to-end: `core.sh` | PASS | 131 checks; certificates issued by a local ACME server (Pebble) |
| End-to-end: `v10.sh`, `v11.sh`, `extra.sh` | PASS | After the scripts were brought up to date; PostgreSQL section NOT RUN (not installed) |
| phpMyAdmin and webmail with one click | PASS | Failed before: PHP of EasyApache does not open addresses |
| Softaculous: install, WordPress, backup, update, remove | PASS | With the compatibility layer |
| VM, SELinux enforcing: installation, self-test, restart | PASS | Corrected on 2026-12-25: the audit log did have denials (PHP `execmem`; the message bus and the pipes of the agent, which kept plugin pages from opening). Fixed in 1.3.1 |
| VM: `core.sh` | PASS | 127 checks; the 3 certificate checks need Pebble and were not run there. The relay check failed in the script and was repeated by hand: refused |
| VM: `accounts.sh` (disk quotas on XFS, move to `/home2` and back, rename) | FAIL | 99 passed, 4 failed: mail of accounts on `/home2` after its disk was replaced. Fixed; see the next row |
| VM: upgrade, then `accounts.sh` after the fix | PASS | 103 checks |
| VM: `apps.sh` | PASS | 80 checks; the first page of Mautic took longer than the 30 seconds of the check there |
| Archive made by a real server of another panel | NOT RUN | |
| LiteSpeed, CloudLinux | NOT RUN | Licence and a VPS with a snapshot |
| Mail to and from the internet, public DNS, Let's Encrypt | NOT RUN | Needs a public server |
| SFTP and S3 backup destinations | NOT RUN | |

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
| Reboot: services, disk quotas | PASS | All services active, XFS user quota accounting and enforcement on |
| End-to-end suites, run 1 (original scripts, all five) | FAIL | 497 passed, 97 failed, 1 skipped: `evidence/phase-0/run1.tsv` |
| End-to-end suites, run 2 (affected sections, corrected scripts) | FAIL | 209 passed, 37 failed: `evidence/phase-0/run2.tsv` |
| Screenshots from the installed panel | PASS | 22 images in `screenshots/phase-0/` |
| CloudLinux 9 / 10, AlmaLinux 10 in a VM | NOT RUN | CloudLinux needs a VPS |

**Phase 0 result: done.** Build and unit tests pass, and the list of what fails on AlmaLinux 9 is below.
Everything not listed passed in at least one run.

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

4. **PHP cannot write to website folders when SELinux is enforcing.** `public_html` of a new account
   gets `httpd_user_content_t` (read only) instead of `httpd_user_rw_content_t`. The rule the installer
   adds is right, but new accounts are not relabelled, and a plain `restorecon` skips this type because
   it is in `customizable_types`; it needs `restorecon -F`. A test script failed to write when enforcing
   and wrote when permissive. After `restorecon -RF /home/ab9`, MediaWiki, Grav and WonderCMS changed
   from HTTP 500 to 200, and Joomla from 504 to 200. Matomo answered 200, then 503: not explained yet.
5. **Mailing lists do not deliver.** SELinux stops `mlmmj-receive` (`postfix_pipe_t`) from reading
   `/var/spool/mlmmj` (`var_spool_t`). The message bounces.
6. **PostgreSQL password logins fail.** `pg_hba.conf` keeps the distribution's `ident` method for
   127.0.0.1 and ::1.
7. **The WAF is never active.** The ModSecurity packages are not installed. The panel says so and saves
   the setting. AppStream and EPEL have `mod_security`, `mod_security_crs`, `nginx-mod-modsecurity`.
8. **DNS cluster settings are not applied.** `ClusterConfPath` in `internal/agent/clusterx.go:30` is the
   Debian path `/etc/powerdns/pdns.d/`; AlmaLinux uses `/etc/pdns/`.
9. **Calendars and contacts are not available.** Radicale is not installed on AlmaLinux.
10. **Other SELinux denials:** Postfix `smtpd` cannot map `/etc/aliases.lmdb`; Apache cannot map the custom
    error pages in `/var/lib/bpanel/webx`. The effect on users was not tested.
11. **The real-time malware scanner falls behind.** After the app installs it had dropped 21,336 files from
    its queue and kept the agent at about 180 % CPU. Measure again on a VPS; emulation makes it worse.

### Failures that are not panel defects

| Checks | Cause |
| --- | --- |
| Relay and ban checks, run 1 | The "outside" address was on `lo`, which is local for Postfix and fail2ban. A client in its own network namespace gets `554 Relay access denied`, and is banned after repeated failures |
| Plugins, WHMCS, Node.js, dedicated IP, PHP extensions, account limits, account import, run 1 | Test files or Node.js missing, Ubuntu paths, or a check that did not wait. All pass in run 2 |
| PHP settings, run 2 | The test asked for a version the account does not use. Fixed, all 4 checks pass |
| AutoSSL, run 2 | The test CA had restarted and lost its accounts. Passed in run 1 |
| Git clone over HTTPS | BLOCKED by the test network's proxy certificate |
| Drupal, Nextcloud, MediaWiki, DokuWiki, Mautic, Omeka S: `agent_timeout` | The install passed the 2 minute limit on the emulated CPU. Repeat on a VPS |

Earlier findings (IPv6, AlmaLinux 10, CloudLinux) are in `phase-0-handoff.md`.
