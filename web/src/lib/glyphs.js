// SPDX-License-Identifier: Apache-2.0
// The tool icons of xPanel, drawn for this project: a thin line drawing on a 40 x 40 grid and a
// small accent mark in the lower right corner. "drawing+mark", or only "drawing".
const c = (x, y, r) => `M${x - r} ${y}a${r} ${r} 0 1 0 ${2 * r} 0a${r} ${r} 0 1 0 ${-2 * r} 0z`;
const r = (x, y, w, h) => `M${x} ${y}h${w}v${h}h${-w}z`;
const php = 'M4 27V13h5a4.2 4.2 0 0 1 0 8.4H4M16 9v12.4M16 16c1-2.8 7-3.4 7 .6v4.8M27 27V13h4a4.2 4.2 0 0 1 0 8.4h-4';

export const DRAW = {
	person: c(17, 11, 7) + 'M4 34c0-8 5-13 13-13s13 5 13 13z',
	people: c(13, 13, 6) + 'M3 33c0-7 4-11 10-11s10 4 10 11zM23 7.500a6 6 0 1 1 1.500 11M27 22c6 0 10 4 10 11h-9',
	feather: 'M7 35C9 24 15 11 29 4c3 9-2 20-14 24M7 35l3-7M14 19l1 6M19 12.500l2 7.500',
	letter: r(3, 8, 32, 23) + 'M3 9l16 12L35 9',
	forward: 'M4 9l11 11L4 31M15 9l11 11-11 11M4 20h31',
	branch: c(8, 9, 4) + c(31, 20, 4) + c(8, 31, 4) + 'M12 9h7v11h8M12 31h7V20',
	reply: 'M33 12A15.500 15.500 0 1 0 35 23M33 4v8h-8' + 'M10 14h18v12H10zM10 14l9 7 9-7',
	at: c(19, 20, 6) + 'M25 14v8.500c0 5 8 4 8-3.500A14.500 14.500 0 1 0 27 32',
	list: 'M4 8h3M4 16h3M4 24h3M4 32h3M12 8h22M12 16h22M12 24h22M12 32h22',
	pin: 'M19 36C11 26 7 21 7 14.500a12 12 0 0 1 24 0C31 21 27 26 19 36z' + c(19, 15, 5),
	funnel: 'M3 6h32L23 21v13l-8-5v-8z',
	mailbox: 'M3 31V16a6 6 0 0 1 12 0v15zM9 10h20a6 6 0 0 1 6 6v15H15M20 31v6M26 10V4h6v4',
	lockbox: r(4, 14, 30, 20) + 'M12 14V9a7 7 0 0 1 14 0v5M15 23v4M23 23v4',
	trap: 'M4 24L20 6l14 13-16 17H4zM20 6v13h14M4 36h30',
	calendar: r(3, 8, 32, 26) + 'M3 15h32M11 4v7M27 4v7M9 20h3M17 20h3M25 20h3M9 26h3M17 26h3',
	disk: 'M8 6h22l5 18v10H3V24zM3 24h32M8 29h3',
	inbox: 'M8 7h22l5 14v12H3V21zM3 21h9l3 5h8l3-5h9',
	folder: 'M3 32V7h12l4 5h16v20zM3 16h32',
	picture: r(3, 6, 32, 27) + c(12, 14, 3) + 'M3 28l10-8 7 6 7-8 8 8',
	eye: 'M2 20c5-8 11-11 17-11s12 3 17 11c-5 8-11 11-17 11S7 28 2 20z' + c(19, 20, 5),
	server: r(4, 5, 30, 10) + r(4, 15, 30, 10) + r(4, 25, 30, 10) + 'M9 10h2M9 20h2M9 30h2M17 10h12M17 20h12',
	clock: 'M8 9A15.500 15.500 0 1 0 19 4.500M8 3v7h7M19 12v9l6 4',
	watch: c(19, 20, 15.5) + 'M19 10v10l7 4',
	tiles: r(4, 5, 11, 11) + r(4, 23, 11, 11) + r(22, 23, 11, 11),
	git: c(10, 8, 4) + c(10, 32, 4) + c(29, 13, 4) + 'M10 12v16M29 17c0 7-10 6-17 11',
	table: r(3, 6, 32, 28) + 'M3 14h32M3 21h32M3 28h32M14 6v28M25 6v28',
	database: 'M5 9c0-6 28-6 28 0v22c0 6-28 6-28 0zM5 9c0 6 28 6 28 0M5 20c0 6 28 6 28 0',
	globe: c(19, 20, 15.5) + 'M3.500 20h31M19 4.500c-9 9-9 22 0 31M19 4.500c9 9 9 22 0 31M6 12h26M6 28h26',
	net: c(19, 20, 5) + c(7, 7, 3) + c(32, 8, 3) + c(7, 33, 3) + c(32, 32, 3) + 'M9 9l6 7M30 10l-7 7M9 31l6-7M30 30l-7-6',
	link: 'M16 24l8-8M13 17l-6 6a6.500 6.500 0 0 0 9 9l6-6M18 14l6-6a6.500 6.500 0 0 1 9 9l-6 6',
	swap: 'M4 13h28l-7-7M35 27H7l7 7',
	cycle: 'M33 15A15 15 0 0 0 6 13M6 5v8h8M5 25a15 15 0 0 0 27 2M32 35v-8h-8',
	cloud: 'M11 32a8 8 0 0 1-1-16 10 10 0 0 1 19-2 9 9 0 0 1 0 18z',
	page: 'M7 4h16l8 8v24H7zM23 4v8h8M12 18h14M12 24h14M12 30h9',
	layout: r(3, 5, 32, 29) + 'M3 12h32M13 12v22M18 18h12M18 24h12M7 8.500h1M11 8.500h1',
	chart: 'M4 4v31h32M10 30v-8M17 30V16M24 30v-9M31 30V10',
	gauge: 'M5 30a16 16 0 1 1 28 0M19 25l8-9M9 24h2M27 24h2M19 11v2' + c(19, 25, 2.5),
	key: c(12, 14, 8.5) + c(12, 14, 2.5) + 'M18 20l15 15M27 29l4-4M31 33l4-4',
	shield: 'M19 3c5 4 10 5 15 5 0 13-3 22-15 29C7 30 4 21 4 8c5 0 10-1 15-5z',
	phone: r(10, 3, 18, 34) + 'M10 9h18M10 30h18M18 33.500h2',
	php,
	cube: 'M19 4l15 8v17l-15 8-15-8V12zM4 12l15 8 15-8M19 20v17',
	stack: 'M19 4l16 8-16 8L3 12zM3 20l16 8 16-8M3 28l16 8 16-8',
	screen: r(3, 6, 32, 27) + 'M3 13h32M9 19l5 4-5 4M17 27h8',
	lens: c(16, 16, 11.5) + 'M24.500 24.500L36 36',
	tree: r(4, 4, 10, 8) + r(22, 14, 12, 8) + r(22, 27, 12, 8) + 'M9 12v19h13M9 18h13',
	cog: c(19, 20, 5) + 'M16 4h6l1 5 4 2 5-2 3 5-4 4v4l4 4-3 5-5-2-4 2-1 5h-6l-1-5-4-2-5 2-3-5 4-4v-4l-4-4 3-5 5 2 4-2z',
	sliders: 'M4 9h13M25 9h10M4 20h4M16 20h19M4 31h16M28 31h7' + c(21, 9, 4) + c(12, 20, 4) + c(24, 31, 4),
	speech: 'M3 6h32v22H18l-8 8v-8H3zM12 23l6-13 6 13M14 19h8',
	card: r(3, 7, 32, 26) + c(12, 17, 4) + 'M6 28c0-9 12-9 12 0M23 15h8M23 21h8M23 27h5',
	palette: 'M19 4C9 4 3 12 3 20s7 16 15 16c5 0 1-6 4-8s13 2 13-9S27 4 19 4z' + c(12, 14, 2) + c(21, 11, 2) + c(28, 17, 2) + c(10, 23, 2),
	flow: 'M10 6H5v5M28 6h5v5M10 34H5v-5M15 3h8v7h-8zM4 16h8v8H4zM28 15l5 9H23zM16 28h5v8h-5z',
	power: 'M12 8a14.500 14.500 0 1 0 14 0M19 3v17',
	pause: c(19, 20, 15.5) + 'M14 13v14M24 13v14',
	box: 'M4 12l6-8h18l6 8v23H4zM4 12h30M19 4v8M14 19h10',
	book: 'M19 9c-4-4-10-4-16-3v26c6-1 12-1 16 3 4-4 10-4 16-3V6c-6-1-12-1-16 3zM19 9v26',
	bill: 'M7 3h24v33l-4-3-4 3-4-3-4 3-4-3-4 3zM12 11h14M12 17h14M12 23h8',
	plug: 'M13 3v9M25 3v9M8 12h22v6a11 11 0 0 1-22 0zM19 29v8',
	bell: 'M7 30c4-4 3-8 3-13a9 9 0 0 1 18 0c0 5-1 9 3 13zM15 30a4 4 0 0 0 8 0',
	health: c(12, 9, 3) + 'M4 5v9a8 8 0 0 0 16 0V5M12 22v3a9 9 0 0 0 18 0v-5' + c(30, 16, 4),
	chip: r(9, 10, 20, 20) + r(15, 16, 8, 8) + 'M14 10V4M24 10V4M14 36v-6M24 36v-6M9 15H3M9 25H3M35 15h-6M35 25h-6',
	bug: 'M11 16a8 8 0 0 1 16 0v10a8 8 0 0 1-16 0zM11 16h16M19 16v18M11 12L6 7M27 12l5-5M11 21H3M27 21h8M12 29l-6 5M26 29l6 5'
};

