# Functions of xPanel

Everything in the menus of both panels, and what is not there. "Who" says who sees the entry; a reseller also needs the
privilege for it. The functions below exist in the panel; which of them were tried on a real server is in the test notes.

## Not there

| Function | State | Reason |
|---|---|---|
| Mailbox format conversion | missing | Mailboxes are always Maildir. Quotas, virus scan, backups and the file manager rely on it. |
| Marketplace, certificate shop | missing | They need contracts with the companies that sell these products. |
| Passenger, mod_lsapi, suPHP, mod_ruid2 | missing | The packages are licensed for another panel, or unsafe. |
| Website toolkits with a licence of their own | missing | The app installer covers installation, updates and removal. |
| Copying mailing lists, mail filters, autoresponders, PostgreSQL from another server | missing | Transfers copy files, MariaDB/MySQL databases, mail, DNS, cron and certificates. |
| Limits for memory, processes and I/O per account | partly | cgroup limits exist; a cage per account comes with CloudLinux. |
| LiteSpeed, CloudLinux | not tried | They need a licence and a test server with a snapshot. |

## Server administration

### Server Configuration

| Function | Page | Who |
|---|---|---|
| Basic Server Setup | `/settings` | root |
| My Nameservers | `/my-nameservers` | reseller |
| Change Root Password | `/root-password` | root |
| Servers | `/servers` | root |
| Integrations | `/integrations` | root, reseller |
| Configure Cron Jobs | `/cron-times` | root |
| Initial Quota Setup | `/quota-setup` | root |
| Server Profile | `/server-profile` | root |
| Server Time | `/time` | root |
| Statistics Software Configuration | `/stats-config` | root |
| Terminal | `/terminal` | root |
| Tweak Settings | `/tweak-settings` | root |
| Update Preferences | `/update-prefs` | root |

### Support

| Function | Page | Who |
|---|---|---|
| Create Support Ticket | `/support/ticket` | root |
| Grant Support Access | `/support/access` | root |
| Support Center | `/support/center` | root |

### Networking Setup

| Function | Page | Who |
|---|---|---|
| Change Hostname | `/hostname` | root |
| Resolver Configuration | `/resolver` | root |

### Security Center

| Function | Page | Who |
|---|---|---|
| Apache mod_userdir Tweak | `/mod-userdir` | root |
| SMTP Restrictions | `/host/smtp_restrict` | root |
| Compiler Access | `/host/compilers` | root |
| Configure Security Policies | `/security-policies` | root |
| Brute-Force Protection | `/brute-force` | root |
| Host Access Control | `/host-access` | root |
| Manage External Authentications | `/external-auth` | root |
| Manage root's SSH Keys | `/root-keys` | root |
| Manage Wheel Group Users | `/wheel` | root |
| ModSecurity Configuration | `/modsecurity-configuration` | root |
| ModSecurity Tools | `/modsecurity-tools` | root |
| ModSecurity Vendors | `/modsecurity-vendors` | root |
| Password Strength Configuration | `/password-strength` | root |
| Security Advisor | `/security-advisor` | root |
| Security Questions | `/security-questions` | root, reseller |
| Shell Fork Bomb Protection | `/host/forkbomb` | root |
| SSH Password Authentication | `/host/ssh_password` | root |
| Traceroute Enable/Disable | `/host/traceroute` | root |
| Two-Factor Authentication | `/security` | root, reseller |
| Firewall | `/firewall` | root |
| xPanel Shield | `/shield` | root, reseller |
| Security Events | `/events` | root, reseller |
| Audit Log | `/audit` | root |

### Server Contacts

| Function | Page | Who |
|---|---|---|
| Contact Manager | `/contact-manager` | root |
| Edit System Mail Preferences | `/system-mail` | root |
| Alerts & Incidents | `/alerts` | root |
| Webhooks | `/webhooks` | root |

### Resellers

| Function | Page | Who |
|---|---|---|
| Change Ownership of an Account | `/modify-account?for=owner` | root, reseller |
| Change Ownership of Multiple Accounts | `/multi-fn/owner` | root, reseller |
| Edit Reseller Nameservers and Privileges | `/edit-reseller` | root, reseller |
| Email All Resellers | `/announce?to=resellers` | root, reseller |
| Manage Reseller’s IP Delegation | `/resellers/ips` | root, reseller |
| Manage Reseller’s Shared IP | `/resellers/shared-ip` | root, reseller |
| Reseller Center | `/resellers/center` | root, reseller |
| Reset Resellers | `/resellers/reset` | root, reseller |
| Show Reseller Accounts | `/resellers/accounts` | root, reseller |
| View Reseller Usage and Manage Account Status | `/resellers/usage` | root, reseller |

