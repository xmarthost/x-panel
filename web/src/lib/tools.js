// Tool registry: drives the user tool grid, the admin menu, search and the
// command palette. Names come from i18n keys tools.<id>. Every tool is a
// working feature: there is no "coming soon" state.
import { Wrench, ChartLine, ShieldBan, ListFilter,
	Mail, Forward, AtSign, Reply, ShieldCheck, Inbox, Filter, ShieldAlert, Users, HardDrive, FolderOpen,
	MailCheck, PieChart, Server, Archive, ArchiveRestore, Replace, History, Lock, GitBranch, Database, Wand2, Table2, Globe, Link2, Waypoints,
	Network, ArrowRightLeft, FileWarning, FileText, BarChart3, Gauge, KeyRound, Smartphone, Ban, Image,
	Code2, Settings2, Boxes, Puzzle, Clock, Terminal, Search, Languages, Contact, Palette, UserCog, Activity,
	Package, UserPlus, UserX, PauseCircle, ListChecks, Cpu, RefreshCw, Info, ScrollText, Settings, BookOpen,
	Truck, LayoutGrid, Layers, Shield, Webhook, MonitorCog, PlugZap,
	Route, ShieldQuestion, KeySquare, CalendarDays, LayoutTemplate, Cloud, Stethoscope, SlidersHorizontal, Receipt, FolderTree, Cog, Import, Hourglass, Share2, CalendarCog, Plus, Eye, HousePlug, CircleHelp, Megaphone, Feather, LifeBuoy, FileCode, Sparkles } from '@lucide/svelte';

import { get } from 'svelte/store';
import { session } from './stores.js';
import { names } from './i18n/index.js';