// marks live in a 14 x 14 field
export const MARK = {
	letter: 'M1 3h12v9H1zM1 3.500l6 5 6-5', plus: 'M7 1.500v11M1.500 7h11', minus: 'M1.500 7h11', cross: 'M2.500 2.500l9 9M11.500 2.500l-9 9', check: 'M1.500 7.500l4 4 7-9',
	up: 'M7 13V2M2.500 6.500L7 2l4.500 4.500', right: 'M1 7h12M8.500 2.500L13 7l-4.500 4.500', folder: 'M1 12V2.500h4.500l1.500 2h6V12z', globe: c(7, 7, 6) + 'M1 7h12M7 1c-3 3-3 9 0 12M7 1c3 3 3 9 0 12',
	warn: c(7, 7, 6) + 'M7 3.500v4M7 9.500v1', gear: c(7, 7, 2.2) + 'M7 1v2.500M7 10.500V13M1 7h2.500M10.500 7H13M2.800 2.800l1.700 1.700M9.500 9.500l1.700 1.700M11.200 2.800L9.500 4.500M4.500 9.500l-1.700 1.700',
	person: c(7, 4, 2.8) + 'M1.500 13c0-7 11-7 11 0z', lock: r(2, 6, 10, 7) + 'M4.500 6V4a2.500 2.500 0 0 1 5 0v2', pie: 'M7 1a6 6 0 1 0 6 6H7zM9.500 1.200a6 6 0 0 1 3.300 3.300H9.500z', clock: c(7, 7, 6) + 'M7 3v4l3 2',
	pencil: 'M1.500 12.500l1-4 7-7 3 3-7 7z', key: c(4.5, 4.5, 3) + 'M7 7l6 6M10.500 10.500l2-2', cycle: 'M12.500 5A6 6 0 0 0 2 4M2 1v3h3M1.500 9A6 6 0 0 0 12 10M12 13v-3H9', pulse: 'M0.500 7h3l2-5 3 10 2-5h3',
	stop: c(7, 7, 6) + 'M2.800 2.800l8.400 8.400', eye: 'M0.500 7c4-6 9-6 13 0-4 6-9 6-13 0z' + c(7, 7, 1.8), wand: 'M1.500 12.500l7-7M10 1v3M8.500 2.500h3M12.500 6v2M4 1.500v2', code: 'M4 3L0.500 7 4 11M10 3l3.500 4-3.500 4',
	down: 'M7 1v11M2.500 7.500L7 12l4.500-4.500', disk: 'M1 13V1h9l3 3v9zM4 1v4h5V1M4 13V8h6v5', ftp: 'M1 11V3h3M1 7h2.500M5.500 3h4M7.500 3v8M11 11V3h1a2 2 0 0 1 0 4h-1', star: 'M7 1l1.800 4 4.200.5-3 3 .8 4.500L7 11l-3.800 2 .8-4.500-3-3 4.200-.5z'
};