### Service Configuration

| Function | Page | Who |
|---|---|---|
| Apache Configuration | `/apache-config` | root, reseller |
| Log Rotation Configuration | `/service-config/logs` | root, reseller |
| Web Disk Configuration | `/service-config/webdisk` | root, reseller |
| Web Services Configuration | `/service-config/webservices` | root, reseller |
| Exim Configuration Manager (Postfix) | `/mail-config` | root, reseller |
| FTP Server Configuration | `/service-config/ftp` | root, reseller |
| FTP Server Selection | `/service-choice/ftp` | root, reseller |
| Mailserver Configuration | `/service-config/mailbox` | root, reseller |
| Manage Service SSL Certificates | `/service-certs` | root, reseller |
| Nameserver Selection | `/service-choice/dns` | root, reseller |
| Service Manager | `/services` | root, reseller |

### Locales

| Function | Page | Who |
|---|---|---|
| Configure Application Locales | `/locales/configure` | root, reseller |
| Copy a Locale | `/locales/copy` | root, reseller |
| Delete a Locale | `/locales/delete` | root, reseller |
| Edit a Locale | `/locales/edit` | root, reseller |
| Locale XML Download | `/locales/download` | root, reseller |
| Locale XML Upload | `/locales/upload` | root, reseller |
| View Available Locales | `/locales/view` | root, reseller |

### Backup

| Function | Page | Who |
|---|---|---|
| Backup Configuration | `/backups` | root, reseller |
| Backup Restoration | `/backup-restoration` | root, reseller |
| Backup User Selection | `/backup-users` | root, reseller |
| File and Directory Restoration | `/for/filerestore` | root, reseller |

### Clusters

| Function | Page | Who |
|---|---|---|
| Configuration Cluster | `/config-cluster` | root |
| DNS Cluster | `/dns-cluster` | root, reseller |

### System Reboot

| Function | Page | Who |
|---|---|---|
| Forceful Server Reboot | `/reboot?force=1` | root, reseller |
| Graceful Server Reboot | `/reboot` | root, reseller |

### Server Status

| Function | Page | Who |
|---|---|---|
| Apache Status | `/apache-status` | root |
| Daily Process Log | `/process-log` | root, reseller |
| Server Information | `/server` | root |
| Service Status | `/service-status` | root, reseller |
| Task Queue Monitor | `/task-queue` | root, reseller |
| Monitoring & Health | `/monitoring` | root |

### Account Information

| Function | Page | Who |
|---|---|---|
| Manage Account Enhancements | `/account-enhancements` | root |
| List Accounts | `/accounts` | root, reseller |
| List Parked Domains | `/list/parked` | root, reseller |
| List Subdomains | `/list/subdomains` | root, reseller |
| List Suspended Accounts | `/list/suspended` | root, reseller |
| Show Accounts Over Quota | `/list/over-quota` | root, reseller |
| View Bandwidth Usage | `/bandwidth` | root, reseller |

### Account Functions

| Function | Page | Who |
|---|---|---|
| Change Site's IP Address | `/account-fn/ip` | root |
| Create a New Account | `/accounts/new` | root, reseller |
| Email All Users | `/announce?to=users` | root |
| Force Password Change | `/force-password` | root, reseller |
| Limit Bandwidth Usage | `/account-fn/bandwidth` | root, reseller |
| Manage Account Suspension | `/account-fn/suspension` | root, reseller |
| Manage Demo Mode | `/account-fn/demo` | root, reseller |
| Manage Shell Access | `/shell-access` | root, reseller |
| Modify an Account | `/modify-account` | root, reseller |
| Password Modification | `/account-fn/password` | root, reseller |
| Quota Modification | `/account-fn/quota` | root, reseller |
| Raw Access Logs | `/for/access` | root, reseller |
| Raw FTP Log Download | `/ftp-log` | root |
| Rearrange an Account | `/account-fn/rearrange` | root |
| Reset Account Bandwidth Limit | `/reset-bandwidth` | root, reseller |
| Terminate Accounts | `/terminate` | root, reseller |
| Unsuspend Bandwidth Exceeders | `/bandwidth-exceeders` | root |
| Upgrade/Downgrade an Account | `/account-fn/package` | root, reseller |
| Web Log Retention | `/log-retention` | root |
| Web Template Editor | `/web-templates` | root |