export const userGroups = [
	{ id: 'email', icon: Mail, tools: [
		{ id: 'email_accounts', icon: Mail, to: '/email/accounts', kw: 'mailbox imap pop', feature: 'mail' },
		{ id: 'forwarders', icon: Forward, to: '/email/forwarders', kw: 'alias redirect', feature: 'mail' },
		{ id: 'email_routing', icon: Route, to: '/email/routing', kw: 'mx local remote backup routing yönlendirme', feature: 'email_routing' },
		{ id: 'autoresponders', icon: Reply, to: '/email/autoresponders', kw: 'vacation out of office sieve', feature: 'mail' },
		{ id: 'default_address', icon: AtSign, to: '/email/default', kw: 'catch-all catchall', feature: 'mail' },
		{ id: 'mailing_lists', icon: Users, to: '/email/lists', kw: 'mlmmj list newsletter subscribers', feature: 'mailing_lists' },
		{ id: 'track_delivery', icon: Truck, to: '/email/track', kw: 'mail log bounce postfix', feature: 'mail' },
		{ id: 'global_filters', icon: ListFilter, to: '/email/filters/global', kw: 'sieve rules all account', feature: 'mail' },
		{ id: 'email_filters', icon: Filter, to: '/email/filters', kw: 'sieve rules folder', feature: 'mail' },
		{ id: 'deliverability', icon: ShieldCheck, to: '/email/deliverability', kw: 'spf dkim dmarc', feature: 'mail' },
		{ id: 'address_importer', icon: Import, to: '/email/import', kw: 'csv xlsx excel bulk import', feature: 'mail' },
		{ id: 'spam_filters', icon: ShieldAlert, to: '/email/spam', kw: 'rspamd junk whitelist blacklist', feature: 'spam_filter' },
		{ id: 'encryption', icon: KeySquare, to: '/email/encryption', kw: 'gpg gnupg pgp encryption şifreleme anahtar', feature: 'encryption' },
		{ id: 'boxtrapper', icon: ShieldQuestion, to: '/email/boxtrapper', kw: 'whitelist quarantine challenge karantina beyaz liste', feature: 'boxtrapper' },
		{ id: 'greylisting', icon: Hourglass, to: '/email/greylisting', kw: 'greylist gri liste rspamd', feature: 'greylisting' },
		{ id: 'calendars', icon: CalendarDays, to: '/calendars', kw: 'caldav carddav calendar contacts radicale takvim kişiler', feature: 'calendars' },
		{ id: 'calendars_sharing', icon: Share2, to: '/calendars/sharing', kw: 'caldav carddav share paylaş', feature: 'calendars' },
		{ id: 'calendars_manage', icon: CalendarCog, to: '/calendars/manage', kw: 'caldav carddav address book create', feature: 'calendars' },
		{ id: 'email_disk_usage', icon: PieChart, to: '/email/disk', kw: 'quota', feature: 'mail' },
		{ id: 'webmail', icon: Inbox, action: 'webmail', kw: 'roundcube', feature: 'webmail' }
	] },
	{ id: 'files', icon: FolderOpen, tools: [
		{ id: 'file_manager', icon: FolderOpen, to: '/files', kw: 'upload edit zip chmod trash', tab: true },
		{ id: 'images', icon: Image, to: '/images', kw: 'thumbnail scale convert resize görsel küçük resim', feature: 'images' },
		{ id: 'directory_privacy', icon: Lock, to: '/web/privacy', kw: 'password protect htpasswd basic auth parola koruma' },
		{ id: 'disk_usage', icon: PieChart, to: '/disk', kw: 'space quota' },
		{ id: 'web_disk', icon: HardDrive, to: '/webdisk', kw: 'webdav network drive map mount ağ sürücüsü' },
		{ id: 'ftp_accounts', icon: Server, to: '/ftp', kw: 'sftp', feature: 'ftp' },
		{ id: 'anonymous_ftp', icon: Server, to: '/ftp/anonymous', kw: 'public_ftp visitors incoming upload genel ziyaretçi', feature: 'ftp' },
		{ id: 'ftp_connections', icon: Server, to: '/ftp/sessions', kw: 'ftp session connected disconnect', feature: 'ftp' },
		{ id: 'backups', icon: Archive, to: '/backups', kw: 'restic snapshot' },
		{ id: 'backup_wizard', icon: Archive, to: '/backups/wizard', kw: 'backup restore download yedek sihirbaz' },
		{ id: 'git', icon: GitBranch, to: '/git', kw: 'git version control repository clone deploy depo sürüm' },
		{ id: 'file_restore', icon: History, to: '/backups/files', kw: 'restore' }
	] },
	{ id: 'databases', icon: Database, tools: [
		{ id: 'phpmyadmin', icon: Table2, action: 'phpmyadmin', kw: 'sql' },
		{ id: 'mysql_databases', icon: Database, to: '/databases', kw: 'mariadb mysql user' },
		{ id: 'db_wizard', icon: Wand2, to: '/databases?wizard=1', kw: 'wizard' },
		{ id: 'remote_mysql', icon: Network, to: '/databases/remote', kw: 'remote mysql mariadb host ip uzak' },
		{ id: 'postgresql', icon: Database, to: '/postgresql', kw: 'postgres pgsql psql' },
		{ id: 'pg_wizard', icon: Wand2, to: '/postgresql?wizard=1', kw: 'postgres pgsql wizard sihirbaz' },
		{ id: 'pg_browser', icon: Table2, to: '/postgresql/browser', kw: 'phppgadmin pgadmin sql query sorgu', feature: 'pg_browser' },
		{ id: 'db_processes', icon: Activity, to: '/databases/processes', kw: 'processlist slow query kill sorgu' }
	] },
	{ id: 'domains', icon: Globe, tools: [
		{ id: 'wordpress', icon: LayoutGrid, to: '/wordpress', kw: 'wp blog cms maintenance wp-cli bakım' },
		{ id: 'site_publisher', icon: LayoutTemplate, to: '/site-publisher', kw: 'template website builder site şablon', feature: 'site_publisher' },
		{ id: 'domains', icon: Globe, to: '/domains', kw: 'addon subdomain alias parked park https redirect alt alan' },
		{ id: 'redirects', icon: ArrowRightLeft, to: '/redirects', kw: '301 302 forward' },
		{ id: 'zone_editor', icon: Network, to: '/dns', kw: 'dns record mx txt cname', feature: 'dns' },
		{ id: 'dynamic_dns', icon: RefreshCw, to: '/ddns', kw: 'ddns dynamic dns dyndns home ip dinamik' },
		{ id: 'dns_tools', icon: Network, to: '/dnsx', kw: 'dnssec ds import export bind zone file history revert check', feature: 'dns' },
		{ id: 'cloudflare', icon: Cloud, to: '/cloudflare', kw: 'cloudflare cdn proxy dns', feature: 'cloudflare' }
	] },
	{ id: 'metrics', icon: BarChart3, tools: [
		{ id: 'visitors', icon: Users, to: '/stats/visitors', kw: 'visits analytics latest ziyaretçi' },
		{ id: 'errors', icon: FileWarning, to: '/logs/error', kw: 'error log' },
		{ id: 'bandwidth', icon: Activity, to: '/bandwidth', kw: 'traffic transfer trafik bant genişliği' },
		{ id: 'raw_access', icon: FileText, to: '/logs/access', kw: 'access log archive download' },
		{ id: 'awstats', icon: BarChart3, to: '/stats/program/awstats', kw: 'awstats statistics istatistik' },
		{ id: 'traffic_summary', icon: BarChart3, to: '/stats/summary', kw: 'analog pages referrers browsers statistics istatistik', feature: 'visitors' },
		{ id: 'webalizer', icon: BarChart3, to: '/stats/program/webalizer', kw: 'webalizer statistics istatistik' },
		{ id: 'webalizer_ftp', icon: BarChart3, to: '/stats/program/webalizer-ftp', kw: 'ftp statistics istatistik', feature: 'ftp' },
		{ id: 'metrics_editor', icon: Settings, to: '/stats/editor', kw: 'statistics programs choose istatistik' },
		{ id: 'resource_usage', icon: Gauge, to: '/usage', kw: 'cpu memory io kaynak kullanımı' }
	] },
	{ id: 'security', icon: Shield, tools: [
		{ id: 'ssh_access', icon: KeyRound, to: '/ssh', kw: 'sftp ssh key authorized_keys ed25519 rsa putty ppk anahtar', feature: 'ssh_keys' },
		{ id: 'ip_blocker', icon: Ban, to: '/web/ip-blocker', kw: 'deny block ip cidr engelle' },
		{ id: 'ssl_status', icon: ShieldCheck, to: '/ssl', kw: 'autossl lets encrypt https certificate' },
		{ id: 'api_tokens', icon: Webhook, to: '/api-tokens', kw: 'api token bearer anahtar' },
		{ id: 'hotlink', icon: Image, to: '/web/hotlink', kw: 'referer referrer bandwidth images' },
		{ id: 'leech_protection', icon: ShieldAlert, to: '/web/leech', kw: 'password sharing leech sızma paylaşım', feature: 'leech_protection' },
		{ id: 'modsecurity', icon: ShieldAlert, to: '/modsecurity', kw: 'waf crs owasp güvenlik duvarı' },
		{ id: 'two_factor', icon: Smartphone, to: '/two-factor', kw: '2fa totp' },
		{ id: 'security_questions', icon: CircleHelp, to: '/security-questions', kw: 'verify ip answer login policy' }
	] },
	{ id: 'software', icon: Boxes, tools: [
		{ id: 'pear', icon: Puzzle, to: '/modules/pear', kw: 'php pear packages extension paket' },
		{ id: 'perl_modules', icon: Puzzle, to: '/modules/perl', kw: 'cpan perl module modül' },
		{ id: 'nginx_caching', icon: Server, to: '/web-cache', kw: 'nginx cache önbellek hız', feature: 'nginx' },
		{ id: 'optimize', icon: Gauge, to: '/web/optimize', kw: 'compress gzip deflate speed sıkıştırma' },
		{ id: 'multiphp', icon: Code2, to: '/php', kw: 'php version' },
		{ id: 'php_ini', icon: Settings2, to: '/php-ini', kw: 'php.ini memory_limit upload timezone' },
		{ id: 'app_installer', icon: Puzzle, to: '/installer', kw: 'softaculous joomla drupal nextcloud install kurulum uygulama' },
		{ id: 'nodejs', icon: Layers, to: '/apps', kw: 'node npm python pip wsgi ruby rack rails gem bundler application manager uygulama yöneticisi' }
	] },
	{ id: 'advanced', icon: Settings2, tools: [
		{ id: 'terminal', icon: Terminal, to: '/terminal', feature: 'terminal', kw: 'shell ssh console bash konsol' },
		{ id: 'cron_jobs', icon: Clock, to: '/cron', kw: 'schedule' },
		{ id: 'track_dns', icon: Search, to: '/track-dns', kw: 'dig nslookup traceroute lookup dns izle' },
		{ id: 'directory_indexes', icon: FolderTree, to: '/web/indexes', kw: 'autoindex listing indexes dizin listeleme' },
		{ id: 'error_pages', icon: FileWarning, to: '/web/error-pages', kw: '404 500 errordocument hata sayfası' },
		{ id: 'apache_handlers', icon: Cog, to: '/web/handlers', kw: 'handler addhandler ssi shtml işleyici' },
		{ id: 'mime_types', icon: FileText, to: '/web/mime', kw: 'content-type addtype' },
		{ id: 'malware_scans', icon: ShieldCheck, to: '/virus-scanner', kw: 'malware virus shield antivirus quarantine zararlı tarama' }
	] },
	{ id: 'preferences', icon: UserCog, tools: [
		{ id: 'account_prefs', icon: Settings2, to: '/preferences', kw: 'notifications push toast dark mode theme tema bildirim' },
		{ id: 'password_security', icon: KeyRound, to: '/security', kw: 'password strength parola' },
		{ id: 'change_language', icon: Languages, to: '/language', kw: 'language dil' },
		{ id: 'contact_info', icon: Contact, to: '/contact', kw: 'email notify pushbullet bildirim' },
		{ id: 'user_manager', icon: Users, to: '/user-manager', kw: 'sub-users subaccounts email ftp alt kullanıcı' },
		{ id: 'manage_team', icon: Users, to: '/team', kw: 'team users roles ekip rol' }
	] }
];

