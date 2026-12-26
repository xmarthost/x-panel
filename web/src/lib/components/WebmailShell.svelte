<script>
	// Frame of the webmail pages: dark bar with storage, address menu and Logout.
	import { PieChart, UserRound, LogOut, ChevronDown } from '@lucide/svelte';
	import { bare, toLogin, u } from '$lib/nav.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { session, meta, logout, webbox, loadWebbox, openInbox } from '$lib/stores.js';
	import { webmailGroups } from '$lib/tools.js';
	import { showErr } from '$lib/util.js';
	import { BRAND } from '$lib/brand.js';
	import { page } from '$app/state';
	let { children } = $props();
	let menu = $state(false);
	loadWebbox().catch(showErr);
	let home = $derived(bare(page.url.pathname) === '/');
	const panelPort = () => { const p = $meta?.ports; const shift = Number(location.port || 443) - (p?.webmail ?? 0); return (p?.user ?? 2083) + (shift > 0 ? shift : 0); };
	const size = (b) => $fmt.bytes(b.used_bytes) + ' / ' + (b.quota_mb > 0 ? $fmt.bytes(b.quota_mb * 1048576) : '∞');
	async function out() { const url = await logout(); if (url) location.href = url; else toLogin('', 'logged_out'); }
</script>

<svelte:window onclick={() => (menu = false)} onkeydown={(e) => e.key === 'Escape' && (menu = false)} />
<header>
	<a class="lg" href={u('/')}>Webmail</a>
	<nav>
		{#if $webbox}<span><PieChart size={15} /> {size($webbox)}</span>{/if}
		<button aria-expanded={menu} class:on={menu} onclick={(e) => { e.stopPropagation(); menu = !menu; }}><UserRound size={14} fill="currentColor" /> {$session.user.username} <ChevronDown size={13} /></button>
		<button onclick={out}><LogOut size={14} /> {$t('shell.logout')}</button>
		{#if menu}<div class="mn">{#each $webbox?.apps ?? [] as a (a.id)}<button onclick={() => openInbox(a.id).catch(showErr)}>{a.name}</button>{/each}<hr />
			{#each webmailGroups.flatMap((g) => g.tools).filter((x) => $webbox?.id || x.system) as x}<a href={u(x.to)}>{$t('tools.' + x.id)}</a>{/each}
			{#if $session.from_panel}<hr /><a href={`${location.protocol}//${location.hostname}:${panelPort()}/`}>{$t('wm.return', { name: BRAND })}</a>{/if}</div>{/if}
	</nav>
</header>
<main id="main-content" tabindex="-1" class:in={!home}>{@render children()}</main>
<footer><span>{BRAND} <small>{$meta?.version ?? ''}</small></span><a href={u('/')}>{$t('nav.home')}</a></footer>

<style>
	header { position: sticky; top: 0; z-index: 20; background: #0f1d45; color: #fff; height: 51px; display: flex; align-items: stretch; justify-content: space-between; }
	.lg { color: #fff; font-size: 26px; font-weight: 700; font-style: italic; padding: 8px 16px; text-decoration: none; }
	nav { display: flex; position: relative; font-size: 13px; } nav > span, nav > button { display: flex; gap: 5px; align-items: center; padding: 0 13px; border: 0; border-left: 1px solid #0a1533; background: none; color: #fff; font: inherit; } nav > button { cursor: pointer; } nav > button:hover, .on { background: #1f3676; }
	.mn { position: absolute; right: 80px; top: 51px; width: 306px; max-width: 95vw; background: var(--card); color: var(--text); box-shadow: 0 4px 14px rgb(0 0 0 / .3); padding: 4px 0; } .mn a, .mn button { display: block; width: 100%; text-align: left; border: 0; background: none; color: var(--text); font: inherit; font-size: 14px; padding: 6px 11px; cursor: pointer; text-decoration: none; } .mn a:hover, .mn button:hover { background: var(--card-2); } hr { border: 0; border-top: 1px solid var(--border); margin: 8px 0; }
	main { padding: 0 16px 30px; min-height: calc(100vh - 130px); outline: none; } .in { padding-top: 20px; max-width: 1180px; }
	footer { display: flex; justify-content: space-between; padding: 20px; } footer span { font-weight: 700; } small { font-weight: 400; color: var(--muted); }
</style>