### Multi Account Functions

| Function | Page | Who |
|---|---|---|
| Change Multiple Sites' IP Addresses | `/multi-fn/ip` | root, reseller |
| Modify/Upgrade Multiple Accounts | `/multi-fn/package` | root, reseller |

### Transfers

| Function | Page | Who |
|---|---|---|
| Convert Addon Domain to Account | `/convert-addon` | root |
| Review Transfers and Restores | `/transfer-review` | root |
| Transfer or Restore an Account | `/transfer-restore` | root |
| Transfer Tool | `/transfer` | root |

### Themes

| Function | Page | Who |
|---|---|---|
| Theme Manager | `/themes` | root, reseller |

### Packages

| Function | Page | Who |
|---|---|---|
| Add a Package | `/packages/add` | root, reseller |
| Delete a Package | `/packages/delete` | root, reseller |
| Edit a Package | `/packages` | root, reseller |
| Feature Manager | `/feature-manager` | root, reseller |
| Resource Limits | `/limits` | root, reseller |

### DNS Functions

| Function | Page | Who |
|---|---|---|
| Add a DNS Zone | `/dns-tasks/add` | root |
| Add an A Entry for Your Hostname | `/dns-tasks/hostname` | root |
| Delete a DNS Zone | `/dns-zones?delete=1` | root |
| DNS Zone Manager | `/dns-zones` | root, reseller |
| Edit Zone Templates | `/dns-tasks/template` | root |
| Email DNS Record Manager | `/email-dns` | root |
| Email Routing Configuration | `/for/routing` | root, reseller |
| Enable DKIM/SPF Globally | `/dns-tasks/mail-auth` | root |
| Nameserver Record Report | `/dns-tasks/nameservers` | root |
| Park a Domain | `/for/park` | root, reseller |
| Perform a DNS Cleanup | `/dns-tasks/cleanup` | root |
| Set Zone TTL | `/dns-tasks/ttl` | root |
| Setup/Edit Domain Forwarding | `/for/redirects` | root, reseller |
| Synchronize DNS Records | `/dns-sync` | root |
| Nameserver Setup | `/settings` | root |

### Database Services

| Function | Page | Who |
|---|---|---|
| Change Database Root Password | `/database/root-password` | root, reseller |
| Change Database User Password | `/database/user-password` | root, reseller |
| Database Map Tool | `/database/map` | root, reseller |
| Edit Database Configuration | `/database/config` | root, reseller |
| Manage Database Access Hosts | `/database/hosts` | root, reseller |
| Manage Database Users | `/database/list/users` | root, reseller |
| Manage Databases | `/database/list/databases` | root, reseller |
| phpMyAdmin | `/database/phpmyadmin` | root, reseller |
| Repair Databases | `/database/repair` | root, reseller |
| Show Database Processes | `/database/processes` | root, reseller |
| Upgrade Database Version | `/database/upgrade` | root, reseller |
| Database Settings | `/db-settings` | root |

### IP Functions

| Function | Page | Who |
|---|---|---|
| IPv6 Ranges | `/ips/ipv6` | root, reseller |
| Add a New IP Address | `/ips/add` | root, reseller |
| Assign IPv6 Address | `/ips/assign-ipv6` | root, reseller |
| Configure Remote Service IPs | `/ips/remote` | root, reseller |
| IP Migration Wizard | `/ips/migrate` | root, reseller |
| Rebuild the IP Address Pool | `/ips/rebuild` | root, reseller |
| Show IP Address Usage | `/ips/usage` | root, reseller |
| Show or Delete Current IP Addresses | `/ips/list` | root, reseller |
| Show/Edit Reserved IPs | `/ips/reserved` | root, reseller |

### Software

| Function | Page | Who |
|---|---|---|
| Install a Perl Module | `/server-modules/perl` | root, reseller |
| Install Distro Packages | `/distro-packages` | root |
| Module Installers | `/server-modules` | root, reseller |
| MultiPHP INI Editor | `/php-ini-editor` | root, reseller |
| MultiPHP Manager | `/php` | root, reseller |
| NGINX Manager | `/nginx-manager` | root, reseller |
| Rebuild RPM Database | `/distro-packages?rebuild=1` | root |
| System Update | `/update-packages/system` | root, reseller |
| Update Server Software | `/update-packages/software` | root, reseller |
| EasyApache 4 | `/easyapache` | root |