// Groups and items stand in the order administrators know from other hosting panels.
export const adminGroups = [
	{ id: 'server_config', icon: MonitorCog, adminOnly: true, tools: [
		{ id: 'basic_setup', icon: Settings, to: '/settings', kw: 'nameserver ip contact language', adminOnly: true },
		{ id: 'my_nameservers', icon: Network, to: '/my-nameservers', kw: 'ns dns', resellerOnly: true },
		{ id: 'change_root_password', icon: KeyRound, to: '/root-password', kw: 'passwd root parola', adminOnly: true },
		{ id: 'servers', icon: Server, to: '/servers', kw: 'multi server node cluster mtls agent sunucu düğüm', adminOnly: true },
		{ id: 'integrations', icon: Cpu, to: '/integrations', kw: 'providers license imunify monarx detect' },
		{ id: 'cron_times', icon: CalendarCog, to: '/cron-times', kw: 'cron update backup time schedule', adminOnly: true },
		{ id: 'quota_setup', icon: HardDrive, to: '/quota-setup', kw: 'disk quota xfs ext4 limit', adminOnly: true },
		{ id: 'server_profile', icon: Server, to: '/server-profile', kw: 'role dns mail database node standard', adminOnly: true },
		{ id: 'server_time', icon: Clock, to: '/time', kw: 'timezone ntp clock saat', adminOnly: true },
		{ id: 'stats_config', icon: ChartLine, to: '/stats-config', kw: 'awstats webalizer statistics bandwidth', adminOnly: true },
		{ id: 'root_terminal', icon: Terminal, to: '/terminal', kw: 'ssh shell console root', adminOnly: true },
		{ id: 'tweak_settings', icon: SlidersHorizontal, to: '/tweak-settings', kw: 'tweak settings feature toggle ince ayar', adminOnly: true },
		{ id: 'update_prefs', icon: RefreshCw, to: '/update-prefs', kw: 'apt dnf upgrade security reboot güncelleme', adminOnly: true }
	] },
	{ id: 'support', icon: LifeBuoy, adminOnly: true, tools: [
		{ id: 'support_ticket', icon: Mail, to: '/support/ticket', kw: 'help request email', adminOnly: true },
		{ id: 'support_access', icon: KeyRound, to: '/support/access', kw: 'grant temporary ssh key root', adminOnly: true },
		{ id: 'support_center', icon: LifeBuoy, to: '/support/center', kw: 'help diagnostics report', adminOnly: true }
	] },
	{ id: 'networking', icon: Network, adminOnly: true, tools: [
		{ id: 'change_hostname', icon: Server, to: '/hostname', kw: 'hostname fqdn sunucu adı', adminOnly: true },
		{ id: 'resolver', icon: Search, to: '/resolver', kw: 'dns resolv.conf nameserver', adminOnly: true }
	] },
	{ id: 'security_center', icon: Shield, tools: [
		{ id: 'userdir_tweak', icon: FolderTree, to: '/mod-userdir', kw: 'apache tilde temporary url', adminOnly: true },
		{ id: 'smtp_restrictions', icon: Mail, to: '/host/smtp_restrict', kw: 'port 25 spam', adminOnly: true },
		{ id: 'compiler_access', icon: Code2, to: '/host/compilers', kw: 'gcc cc', adminOnly: true },
		{ id: 'security_policies', icon: ListChecks, to: '/security-policies', kw: 'login policy password age 2fa verified ip', adminOnly: true },
		{ id: 'brute_force', icon: ShieldAlert, to: '/brute-force', adminOnly: true, kw: 'fail2ban cphulk ban unban allowlist kaba kuvvet' },
		{ id: 'host_access', icon: HousePlug, to: '/host-access', kw: 'port allow deny tcp wrappers iptables nftables', adminOnly: true },
		{ id: 'external_auth', icon: KeyRound, to: '/external-auth', kw: 'openid google microsoft slack sso login provider', adminOnly: true },
		{ id: 'root_ssh_keys', icon: KeySquare, to: '/root-keys', kw: 'authorized_keys ssh', adminOnly: true },
		{ id: 'wheel_users', icon: Users, to: '/wheel', kw: 'sudo su', adminOnly: true },
		{ id: 'modsec_config', icon: ShieldAlert, to: '/modsecurity-configuration', kw: 'waf engine audit log', adminOnly: true },
		{ id: 'modsec_tools', icon: ShieldAlert, to: '/modsecurity-tools', kw: 'waf hits rules', adminOnly: true },
		{ id: 'modsec_vendors', icon: ShieldAlert, to: '/modsecurity-vendors', kw: 'waf owasp crs comodo rule set', adminOnly: true },
		{ id: 'password_strength', icon: KeyRound, to: '/password-strength', kw: 'minimum password weak', adminOnly: true },
		{ id: 'security_advisor', icon: ShieldCheck, to: '/security-advisor', kw: 'scan check risk audit', adminOnly: true },
		{ id: 'security_questions', icon: CircleHelp, to: '/security-questions', kw: 'verify ip answer login' },
		{ id: 'fork_bomb', icon: Layers, to: '/host/forkbomb', kw: 'ulimit nproc limits', adminOnly: true },
		{ id: 'ssh_password_auth', icon: KeyRound, to: '/host/ssh_password', kw: 'sshd password root login', adminOnly: true },
		{ id: 'traceroute_tweak', icon: Route, to: '/host/traceroute', kw: 'mtr tracepath', adminOnly: true },
		{ id: 'two_factor', icon: Smartphone, to: '/security', kw: '2fa totp password' },
		{ id: 'firewall', icon: Ban, to: '/firewall', adminOnly: true, kw: 'nftables block ip waf modsecurity crs güvenlik duvarı' },
		{ id: 'clamav_config', icon: ShieldCheck, to: '/shield/scanner', kw: 'clamav virus scanner scan tarama' },
		{ id: 'xpanel_shield', icon: ShieldCheck, to: '/shield', kw: 'malware virus clamav yara quarantine antivirus zararlı karantina' },
		{ id: 'sec_events', icon: Activity, to: '/events', kw: 'events security olay' },
		{ id: 'audit_log', icon: ScrollText, to: '/audit', kw: 'history log', adminOnly: true }
	] },
	{ id: 'server_contacts', icon: Contact, adminOnly: true, tools: [
		{ id: 'contact_manager', icon: Contact, to: '/contact-manager', kw: 'notify email pushbullet slack importance alert bildirim', adminOnly: true },
		{ id: 'system_mail', icon: Mail, to: '/system-mail', kw: 'root nobody forward alias posta', adminOnly: true },
		{ id: 'alerts', icon: FileWarning, to: '/alerts', kw: 'alert incident telegram slack discord notification uyarı olay bildirim', adminOnly: true },
		{ id: 'webhooks', icon: Webhook, to: '/webhooks', kw: 'webhook hmac notify bildirim', adminOnly: true }
	] },
	{ id: 'resellers', icon: Users, adminOnly: true, tools: [
		{ id: 'change_owner', icon: UserCog, to: '/modify-account?for=owner', kw: 'reseller owner' },
		{ id: 'multi_owner', icon: Users, to: '/multi-fn/owner', kw: 'reseller owner bulk' },
		{ id: 'edit_reseller', icon: UserCog, to: '/edit-reseller', kw: 'reseller limits acl privileges nameservers bayi' },
		{ id: 'email_all_resellers', icon: Mail, to: '/announce?to=resellers', kw: 'message mail' },
		{ id: 'reseller_ips', icon: Network, to: '/resellers/ips', kw: 'ip delegation dedicated address' },
		{ id: 'reseller_main_ip', icon: Network, to: '/resellers/shared-ip', kw: 'main shared ip address' },
		{ id: 'reseller_center', icon: Users, to: '/resellers/center', kw: 'add remove reseller privileges' },
		{ id: 'reset_resellers', icon: RefreshCw, to: '/resellers/reset', kw: 'package permissions default' },
		{ id: 'reseller_accounts', icon: ListChecks, to: '/resellers/accounts', kw: 'list owner users' },
		{ id: 'reseller_usage', icon: Gauge, to: '/resellers/usage', kw: 'suspend unsuspend terminate all disk bandwidth statistics' }
	] },
	{ id: 'service_config', icon: Cpu, adminOnly: true, tools: [
		{ id: 'apache_config', icon: Settings2, to: '/apache-config', kw: 'httpd nginx tls directoryindex include reserved ip memory' },
		{ id: 'log_rotation', icon: History, to: '/service-config/logs', kw: 'logrotate' },
		{ id: 'webdisk_config', icon: HardDrive, to: '/service-config/webdisk', kw: 'webdav tls cipher' },
		{ id: 'webservices_config', icon: Globe, to: '/service-config/webservices', kw: 'panel tls cipher' },
		{ id: 'mail_config', icon: Mail, to: '/mail-config', kw: 'exim postfix smtp acl rbl smarthost srs spamassassin' },
		{ id: 'ftp_config', icon: Settings2, to: '/service-config/ftp', kw: 'pure-ftpd anonymous tls' },
		{ id: 'ftp_selection', icon: ListChecks, to: '/service-choice/ftp', kw: 'pure-ftpd disable' },
		{ id: 'mailserver_config', icon: Inbox, to: '/service-config/mailbox', kw: 'dovecot imap pop3 lmtp' },
		{ id: 'service_certs', icon: ShieldCheck, to: '/service-certs', kw: 'ssl tls dovecot postfix ftp certificate' },
		{ id: 'dns_selection', icon: ListChecks, to: '/service-choice/dns', kw: 'powerdns bind named disable' },
		{ id: 'service_manager', icon: Cpu, to: '/services', kw: 'nginx apache mariadb' }
	] },
	{ id: 'locales_group', icon: Languages, adminOnly: true, tools: [
		{ id: 'locale_configure', icon: Languages, to: '/locales/configure', kw: 'language translation default' },
		{ id: 'locale_copy', icon: Languages, to: '/locales/copy', kw: 'language translation add new' },
		{ id: 'locale_delete', icon: Languages, to: '/locales/delete', kw: 'language translation remove' },
		{ id: 'locale_edit', icon: Languages, to: '/locales/edit', kw: 'language translation phrases texts' },
		{ id: 'locale_download', icon: Languages, to: '/locales/download', kw: 'language translation xml xliff export' },
		{ id: 'locale_upload', icon: Languages, to: '/locales/upload', kw: 'language translation xml xliff import' },
		{ id: 'locale_view', icon: Languages, to: '/locales/view', kw: 'language translation list' }
	] },
	{ id: 'backup', icon: Archive, adminOnly: true, tools: [
		{ id: 'backup_config', icon: Archive, to: '/backups', kw: 'restic retention verify destination s3 sftp yedek saklama' },
		{ id: 'backup_restore', icon: History, to: '/backup-restoration', kw: 'restore queue account geri yükle' },
		{ id: 'backup_users', icon: Users, to: '/backup-users', kw: 'enable disable accounts yedek' },
		{ id: 'file_restoration', icon: History, to: '/for/filerestore', kw: 'restore snapshot' }
	] },
	{ id: 'clusters', icon: Waypoints, adminOnly: true, tools: [
		{ id: 'config_cluster', icon: Waypoints, to: '/config-cluster', kw: 'cluster copy settings servers küme ayar kopyala' },
		{ id: 'dns_cluster', icon: Waypoints, to: '/dns-cluster', kw: 'powerdns secondary slave axfr notify replication ikincil küme' }
	] },
	{ id: 'system_reboot', icon: RefreshCw, adminOnly: true, tools: [
		{ id: 'reboot_force', icon: PauseCircle, to: '/reboot?force=1', kw: 'restart' },
		{ id: 'reboot_graceful', icon: RefreshCw, to: '/reboot', kw: 'restart' }
	] },
	{ id: 'server_status', icon: Activity, adminOnly: true, tools: [
		{ id: 'apache_status', icon: Activity, to: '/apache-status', kw: 'httpd workers scoreboard', adminOnly: true },
		{ id: 'process_log', icon: ListChecks, to: '/process-log', kw: 'daily cpu memory user average günlük' },
		{ id: 'server_info', icon: Info, to: '/server', kw: 'cpu memory kernel', adminOnly: true },
		{ id: 'service_status', icon: Cpu, to: '/service-status', kw: 'up down load memory swap disk durum' },
		{ id: 'task_queue', icon: ListChecks, to: '/task-queue', kw: 'jobs background queue iş kuyruğu' },
		{ id: 'monitoring', icon: Activity, to: '/monitoring', kw: 'health smart raid ntp prometheus grafana fim integrity retention izleme sağlık', adminOnly: true }
	] },
	{ id: 'account_info', icon: ListChecks, tools: [
		{ id: 'account_enhancements', icon: Sparkles, to: '/account-enhancements', kw: 'extra features ek özellik', adminOnly: true },
		{ id: 'list_accounts', icon: ListChecks, to: '/accounts', kw: 'users' },
		{ id: 'list_parked', icon: Link2, to: '/list/parked', kw: 'alias park' },
		{ id: 'list_subdomains', icon: Waypoints, to: '/list/subdomains', kw: 'sub' },
		{ id: 'list_suspended', icon: PauseCircle, to: '/list/suspended', kw: 'suspend' },
		{ id: 'over_quota', icon: PieChart, to: '/list/over-quota', kw: 'disk quota kota' },
		{ id: 'view_bandwidth', icon: Activity, to: '/bandwidth', kw: 'traffic transfer trafik' }
	] },
	{ id: 'account_functions', icon: UserPlus, tools: [
		{ id: 'change_ip', icon: Network, to: '/account-fn/ip', kw: 'ip address dedicated', adminOnly: true },
		{ id: 'create_account', icon: UserPlus, to: '/accounts/new', kw: 'new add' },
		{ id: 'email_all_users', icon: Mail, to: '/announce?to=users', kw: 'message mail', adminOnly: true },
		{ id: 'force_password', icon: KeyRound, to: '/force-password', kw: 'password expire' },
		{ id: 'limit_bandwidth', icon: Gauge, to: '/account-fn/bandwidth', kw: 'traffic limit' },
		{ id: 'manage_suspension', icon: PauseCircle, to: '/account-fn/suspension', kw: 'suspend unsuspend' },
		{ id: 'manage_demo', icon: Info, to: '/account-fn/demo', kw: 'demo' },
		{ id: 'manage_shell', icon: Terminal, to: '/shell-access', kw: 'ssh shell' },
		{ id: 'modify_account', icon: UserCog, to: '/modify-account', kw: 'shell ssh owner package overrides hesap değiştir' },
		{ id: 'change_password', icon: KeyRound, to: '/account-fn/password', kw: 'password' },
		{ id: 'quota_modification', icon: PieChart, to: '/account-fn/quota', kw: 'disk quota kota' },
		{ id: 'raw_apache_log', icon: FileText, to: '/for/access', kw: 'access log' },
		{ id: 'raw_nginx_log', icon: FileText, to: '/for/nginx', kw: 'access log' },
		{ id: 'raw_ftp_log', icon: FileText, to: '/ftp-log', kw: 'ftp log download günlük', adminOnly: true },
		{ id: 'rearrange_account', icon: HardDrive, to: '/account-fn/rearrange', kw: 'move partition home', adminOnly: true },
		{ id: 'reset_bandwidth', icon: RefreshCw, to: '/reset-bandwidth', kw: 'traffic' },
		{ id: 'terminate_account', icon: UserX, to: '/terminate', kw: 'delete remove' },
		{ id: 'unsuspend_bandwidth', icon: PauseCircle, to: '/bandwidth-exceeders', kw: 'traffic limit 509 unsuspend trafik', adminOnly: true },
		{ id: 'upgrade_account', icon: Package, to: '/account-fn/package', kw: 'package plan change' },
		{ id: 'log_retention', icon: Clock, to: '/log-retention', kw: 'archive raw access logs days günlük', adminOnly: true },
		{ id: 'web_templates', icon: FileText, to: '/web-templates', kw: 'default page suspended 509 html şablon', adminOnly: true }
	] },
	{ id: 'multi_account', icon: Users, adminOnly: true, tools: [
		{ id: 'multi_ip', icon: Network, to: '/multi-fn/ip', kw: 'ip address bulk' },
		{ id: 'multi_modify', icon: Package, to: '/multi-fn/package', kw: 'package plan bulk' }
	] },
	{ id: 'transfers', icon: ArrowRightLeft, adminOnly: true, tools: [
		{ id: 'convert_addon', icon: Replace, to: '/convert-addon', kw: 'addon domain split own account ek alan adı', adminOnly: true },
		{ id: 'transfer_review', icon: History, to: '/transfer-review', kw: 'history sessions log restore geçmiş', adminOnly: true },
		{ id: 'transfer_restore', icon: ArchiveRestore, to: '/transfer-restore', kw: 'cpmove backup import upload export yedek geri yükle', adminOnly: true },
		{ id: 'transfer_tool', icon: ArrowRightLeft, to: '/transfer', kw: 'cpanel cpmove whm migration import export restore taşıma aktarım', adminOnly: true }
	] },
	{ id: 'themes_group', icon: LayoutTemplate, adminOnly: true, tools: [
		{ id: 'theme_manager', icon: LayoutTemplate, to: '/themes', kw: 'dark light appearance default' }
	] },
	{ id: 'packages', icon: Package, tools: [
		{ id: 'add_package', icon: Package, to: '/packages/add', kw: 'new plan' },
		{ id: 'delete_package', icon: Package, to: '/packages/delete', kw: 'remove plan' },
		{ id: 'packages', icon: Package, to: '/packages', kw: 'edit plan limits' },
		{ id: 'feature_manager', icon: ListChecks, to: '/feature-manager', kw: 'feature list features disable enable özellik' },
		{ id: 'resource_limits', icon: Gauge, to: '/limits', kw: 'cpu memory io cgroup isolation limit profile kaynak' }
	] },
	{ id: 'dns_functions', icon: Globe, tools: [
		{ id: 'add_zone', icon: Network, to: '/dns-tasks/add', kw: 'dns zone new', adminOnly: true },
		{ id: 'hostname_a', icon: Server, to: '/dns-tasks/hostname', kw: 'dns address record hostname', adminOnly: true },
		{ id: 'delete_zone', icon: UserX, to: '/dns-zones?delete=1', kw: 'dns remove', adminOnly: true },
		{ id: 'dns_zone_manager', icon: Network, to: '/dns-zones', kw: 'dns record mx cname txt dnssec zone editor' },
		{ id: 'zone_templates', icon: FileText, to: '/dns-tasks/template', kw: 'dns default records', adminOnly: true },
		{ id: 'email_dns', icon: MailCheck, to: '/email-dns', kw: 'dmarc bulk policy', adminOnly: true },
		{ id: 'email_routing_config', icon: Route, to: '/for/routing', kw: 'mx local remote' },
		{ id: 'dkim_spf_global', icon: ShieldCheck, to: '/dns-tasks/mail-auth', kw: 'dkim spf', adminOnly: true },
		{ id: 'nameserver_report', icon: ListChecks, to: '/dns-tasks/nameservers', kw: 'ns', adminOnly: true },
		{ id: 'park_domain', icon: Link2, to: '/for/park', kw: 'alias parked' },
		{ id: 'dns_cleanup', icon: Filter, to: '/dns-tasks/cleanup', kw: 'dns stale zones', adminOnly: true },
		{ id: 'zone_ttl', icon: Clock, to: '/dns-tasks/ttl', kw: 'dns ttl', adminOnly: true },
		{ id: 'domain_forwarding', icon: ArrowRightLeft, to: '/for/redirects', kw: 'redirect 301' },
		{ id: 'dns_sync', icon: RefreshCw, to: '/dns-sync', kw: 'cluster secondary zones notify eşitle', adminOnly: true },
		{ id: 'nameservers', icon: Network, to: '/settings', kw: 'ns', adminOnly: true }
	] },
	{ id: 'database_services', icon: Database, adminOnly: true, tools: [
		{ id: 'db_profiles', icon: Server, to: '/database-profiles', kw: 'remote mysql mariadb server profile uzak sunucu', adminOnly: true },
		{ id: 'db_root_password', icon: Lock, to: '/database/root-password', kw: 'mysql mariadb root parola' },
		{ id: 'db_user_password', icon: Lock, to: '/database/user-password', kw: 'mysql mariadb parola' },
		{ id: 'pg_config', icon: Database, to: '/database/postgresql', kw: 'postgres pgsql install password hba kur parola', adminOnly: true },
		{ id: 'db_map', icon: Database, to: '/database/map', kw: 'owner assign adopt sahip' },
		{ id: 'db_config', icon: Database, to: '/database/config', kw: 'my.cnf max_connections innodb buffer tuning ayar' },
		{ id: 'db_hosts', icon: Network, to: '/database/hosts', kw: 'remote mysql host uzak' },
		{ id: 'manage_db_users', icon: Database, to: '/database/list/users', kw: 'mysql user rename' },
		{ id: 'manage_databases', icon: Database, to: '/database/list/databases', kw: 'mysql rename' },
		{ id: 'admin_phpmyadmin', icon: Table2, to: '/database/phpmyadmin', kw: 'pma sql' },
		{ id: 'db_repair', icon: Database, to: '/database/repair', kw: 'check onar' },
		{ id: 'admin_db_processes', icon: Activity, to: '/database/processes', kw: 'processlist query sorgu' },
		{ id: 'db_upgrade', icon: Database, to: '/database/upgrade', kw: 'mariadb mysql version sürüm' },
		{ id: 'db_settings', icon: Database, to: '/db-settings', kw: 'mysql postgresql remote 3306 max connections veritabanı', adminOnly: true }
	] },
	{ id: 'ip_group', icon: Layers, adminOnly: true, tools: [
		{ id: 'ipv6_ranges', icon: Network, to: '/ips/ipv6', kw: 'ip v6 network' },
		{ id: 'add_ip', icon: Plus, to: '/ips/add', kw: 'ip address additional ekle' },
		{ id: 'assign_ipv6', icon: Network, to: '/ips/assign-ipv6', kw: 'ip v6 account aaaa' },
		{ id: 'remote_ips', icon: Server, to: '/ips/remote', kw: 'remote mail name server gateway' },
		{ id: 'ip_migration', icon: ArrowRightLeft, to: '/ips/migrate', kw: 'ip move new address taşı' },
		{ id: 'rebuild_ip_pool', icon: RefreshCw, to: '/ips/rebuild', kw: 'ip pool' },
		{ id: 'ip_usage', icon: Eye, to: '/ips/usage', kw: 'ip address usage http ftp mail' },
		{ id: 'list_ips', icon: ListChecks, to: '/ips/list', kw: 'ip address dedicated delete ip adresi' },
		{ id: 'reserved_ips', icon: Lock, to: '/ips/reserved', kw: 'ip reserve' }
	] },
	{ id: 'software_group', icon: Boxes, adminOnly: true, tools: [
		{ id: 'install_perl', icon: Puzzle, to: '/server-modules/perl', kw: 'cpan perl module modül' },
		{ id: 'distro_packages', icon: Package, to: '/distro-packages', kw: 'dnf yum rpm install', adminOnly: true },
		{ id: 'module_installers', icon: Puzzle, to: '/server-modules', kw: 'pear pecl perl ruby gem modül' },
		{ id: 'php_ini_editor', icon: Settings2, to: '/php-ini-editor', kw: 'php.ini memory_limit' },
		{ id: 'php_versions', icon: Code2, to: '/php', kw: 'multiphp fpm' },
		{ id: 'nginx_manager', icon: Server, to: '/nginx-manager', kw: 'cache caching reverse proxy önbellek' },
		{ id: 'rebuild_rpmdb', icon: Database, to: '/distro-packages?rebuild=1', kw: 'rpm rebuilddb', adminOnly: true },
		{ id: 'system_update', icon: RefreshCw, to: '/update-packages/system', kw: 'dnf yum upgrade kernel güncelleme' },
		{ id: 'server_software', icon: RefreshCw, to: '/update-packages/software', kw: 'dnf yum upgrade apache mysql php güncelleme' },
		{ id: 'easyapache', icon: Feather, to: '/easyapache', kw: 'apache php extensions modules mpm profile provision nodejs eklenti modül', adminOnly: true }
	] },
	{ id: 'mail_admin', icon: Mail, adminOnly: true, tools: [
		{ id: 'email_deliverability', icon: ShieldCheck, to: '/email-deliverability', kw: 'spf dkim dmarc ptr' },
		{ id: 'mail_countries', icon: Globe, to: '/mail-block/countries', kw: 'block country filter incoming' },
		{ id: 'mail_domains', icon: Filter, to: '/mail-block/domains', kw: 'block domain filter incoming' },
		{ id: 'greylisting', icon: Clock, to: '/greylisting', kw: 'greylist trusted hosts spam' },
		{ id: 'mail_reports', icon: Truck, to: '/for/track', kw: 'track delivery log' },
		{ id: 'mail_queue', icon: Inbox, to: '/mail-queue', kw: 'postfix queue deferred hold flush kuyruk' },
		{ id: 'mail_troubleshooter', icon: Stethoscope, to: '/mail-troubleshooter', kw: 'trace route mx spf dmarc sorun giderici' },
		{ id: 'mailbox_conversion', icon: Inbox, to: '/mailbox-conversion', kw: 'maildir mdbox format convert' },
		{ id: 'mail_permissions', icon: Wrench, to: '/mail-permissions', kw: 'owner chown maildir fix' },
		{ id: 'spamd_config', icon: ShieldAlert, to: '/spamd', kw: 'rspamd spamassassin workers children' },
		{ id: 'mail_stats', icon: ChartLine, to: '/mail-statistics', kw: 'eximstats postfix report volume' },
		{ id: 'mail_relayers', icon: Mail, to: '/mail-report/relayers', kw: 'relay sent remote' },
		{ id: 'mail_sent', icon: ListChecks, to: '/mail-report/sent', kw: 'failed deferred sent domain' }
	] },
	{ id: 'system_health', icon: Gauge, adminOnly: true, tools: [
		{ id: 'process_killer', icon: ShieldBan, to: '/process-killer', kw: 'irc bouncer bot sniffer psybnc' },
		{ id: 'process_manager', icon: Activity, to: '/processes', kw: 'kill top ps' },
		{ id: 'current_disk_usage', icon: HardDrive, to: '/disks', kw: 'df iostat disk' },
		{ id: 'running_processes', icon: ListChecks, to: '/running-processes', kw: 'ps top' }
	] },
	{ id: 'panel_group', icon: LayoutGrid, tools: [
		{ id: 'changelog', icon: ScrollText, to: '/changelog', adminOnly: true, kw: 'release notes version' },
		{ id: 'customization', icon: Palette, to: '/customization', adminOnly: true, kw: 'logo brand color favicon company' },
		{ id: 'manage_plugins', icon: PlugZap, to: '/plugins', adminOnly: true, kw: 'extension addon install' },
		{ id: 'news', icon: Megaphone, to: '/news', kw: 'message announcement start page' },
		{ id: 'list_owners', icon: Users, to: '/list-owners', adminOnly: true, kw: 'mailman password mailing list mlmmj' },
		{ id: 'panel_upgrade', icon: RefreshCw, to: '/panel-upgrade', adminOnly: true, kw: 'update release upcp new version' }
	] },
	{ id: 'ssl_group', icon: ShieldCheck, tools: [
		{ id: 'account_ssl', icon: ShieldCheck, to: '/for/ssl', resellerOnly: true, kw: 'certificate https' },
		{ id: 'ssl_generate', icon: ShieldCheck, to: '/ssl/generate', adminOnly: true, kw: 'csr crt private key self signed' },
		{ id: 'ssl_install', icon: ShieldCheck, to: '/ssl/install', adminOnly: true, kw: 'crt bundle' },
		{ id: 'manage_autossl', icon: ShieldCheck, to: '/autossl', adminOnly: true, kw: 'lets encrypt free certificate' },
		{ id: 'ssl_hosts', icon: ShieldCheck, to: '/ssl/hosts', adminOnly: true, kw: 'certificate https' },
		{ id: 'ssl_storage', icon: ShieldCheck, to: '/ssl/storage', adminOnly: true, kw: 'key crt csr' },
		{ id: 'ssl_config', icon: ShieldCheck, to: '/ssl/config', adminOnly: true, kw: 'key type rsa ecdsa' }
	] },
	{ id: 'restart_group', icon: RefreshCw, adminOnly: true, tools: [
		{ id: 'restart_db', icon: RefreshCw, to: '/restart/db', kw: 'mysql mariadb' },
		{ id: 'restart_dns', icon: RefreshCw, to: '/restart/dns', kw: 'powerdns named bind' },
		{ id: 'restart_ftp', icon: RefreshCw, to: '/restart/ftp', kw: 'pure-ftpd' },
		{ id: 'restart_http', icon: RefreshCw, to: '/restart/http', kw: 'apache nginx httpd web' },
		{ id: 'restart_imap', icon: RefreshCw, to: '/restart/imap', kw: 'dovecot pop3' },
		{ id: 'restart_mail', icon: RefreshCw, to: '/restart/mail', kw: 'postfix smtp exim' },
		{ id: 'restart_nginx', icon: RefreshCw, to: '/restart/nginx', kw: 'proxy web' },
		{ id: 'restart_php', icon: RefreshCw, to: '/restart/php', kw: 'php-fpm' },
		{ id: 'restart_pgsql', icon: RefreshCw, to: '/restart/pgsql', kw: 'postgresql database' },
		{ id: 'restart_ssh', icon: RefreshCw, to: '/restart/ssh', kw: 'sshd' },
		{ id: 'restart_spam', icon: RefreshCw, to: '/restart/spam', kw: 'rspamd spamd spamassassin redis' },
		{ id: 'restart_virus', icon: RefreshCw, to: '/restart/virus', kw: 'clamav clamd' },
		{ id: 'restart_cron', icon: RefreshCw, to: '/restart/cron', kw: 'crond' }
	] },
	{ id: 'development', icon: Code2, tools: [
		{ id: 'api_docs', icon: BookOpen, to: '/dev/api-docs', kw: 'openapi rest whmapi1 admin' },
		{ id: 'api_docs_user', icon: BookOpen, to: '/dev/api-docs?for=user', kw: 'openapi rest uapi account' },
		{ id: 'appconfig', icon: PlugZap, to: '/dev/apps', kw: 'plugin register compat cpanel softaculous', adminOnly: true },
		{ id: 'plugin_file', icon: FileCode, to: '/dev/plugin-file', kw: 'install.json tar.gz icon', adminOnly: true },
		{ id: 'admin_tokens', icon: KeyRound, to: '/api-tokens', kw: 'api token bearer key whmcs' },
		{ id: 'manage_hooks', icon: Webhook, to: '/dev/hooks', kw: 'event script plugin', adminOnly: true },
		{ id: 'billing', icon: Receipt, to: '/billing', adminOnly: true, kw: 'whmcs billing hostbill blesta provisioning fatura' }
	] },
	{ id: 'plugins_group', icon: PlugZap, adminOnly: true, tools: [
		{ id: 'plugins', icon: PlugZap, to: '/plugins', adminOnly: true, kw: 'plugin extension addon ed25519 eklenti' }
	] }
];

