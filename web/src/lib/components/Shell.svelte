<script>
	import { untrack } from 'svelte';
	import { bare, toLogin, u } from '$lib/nav.js';
	import { brandOf, ADMIN_SUFFIX } from '$lib/brand.js';
	import { LayoutTemplate, Wrench, Globe, KeyRound, Lock, Contact, RefreshCw, SlidersHorizontal, Search, Bell, Moon, Sun, ChevronDown, ChevronRight, LogOut, UserCog, Menu, ArrowLeftCircle, User, X, CheckCircle2, XCircle, Languages, ArrowDown, ArrowUp, ArrowUpDown, UserRound, Users, UserPlus } from '@lucide/svelte';
	import Logo from './Logo.svelte';
	import ToolIcon from './ToolIcon.svelte';
	import { t, fmt, languages, locale, setLocale } from '$lib/i18n/index.js';
	import { session, meta, paletteOpen, logout, applyTheme } from '$lib/stores.js';
	import { adminGroups, allTools, visibleGroups, hasFeature, fullPage } from '$lib/tools.js';
	import { openTool, toolTag, toolProps } from '$lib/actions.js';
	import { api } from '$lib/api.js';
	import { norm, toolHaystack, matches, score } from '$lib/search.js';
	import { auditLabel } from '$lib/util.js';
	import { trapFocus } from '$lib/a11y.js';
		import { page } from '$app/state';

	let { realm, sys = null, children } = $props();

	let q = $state('');
	let searchEl = $state();
	let showResults = $state(false);
	let activeIdx = $state(0);
	let userMenu = $state(false);
	let mobileNav = $state(false);
	let sideQ = $state((typeof sessionStorage !== 'undefined' && sessionStorage.getItem('xp_menu_q')) || ''); // stays while pages change
	$effect(() => sessionStorage.setItem('xp_menu_q', sideQ));
	let entities = $state(null); // accounts (admin) or domains (user) for the top-bar search
	let theme = $state(typeof document !== 'undefined' ? document.documentElement.dataset.theme || 'light' : 'light');
	let catsEl = $state(null); // the menu stays where it was when the next page loads
	$effect(() => { if (catsEl) untrack(() => (catsEl.scrollTop = Number(sessionStorage.getItem('xp_menu_top') || 0))); });
	let openCats = $state(JSON.parse((typeof localStorage !== 'undefined' && localStorage.getItem('xp_admin_cats')) || 'null') ?? adminGroups.map((g) => g.id));

	// notifications (recent audit events; hidden where the API offers none)
	let notifOpen = $state(false);
	let notif = $state(null); // null = not loaded, [] = loaded
	let notifAvailable = $state(false);
	let seenId = $state(Number((typeof localStorage !== 'undefined' && localStorage.getItem('xp_notif_seen')) || 0));
	let unread = $derived((notif ?? []).filter((n) => n.id > seenId).length);

	const userNav = [
		{ to: '/', icon: Wrench, key: 'nav.tools', match: ['/'] },
		{ to: '/site-publisher', icon: LayoutTemplate, key: 'tools.site_publisher', match: ['/site-publisher'], feature: 'site_publisher' },
		{ to: '/wordpress', app: 'wordpress', key: 'nav.wordpress', match: ['/wordpress'] },
		{ to: '/user-manager', icon: UserPlus, key: 'tools.user_manager', match: ['/user-manager'] }
	]

	let me = $derived($session?.user);
	let groups = $derived(visibleGroups('admin', me?.role, $session?.features));
	let userNavShown = $derived(userNav.filter((n) => !n.feature || hasFeature($session?.features, n.feature)));
	let cur = $derived(bare(page.url.pathname));
	let curSearch = $derived(page.url.search.replace(/^\?/, ''));

	// Exactly one highlighted entry: the longest matching prefix (user) / first exact match (admin).
	let activeUserNav = $derived.by(() => {
		let best = null, len = -1;
		for (const n of userNav) for (const m of n.match) {
			const hit = m === '/' ? cur === '/' : cur === m || cur.startsWith(m + '/');
			if (hit && m.length > len) { best = n.to; len = m.length; }
		}
		return best;
	});
	let activeToolId = $derived.by(() => {
		const all = groups.flatMap((g) => g.tools).filter((x) => x.to);
		const exact = all.find((x) => { const [p, qq = ''] = x.to.split('?'); return p === cur && qq === curSearch; });
		if (exact) return exact.id;
		return all.find((x) => x.to.split('?')[0] === cur)?.id ?? null;
	});

	function visibleTools() {
		return allTools(realm, me?.role, $session?.features);
	}
	// R2-UX-31: the palette shortcut is Ctrl K everywhere except on macOS (⌘ K).
	const isMac = typeof navigator !== 'undefined' && /mac/i.test(navigator.userAgentData?.platform || navigator.platform || '');
	let badge = $derived(unread > 9 ? '9+' : String(unread));
	const printedAt = new Date();
	let results = $derived.by(() => {
		const query = q.trim();
		if (!query) return [];
		const tools = visibleTools()
			.filter((x) => matches(toolHaystack(x), query))
			.map((x) => ({ kind: 'tool', tool: x, label: $t('tools.' + x.id), sub: $t('groups.' + x.group), icon: x.icon }));
		const ents = (entities ?? [])
			.filter((e) => matches(e.hay, query))
			.map((e) => ({ kind: 'entity', to: e.to, label: e.label, sub: e.sub, icon: e.icon }));
		return [...tools, ...ents].sort((a, b) => score(a.label, query) - score(b.label, query)).slice(0, 10);
	});
	$effect(() => { results; activeIdx = 0; });

	async function loadEntities() {
		if (entities) return;
		entities = [];
		try {
			if (realm === 'admin') {
				const list = await api.get('/admin/accounts');
				entities = list.map((a) => ({ to: '/accounts?q=' + encodeURIComponent(a.username), label: a.username, sub: a.primary_domain + ' · ' + $t('shell.account'), hay: [a.username, a.primary_domain, a.email].join(' '), icon: User }));
			} else {
				const list = await api.get('/user/domains');
				entities = list.map((d) => ({ to: d.kind === 'sub' ? '/domains' : '/dns/' + d.name, label: d.name, sub: $t('domains.kind_' + d.kind), hay: d.name, icon: Globe }));
			}
		} catch { /* search still works for tools */ }
	}

	let sideGroups = $derived.by(() => {
		const query = sideQ.trim();
		if (!query) return groups;
		return groups
			.map((g) => ({ ...g, tools: g.tools.filter((x) => matches(toolHaystack({ ...x, group: g.id }), query)) }))
			.filter((g) => g.tools.length);
	});

	function toggleCat(id) {
		openCats = openCats.includes(id) ? openCats.filter((x) => x !== id) : [...openCats, id];
		localStorage.setItem('xp_admin_cats', JSON.stringify(openCats));
	}
	function expandAll(v) {
		openCats = v ? groups.map((g) => g.id) : [];
		localStorage.setItem('xp_admin_cats', JSON.stringify(openCats));
	}
	async function toggleTheme() {
		theme = theme === 'dark' ? 'light' : 'dark';
		applyTheme(theme);
		try { await api.put('/account/preferences', { theme }); } catch {}
	}
	async function changeLang(code) {
		setLocale(code);
		try { await api.put('/account/preferences', { lang: code }); } catch {}
	}
	// "Reset Page Settings": forgets what this browser remembers about lists and boxes.
	function resetPages() {
		for (const k of Object.keys(localStorage)) if (k.startsWith('xp_') && !['xp_lang', 'xp_theme'].includes(k)) localStorage.removeItem(k);
		location.reload();
	}
	async function doLogout() {
		const url = await logout();
		if (url) location.href = url; else toLogin('', 'logged_out');
	}
	function closeAll() { userMenu = false; notifOpen = false; }
	function onKey(e) {
		const tag = (e.target?.tagName || '').toLowerCase();
		const typing = tag === 'input' || tag === 'textarea' || tag === 'select' || e.target?.isContentEditable;
		if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') { e.preventDefault(); $paletteOpen = !$paletteOpen; }
		else if ((e.ctrlKey || e.metaKey) && e.key === '/') { e.preventDefault(); (document.getElementById('side-search') || searchEl)?.focus(); }
		else if (e.key === '/' && !typing && !document.querySelector('[role=dialog]')) { e.preventDefault(); if (searchEl?.offsetParent) searchEl.focus(); else $paletteOpen = true; }
		else if (e.key === 'Escape') {
			if (mobileNav) { mobileNav = false; document.querySelector('.burger')?.focus(); }
			if (userMenu || notifOpen) { closeAll(); }
		}
	}
	function pick(r) {
		q = ''; showResults = false; searchEl?.blur();
		if (r.kind === 'tool') openTool(r.tool); else location.assign(u(r.to));
	}
	function searchKey(e) {
		if (e.key === 'ArrowDown') { e.preventDefault(); showResults = true; activeIdx = Math.min(activeIdx + 1, results.length - 1); }
		else if (e.key === 'ArrowUp') { e.preventDefault(); activeIdx = Math.max(activeIdx - 1, 0); }
		else if (e.key === 'Enter' && results[activeIdx]) { e.preventDefault(); pick(results[activeIdx]); }
		else if (e.key === 'Escape') { e.stopPropagation(); if (q) q = ''; else searchEl.blur(); }
	}

	// notifications
	// Admins read the full audit log; resellers and hosting users read their own
	// activity feed (GET /account/activity, which also lists failed logins against them).
	let fullAudit = $derived(realm === 'admin' && me?.role === 'admin');
	async function loadNotif() {
		try {
			if (fullAudit) notif = await api.get('/admin/audit?limit=10', { noRedirect: true });
			else notif = (await api.get('/account/activity?limit=10', { noRedirect: true })).items;
			notifAvailable = true;
		} catch { notifAvailable = false; notif = null; }
	}
	$effect(() => { if (me) loadNotif(); });
	function toggleNotif(e) {
		e.stopPropagation();
		userMenu = false;
		notifOpen = !notifOpen;
		if (notifOpen) {
			loadNotif().then(() => {
				const max = Math.max(seenId, ...(notif ?? []).map((n) => n.id));
				seenId = max;
				localStorage.setItem('xp_notif_seen', String(max));
			});
		}
	}
	function menuKey(e) {
		const items = [...e.currentTarget.querySelectorAll('[role=menuitem]')];
		const i = items.indexOf(document.activeElement);
		if (e.key === 'ArrowDown') { e.preventDefault(); items[(i + 1) % items.length]?.focus(); }
		else if (e.key === 'ArrowUp') { e.preventDefault(); items[(i - 1 + items.length) % items.length]?.focus(); }
		else if (e.key === 'Escape') { e.preventDefault(); userMenu = false; document.getElementById('um-btn')?.focus(); }
	}
	function focusFirstItem(node) { setTimeout(() => node.querySelector('[role=menuitem]')?.focus(), 0); }

	$effect(() => {
		// lock page scroll while the mobile drawer is open
		document.body.style.overflow = mobileNav ? 'hidden' : '';
		return () => (document.body.style.overflow = '');
	});
	$effect(() => { cur; mobileNav = false; });