// tool id (or "g:" + group id) -> drawing+mark
const T = `
email_accounts person+letter|forwarders forward+letter|email_routing branch+letter|autoresponders reply|default_address at|mailing_lists list+letter|track_delivery pin+letter|global_filters globe+funnel|email_filters funnel|deliverability mailbox|address_importer person+plus|greylisting clock+letter|calendars_sharing calendar+right|calendars_manage calendar+gear|spam_filters funnel+warn|encryption lockbox|boxtrapper trap|wm_password lockbox|wm_contact person|calendars calendar+person|email_disk_usage disk+pie|webmail inbox+letter
file_manager folder+pencil|images picture|directory_privacy eye+folder|disk_usage disk+pie|ftp_accounts person+ftp|ftp_connections branch+ftp|backups clock|web_disk disk+branch|backup_wizard clock|git git|file_restore clock+folder
phpmyadmin table+wand|mysql_databases database+gear|db_wizard database+wand|remote_mysql database+globe|postgresql database+star|pg_wizard database+wand|pg_browser table+eye|db_processes database+pulse
wordpress layout+wand|site_publisher layout+pencil|domains globe|subdomains globe+plus|aliases link|redirects swap+globe|zone_editor globe+pencil|dynamic_dns cycle+globe|dns_tools globe+gear|cloudflare cloud+globe
visitors people+eye|errors page+warn|bandwidth chart+pulse|raw_access page+down|awstats chart+eye|traffic_summary chart+globe|webalizer chart+gear|webalizer_ftp chart+ftp|metrics_editor chart+pencil|resource_usage gauge
ssh_access screen+key|ssh_keys key|ip_blocker globe+stop|ssl_status shield+lock|api_tokens key+code|hotlink link+stop|leech_protection people+stop|modsecurity shield+gear|two_factor phone+lock|wm_client phone+gear
pear php+plus|perl_modules cube+code|nginx_caching gauge+cycle|optimize gauge+up|multiphp php+gear|php_ini php+pencil|app_installer cube+down|nodejs stack+code
terminal screen|cron_jobs watch+gear|track_dns lens+globe|directory_indexes tree|error_pages layout+warn|apache_handlers cog|mime_types page+gear|malware_scans bug+check
account_prefs person+gear|password_security key+lock|change_language speech|contact_info card+letter|user_manager people+gear|manage_team people+gear|theme palette
basic_setup sliders+wand|change_root_password key+lock|servers server+plus|integrations plug+gear|cron_times calendar+clock|stats_config chart+gear|news speech+star|changelog book+clock|customization palette+wand|manage_plugins plug+gear|list_owners people+key|panel_upgrade cycle+up|theme_manager layout+gear|locale_configure speech+gear|locale_copy speech+plus|locale_delete speech+cross|locale_edit speech+pencil|locale_download speech+down|locale_upload speech+up|locale_view speech+eye|server_time watch|root_terminal screen|tweak_settings sliders|update_prefs cycle+gear
change_hostname server+pencil|quota_setup disk+gauge|server_profile server+gear|support_ticket letter+pencil|support_access key+clock|support_center speech+pulse|appconfig link+gear|plugin_file page+gear|manage_hooks link+code|resolver lens+globe
userdir_tweak folder+person|modsec_config shield+gear|modsec_tools shield+pulse|modsec_vendors shield+down|security_policies list+lock|host_access server+lock|external_auth key+globe|password_strength key+pulse|security_advisor shield+eye|security_questions speech+lock|smtp_restrictions letter+stop|compiler_access chip+lock|brute_force shield+stop|firewall shield+globe|root_ssh_keys key+person|wheel_users people+key|xpanel_shield shield+check|sec_events shield+pulse|audit_log page+eye|fork_bomb branch+stop|ssh_password_auth screen+lock|traceroute_tweak branch+globe
alerts bell|webhooks link+code
change_owner person+cycle|multi_owner people+cycle|edit_reseller person+pencil|email_all_resellers people+letter|reseller_ips people+branch|reseller_main_ip people+globe|reseller_center people+gear|reset_resellers people+cycle|reseller_accounts list+people|reseller_usage people+pulse|admin_tokens key+code|contact_manager card+gear|system_mail letter+gear|my_nameservers server+globe|account_ssl shield+lock
apache_config globe+gear|log_rotation page+cycle|webdisk_config disk+gear|webservices_config layout+gear|ftp_config swap+gear|ftp_selection swap+check|mailserver_config inbox+gear|service_certs shield+lock|dns_selection globe+check|service_manager cog+check|mail_config letter+gear|mail_countries globe+lock|mail_domains funnel+lock|greylisting clock+shield|backup_config clock+gear|file_restoration clock+folder|dns_cluster net+globe|reboot_force power+warn|reboot_graceful power+cycle
apache_status gauge+globe|process_log chart+person|service_status server+check|task_queue list+gear|server_info server+eye|monitoring chart+pulse
list_accounts list+person|list_parked link+globe|list_subdomains list+globe|list_suspended pause+person|over_quota disk+warn
change_ip net+pencil|create_account person+plus|email_all_users people+letter|force_password key+cycle|limit_bandwidth gauge+down|manage_suspension pause+gear|manage_demo person+eye|manage_shell screen+person|modify_account person+pencil|change_password key+pencil|quota_modification disk+pencil|raw_apache_log page+down|raw_ftp_log swap+down|unsuspend_bandwidth gauge+check|log_retention page+clock|web_templates page+pencil|rearrange_account disk+right|reset_bandwidth gauge+cycle|terminate_account person+cross|upgrade_account box+up
multi_ip net+pencil|multi_modify people+up|transfer_tool swap+person|email_dns letter+shield|install_perl cube+code|module_installers cube+plus|nginx_manager gauge+gear|system_update screen+up|server_software stack+up|dns_sync globe+cycle|convert_addon globe+person|transfer_review swap+clock|transfer_restore person+down|add_package box+plus|feature_manager gear+check|packages box+pencil|resource_limits gauge+gear
add_zone globe+plus|hostname_a server+plus|delete_zone globe+cross|dns_zone_manager globe+pencil|zone_templates page+pencil|email_routing_config branch+letter|dkim_spf_global mailbox+check|nameserver_report page+eye|park_domain link+plus|dns_cleanup funnel+globe|zone_ttl watch+globe|domain_forwarding swap+globe|nameservers server+globe
db_root_password database+key|db_user_password database+lock|db_map database+person|db_config database+gear|db_hosts database+globe|manage_db_users people+gear|manage_databases database+pencil|admin_phpmyadmin table+wand|db_repair database+wand|admin_db_processes database+pulse|db_upgrade database+up|db_settings database+pencil|ipv6_ranges net+gear|add_ip net+plus|assign_ipv6 net+person|remote_ips server+globe|ip_migration swap+right|rebuild_ip_pool net+cycle|ip_usage net+eye|list_ips list+cross|reserved_ips net+lock|distro_packages box+down|php_ini_editor php+pencil|php_versions php+gear|rebuild_rpmdb database+cycle|easyapache feather+gear
email_deliverability mailbox|mail_reports pin+letter|mail_queue inbox+clock|mail_troubleshooter health+letter|mailbox_conversion mailbox+swap|mail_permissions letter+lock|backup_restore clock+cycle|backup_users people+check|spamd_config shield+gear|mail_stats chart+letter|mail_relayers letter+right|mail_sent list+letter|process_killer flow+stop|ssl_generate shield+plus|ssl_install shield+down|manage_autossl shield+cycle|ssl_hosts shield+lock|ssl_storage shield+folder|ssl_config shield+gear|restart_db database+cycle|restart_dns net+cycle|restart_ftp swap+cycle|restart_http globe+cycle|restart_imap inbox+cycle|restart_mail mailbox+cycle|restart_nginx server+cycle|restart_spam funnel+cycle|restart_virus bug+cycle|restart_cron watch+cycle|restart_php php+cycle|restart_ssh screen+cycle|api_docs book+code|billing bill
process_manager flow+gear|current_disk_usage disk+pie|running_processes flow+eye|plugins plug
g:email letter|g:files folder|g:databases database|g:domains globe|g:metrics chart|g:security shield|g:software cube|g:advanced cog|g:preferences sliders
g:server_config server+gear|g:networking net|g:security_center shield|g:server_contacts card|g:resellers people|g:service_config cog|g:backup clock|g:clusters net|g:system_reboot power|g:server_status gauge|g:account_info list+person|g:account_functions person+gear|g:multi_account people+gear|g:transfers swap|g:themes_group layout|g:locales_group speech+globe|g:packages box|g:dns_functions globe+gear|g:database_services database|g:ip_group net+gear|g:software_group cube|g:mail_admin letter|g:ssl_group shield+lock|g:restart_group cycle|g:development book+code|g:system_health health|g:plugins_group plug
`;
export const ICONS = Object.fromEntries(T.trim().split(/[|\n]/).map((x) => x.trim().split(' ')).map(([id, v]) => [id, v.split('+')]));