### Email

| Function | Page | Who |
|---|---|---|
| Email Deliverability | `/email-deliverability` | root, reseller |
| Filter Incoming Emails by Country | `/mail-block/countries` | root, reseller |
| Filter Incoming Emails by Domain | `/mail-block/domains` | root, reseller |
| Greylisting | `/greylisting` | root, reseller |
| Mail Delivery Reports | `/for/track` | root, reseller |
| Mail Queue Manager | `/mail-queue` | root, reseller |
| Mail Troubleshooter | `/mail-troubleshooter` | root, reseller |
| Repair Mailbox Permissions | `/mail-permissions` | root, reseller |
| Spamd Startup Configuration | `/spamd` | root, reseller |
| View Mail Statistics Summary | `/mail-statistics` | root, reseller |
| View Relayers | `/mail-report/relayers` | root, reseller |
| View Sent Summary | `/mail-report/sent` | root, reseller |

### System Health

| Function | Page | Who |
|---|---|---|
| Background Process Killer | `/process-killer` | root, reseller |
| Process Manager | `/processes` | root, reseller |
| Show Current Disk Usage | `/disks` | root, reseller |
| Show Current Running Processes | `/running-processes` | root, reseller |

### xPanel

| Function | Page | Who |
|---|---|---|
| Change Log | `/changelog` | root |
| Customization | `/customization` | root |
| Manage Plugins | `/plugins` | root |
| Modify News | `/news` | root, reseller |
| Change a Mailing List Owner | `/list-owners` | root |
| Upgrade to Latest Version | `/panel-upgrade` | root |

### SSL/TLS

| Function | Page | Who |
|---|---|---|
| SSL/TLS of an Account | `/for/ssl` | reseller |
| Generate an SSL Certificate and Signing Request | `/ssl/generate` | root |
| Install an SSL Certificate on a Domain | `/ssl/install` | root |
| Manage AutoSSL | `/autossl` | root |
| Manage SSL Hosts | `/ssl/hosts` | root |
| SSL Storage Manager | `/ssl/storage` | root |
| SSL/TLS Configuration | `/ssl/config` | root |

### Restart Services

| Function | Page | Who |
|---|---|---|
| SQL Server (MySQL or MariaDB) | `/restart/db` | root, reseller |
| DNS Server | `/restart/dns` | root, reseller |
| FTP Server | `/restart/ftp` | root, reseller |
| HTTP Server (Apache) | `/restart/http` | root, reseller |
| IMAP Server | `/restart/imap` | root, reseller |
| Mail Server (Postfix) | `/restart/mail` | root, reseller |
| NGINX | `/restart/nginx` | root, reseller |
| PHP-FPM Service | `/restart/php` | root, reseller |
| SSH Server | `/restart/ssh` | root, reseller |
| Spam Filter | `/restart/spam` | root, reseller |
| Virus Scanner (ClamAV) | `/restart/virus` | root, reseller |
| Cron Daemon | `/restart/cron` | root, reseller |

### Development

| Function | Page | Who |
|---|---|---|
| API Documentation (Administrators) | `/dev/api-docs` | root, reseller |
| API Documentation (Accounts) | `/dev/api-docs?for=user` | root, reseller |
| Apps Managed by AppConfig | `/dev/apps` | root |
| Plugin File Generator | `/dev/plugin-file` | root |
| Manage API Tokens | `/api-tokens` | root, reseller |
| Manage Hooks | `/dev/hooks` | root |
| Billing (WHMCS) | `/billing` | root |

### Plugins

| Function | Page | Who |
|---|---|---|
| Plugins | `/plugins` | root |

## Hosting panel

### Email