// Role filter (R2-UX-01/02): a group or tool marked adminOnly is never shown to a reseller,
// neither in the menu, the dashboard, favorites, search nor the command palette.
// A tool named in PRIV needs one of those reseller privileges (internal/api/privileges.go) instead.
const PRIV = Object.fromEntries(`
my_nameservers ns-config|account_ssl ssl|file_restoration file-restore|dns_cluster clustering
apache_status status|process_log status|server_info status|service_status status|current_disk_usage stats
list_accounts list-accts acct-summary|list_parked list-accts|list_subdomains list-accts|list_suspended list-accts|over_quota list-accts|view_bandwidth show-bandwidth
create_account create-acct|force_password passwd|limit_bandwidth limit-bandwidth edit-account|manage_suspension suspend-acct|manage_demo demo-setup
manage_shell allow-shell|modify_account edit-account|change_password passwd|quota_modification quota edit-account|raw_apache_log create-user-session|raw_nginx_log create-user-session|rearrange_account rearrange-accts
reset_bandwidth limit-bandwidth edit-account|terminate_account kill-acct|upgrade_account upgrade-account
add_package add-pkg|delete_package edit-pkg|packages edit-pkg|feature_manager edit-pkg|news list-pkgs|resource_limits edit-account
add_zone create-dns|delete_zone kill-dns|dns_zone_manager edit-dns manage-dns-records|email_routing_config edit-mx|park_domain park-dns|domain_forwarding park-dns
email_deliverability track-email|mail_reports track-email|mail_troubleshooter mailcheck
restart_db restart|restart_dns restart|restart_ftp restart|restart_http restart|restart_imap restart|restart_mail restart|restart_nginx restart|restart_php restart|restart_ssh restart|restart_spam restart|restart_virus restart|restart_cron restart|admin_tokens manage-api-tokens
`.trim().split(/[|\n]/).map((l) => { const [id, ...codes] = l.split(' '); return [id, codes]; }));
/** May this role see tool x of group g? */
function canSee(g, x, role) {
	if (role === 'admin') return !x.resellerOnly;
	const have = get(session)?.privs;
	if (PRIV[x.id] && have) return PRIV[x.id].some((c) => have.includes(c));
	return !g.adminOnly && !x.adminOnly;
}
// Install-profile filter (R2-SYS-16): a tool tagged feature: 'mail' | 'dns' | 'ftp' | 'webmail' is hidden when
// /auth/me reports that feature as not installed (features[name] === false); unknown = shown.
// "tool:<id>" is false for a tool the feature list of the account's package switches off.
const installed = (x, features) => !features || ((!x.feature || features[x.feature] !== false) && features['tool:' + x.id] !== false);

