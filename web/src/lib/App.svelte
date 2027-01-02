<script>
	import { bare, enter, goto, sessionBase, toLogin } from '$lib/nav.js';
	import Reauth from '$lib/components/Reauth.svelte';
	import { brandOf } from '$lib/brand.js';
	import { onMount } from 'svelte';
	import { page } from '$app/state';
		import { meta, session, loadMeta, loadSession, applyTheme, logout } from './stores.js';
	import { t } from './i18n/index.js';
	import { match } from './router.js';
	import { api } from './api.js';
	import { installValidationMessages } from './a11y.js';
	import WebmailShell from './components/WebmailShell.svelte';
	import Shell from './components/Shell.svelte';
	import Toasts from './components/Toasts.svelte';
	import CommandPalette from './components/CommandPalette.svelte';
	import Login from './pages/Login.svelte';
	import ConfirmSender from './pages/ConfirmSender.svelte';
	import LoadFailed from './pages/LoadFailed.svelte';
	import NotFound from './pages/NotFound.svelte';
	import AdminOnly from './pages/AdminOnly.svelte';
	import { pageTitle } from './stores.js';
	import { closedPath } from './tools.js';

	// Route-level code splitting: every page is its own chunk, loaded on first visit.
	const P = {
		Security: () => import('./pages/Security.svelte'),
		Preferences: () => import('./pages/Preferences.svelte')
	};
	const routes = {
		user: [
			['/', () => import('./pages/user/Dashboard.svelte')], ['/server-info', () => import('./pages/user/ServerInfo.svelte')], ['/redirects', () => import('./pages/user/Redirects.svelte')], ['/domains', () => import('./pages/user/Domains.svelte')],
			['/dns', () => import('./pages/user/ZoneList.svelte')], ['/dns/:domain', () => import('./pages/user/ZoneEditor.svelte')], ['/dns/:domain/dnssec', () => import('./pages/user/Dnssec.svelte')],
			['/email/accounts', () => import('./pages/user/EmailAccounts.svelte')], ['/email/forwarders', () => import('./pages/user/Forwarders.svelte')], ['/email/default', () => import('./pages/user/DefaultAddress.svelte')], ['/email/autoresponders', () => import('./pages/user/Autoresponders.svelte')], ['/email/filters', () => import('./pages/user/EmailFilters.svelte')], ['/email/filters/global', () => import('./pages/user/EmailFilters.svelte')], ['/email/spam', () => import('./pages/user/SpamFilters.svelte')], ['/email/track', () => import('./pages/user/TrackDelivery.svelte')], ['/email/lists', () => import('./pages/user/MailingLists.svelte')], ['/dnsx', () => import('./pages/user/DnsTools.svelte')],
			['/email/deliverability', () => import('./pages/user/Deliverability.svelte')], ['/databases', () => import('./pages/user/Databases.svelte')], ['/databases/remote', () => import('./pages/user/RemoteMySQL.svelte')], ['/databases/processes', () => import('./pages/user/DBProcesses.svelte')], ['/postgresql', () => import('./pages/user/PostgreSQL.svelte')],
			['/files', () => import('./pages/user/FileManager.svelte')], ['/files/upload', () => import('./pages/user/Upload.svelte')], ['/ftp', () => import('./pages/user/FTP.svelte')], ['/ftp/anonymous', () => import('./pages/user/FTPAnonymous.svelte')], ['/ftp/sessions', () => import('./pages/user/FTPSessions.svelte')], ['/cron', () => import('./pages/user/Cron.svelte')],
			['/ssl', () => import('./pages/user/SSL.svelte')], ['/php', () => import('./pages/user/PHP.svelte')], ['/disk', () => import('./pages/user/Disk.svelte')], ['/usage', () => import('./pages/user/Usage.svelte')], ['/bandwidth', () => import('./pages/user/Traffic.svelte')], ['/php-ini', () => import('./pages/user/PHPIni.svelte')], ['/api-tokens', () => import('./pages/user/ApiTokens.svelte')], ['/modsecurity', () => import('./pages/user/ModSecurity.svelte')], ['/virus-scanner', () => import('./pages/user/VirusScanner.svelte')], ['/web/privacy', () => import('./pages/user/DirPrivacy.svelte')], ['/web/ip-blocker', () => import('./pages/user/IPBlocker.svelte')], ['/web/hotlink', () => import('./pages/user/Hotlink.svelte')], ['/web/leech', () => import('./pages/user/Leech.svelte')], ['/web/indexes', () => import('./pages/user/Indexes.svelte')], ['/web/error-pages', () => import('./pages/user/ErrorPages.svelte')], ['/web/handlers', () => import('./pages/user/WebTypes.svelte')], ['/web/mime', () => import('./pages/user/WebTypes.svelte')], ['/web/optimize', () => import('./pages/user/Optimize.svelte')], ['/ssh', () => import('./pages/user/SSHKeys.svelte')], ['/git', () => import('./pages/user/Git.svelte')], ['/git/create', () => import('./pages/user/Git.svelte')], ['/git/:id', () => import('./pages/user/GitRepo.svelte')], ['/terminal', () => import('./pages/user/Terminal.svelte')], ['/track-dns', () => import('./pages/user/TrackDNS.svelte')], ['/ddns', () => import('./pages/user/DynamicDNS.svelte')], ['/apps', () => import('./pages/user/Apps.svelte')], ['/installer', () => import('./pages/user/Installer.svelte')], ['/wordpress', () => import('./pages/user/WordPress.svelte')],
			['/logs/error', () => import('./pages/user/Errors.svelte')], ['/logs/access', () => import('./pages/user/RawAccess.svelte')], ['/stats/summary', () => import('./pages/user/TrafficSummary.svelte')], ['/stats/program/:program', () => import('./pages/user/StatsProgram.svelte')], ['/stats/editor', () => import('./pages/user/MetricsEditor.svelte')], ['/backups', () => import('./pages/user/Backups.svelte')], ['/backups/full', () => import('./pages/user/Backups.svelte')], ['/backups/wizard', () => import('./pages/user/BackupWizard.svelte')], ['/backups/files', () => import('./pages/user/FileRestore.svelte')], ['/webdisk', () => import('./pages/user/WebDisk.svelte')], ['/contact', () => import('./pages/user/ContactInfo.svelte')], ['/team', () => import('./pages/user/Team.svelte')], ['/user-manager', () => import('./pages/user/UserManager.svelte')], ['/user-manager/add', () => import('./pages/user/SubUser.svelte')], ['/user-manager/edit/:login', () => import('./pages/user/SubUser.svelte')], ['/language', () => import('./pages/user/Language.svelte')], ['/external-login', () => import('./pages/ExternalLogin.svelte')], ['/security-questions', () => import('./pages/SecurityQuestions.svelte')], ['/two-factor', () => import('./pages/user/TwoFactor.svelte')], ['/web-cache', () => import('./pages/user/WebCache.svelte')], ['/modules/:kind', () => import('./pages/user/Modules.svelte')],
			['/stats/visitors', () => import('./pages/user/Visitors.svelte')], ['/email/device/:id', () => import('./pages/user/Device.svelte')], ['/email/routing', () => import('./pages/user/EmailRouting.svelte')], ['/email/boxtrapper', () => import('./pages/user/BoxTrapper.svelte')], ['/email/encryption', () => import('./pages/user/Encryption.svelte')], ['/calendars', () => import('./pages/user/Calendars.svelte')], ['/calendars/sharing', () => import('./pages/user/Calendars.svelte')], ['/calendars/manage', () => import('./pages/user/Calendars.svelte')], ['/email/disk', () => import('./pages/user/EmailDisk.svelte')], ['/email/greylisting', () => import('./pages/user/Greylisting.svelte')], ['/email/import', () => import('./pages/user/AddressImport.svelte')], ['/ssh-keys', () => import('./pages/user/SSHKeys.svelte')], ['/site-publisher', () => import('./pages/user/SitePublisher.svelte')], ['/images', () => import('./pages/user/Images.svelte')], ['/postgresql/browser', () => import('./pages/user/PgBrowser.svelte')], ['/cloudflare', () => import('./pages/user/Cloudflare.svelte')], // v1.1
			['/plugin/:name', () => import('./pages/PluginPage.svelte')], ['/security', () => import('./pages/user/PasswordSecurity.svelte')], ['/preferences', () => import('./pages/user/AccountPreferences.svelte')]
		],
		admin: [
			['/', () => import('./pages/admin/Dashboard.svelte')], ['/accounts', () => import('./pages/admin/Accounts.svelte')],
			['/accounts/new', () => import('./pages/admin/CreateAccount.svelte')], ['/packages', () => import('./pages/admin/Packages.svelte')], ['/email-deliverability', () => import('./pages/user/Deliverability.svelte')], ['/group/:id', () => import('./pages/admin/ToolGroup.svelte')], ['/packages/:mode', () => import('./pages/admin/Packages.svelte')], ['/limits', () => import('./pages/admin/Isolation.svelte')], ['/shield', () => import('./pages/admin/Shield.svelte')], ['/firewall', () => import('./pages/admin/Firewall.svelte')], ['/brute-force', () => import('./pages/admin/BruteForce.svelte')], ['/bandwidth', () => import('./pages/admin/Bandwidth.svelte')],
			['/services', () => import('./pages/admin/Services.svelte')], ['/integrations', () => import('./pages/admin/Integrations.svelte')], ['/php', () => import('./pages/admin/PHP.svelte')], ['/shell-access', () => import('./pages/admin/ShellAccess.svelte')], ['/php-ini-editor', () => import('./pages/admin/PHPIni.svelte')],
			['/server', () => import('./pages/admin/ServerInfo.svelte')], ['/audit', () => import('./pages/admin/Audit.svelte')], ['/webhooks', () => import('./pages/admin/Webhooks.svelte')], ['/events', () => import('./pages/admin/Events.svelte')], ['/backups', () => import('./pages/admin/Backups.svelte')], ['/db-settings', () => import('./pages/admin/DBSettings.svelte')], ['/dns-cluster', () => import('./pages/admin/DnsCluster.svelte')], ['/plugins', () => import('./pages/admin/Plugins.svelte')], ['/servers', () => import('./pages/admin/Servers.svelte')], ['/transfer', () => import('./pages/admin/TransferTool.svelte')], ['/transfer-selection', () => import('./pages/admin/TransferSelect.svelte')], ['/transfer-session', () => import('./pages/admin/TransferSession.svelte')], ['/transfer-log', () => import('./pages/admin/TransferLog.svelte')], ['/transfer-send', () => import('./pages/admin/TransferSend.svelte')], ['/email-dns', () => import('./pages/admin/EmailDns.svelte')], ['/dns-sync', () => import('./pages/admin/DnsSync.svelte')], ['/transfer-restore', () => import('./pages/admin/TransferRestore.svelte')], ['/transfer-review', () => import('./pages/admin/TransferReview.svelte')], ['/convert-addon', () => import('./pages/admin/ConvertAddon.svelte')],
			['/settings', () => import('./pages/admin/Settings.svelte')], ['/modify-account', () => import('./pages/admin/ModifyAccount.svelte')], ['/edit-reseller', () => import('./pages/admin/EditReseller.svelte')], ['/api-tokens', () => import('./pages/admin/ApiTokens.svelte')], ['/contact-manager', () => import('./pages/admin/Contacts.svelte')], ['/system-mail', () => import('./pages/admin/SystemMail.svelte')], ['/resellers/:task', () => import('./pages/admin/Resellers.svelte')], ['/my-nameservers', () => import('./pages/admin/MyNameservers.svelte')], ['/update-prefs', () => import('./pages/admin/UpdatePrefs.svelte')], ['/monitoring', () => import('./pages/admin/Monitoring.svelte')], ['/alerts', () => import('./pages/admin/Alerts.svelte')],
			['/mail-queue', () => import('./pages/admin/MailQueue.svelte')], ['/mail-troubleshooter', () => import('./pages/admin/MailTroubleshooter.svelte')], ['/ips/:task', () => import('./pages/admin/IPs.svelte')], ['/hostname', () => import('./pages/admin/Hostname.svelte')], ['/autossl', () => import('./pages/admin/AutoSSL.svelte')], ['/ssl/:task', () => import('./pages/admin/ServerSSL.svelte')], ['/mail-config', () => import('./pages/admin/MailConfig.svelte')], ['/apache-config', () => import('./pages/admin/ApacheConfig.svelte')], ['/service-config/:page', () => import('./pages/admin/ServiceConfig.svelte')], ['/service-choice/:service', () => import('./pages/admin/ServiceChoice.svelte')], ['/service-certs', () => import('./pages/admin/ServiceCerts.svelte')], ['/greylisting', () => import('./pages/admin/Greylisting.svelte')], ['/mail-block/:what', () => import('./pages/admin/MailBlock.svelte')], ['/tweak-settings', () => import('./pages/admin/TweakSettings.svelte')], ['/easyapache', () => import('./pages/admin/EasyApache.svelte')], ['/php-extensions', () => import('./pages/admin/PHPExtensions.svelte')], ['/billing', () => import('./pages/admin/Billing.svelte')], // v1.1
			['/support/ticket', () => import('./pages/admin/support/Ticket.svelte')], ['/support/access', () => import('./pages/admin/support/Access.svelte')], ['/support/center', () => import('./pages/admin/support/Center.svelte')], ['/dev/api-docs', () => import('./pages/admin/dev/ApiDocs.svelte')], ['/dev/apps', () => import('./pages/admin/dev/Apps.svelte')], ['/dev/hooks', () => import('./pages/admin/dev/Hooks.svelte')], ['/dev/plugin-file', () => import('./pages/admin/dev/PluginFile.svelte')], ['/server-profile', () => import('./pages/admin/sys/ServerProfile.svelte')], ['/quota-setup', () => import('./pages/admin/sys/QuotaSetup.svelte')], // support and development
			['/root-password', () => import('./pages/admin/sys/RootPassword.svelte')], ['/time', () => import('./pages/admin/sys/ServerTime.svelte')], ['/resolver', () => import('./pages/admin/sys/Resolver.svelte')], ['/reboot', () => import('./pages/admin/sys/Reboot.svelte')], ['/processes', () => import('./pages/admin/sys/Processes.svelte')], ['/running-processes', () => import('./pages/admin/sys/Running.svelte')], ['/disks', () => import('./pages/admin/sys/DiskInfo.svelte')], ['/host/:key', () => import('./pages/admin/sys/HostSwitch.svelte')], ['/root-keys', () => import('./pages/admin/sys/RootKeys.svelte')], ['/modsecurity-configuration', () => import('./pages/admin/modsec/Config.svelte')], ['/modsecurity-tools', () => import('./pages/admin/modsec/Tools.svelte')], ['/modsecurity-vendors', () => import('./pages/admin/modsec/Vendors.svelte')], ['/mailbox-conversion', () => import('./pages/admin/MailConvert.svelte')], ['/mail-permissions', () => import('./pages/admin/MailPermissions.svelte')], ['/spamd', () => import('./pages/admin/Spamd.svelte')], ['/ftp-log', () => import('./pages/admin/FtpLog.svelte')], ['/bandwidth-exceeders', () => import('./pages/admin/BandwidthExceeders.svelte')], ['/log-retention', () => import('./pages/admin/LogRetention.svelte')], ['/web-templates', () => import('./pages/admin/WebTemplates.svelte')], ['/cron-times', () => import('./pages/admin/CronTimes.svelte')], ['/stats-config', () => import('./pages/admin/StatsConfig.svelte')], ['/news', () => import('./pages/admin/News.svelte')], ['/locales/:what', () => import('./pages/admin/Locales.svelte')], ['/changelog', () => import('./pages/admin/ChangeLog.svelte')], ['/customization', () => import('./pages/admin/Customization.svelte')], ['/themes', () => import('./pages/admin/Themes.svelte')], ['/panel-upgrade', () => import('./pages/admin/PanelUpgrade.svelte')], ['/list-owners', () => import('./pages/admin/ListOwners.svelte')], ['/feature-manager', () => import('./pages/admin/FeatureManager.svelte')], ['/backup-users', () => import('./pages/admin/BackupUsers.svelte')], ['/backup-restoration', () => import('./pages/admin/Restore.svelte')], ['/mail-statistics', () => import('./pages/admin/MailStats.svelte')], ['/mail-report/:view', () => import('./pages/admin/MailSenders.svelte')], ['/process-killer', () => import('./pages/admin/ProcessKiller.svelte')], ['/mod-userdir', () => import('./pages/admin/sys/Userdir.svelte')], ['/external-auth', () => import('./pages/admin/ExternalAuth.svelte')], ['/password-strength', () => import('./pages/admin/PasswordStrength.svelte')], ['/security-policies', () => import('./pages/admin/SecurityPolicies.svelte')], ['/external-login', () => import('./pages/ExternalLogin.svelte')], ['/security-questions', () => import('./pages/SecurityQuestions.svelte')], ['/host-access', () => import('./pages/admin/HostAccess.svelte')], ['/security-advisor', () => import('./pages/admin/SecurityAdvisor.svelte')], ['/wheel', () => import('./pages/admin/sys/Wheel.svelte')], ['/database/config', () => import('./pages/admin/db/Config.svelte')], ['/database/upgrade', () => import('./pages/admin/db/Upgrade.svelte')], ['/database/list/:kind', () => import('./pages/admin/db/Manage.svelte')], ['/database/:task', () => import('./pages/admin/db/Tasks.svelte')], ['/terminate', () => import('./pages/admin/Terminate.svelte')], ['/restart/:service', () => import('./pages/admin/sys/RestartService.svelte')], ['/service-status', () => import('./pages/admin/sys/ServiceStatus.svelte')], ['/task-queue', () => import('./pages/admin/sys/TaskQueue.svelte')], ['/process-log', () => import('./pages/admin/sys/ProcessLog.svelte')], ['/apache-status', () => import('./pages/admin/sys/ApacheStatus.svelte')], ['/nginx-manager', () => import('./pages/admin/NginxManager.svelte')], ['/server-modules', () => import('./pages/admin/ServerModules.svelte')], ['/server-modules/:kind', () => import('./pages/admin/ServerModules.svelte')], ['/update-packages/:what', () => import('./pages/admin/SystemUpdate.svelte')], ['/distro-packages', () => import('./pages/admin/sys/DistroPackages.svelte')], ['/terminal', () => import('./pages/admin/sys/RootTerminal.svelte')], // v1.2 server functions
			['/account-enhancements', () => import('./pages/admin/Enhancements.svelte')], ['/database-profiles', () => import('./pages/admin/DBProfiles.svelte')], ['/config-cluster', () => import('./pages/admin/ConfigCluster.svelte')], ['/shield/scanner', () => import('./pages/admin/VirusConf.svelte')], ['/for/:tool', () => import('./pages/admin/For.svelte')], ['/force-password', () => import('./pages/admin/ForcePassword.svelte')], ['/reset-bandwidth', () => import('./pages/admin/ResetBandwidth.svelte')], ['/account-fn/:fn', () => import('./pages/admin/AccountFn.svelte')], ['/multi-fn/:fn', () => import('./pages/admin/MultiAccounts.svelte')], ['/list/suspended', () => import('./pages/admin/SuspendedList.svelte')], ['/list/:what', () => import('./pages/admin/DomainLists.svelte')], ['/dns-zones', () => import('./pages/admin/DnsZones.svelte')], ['/dns-tasks/:task', () => import('./pages/admin/DnsTasks.svelte')], ['/announce', () => import('./pages/admin/Announce.svelte')], // v1.2 account and DNS functions
			['/plugin/:name', () => import('./pages/PluginPage.svelte')], ['/security', P.Security], ['/preferences', P.Preferences]
		]
	};
	routes.webmail = [
		['/', () => import('./pages/webmail/Home.svelte')], ['/client', () => import('./pages/user/Device.svelte')],
		['/password', () => import('./pages/webmail/Settings.svelte')], ['/contact', () => import('./pages/webmail/Settings.svelte')],
		...routes.user.filter(([p]) => ['/email/forwarders', '/email/autoresponders', '/email/filters', '/email/track', '/email/boxtrapper'].includes(p))
	];
	const loaded = new Map(); // loader -> component, so a revisit renders without waiting

	let ready = $state(false);
	let sys = $state(null);
	let realm = $derived($meta?.realm ?? 'user');
	let path = $derived(bare(page.url.pathname).replace(/\/+$/, '') || '/');
	// Remount the page when the path OR the query string changes (/accounts?status=… -> /accounts?role=…),
	// so pages that read ?new=1 / ?kind= / ?q= on init always reflect the URL. The File Manager keeps its
	// own ?path= in sync without a remount.
	let viewKey = $derived(path === '/files' ? path : path + page.url.search);
	let isSender = $derived(path.startsWith('/login/sender/')); // opened by strangers from a BoxTrapper message
	let isLogin = $derived(isSender || isLoginPage);
	let isLoginPage = $derived(path === '/login' || path === '/login/reset' || path.startsWith('/login/once/') || path.startsWith('/login/set/'));
	let role = $derived($session?.user?.role);
	let resolved = $derived.by(() => {
		for (const [pat, load] of routes[realm] ?? []) {
			const params = match(pat, path);
			if (!params) continue;
			// R2-UX-01: resellers share the admin port but never get the administrator's tools
			if (realm === 'admin' && role && role !== 'admin' && closedPath(path, role)) return { comp: AdminOnly, params };
			return { load, params };
		}
		return { comp: NotFound, params: {} };
	});
	let comp = $state.raw(null);
	let compFor = $state.raw(null); // raw: compared by identity with resolved
	$effect(() => {
		const r = resolved;
		if (r.comp) { comp = r.comp; compFor = r; return; }
		if (loaded.has(r.load)) { comp = loaded.get(r.load); compFor = r; return; }
		r.load().then((m) => { loaded.set(r.load, m.default); if (resolved === r) { comp = m.default; compFor = r; } }).catch(() => {
			// After an update of the panel an open tab asks for files that are gone: load the new
			// panel once. A second failure within a minute is shown.
			const last = Number(sessionStorage.getItem('xp_reload') || 0);
			if (Date.now() - last > 60000) { sessionStorage.setItem('xp_reload', String(Date.now())); location.reload(); return; }
			if (resolved === r) { comp = LoadFailed; compFor = r; }
		});
	});

	onMount(async () => {
		if (localStorage.getItem('xp_theme')) applyTheme(localStorage.getItem('xp_theme'));
		installValidationMessages();
		try { await loadMeta(); } catch {}
		await loadSession();
		if ($session && path === '/logout') { // the way out of a plugin
			location.replace((await logout()) || '/login');
			return;
		}
		// the frame and its page appear together
		const r = resolved;
		if ($session && !isLogin && r.load && !loaded.has(r.load)) {
			await Promise.race([r.load().then((m) => loaded.set(r.load, m.default)).catch(() => {}), new Promise((end) => setTimeout(end, 4000))]);
		}
		if (r.load && loaded.has(r.load)) { comp = loaded.get(r.load); compFor = r; }
		ready = true;
		window.addEventListener('xp:unauthenticated', () => { session.set(null); toLogin(bare(location.pathname) + location.search, 'session_over'); });
	});

	$effect(() => {
		if (!ready) return;
		if (!$session && !isLogin) toLogin(path + page.url.search, sessionBase() ? 'session_over' : '');
		// Force Password Change: nothing else opens until a new password is set
		const first = { password: '/security', two_factor: '/security', questions: '/security-questions' }[$session?.must];
		if (first && path !== first) goto(first);
		if ($session && path === '/login') enter(page.url.searchParams.get('next'));
	});

	$effect(() => {
		if (ready && $session && realm === 'admin' && $session.user.role === 'admin') {
			const strip = () => { if (!document.hidden) api.get('/admin/server').then((r) => (sys = r.sys)).catch(() => {}); };
			if ($session.sys) sys = $session.sys; else strip();
			const timer = setInterval(strip, 60000); // the load averages in the header
			return () => clearInterval(timer);
		}
	});

	// After a client-side navigation, move focus to the new page (screen readers announce it).
	let standalone = $derived(realm === 'user' && (path === '/files' || path === '/files/upload')); // the File Manager has a window of its own
	let lastKey = '';
	$effect(() => {
		const k = viewKey;
		if (!ready || !$session) return;
		if (lastKey && lastKey !== k) {
			const a = document.activeElement;
			if (!a || a === document.body || a.closest('aside') || a.closest('.results')) {
				// R2-UX-07: a dialog the new page opened (…?wizard=1, ?new=1) keeps its focus
				setTimeout(() => {
					const act = document.activeElement;
					if (document.querySelector('[role=dialog][aria-modal=true]') || act?.closest?.('[role=dialog]')) return;
					if (act && act !== document.body && act.closest?.('main')) return;
					document.getElementById('main-content')?.focus({ preventScroll: true });
				}, 60);
			}
		}
		lastKey = k;
	});

	// R2-UX-24: per-route title "<page> — <panel> — xPanel" (PageHead publishes <page>)
	$effect(() => {
		const name = realm === 'admin' ? $t('app.admin_title') : $t('app.user_title');
		const pageName = isLogin || !$session ? $t('login.submit') : $pageTitle;
		document.title = [pageName, name, brandOf(realm)].filter(Boolean).join(' — ');
	});
	// R2-UX-36: "Follow system" follows later OS theme switches too
	onMount(() => {
		const mq = matchMedia('(prefers-color-scheme: dark)');
		const on = () => { if (localStorage.getItem('xp_theme') === 'system') applyTheme('system'); };
		mq.addEventListener?.('change', on);
		return () => mq.removeEventListener?.('change', on);
	});
</script>

{#if !ready}
	<div class="boot" aria-busy="true"></div>
{:else if isSender}
	<ConfirmSender />
{:else if isLogin || !$session}
	<Login {realm} />
{:else}
	{#if standalone}
		{#if comp && compFor === resolved}{@const C = comp}<main id="main-content" tabindex="-1"><C params={resolved.params} {realm} /></main>{/if}
	{:else}
	{@const Frame = realm === 'webmail' ? WebmailShell : Shell}
	<Frame {realm} {sys}>
		{#key viewKey}
			{#if comp && compFor === resolved}
				{@const C = comp}
				<C params={resolved.params} {realm} />
			{:else}
				<p class="muted loading" aria-busy="true">{$t('common.loading')}</p>
			{/if}
		{/key}
	</Frame>
	{/if}
	{#if realm !== 'webmail'}<CommandPalette {realm} />{/if}
{/if}
{#if $session}<Reauth />{/if}
<Toasts />

<style>
	.boot { min-height: 100vh; background: var(--bg); }
	.loading { padding: 24px 0; }
</style>