| Function | Page | Who |
|---|---|---|
| Email Accounts | `/email/accounts` | account |
| Forwarders | `/email/forwarders` | account |
| Email Routing | `/email/routing` | account |
| Autoresponders | `/email/autoresponders` | account |
| Default Address | `/email/default` | account |
| Mailing Lists | `/email/lists` | account |
| Track Delivery | `/email/track` | account |
| Global Email Filters | `/email/filters/global` | account |
| Email Filters | `/email/filters` | account |
| Email Deliverability | `/email/deliverability` | account |
| Address Importer | `/email/import` | account |
| Spam Filters | `/email/spam` | account |
| Encryption | `/email/encryption` | account |
| BoxTrapper | `/email/boxtrapper` | account |
| Greylisting | `/email/greylisting` | account |
| Calendars and Contacts Configuration | `/calendars` | account |
| Calendars and Contacts Sharing | `/calendars/sharing` | account |
| Calendars and Contacts Management | `/calendars/manage` | account |
| Email Disk Usage | `/email/disk` | account |

### Files

| Function | Page | Who |
|---|---|---|
| File Manager | `/files` | account |
| Images | `/images` | account |
| Directory Privacy | `/web/privacy` | account |
| Disk Usage | `/disk` | account |
| Web Disk | `/webdisk` | account |
| FTP Accounts | `/ftp` | account |
| Anonymous FTP | `/ftp/anonymous` | account |
| FTP Connections | `/ftp/sessions` | account |
| Backup | `/backups` | account |
| Backup Wizard | `/backups/wizard` | account |
| Git Version Control | `/git` | account |
| File and Directory Restoration | `/backups/files` | account |

### Databases

| Function | Page | Who |
|---|---|---|
| Manage My Databases | `/databases` | account |
| Database Wizard | `/databases?wizard=1` | account |
| Remote Database Access | `/databases/remote` | account |
| PostgreSQL Databases | `/postgresql` | account |
| phpPgAdmin (PostgreSQL UI) | `/postgresql/browser` | account |
| Database Processes | `/databases/processes` | account |

### Domains

| Function | Page | Who |
|---|---|---|
| WordPress Toolkit | `/wordpress` | account |
| Site Publisher | `/site-publisher` | account |
| Domains | `/domains` | account |
| Redirects | `/redirects` | account |
| Zone Editor | `/dns` | account |
| Dynamic DNS | `/ddns` | account |
| DNSSEC & Zone Tools | `/dnsx` | account |
| Cloudflare | `/cloudflare` | account |

### Metrics

| Function | Page | Who |
|---|---|---|
| Visitors | `/stats/visitors` | account |
| Errors | `/logs/error` | account |
| Bandwidth | `/bandwidth` | account |
| Raw Access | `/logs/access` | account |
| Awstats | `/stats/program/awstats` | account |
| Traffic Summary | `/stats/summary` | account |
| Webalizer | `/stats/program/webalizer` | account |
| Webalizer FTP | `/stats/program/webalizer-ftp` | account |
| Metrics Editor | `/stats/editor` | account |
| Resource Usage | `/usage` | account |

### Security

| Function | Page | Who |
|---|---|---|
| SSH Access | `/ssh` | account |
| IP Blocker | `/web/ip-blocker` | account |
| SSL/TLS Certificates | `/ssl` | account |
| Manage API Tokens | `/api-tokens` | account |
| Hotlink Protection | `/web/hotlink` | account |
| Leech Protection | `/web/leech` | account |
| ModSecurity | `/modsecurity` | account |
| Two-Factor Authentication | `/two-factor` | account |
| Security Questions | `/security-questions` | account |

### Software

| Function | Page | Who |
|---|---|---|
| PHP PEAR Packages | `/modules/pear` | account |
| Perl Modules | `/modules/perl` | account |
| NGINX Caching | `/web-cache` | account |
| Optimize Website | `/web/optimize` | account |
| MultiPHP Manager | `/php` | account |
| MultiPHP INI Editor | `/php-ini` | account |
| Application Installer | `/installer` | account |
| Node.js Apps | `/apps` | account |

### Advanced

| Function | Page | Who |
|---|---|---|
| Terminal | `/terminal` | account |
| Cron Jobs | `/cron` | account |
| Track DNS | `/track-dns` | account |
| Indexes | `/web/indexes` | account |
| Error Pages | `/web/error-pages` | account |
| Apache Handlers | `/web/handlers` | account |
| MIME Types | `/web/mime` | account |
| Virus Scanner | `/virus-scanner` | account |

### Preferences

| Function | Page | Who |
|---|---|---|
| Account Preferences | `/preferences` | account |
| Password & Security | `/security` | account |
| Change Language | `/language` | account |
| Contact Information | `/contact` | account |
| User Manager | `/user-manager` | account |
| Manage Team | `/team` | account |