/** Address of a plugin that has a frame of its own and opens in the whole window. */
export const fullPage = (x) => (x.full ? '/cpsess' + (location.pathname.match(/^\/xpsess(\d+)/)?.[1] ?? '') + x.entry : undefined);

/** Pages that plugins have registered; the server sends the ones this user may open. */
const pluginTools = (realm) => (get(session)?.plugins ?? []).filter((x) => !x.side).map((x) => {
	const id = 'x:' + x.name;
	names['tools.' + id] = x.title;
	return { id, icon: PlugZap, img: x.icon, to: '/plugin/' + encodeURIComponent(x.name), full: fullPage(x), in: realm === 'admin' ? 'plugins_group' : userGroups.some((g) => g.id === x.group) || x.group_title ? x.group : 'software', gt: x.group_title, kw: x.name };
});

/** Groups (with their tools) the given role may see on this server; empty groups are dropped. */
export function visibleGroups(realm, role, features) {
	const groups = realm === 'admin' ? adminGroups : userGroups;
	const extra = pluginTools(realm);
	const own = [...new Map(extra.filter((x) => x.gt && !groups.some((g) => g.id === x.in)).map((x) => [x.in, x.gt]))].map(([id, title]) => {
		names['groups.' + id] = title;
		return { id, icon: PlugZap, tools: [] };
	});
	const lve = extra.some((x) => x.id === 'x:lveresusage'); // CloudLinux limits the accounts and shows their use itself
	return [...groups, ...own]
		.map((g) => ({ ...g, tools: [...g.tools.filter((x) => !(lve && x.id === 'resource_usage') && (realm !== 'admin' || canSee(g, x, role)) && installed(x, features)), ...extra.filter((x) => x.in === g.id || (g.id === 'server_config' && x.id === 'x:lvemanager'))] })) // the manager of CloudLinux stands in both places
		.filter((g) => g.tools.length);
}