// Groups: a drawing with one part filled in the accent colour.
const cog = c(19, 20, 5), heads = c(13, 13, 6);
export const GROUPS = {
	server_config: ['server', r(4, 15, 30, 10)], networking: ['net', c(19, 20, 5)], security_center: ['shield', c(19, 18, 5.5)], server_contacts: ['card', c(12, 17, 4)],
	resellers: ['people', heads], service_config: ['cog', cog], locales: ['speech', 'M3 6h32v22H18l-8 8v-8H3z'], backup: ['folder', c(19, 24, 5)],
	clusters: ['net', c(7, 7, 3) + c(32, 8, 3) + c(7, 33, 3) + c(32, 32, 3)], system_reboot: ['power', c(19, 22, 14.5)], server_status: ['gauge', c(19, 25, 4.5)],
	account_info: ['person', r(25, 25, 13, 10)], account_functions: ['person', c(31, 30, 5.5)], multi_account: ['people', c(33, 33, 5)], transfers: ['swap', 'M25 6l7 7-7 7zM14 20l-7 7 7 7z'],
	themes: ['palette', c(12, 14, 3) + c(21, 11, 3) + c(28, 17, 3) + c(10, 23, 3)], packages: ['box', 'M4 12l6-8h18l6 8z'], dns_functions: ['globe', r(6, 15, 26, 10)],
	database_services: ['database', 'M5 9c0-6 28-6 28 0s-28 6-28 0z'], ip_group: ['globe', c(29, 29, 6.5)], software_group: ['screen', r(3, 6, 32, 7)], mail_admin: ['letter', 'M3 9l16 12L35 9z'],
	system_health: ['health', c(30, 16, 5)], panel_group: ['layout', r(3, 5, 32, 7)], ssl_group: ['page', c(31, 31, 6)], restart_group: ['cycle', c(19, 20, 5)], development: ['chip', r(13, 14, 12, 12)],
	// the groups of accounts: thinner lines
	email: ['letter', 'M3 9l16 12L35 9z', 1.6], files: ['folder', 'M3 16V7h12l4 5h16v4z', 1.6], databases: ['database', 'M5 9c0-6 28-6 28 0s-28 6-28 0z', 1.6], domains: ['globe', r(6, 15, 26, 10), 1.6],
	metrics: ['chart', r(15, 16, 4, 14) + r(29, 10, 4, 20), 1.6], security: ['shield', c(19, 18, 5.5), 1.6], software: ['cube', 'M19 4l15 8-15 8L4 12z', 1.6], advanced: ['cog', cog, 1.6],
	preferences: ['sliders', c(21, 9, 4) + c(12, 20, 4) + c(24, 31, 4), 1.6], soft_div: ['tiles', 'M27.500 2.500l8 8-8 8-8-8z', 1.6],
	plugins_group: ['plug', 'M8 12h22v6a11 11 0 0 1-22 0z']
};
