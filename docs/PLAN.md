# Smart Panel: build plan for Claude Code

Date: 2026-12-23. Owner: Shoaib Manzoor (XMart Host).

## 0. What to build

Smart Panel is a web hosting control panel for the owner's own servers. It must feel and work like cPanel/WHM: the same kind of layout and menus, the same ports, the same paths on disk and the same command names. Third-party installers written for cPanel should then run on it with as little extra work as possible.

It starts from an existing open source panel, BPanel (Apache-2.0, Go + SvelteKit), and adds:

1. New name and branding: Smart Panel.
2. EasyApache 4 (EA4) packages from cPanel's repository for Apache and PHP, with an EA4 screen in the admin panel.
3. A cPanel compatibility layer (paths, commands, API).
4. LiteSpeed Enterprise, Softaculous and CloudLinux support.
5. Its own GitHub repository, `smart-panel`, and a one-command install.

First use is one small test VPS. No client data goes on it.

### Rules for you, Claude Code

- Reply to the owner in Roman Urdu (Latin script), short and direct. Code, comments and docs are in English.
- Build real, working features. No demo screens, no simulated output, no hardcoded success. If something is not done, the UI must not pretend it is.
- Report results honestly. Use only: PASS, FAIL, BLOCKED (say what blocks it), NOT RUN. Never call something tested because it compiled.
- Stay inside this plan. Ask before adding features that are not here.
- Make small, targeted commits. Do not rewrite BPanel code that already works.
- Finish a phase and meet its pass conditions before starting the next one.
- Never put passwords, tokens or licence keys in the repository, logs or screenshots.
- Work only on containers or the test VPS. Never touch the owner's live cPanel servers.

### Decisions already made by the owner

These are the owner's statements. They were not independently checked while writing this plan.

| Decision | Status |
| --- | --- |
| Product name is "Smart Panel" | Decided |
| Base is BPanel | Decided |
| EA4 packages come from cPanel's own repository | Decided. The owner says he has spoken to them and may use it. Keep the written confirmation on file |
| Building a cPanel-like panel is legally fine | The owner says his lawyer confirmed it |
| Use is private, one test VPS for now | Decided |

### Hard limits

- Do not use the names or logos "cPanel", "WHM" or "WebHost Manager" in the UI, logo, page titles or marketing text. Compatibility paths, command names and technical docs may contain them where software needs them.
- Do not copy cPanel's code, templates, icons, images, CSS or text. Do not decompile it or read its program files. Write everything from public documentation, from observing what installers ask for and, by owner decision of 2026-12-23, from using the web interface of a WHM reference server that the owner names and has a snapshot of (rules in `CLAUDE.md`).
- cPanel's `Cpanel::*` Perl modules are not part of the EA4 packages and are not ours to copy.
- Do not bypass or fake any licence check of LiteSpeed, Softaculous, CloudLinux or ionCube.

## 1. Research results

### 1.1 Verified by reading source or documentation