/** Every tool of the realm, flattened with its group id; role applies the admin-only filter, features the profile filter. */
export function allTools(realm, role = 'admin', features) {
	const all = visibleGroups(realm, role, features).flatMap((g) => g.tools.map((t) => ({ ...t, group: g.id })));
	return [...new Map(all.map((x) => [x.id, x])).values()];
}

/** Group and tool of an admin path, for the breadcrumb of the page. */
export const adminToolAt = (path, search) => toolAt(adminGroups, path, search);
export const userToolAt = (path, search) => toolAt(userGroups, path, search);
function toolAt(groups, path, search = '') {
	if (/^\/transfer-(selection|session|log|send)$/.test(path)) path = '/transfer'; // steps of the Transfer Tool
	let hit = null;
	for (const g of groups) for (const x of g.tools) {
		if (!x.to) continue;
		const [p, q = ''] = x.to.split('?');
		if (p !== path) continue;
		if (q === search) return { group: g.id, tool: x.id };
		hit ??= { group: g.id, tool: x.id };
	}
	return hit;
}

/** Is a feature installed? (missing flag = yes, for servers older than v0.3) */
export const hasFeature = (features, name) => !features || features[name] !== false;

/** Admin-realm paths that only the server administrator may open (route guard in App.svelte). */
const ALWAYS_ADMIN = ['/services', '/integrations', '/php', '/settings', '/billing'];
/** Is this page closed for the role? Pages no tool leads to stay open: their requests are refused by the server. */
export function closedPath(path, role) {
	const at = adminGroups.flatMap((g) => g.tools.filter((x) => x.to?.split('?')[0] === path).map((x) => [g, x]));
	return at.length ? !at.some(([g, x]) => canSee(g, x, role)) : ALWAYS_ADMIN.includes(path);
}

// The tools of the webmail page; "system" ones also work for the account's own mailbox.
export const webmailGroups = [
	{ id: 'inbox', tools: [{ id: 'autoresponders', icon: Reply, to: '/email/autoresponders' }, { id: 'email_filters', icon: Filter, to: '/email/filters' }, { id: 'forwarders', icon: Forward, to: '/email/forwarders' }] },
	{ id: 'settings', tools: [{ id: 'wm_password', icon: KeyRound, to: '/password' }, { id: 'wm_contact', icon: Contact, to: '/contact' }] },
	{ id: 'spam', tools: [{ id: 'boxtrapper', icon: ShieldQuestion, to: '/email/boxtrapper' }] },
	{ id: 'other', tools: [{ id: 'wm_client', icon: Smartphone, to: '/client', system: true }, { id: 'track_delivery', icon: Truck, to: '/email/track', system: true }] }
];