</script>

{#snippet toolsMark()}
	<svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M3 5l2-2 3.500 2 .5 2.500 3 3M9 7.500L7.500 9 5 8.500 3 5M13.500 15l1.500-1.500 1.200.300 4.600 4.700a1.600 1.600 0 0 1-2.300 2.300l-4.700-4.600z" /><path d="M20.700 6.200l-2.900 2.900-2.300-.600-.600-2.300 2.900-2.900a5 5 0 0 0-6.200 6.300L3.700 17.500a2 2 0 0 0 2.800 2.800l7.900-7.900a5 5 0 0 0 6.300-6.200z" /></svg>
{/snippet}

{#snippet wp()}
	<!-- WordPress mark, Simple Icons (CC0) -->
	<svg width="24" height="24" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M21.469 6.825c.84 1.537 1.318 3.3 1.318 5.175 0 3.979-2.156 7.456-5.363 9.325l3.295-9.527c.615-1.54.82-2.771.82-3.864 0-.405-.026-.78-.07-1.11m-7.981.105c.647-.03 1.232-.105 1.232-.105.582-.075.514-.93-.067-.899 0 0-1.755.135-2.88.135-1.064 0-2.85-.15-2.85-.15-.585-.03-.661.855-.075.885 0 0 .54.061 1.125.09l1.68 4.605-2.37 7.08L5.354 6.9c.649-.03 1.234-.1 1.234-.1.585-.075.516-.93-.065-.896 0 0-1.746.138-2.874.138-.2 0-.438-.008-.69-.015C4.911 3.15 8.235 1.215 12 1.215c2.809 0 5.365 1.072 7.286 2.833-.046-.003-.091-.009-.141-.009-1.06 0-1.812.923-1.812 1.914 0 .89.513 1.643 1.06 2.531.411.72.89 1.643.89 2.977 0 .915-.354 1.994-.821 3.479l-1.075 3.585-3.9-11.61.001.014zM12 22.784c-1.059 0-2.081-.153-3.048-.437l3.237-9.406 3.315 9.087c.024.053.05.101.078.149-1.12.393-2.325.609-3.582.609M1.211 12c0-1.564.336-3.05.935-4.39L7.29 21.709C3.694 19.96 1.212 16.271 1.211 12M12 0C5.385 0 0 5.385 0 12s5.385 12 12 12 12-5.385 12-12S18.615 0 12 0" /></svg>
{/snippet}

<svelte:window onkeydown={onKey} onclick={closeAll} />

<a class="skip" href="#main-content">{$t('shell.skip_to_content')}</a>
<!-- every link loads its page afresh, also the one that is open -->
<div class="shell" class:admin={realm === 'admin'} data-sveltekit-reload>
	{#if mobileNav}<div class="drawer-backdrop" role="presentation" onclick={() => (mobileNav = false)}></div>{/if}
	<aside class:open={mobileNav} id="side-nav" aria-label={$t('shell.navigation')}>
		<div class="brand-row">
			<a class="brand" href={u('/')}><Logo suffix={realm === 'admin' ? ADMIN_SUFFIX : ''} size={realm === 'admin' ? 30 : 37} /><span class="sr-only"> — {$t('nav.home')}</span></a>
			<button class="btn ghost sm close-nav" aria-label={$t('common.close')} onclick={() => (mobileNav = false)}><X size={18} /></button>
		</div>
		{#if realm === 'admin'}
			<div class="exp">
				<button onclick={() => expandAll(true)}><ArrowDown size={15} /> {$t('shell.expand')}</button>
				<button onclick={() => expandAll(false)}><ArrowUp size={15} /> {$t('shell.collapse')}</button>
			</div>
			<div class="side-search">
				<input id="side-search" type="search" bind:value={sideQ} placeholder={$t('shell.search_menu')} aria-label={$t('shell.search_menu')} />
			</div>
			<nav class="cats" bind:this={catsEl} onscroll={() => sessionStorage.setItem('xp_menu_top', String(catsEl.scrollTop))} aria-label={$t('shell.navigation')}>
				{#each sideGroups as g}
					{@const open = openCats.includes(g.id) || sideQ.trim() !== ''}
					<div class="cat">
						<button class="cat-h" aria-expanded={open} onclick={() => toggleCat(g.id)}>
							{#if open}<ChevronDown size={14} />{:else}<ChevronRight size={14} />{/if}
							<span>{$t('groups.' + g.id)}</span>
						</button>
						{#if open}
							<ul>
								{#each g.tools as tool}
									<li>
										<svelte:element this={toolTag(tool)} {...toolProps(tool)} class="cat-l" class:active={tool.id === activeToolId} aria-current={tool.id === activeToolId ? 'page' : undefined}>
											{$t('tools.' + tool.id)}
										</svelte:element>
									</li>
								{/each}
							</ul>
						{/if}
					</div>
				{:else}
					<p class="side-empty">{$t('palette.no_results')}</p>
				{/each}
			</nav>
		{:else}
			<nav class="main-nav" aria-label={$t('shell.navigation')}>
				{#each userNavShown as n}
					<a href={u(n.to)} class:active={activeUserNav === n.to} aria-current={activeUserNav === n.to ? 'page' : undefined}>
						{#if n.app}{@render wp()}{:else if n.to === '/'}{@render toolsMark()}{:else}<n.icon size={24} strokeWidth={1.5} aria-hidden="true" />{/if} <span>{$t(n.key)}</span>
					</a>
				{/each}
				{#each ($session?.plugins ?? []).filter((x) => x.side) as x (x.name)}
					<a href={fullPage(x)}>{@render wp()} <span>{x.title}</span></a>
				{/each}
			</nav>
		{/if}
	</aside>

	<div class="main">
		<div class="head">
		{#if realm === 'admin'}
			<div class="metastrip" role="region" aria-label={$t('shell.server_strip')}>
				<span><em>{$t('shell.username')}</em> {me?.username}</span>
				<span class="ellip"><em>{$t('shell.hostname')}</em> {sys?.hostname || $meta?.hostname || '—'}</span>
				{#if sys?.os}<span class="hide-sm"><em>{$t('shell.os')}</em> {sys.os}</span>{/if}
				<span class="hide-sm"><em>{$t('shell.version')}</em> {$meta?.version}</span>
				{#if sys?.load}
					{@const trend = sys.load[0] > sys.load[1] * 1.05 ? 'up' : sys.load[0] < sys.load[1] * 0.95 ? 'down' : 'same'}
					<svelte:element this={me?.role === 'admin' ? 'a' : 'span'} class="push hide-sm load" href={me?.role === 'admin' ? u('/processes') : undefined} title={$t('shell.load_' + trend)}><em>{$t('shell.load')}</em>
						<span class="tr {trend}" role="img" aria-label={$t('shell.load_' + trend)}>{#if trend === 'up'}<ArrowUp size={13} />{:else if trend === 'down'}<ArrowDown size={13} />{:else}<ArrowUpDown size={13} />{/if}</span> {sys.load.map((x) => x.toFixed(2)).join('  ')}</svelte:element>
				{/if}
			</div>
		{/if}
		{#if $session?.impersonator}
			<div class="imp">
				<ArrowLeftCircle size={15} />
				<span class="grow">{$t('shell.impersonating', { admin: $session.impersonator, user: me?.username })}</span>
				<button class="linkbtn" onclick={doLogout}>{$t('shell.end_impersonation')}</button>
			</div>
		{/if}
		<header class="topbar">
			<button class="btn ghost sm burger" aria-label={$t('shell.menu')} aria-controls="side-nav" aria-expanded={mobileNav} onclick={(e) => { e.stopPropagation(); mobileNav = !mobileNav; }}><Menu size={18} /></button>
			<a class="mlogo" href={u('/')} aria-label={$t('nav.home')}><Logo suffix={realm === 'admin' ? ADMIN_SUFFIX : ''} size={26} word={false} /></a>
			<div class="spacer"></div>
			<div class="search">
				<input bind:this={searchEl} type="search" bind:value={q}
					onfocus={() => { showResults = true; loadEntities(); }} onblur={() => setTimeout(() => (showResults = false), 150)}
					oninput={() => (showResults = true)} onkeydown={searchKey}
					role="combobox" aria-expanded={showResults && !!q.trim()} aria-haspopup="listbox" aria-autocomplete="list" aria-controls="search-results" aria-activedescendant={showResults && results[activeIdx] ? 'sr-' + activeIdx : undefined}
					placeholder={realm === 'admin' ? $t('shell.search_admin') : $t('shell.search_tools')} aria-label={realm === 'admin' ? $t('shell.search_admin') : $t('shell.search_tools')} />
				<Search size={16} aria-hidden="true" />
				{#if showResults && q.trim()}
					<ul class="results card" id="search-results" role="listbox" aria-label={$t('shell.search_results')}>
						{#each results as r, i}
							<li id={'sr-' + i} role="option" aria-selected={i === activeIdx}>
								<button tabindex="-1" class:sel={i === activeIdx} onmousedown={(e) => { e.preventDefault(); pick(r); }} onmouseenter={() => (activeIdx = i)}>
									<ToolIcon icon={r.icon} size={20} /> <span class="grow">{r.label}</span> <span class="muted small">{r.sub}</span>
								</button>
							</li>
						{:else}
							<li class="noresult muted small" role="option" aria-selected="false" aria-disabled="true">{$t('palette.no_results')}</li>
						{/each}
					</ul>
				{/if}
			</div>
			<button class="btn ghost sm msearch" onclick={() => ($paletteOpen = true)} aria-label={$t('common.search')}><Search size={18} /></button>
			{#if notifAvailable}
				<div class="um">
					<button class="btn ghost sm bell" onclick={toggleNotif} aria-haspopup="dialog" aria-expanded={notifOpen} title={$t('shell.notifications')}>
						<Bell size={17} aria-hidden="true" /><span class="sr-only">{unread ? $t('shell.notifications_unread', { n: unread }) : $t('shell.notifications')}</span>{#if unread}<span class="dotn" aria-hidden="true">{badge}</span>{/if}
					</button>
					{#if notifOpen}
						<!-- svelte-ignore a11y_click_events_have_key_events -->
						<div class="menu notif card" role="dialog" aria-label={$t('shell.notifications')} tabindex="-1" onclick={(e) => e.stopPropagation()} use:trapFocus={{ onEscape: () => { notifOpen = false; document.querySelector('.bell')?.focus(); } }}>
							<div class="nh"><b class="grow">{$t('shell.recent_activity')}</b>{#if fullAudit}<a href={u('/audit')} onclick={() => (notifOpen = false)}>{$t('shell.view_all')}</a>{/if}</div>
							<ul>
								{#each notif ?? [] as n}
									<li>
										{#if n.ok}<CheckCircle2 size={15} class="okc" />{:else}<XCircle size={15} class="badc" />{/if}
										<div class="grow"><div>{auditLabel(n.action)}{#if n.target && n.target !== n.actor} <span class="muted">{n.target}</span>{/if}</div>
											<div class="muted small">{n.actor || '—'} · {$fmt.date(n.at)}</div></div>
									</li>
								{:else}
									<li class="muted">{$t('shell.no_activity')}</li>
								{/each}
							</ul>
						</div>
					{/if}
				</div>
			{/if}
			<div class="um">
				<button id="um-btn" class="btn ghost sm user" onclick={(e) => { e.stopPropagation(); notifOpen = false; userMenu = !userMenu; }} aria-haspopup="menu" aria-expanded={userMenu}>
					<UserRound size={17} aria-hidden="true" /><span class="sr-only">{$t('shell.user_menu', { user: me?.username ?? '' })}</span>
				</button>
				{#if userMenu}
					<div class="menu card" class:um2={realm === 'user'} role="menu" tabindex="-1" onkeydown={menuKey} onclick={(e) => e.stopPropagation()} use:focusFirstItem>
						{#if realm === 'user'}
							{#if $session?.team}<b class="tm">{$session.team.login}</b>{:else}<a href={u('/preferences')} role="menuitem" onclick={() => (userMenu = false)}><SlidersHorizontal size={18} /> {$t('shell.account_prefs')}</a>{/if}
							<a href={u('/security')} role="menuitem" onclick={() => (userMenu = false)}><Lock size={18} /> {$t('nav.security')}</a>
							{#if !$session?.team}<a href={u('/language')} role="menuitem" onclick={() => (userMenu = false)}><Languages size={18} /> {$t('tools.change_language')}</a>
							<a href={u('/contact')} role="menuitem" onclick={() => (userMenu = false)}><Contact size={18} /> {$t('tools.contact_info')}</a>
							<a href={u('/team')} role="menuitem" onclick={() => (userMenu = false)}><Users size={18} /> {$t('tools.manage_team')}</a>{/if}
							<button role="menuitem" onclick={resetPages}><RefreshCw size={18} /> {$t('shell.reset_pages')}</button>
							<button role="menuitem" class="out" onclick={doLogout}><LogOut size={18} /> {$t('shell.logout')}</button>
						{:else}
						<a href={u('/preferences')} role="menuitem" onclick={() => (userMenu = false)}><UserCog size={15} /> {$t('nav.preferences')}</a>
						<a href={u('/security')} role="menuitem" onclick={() => (userMenu = false)}><KeyRound size={15} /> {$t('nav.security')}</a>
						<button role="menuitem" onclick={() => { toggleTheme(); userMenu = false; }}>{#if theme === 'dark'}<Sun size={15} />{:else}<Moon size={15} />{/if} {$t('prefs.theme_toggle')}</button>
						{#each languages.filter((l) => l.code !== $locale) as l}
							<button role="menuitem" onclick={() => { changeLang(l.code); userMenu = false; }}><Languages size={15} /> {l.name}</button>
						{/each}
						<button role="menuitem" onclick={doLogout}><LogOut size={15} /> {$t('shell.logout')}</button>
						{/if}
					</div>
				{/if}
			</div>
		</header>
		</div>
		{#if userMenu && realm === 'user'}<div class="veil" aria-hidden="true"></div>{/if}
		<main class="content" id="main-content" tabindex="-1">
			<div class="printhead" aria-hidden="true">{brandOf(realm)} · {sys?.hostname || $meta?.hostname || ''} · {me?.username} · {$fmt.date(Math.floor(printedAt.getTime() / 1000))}</div>
			{@render children()}
		</main>
		{#if realm}<footer class="foot"><Logo suffix={realm === 'admin' ? ADMIN_SUFFIX : ''} size={26} light={false} /> <span>{$meta?.version ?? ''}</span><nav aria-label={$t('shell.navigation')}><a href={u('/')}>{$t('nav.home')}</a><a href={u('/security')}>{$t('nav.security')}</a><a href={u('/preferences')}>{$t('nav.preferences')}</a>{#if realm === 'admin'}<a href={u('/news')}>{$t('nav.news')}</a><a href={u('/dev/api-docs')}>{$t('nav.docs')}</a>{#if me?.role === 'admin'}<a href={u('/support/center')}>{$t('groups.support')}</a>{/if}{/if}{#if realm !== 'admin'}{#each ['docs_url', 'help_url', 'privacy_url'].filter((k) => $meta?.brand?.[k]) as k}<a href={$meta.brand[k]} target="_blank" rel="noopener noreferrer">{$t('brand.' + k)}</a>{/each}{/if}</nav></footer>{/if}
	</div>
</div>

<style>
	.tm { display: block; padding: 8px 14px; overflow-wrap: anywhere; }
	.skip { position: absolute; left: 8px; top: -60px; z-index: 100; background: var(--primary); color: #fff; padding: 8px 14px; border-radius: var(--radius); font-weight: 600; }
	.skip:focus { top: 8px; text-decoration: none; color: #fff; }
	.shell { display: grid; grid-template-columns: 240px 1fr; min-height: 100vh; background: linear-gradient(to right, var(--sidebar) 240px, transparent 240px); }
	.shell.admin { grid-template-columns: 241px 1fr; background: linear-gradient(to right, var(--sidebar) 241px, transparent 241px); }
	:global([dir='rtl']) .shell { background: linear-gradient(to left, var(--sidebar) 240px, transparent 240px); }
	:global([dir='rtl']) .shell.admin { background: linear-gradient(to left, var(--sidebar) 241px, transparent 241px); }
	aside { scrollbar-width: thin; scrollbar-color: var(--sidebar-active) var(--sidebar); background: var(--sidebar); color: var(--sidebar-text); display: flex; flex-direction: column; position: sticky; top: 0; height: 100vh; overflow-y: auto; z-index: 30; }
	.brand-row { display: flex; align-items: center; justify-content: space-between; }
	.brand { display: block; padding: 26px 22px 24px; }
	.brand:hover { text-decoration: none; }
	.close-nav { display: none; color: var(--sidebar-text); margin-right: 8px; }
	.main-nav { display: flex; flex-direction: column; padding: 0 8px; }
	.main-nav a > :global(:first-child) { flex: none; }
	.main-nav a { display: flex; align-items: flex-start; gap: 8px; padding: 8px 16px; color: var(--sidebar-text); border-radius: 4px; font-size: 16px; line-height: 24px; letter-spacing: 0.5px; }
	.main-nav a:hover { background: var(--sidebar-2); color: #fff; text-decoration: none; }
	aside a:focus-visible, aside button:focus-visible, aside input:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
	.side-empty { padding: 8px 12px; font-size: 12.5px; color: var(--sidebar-foot); }
	.side-search { margin: 0 12px 12px; }
	.side-search input { width: 100%; background: #e5e7e9; border: 1px solid #e5e7e9; border-radius: 4px; color: #1c2143; font-size: 15px; min-height: 32px; height: 32px; padding: 4px 8px; }
	.side-search input::placeholder { color: #42475f; }
	.exp { display: flex; gap: 10px; margin: 0 12px 13px; }
	.exp button { flex: 1; display: inline-flex; align-items: center; justify-content: center; gap: 4px; background: transparent; border: 1px solid #e5e7e9; color: var(--sidebar-text); border-radius: 4px; font: inherit; font-size: 15px; height: 34px; padding: 0; cursor: pointer; }
	.exp button:hover { background: var(--sidebar-2); }
	.cats { padding: 6px 6px 12px 12px; border-top: 1px solid #4b5180; flex: 1 1 auto; min-height: 0; overflow-y: auto; scrollbar-width: thin; scrollbar-color: #6b72a8 var(--sidebar); }
	.shell.admin aside { overflow: hidden; }
	.shell.admin .brand { padding: 14px 12px 14px; }
	.cat-h { display: flex; align-items: center; gap: 6px; width: 100%; padding: 5px 6px; background: none; border: 0; color: var(--sidebar-text); font: inherit; font-size: 15px; line-height: 22.5px; text-align: left; cursor: pointer; border-radius: 5px; }
	.cat-h:hover { background: var(--sidebar-2); color: #fff; }
	.cat ul { list-style: none; margin: 0 0 4px; padding: 0 0 0 24px; }
	.cat-l { display: flex; align-items: center; gap: 6px; width: 100%; background: none; border: 0; color: var(--sidebar-text); font: inherit; font-size: 15px; line-height: 24px; padding: 4px 6px; text-align: left; text-decoration: none; cursor: pointer; border-radius: 4px; }
	.cat-l:hover { color: #fff; text-decoration: none; background: var(--sidebar-2); }
	.cat-l.active { color: #fff; background: var(--sidebar-active); box-shadow: inset 2px 0 0 var(--accent); }
	.main { min-width: 0; display: flex; flex-direction: column; }
	.head { position: sticky; top: 0; z-index: 20; }
	.metastrip { display: flex; flex-wrap: wrap; gap: 4px 12px; padding: 0 24px; min-height: 39px; align-items: center; font-size: 13.5px; line-height: 18px; background: var(--card); border-bottom: 1px solid var(--border); color: var(--text); }
	.metastrip em { display: block; font-style: normal; font-size: 11px; line-height: 14px; color: var(--muted); }
	.metastrip .push em { text-align: right; }
	.metastrip .push { margin-left: auto; }
	.metastrip a.load { color: inherit; text-decoration: none; } .metastrip a.load:hover { color: var(--link); }
	.load .tr { display: inline-flex; vertical-align: -2px; margin-right: 4px; color: #1b8bc0; } .load .tr.up { color: var(--red); } .load .tr.down { color: var(--green); }
	.imp { display: flex; align-items: center; gap: 8px; padding: 7px 24px; background: var(--amber-soft); color: var(--text); border-bottom: 1px solid var(--border); font-size: 13px; flex-wrap: wrap; }
	.topbar { display: flex; align-items: center; gap: 8px; height: 61px; padding: 0 28px; background: var(--card); border-bottom: 1px solid var(--border); box-shadow: var(--shadow); }
	.burger, .mlogo, .msearch, .show-xs { display: none !important; }
	.search { position: relative; display: flex; align-items: center; gap: 8px; flex: 0 1 388px; min-width: 0; margin-right: 6px; border: 1px solid var(--border-strong); border-radius: var(--radius); padding: 0 10px; color: var(--muted); background: var(--card); }
	.search input { border: 0; padding: 4px 0; min-height: 30px; font-size: 16px; background: transparent; min-width: 0; }
	.search input:focus { outline: none; }
	.search:focus-within { border-color: var(--primary); box-shadow: 0 0 0 2px color-mix(in srgb, var(--primary) 25%, transparent); }
	.results { position: absolute; top: calc(100% + 6px); left: 0; right: 0; list-style: none; margin: 0; padding: 6px; box-shadow: var(--shadow-lg); z-index: 40; max-height: 70vh; overflow: auto; }
	.results button { display: flex; align-items: center; gap: 10px; width: 100%; padding: 7px 8px; background: none; border: 0; color: var(--text); font: inherit; border-radius: 5px; cursor: pointer; text-align: left; }
	.results button.sel { background: var(--blue-soft); }
	.noresult { padding: 8px; }
	.spacer { flex: 1; }
	.um { position: relative; }
	.user, .bell { width: 32px; height: 32px !important; padding: 0 !important; border: 1px solid #202654 !important; border-radius: 50% !important; color: var(--text); }
	:global(:root[data-theme='dark']) .user, :global(:root[data-theme='dark']) .bell { border-color: var(--border-strong) !important; }
	.bell { position: relative; }
	.dotn { position: absolute; top: -5px; right: -6px; min-width: 16px; height: 16px; padding: 0 4px; border-radius: 8px; background: var(--red-strong); color: #fff; font-size: 10px; font-weight: 700; line-height: 16px; text-align: center; }
	.menu { position: absolute; right: 0; top: calc(100% + 6px); min-width: 210px; padding: 6px; box-shadow: var(--shadow-lg); z-index: 40; display: flex; flex-direction: column; }
	.menu a, .menu button { display: flex; align-items: center; gap: 10px; padding: 8px 10px; color: var(--text); background: none; border: 0; font: inherit; text-align: left; cursor: pointer; border-radius: 5px; }
	.menu a:hover, .menu button:hover, .menu a:focus-visible, .menu button:focus-visible { background: var(--card-2); text-decoration: none; outline: none; box-shadow: inset 0 0 0 2px var(--primary); }
	.um2 { top: calc(100% + 17px); right: 4px; min-width: 248px; padding: 0; border-radius: 0 0 4px 4px; }
	.um2 a, .um2 button { font-size: 16px; gap: 14px; padding: 0 14px; height: 61px; border-bottom: 1px solid var(--border); border-radius: 0; }
	.um2 .out { border-top: 1px solid var(--muted); border-bottom: 0; margin-top: -1px; }
	.user[aria-expanded='true'] { background: #202654 !important; color: #fff; }
	.veil { position: fixed; inset: 61px 0 0 240px; background: rgba(0, 0, 0, 0.4); z-index: 15; }
	.notif { width: min(380px, calc(100vw - 24px)); padding: 0; }
	.notif .nh { display: flex; align-items: center; padding: 10px 14px; border-bottom: 1px solid var(--border); }
	.notif .nh a { display: inline; padding: 0; }
	.notif ul { list-style: none; margin: 0; padding: 4px 0; max-height: 60vh; overflow: auto; }
	.notif li { display: flex; gap: 10px; padding: 8px 14px; font-size: 13px; align-items: flex-start; }
	.notif li + li { border-top: 1px solid var(--border); }
	.notif :global(.okc) { color: var(--green); flex: none; margin-top: 2px; }
	.notif :global(.badc) { color: var(--red); flex: none; margin-top: 2px; }
	.content { padding: 20px 28px 48px 19px; max-width: 1480px; width: 100%; }
	.shell:not(.admin) .content { padding: 23px 24px 40px; }
	.foot { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; margin-top: auto; padding: 16px 28px 24px 22px; font-size: 13.5px; color: var(--text-2); }
	.foot nav { margin-left: auto; display: flex; gap: 12px; }
	.content:focus { outline: none; }
	.drawer-backdrop { display: none; }
	@media (max-width: 900px) {
		.shell, .shell.admin { grid-template-columns: 1fr; background: none; }
		aside { position: fixed; left: 0; top: 0; width: min(280px, 86vw); transform: translateX(-100%); transition: transform 0.2s; box-shadow: var(--shadow-lg); visibility: hidden; }
		aside.open { transform: none; visibility: visible; z-index: 70; }
		.drawer-backdrop { display: block; position: fixed; inset: 0; background: rgba(10, 15, 25, 0.5); z-index: 65; }
		.close-nav { display: inline-flex; }
		.veil { left: 0; }
		.burger { display: inline-flex !important; }
		.topbar { padding: 0 12px; gap: 4px; }
		.content { padding: 18px 14px 40px; }
		.metastrip { padding: 6px 14px; }
		.imp { padding: 7px 14px; }
	}
	@media (max-width: 600px) {
		.hide-sm { display: none; }
		.search { display: none; }
		.msearch, .mlogo { display: inline-flex !important; }
		.mlogo { align-items: center; }
		.hide-xs { display: none !important; }
		.show-xs { display: flex !important; }
		.ellip { max-width: 60vw; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
		.content { padding: 14px 10px 32px; }
	}
	@media (prefers-reduced-motion: reduce) { aside { transition: none; } }
	/* R2-UX-41: explicit transparent background so contrast tools resolve the top-bar colour */
	#um-btn { background: transparent; }
	/* R2-UX-28: Windows High Contrast — keep the active item visible */
	@media (forced-colors: active) {
		.main-nav a.active, .cat-l.active, .home.active { forced-color-adjust: none; background: Highlight; color: HighlightText; outline: 2px solid Highlight; outline-offset: -2px; }
		.cat-l { color: LinkText; }
		.dotn { forced-color-adjust: none; background: Highlight; color: HighlightText; }
	}
	@media print {
		aside, .head, .skip, .drawer-backdrop { display: none !important; }
		.shell, .shell.admin { display: block; background: none; }
		.content { padding: 0; max-width: none; }
	}
</style>