| Fact | Source |
| --- | --- |
| BPanel is Apache-2.0. Version 1.2.1, commit `54d8c3c79b8aec0a45b6f08f8480660e3062a97d`, one author, 13 commits, last commit 2026-10-11 | [repo](https://github.com/cumabozkurt/bpanel) |
| BPanel uses ports 2083 (user), 2087 (admin), 2096 (webmail) | BPanel README |
| BPanel's end-to-end tests ran only in an Ubuntu 24.04 container. AlmaLinux 9 and a real VPS are untested | BPanel README, "Known limitations" |
| BPanel on AlmaLinux uses distribution and Remi PHP. Apache listens on 127.0.0.1:8080 behind Nginx | `internal/distro/distro.go`, `templates/apache/apache-vhost.conf.tmpl` |
| BPanel imports `cpmove` archives and ships an example WHMCS module. API tokens cannot terminate accounts | `docs/migration.md`, `docs/integrations/whmcs.md` |
| BPanel plugins cannot run code on the server, so they cannot host Softaculous | `docs/plugins.md` |
| EA4 repo file: `https://securedownloads.cpanel.net/EA4/EA4.repo` | [cPanel support](https://support.cpanel.net/hc/en-us/articles/4414098040855-How-to-install-EasyApache-4-repository) |
| cPanel supports EA4 only on servers running cPanel & WHM | [EA4 introduction](https://docs.cpanel.net/ea4/basics/introduction-to-easyapache-4) |
| EA4 package sources are public | [CpanelInc on GitHub](https://github.com/CpanelInc) |
| Softaculous `install.sh` finds a panel by checking for folders. For cPanel it checks `/usr/local/cpanel/whostmgr`, downloads `install.inc` and runs it with `/usr/local/cpanel/3rdparty/bin/php` | [install.sh](https://files.softaculous.com/install.sh) |
| Softaculous has an official package for custom panels | [custom integration](https://www.softaculous.com/docs/developers/custom-integration/) |
| CloudLinux has an official custom panel interface, configured in `/opt/cpvendor/etc/integration.ini` | [control panel integration](https://docs.cloudlinux.com/cloudlinuxos/control_panel_integration/) |
| CloudLinux `cldeploy` detects panels itself and supports cPanel with EA4 | [conversion order](https://cloudlinux.zendesk.com/hc/en-us/articles/4415509582994-Recommended-CloudLinux-control-panel-conversion-order) |
| LiteSpeed Enterprise installs without a panel (option "None") and reads the Apache configuration | [standalone install](https://docs.litespeedtech.com/lsws/standalone/) |

### 1.2 The main technical finding: two EA4 packages need cPanel itself

The Apache and PHP packages are ordinary RPMs. The two glue packages are not:

- `ea-cpanel-tools` requires `/usr/local/cpanel/3rdparty/bin/perl`, and its scripts load `Cpanel::*` modules.
- `ea-apache24-config` and `ea-apache24-config-runtime` install package-manager hooks. The hooks load `Cpanel::*` modules or call `/usr/local/cpanel/scripts/rebuildhttpdconf`, `update_apachectl` and `restartsrv_httpd`.

`ea-apache24` requires `ea-apache24-config`, so a plain `dnf install ea-apache24` will either fail or leave broken hooks. Phase 2 solves this with our own replacement package.

### 1.3 Not verified. Find out by testing

- Which cPanel commands, files and API calls Softaculous' `install.inc` needs after detection. It has not been examined.
- Whether CloudLinux prefers `integration.ini` or the cPanel folders when both exist.
- Whether EA4 packages install cleanly from cPanel's repository on a server without cPanel, once the glue packages are replaced.
- Whether BPanel installs correctly on AlmaLinux 9 with SELinux enforcing.

## 2. Repository

- Name: `smart-panel`, in the owner's GitHub account. Use his logged-in `gh`. If you have no access, prepare everything locally and give him the exact commands.
- Do not use GitHub's Fork button. A fork of a public repository cannot be made private. Create a new empty repository and push the imported code to it.
- The owner will switch it to private later. Before the first push, ask him once whether to create it as private from the start.
- Import BPanel at the commit in section 1.1 as the first commit, unchanged, tagged `upstream-bpanel-1.2.1`. Keep an `upstream` remote.
- Keep BPanel's `LICENSE` and the attribution in `NOTICE`. Add a line that Smart Panel is a modified version. Apache-2.0 requires this.
- Save this file as `docs/PLAN.md`. Add a short `CLAUDE.md` with the rules from section 0, the build and test commands, and the current phase.
- Never commit `node_modules`, build output outside the embedded UI folder, licence keys or private signing keys.

## 3. Target design

### 3.1 Platforms

| Platform | Priority |
| --- | --- |
| AlmaLinux 9 | Required. Main target. Every phase must pass here |
| AlmaLinux 10 | Required (owner decision, 2026-12-23) |
| CloudLinux 9, converted from AlmaLinux 9 | Required. Phase 6 |
| CloudLinux 10, converted from AlmaLinux 10 | Required (owner decision, 2026-12-23). Phase 6 |
| Ubuntu 24.04 | Keep BPanel's existing support working. EA4 on Ubuntu comes after phase 7, if the owner asks |

### 3.2 Web stack

| Mode | Ports 80/443 | PHP |
| --- | --- | --- |
| `apache` (default) | EA4 Apache | EA4 PHP-FPM, one pool per account |
| `litespeed` | LiteSpeed Enterprise, reading the same Apache config | `lsphp` from EA4 `ea-phpNN-php-litespeed`, running as the account user |

Nginx is removed from the site path on AlmaLinux. BPanel uses Nginx for more than proxying, so list everything it does before removing it and rebuild each item in Apache: TLS, HTTP/2, HTTP to HTTPS redirect, ACME challenge, suspended page, static files, caching, redirects, hotlink protection, directory privacy, IP blocking, error pages, WAF, Node/Python/Ruby app proxying and logs. Start with `templates/nginx/`, `internal/webx/render.go` and `internal/agent/web.go`.

### 3.3 Paths

Use EA4's own layout:

| Item | Path |
| --- | --- |
| Main Apache config | `/etc/apache2/conf/httpd.conf` |
| Config includes | `/etc/apache2/conf.d/`, `/etc/apache2/conf.d/includes/`, `/etc/apache2/conf.d/userdata/` |
| Modules config | `/etc/apache2/conf.modules.d/` |
| Domain logs | `/etc/apache2/logs/domlogs` |
| EA4 paths file | `/etc/cpanel/ea4/paths.conf` |
| Older Apache paths | `/usr/local/apache/...` as symlinks to the above |
| Apache user | `nobody` |
| PHP | `/opt/cpanel/ea-phpNN/root/` |
| Account home | `/home/USER`, document root `public_html` |
| Smart Panel's own files | `/etc/smartpanel`, `/var/lib/smartpanel`, `/usr/local/smartpanel`, `/var/log/smartpanel` |

`/usr/local/cpanel` and `/var/cpanel` contain only the compatibility layer.

### 3.4 Security model to keep

BPanel separates an unprivileged API from a root agent that accepts only fixed, typed actions. Keep this. Every compatibility command must go through the same agent actions and permission checks. Do not add a general "run this command as root" action.

## 4. Phases

### Phase 0: baseline

1. Import the code (section 2). Build it. Run `make vet test` and `make test-installer`.
2. Check your environment: Go 1.27 or newer, Node 20 or newer, pnpm 10, Podman or Docker, privileged systemd containers, network access to the hosts in section 6.
3. Write a `Containerfile.almalinux9` next to `test/e2e/Containerfile.ubuntu`.
4. Install unmodified BPanel in the AlmaLinux 9 container and run its end-to-end suites. Record every failure.

**Pass:** build and unit tests pass, and a written list shows what works and what fails on AlmaLinux 9.

### Phase 1: Smart Panel base

1. Rename everywhere: Go module path, binaries, systemd units, system user, folders, environment variables, headers, config comments, UI text, docs, logo, favicon. About 390 files mention the old name. Keep `LICENSE`, `NOTICE` and the upstream links.
2. Draw a new, original logo and icon set.
3. English is the default language. Leave the Turkish translation in place.
4. Fix the AlmaLinux 9 failures from phase 0.
5. Make sure no request goes to `bozkurtpanel.com` or the upstream releases. Generate a new release signing key for Smart Panel. The private key stays with the owner, outside the repository.

**Pass, on AlmaLinux 9:** fresh install, admin login, create package, create account, user login, website loads, PHP version change, database with phpMyAdmin, mailbox sends and receives locally, DNS answers, SSL issued by a local test ACME server, backup and restore, suspend, unsuspend and terminate.

### Phase 2: EasyApache 4

**2a. Replacement glue package.** Build an RPM, `smartpanel-ea4-config`, that:

- has versioned `Provides` for `ea-apache24-config`, `ea-apache24-config-runtime` and `ea-cpanel-tools`, high enough for the EA4 dependencies;
- installs our own `httpd.conf` generator, `paths.conf`, log rotation, default error pages and the symlinks in section 3.3;
- installs our own hooks under `/etc/dnf/universal-hooks/` that rebuild the config, run a syntax check, and reload Apache and PHP-FPM only if the check passes.

Exclude the three original packages in the EA4 repo file, so an update never brings them in. Allow only `ea-*` packages from that repository.

**2b. Platform layer.** Change `internal/distro/distro.go` and its callers so PHP versions, packages, units, pool folders and sockets come from EA4 on AlmaLinux. Remove Remi and the distribution's `httpd` there. Read the real unit names and file paths from the installed packages, not from memory.

**2c. Apache in front.** Apply section 3.2.

**2d. EasyApache 4 screen (admin).** Same flow as administrators know from WHM, with our own design:

- Current profile, list of available profiles, "Customize", "Convert profile", save and export as JSON
- Customize steps: Apache MPM, Apache modules, PHP versions, PHP extensions, additional packages, review
- Resolve dependencies and conflicts with `dnf` before anything is installed, and show exactly what will be added and removed
- Provision as a background job with a live log. On failure, show the real error and keep the working configuration
- List packages from the repository at run time, never from a hardcoded list

Also add MultiPHP Manager (version per domain, system default, PHP-FPM on/off) and MultiPHP INI Editor (basic and editor modes), for both admin and user where it applies.

**2e. Updates.** Keep the owner's main reason for using cPanel's repository: `dnf upgrade` must update Apache and PHP without manual work, and sites must still load afterwards.

**Pass:** two PHP versions run on two domains at once. An extension and an Apache module can be added and removed from the UI. A broken profile does not take sites down. A full `dnf upgrade` leaves all sites working. All phase 1 checks still pass.

### Phase 3: LiteSpeed Enterprise

1. Admin screen to install LiteSpeed with a licence or trial key entered by the owner. It runs LiteSpeed's standard installer with panel "None" and user `nobody`.
2. Set: load Apache configuration, path `/etc/apache2/conf/httpd.conf`, port offset, PHP suEXEC on, `.htaccess` overrides.
3. Map each EA4 PHP version to its `lsphp`.
4. Test first on a port offset. Then a "Switch to LiteSpeed" button and a "Switch to Apache" button. If LiteSpeed fails its health check, go back to Apache automatically.
5. Creating, changing or deleting a domain must reload whichever server is active.

**Pass:** WordPress with the LiteSpeed Cache plugin works, `.htaccess` rules work, PHP runs as the account user, switching both ways works, a new domain works without manual steps.

### Phase 4: compatibility layer

Deliver it as a separate RPM, `smartpanel-compat`, that can be switched on and off with `smartpanel compat on|off|status`.

| Path or command | What it does |
| --- | --- |
| `/usr/local/cpanel/whostmgr/` with `docroot/cgi/` | Folder that installers check, and place for admin plugins |
| `/usr/local/cpanel/version` | A version string that installers can compare. Document that it is a compatibility level |
| `/usr/local/cpanel/3rdparty/bin/php` | Dedicated PHP CLI with the ionCube loader |
| `/usr/local/cpanel/3rdparty/bin/perl` | Wrapper to system Perl |
| `/usr/local/cpanel/php/cpanel.php` | Our own class with the documented LiveAPI methods: `uapi`, `api2`, `header`, `footer`, `end` |
| `/usr/local/cpanel/base/frontend/jupiter/` | Place for user plugins, with only our files in it |
| `/usr/local/cpanel/bin/register_appconfig`, `unregister_appconfig`, `show_appconfig`, `is_registered_with_appconfig` | Read `.conf` files, store them in `/var/cpanel/apps/`, add the plugin to the Smart Panel menu |
| `/usr/local/cpanel/scripts/install_plugin`, `uninstall_plugin` | User plugin packages |
| `/usr/local/cpanel/scripts/rebuildhttpdconf`, `restartsrv_httpd`, `restartsrv_apache_php_fpm`, `update_apachectl` | Call our own generator and service actions |
| `/scripts` | Symlink to `/usr/local/cpanel/scripts` |
| `whmapi1` | Root only. Documented WHM API 1 functions, JSON and YAML output |
| `uapi` | Runs as the account user, or as root with `--user` |
| `https://HOST:2087/json-api/` | Same functions over HTTPS with `Authorization: whm USER:TOKEN` |
| `https://HOST:2083/execute/` | UAPI over HTTPS with an account token |
| `/var/cpanel/users/USER`, `/etc/userdomains`, `/etc/trueuserdomains`, `/etc/trueuserowners`, `/var/cpanel/userdata/` | Generated from Smart Panel's database on every account or domain change. Never read back as input |

First API functions to build:

- WHM: `version`, `listaccts`, `accountsummary`, `createacct`, `suspendacct`, `unsuspendacct`, `removeacct`, `changepackage`, `passwd`, `listpkgs`, `domainuserdata`, `create_user_session`, `php_get_installed_versions`, `php_get_vhost_versions`, `php_set_vhost_versions`
- UAPI: `DomainInfo::list_domains`, `DomainInfo::domains_data`, `Mysql::create_database`, `create_user`, `set_privileges_on_database`, `delete_database`, `delete_user`, `list_databases`, `get_restrictions`, `Quota::get_quota_info`, `Variables::get_user_information`, plus the cron functions that installers use

Method for the rest:

1. Log every compatibility call: time, caller, function, arguments with secrets removed, result.
2. An unknown function returns a proper API error with its name and is logged. It never returns success.
3. Run a real installer, read the log, build only what is missing, repeat.

`removeacct` needs its own token permission, off by default. A plugin's PHP and CGI must run as the right user: root only for registered admin plugins, the account user for user plugins.

**Pass:** automated tests compare each function with the documented output format. A small test plugin that we write registers, appears in the menu, opens, makes an API call and unregisters.

### Phase 5: Softaculous

1. **First attempt:** compatibility layer on, then the vendor's normal cPanel install commands, unchanged:

   ```bash
   wget -N https://files.softaculous.com/install.sh && chmod 755 install.sh && ./install.sh
   ```

2. Use the call log to add what is missing. Do not edit Softaculous' files.
3. **Fallback:** if step 1 needs cPanel internals that are not publicly documented, use the official custom package. Install it to `/usr/local/softaculous` and write `universal.php` and `softpanel.php` against Smart Panel. The class needs `userdata`, `domainroots`, `dbhost`, `maxdb`, `dbsused`, `dbname`, `dbuser`, `dbexists`, `dbuserexists`, `createdb`, `deldb`, `spaceremain`, `addcron` and `delcron`. Wrap it in one button and one command: `smartpanel install softaculous`.
4. Tell the owner which way worked, and why.

**Pass:** a normal user installs WordPress from inside Smart Panel, logs in to it, updates it, backs it up and removes it. Files belong to the account user. Vendor updates still work.

### Phase 6: CloudLinux

Take a VPS snapshot first. This phase changes the kernel and packages.

1. Write `/opt/cpvendor/etc/integration.ini` and the scripts `panel_info`, `db_info`, `packages`, `users`, `domains`, `resellers`, `admins`, `php`. Every script returns `{"data": ..., "metadata": {"result": "ok"}}`.
2. Call the CloudLinux hooks in `/usr/share/cloudlinux/hooks/` when users, domains or packages change. For user deletion call both the `pre` and the `post` hook.
3. Embed LVE Manager for admin, reseller and user, using the `[lvemanager_config]` section.
4. **Detection test, on a snapshot:** run `cldetect --detect-cp` with the compatibility layer on and off, and record both results.
   - If CloudLinux sees a custom panel in both cases, continue.
   - If it sees cPanel, convert with the layer off. Then find out whether it can be turned on again safely. If not, tell the owner to choose, and offer the Softaculous fallback, which does not need the layer.
5. Install CloudLinux's Apache modules for EA4 only from CloudLinux's own repository and documentation.
6. Turn off BPanel's own cgroup limits when LVE is active, so two systems do not limit the same account.

**Pass:** CloudLinux's own check tools report no integration errors. LVE limits apply to a test account under load. CageFS isolates two accounts from each other. PHP Selector works. New accounts get limits automatically. LiteSpeed still works.

### Phase 7: interface and release

1. **User panel:** left menu, search, tool groups (Email, Files, Databases, Domains, Metrics, Security, Software, Advanced, Preferences) and a statistics sidebar.
2. **Admin panel:** searchable left menu with the groups a WHM administrator expects, including Server Configuration, Networking, Security, Accounts, Packages, DNS, SQL Services, IP Functions, Software, Email, System Health, Backup and Plugins.
3. Same positions and tool names where the names are ordinary words ("File Manager", "Zone Editor"). All icons, colours, styles and texts are our own.
4. Test at 1440, 768 and 390 pixels wide, in light and dark mode.
5. Installer, updater and uninstaller (section 5), user docs and a release.

**Pass:** all earlier pass conditions run again on a fresh server from the published release.

**Before any client site goes on it:** an independent security review of the root agent, the compatibility commands and the plugin runner. The owner decides when.

## 5. One-command install

Public repository:

```bash
curl -fsSL https://raw.githubusercontent.com/OWNER/smart-panel/main/installer/install.sh | sudo bash
```

Private repository, with a fine-grained GitHub token that can only read this repository's contents. `GH_TOKEN` is set in the shell first:

```bash
curl -fsSL -H "Authorization: Bearer $GH_TOKEN" -H "Accept: application/vnd.github.raw" https://api.github.com/repos/OWNER/smart-panel/contents/installer/install.sh | sudo -E bash
```

The installer must:

- replace `OWNER` in the docs with the real account name;
- download release files through the GitHub API when `GH_TOKEN` is set, and never store the token;
- check the operating system, CPU, RAM, disk, hostname, free ports and that no other panel is installed;
- set up everything through phase 4 with no manual step afterwards: EA4 repo, Apache, PHP, MariaDB, mail, DNS, FTP, firewall, SSL, panel and compatibility layer;
- verify the release signature;
- be safe to run again after an interruption;
- accept `--hostname`, `--email`, `--profile` and `--yes`;
- end with the login addresses and a one-time admin login.

LiteSpeed, Softaculous and CloudLinux are not installed by default because they need licences. Each has its own button and command: `smartpanel install litespeed|softaculous|cloudlinux`.

Also provide `smartpanel update`, with an automatic return to the previous version if the health check fails, and `smartpanel uninstall`.

## 6. Testing in your own environment

Use privileged systemd containers. Ubuntu is fine as the host, but the tests must run inside an AlmaLinux 9 container.

Hosts you need: `github.com`, `api.github.com`, `proxy.golang.org`, `sum.golang.org`, `registry.npmjs.org`, a container registry, AlmaLinux and EPEL mirrors, `securedownloads.cpanel.net`, `files.softaculous.com`, `api.softaculous.com`, `www.litespeedtech.com`, `rpms.litespeedtech.com`, `repo.cloudlinux.com`, `downloads.ioncube.com`. If one is blocked, tell the owner which one so he can allow it. Do not use an unofficial mirror.

| Test | Your container | Test VPS |
| --- | --- | --- |
| Build, unit tests, installer | Yes | Yes |
| Apache, PHP, EA4 screen, databases, accounts | Yes | Yes |
| Local mail, DNS, SSL with a test ACME server | Yes | Yes |
| Compatibility commands and API | Yes | Yes |
| SELinux enforcing, disk quotas | No | Yes |
| Real SSL, outside mail on port 25, public DNS | No | Yes |
| LiteSpeed, Softaculous | Only if the licence or trial works there | Yes |
| CloudLinux kernel, LVE, CageFS | No | Yes |

Test VPS: KVM, clean AlmaLinux 9, 2 vCPU, 4 GB RAM, 40 GB disk or more, a test domain whose DNS can be changed, and snapshots. The owner gives access when a phase needs it.

### Screenshots

After each phase, take screenshots with Playwright from the **real installed panel**, not from `make dev`, which uses a mock agent. Save them in `docs/screenshots/phase-N/`. Cover login, both dashboards, every new screen, one success state and one real error state. Hide passwords and tokens.

### Report after each phase

Send the owner, in Roman Urdu:

1. What now works
2. A table: check, PASS / FAIL / BLOCKED / NOT RUN, evidence (command output or screenshot)
3. Problems found, and what you need from him
4. The next step

Keep the same table in `docs/test-report.md`.

## 7. Risks

| Risk | What to do |
| --- | --- |
| cPanel changes EA4 packages or restricts the repository | Keep the last working package set. The sources are public, so building our own repository is the fallback |
| An EA4 update brings back the original glue packages | Excludes in the repo file, plus an automated upgrade test |
| Softaculous needs undocumented cPanel internals | Official custom package (phase 5, step 3) |
| CloudLinux mistakes Smart Panel for cPanel | Detection test on a snapshot (phase 6, step 4) |
| A vendor refuses support for the compatibility layer | Use that vendor's official custom panel method |
| BPanel is new and had one developer | Phase 0 baseline, own tests, security review before clients |
| Removing Nginx breaks existing features | Feature list and test for each item before removal (section 3.2) |

## 8. Start here

1. Read this whole file.
2. Do phase 0 only.
3. Send the phase 0 report, the list of blocked hosts and any questions.
4. Continue to phase 1 when phase 0 passes. Stop and ask only if a decision is the owner's, something needs a licence or VPS access, or a pass condition cannot be met.
