<script>
	import { isAlt } from '$lib/php.js';
	// Module Installers: PEAR and PECL packages, Perl modules and Ruby gems for the whole server.
	import { onDestroy } from 'svelte';
	import { Puzzle, ExternalLink } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { u } from '$lib/nav.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import { TableState } from '$lib/table.svelte.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import NotFound from '$lib/pages/NotFound.svelte';
	import SortTh from '$lib/components/SortTh.svelte';
	import Pager from '$lib/components/Pager.svelte';
	let { params } = $props();
	const KINDS = ['pear', 'pecl', 'perl', 'gem'], DOCS = { pear: 'https://pear.php.net/package/', pecl: 'https://pecl.php.net/package/', perl: 'https://metacpan.org/pod/', gem: 'https://rubygems.org/gems/' };
	const HINT = { pear: 'Mail', pecl: 'apcu', perl: 'JSON::XS', gem: 'rake' };
	const kind = $derived(params.kind), php = $derived(kind === 'pear' || kind === 'pecl');
	let ver = $state(''), vers = $state([]), have = $state(null), all = $state(false), hits = $state(null), q = $state(''), name = $state(''), busy = $state(''), log = $state(null), alive = true;
	onDestroy(() => (alive = false));
	const base = $derived('/admin/modules/' + kind), v = $derived(php && ver ? '&php=' + ver : '');
	async function load() { const k = kind; try { const r = await api.get(`${base}?all=${all ? 1 : 0}${v}`); if (k === kind) have = r; } catch (e) { have = { items: [], tool: false, path: '' }; showErr(e); } }
	$effect(() => {
		if (!KINDS.includes(kind)) return;
		have = hits = log = null; q = name = ''; all = false;
		if (php && !vers.length) api.get('/admin/php').then((r) => { vers = (r.versions ?? []).filter((x) => x.installed && !isAlt(x.version)); ver = vers.find((x) => x.default)?.version ?? vers[0]?.version ?? ''; load(); }).catch(showErr);
		else load();
	});
	const mine = new TableState(() => have?.items ?? [], { key: 'name', size: 50 }), found = new TableState(() => hits?.items ?? [], { key: '', size: 50 });
	async function search(text) { busy = text === null ? 'all' : 'find'; try { hits = await api.get(`${base}/search?q=` + encodeURIComponent(text ?? '')); found.reset(); } catch (e) { showErr(e); } busy = ''; }
	async function change(n, remove) {
		busy = (remove ? '-' : '+') + n; log = { name: n, remove, text: '', state: 'running' };
		try {
			const { job } = await api.post(base, { name: n, remove, php: php ? ver : '' });
			for (;;) {
				await new Promise((r) => setTimeout(r, 1500)); if (!alive) return;
				const j = await api.get('/jobs/' + job);
				if (['queued', 'running', 'pending'].includes(j.status)) continue;
				const r = j.result ?? {};
				if (r.ok) { log = { ...log, state: 'ok', text: r.output }; ok(remove ? 'mod.removed' : 'mod.installed', { name: n }); if (!remove) name = ''; }
				else { log = { ...log, state: 'error', text: r.output || '' }; showErr({ code: r.code || j.error_code || 'mod_failed' }); }
				break;
			}
			await load();
		} catch (e) { log = null; showErr(e); }
		busy = '';
	}
	const remove = (n) => { if (ask('smod.remove_q', { name: n })) change(n, true); };
</script>

{#if !kind}
	<PageHead title={$t('tools.module_installers')} icon={Puzzle} />
	<p>{$t('smod.intro')}</p>
	<table class="lt ch"><thead><tr><th>{$t('smod.language')}</th><th>{$t('common.actions')}</th></tr></thead><tbody>{#each KINDS as k}<tr><td>{$t('smod.k_' + k)}</td><td><a href={u('/server-modules/' + k)}>{$t('smod.manage')}</a></td></tr>{/each}</tbody></table>
{:else if !KINDS.includes(kind)}<NotFound />{:else}
<PageHead title={$t(kind === 'perl' ? 'tools.install_perl' : 'tools.module_installers')} icon={Puzzle} />
<div class="cl">
	<h2 class="first">{$t('smod.title', { kind: $t('smod.k_' + kind) })}</h2><p>{$t('smod.t_' + kind)}</p>
	{#if vers.length > 1 && php}<p><label for="sm-v">{$t('smod.php')}</label> <select id="sm-v" class="v" bind:value={ver} disabled={!!busy} onchange={load}>{#each vers as x}<option value={x.version}>PHP {x.version}</option>{/each}</select></p>{/if}
	{#if have && !have.tool}<div class="callout">{$t('smod.no_tool')}</div>{/if}
	<h3>{$t('smod.path')}</h3><p>{$t('mod.path_is')} <code>{have ? have.path || '—' : '…'}</code></p>
	<div class="box">
		<h3>{$t('smod.find')}</h3>
		<form class="fd" onsubmit={(e) => { e.preventDefault(); search(q.trim()); }}><input class="w" type="search" bind:value={q} required maxlength="100" aria-label={$t('common.search')} /><button class="btn sh" disabled={!!busy} aria-busy={busy === 'find'}>{$t('common.go')}</button>{#if kind !== 'gem'}<span>{$t('mod.or')}</span><button type="button" class="btn sh" disabled={!!busy} aria-busy={busy === 'all'} onclick={() => search(null)}>{$t('smod.show_all')}</button>{/if}</form>
		<h3>{$t('smod.install')}</h3>
		<form class="fd" onsubmit={(e) => { e.preventDefault(); change(name.trim(), false); }}><input class="w" bind:value={name} required maxlength="200" aria-label={$t('mod.name')} placeholder={HINT[kind]} autocapitalize="off" spellcheck="false" /><button class="btn primary sh" disabled={!!busy} aria-busy={busy.startsWith('+')}>{$t('mod.install_now')}</button></form>
	</div>
	{#if log}<div class="lg" role="status"><b>{$t(log.state === 'running' ? (log.remove ? 'mod.removing' : 'mod.installing') : log.state === 'ok' ? 'mod.done' : 'mod.failed', { name: log.name })}</b>{#if log.text}<pre>{log.text}</pre>{/if}</div>{/if}
	{#if hits}<p>{$t(hits.total > hits.items.length ? 'mod.hits_cut' : 'mod.hits', { n: $fmt.num(hits.total), shown: $fmt.num(hits.items.length) })}</p>
		<table class="lt"><thead><tr><th style="width:30%">{$t('mod.name')}</th><th style="width:12%">{$t('mod.version')}</th><th>{$t('common.description')}</th><th style="width:110px">{$t('common.actions')}</th></tr></thead><tbody>{#each found.page as x (x.name)}<tr><td>{x.name}</td><td>{x.version || '—'}</td><td>{x.info}</td><td><button class="linkbtn" disabled={!!busy} onclick={() => change(x.name, false)}>{$t('mod.install')}</button></td></tr>{:else}<tr><td colspan="4">{$t('mod.no_hits')}</td></tr>{/each}</tbody></table><Pager {...{ tbl: found }} />{/if}
	<h3>{$t('smod.have')}</h3>
	{#if !php}<label class="c"><input type="checkbox" bind:checked={all} disabled={!!busy} onchange={load} /> {$t('smod.all')}</label>{/if}
	<table class="lt"><thead><tr><SortTh tbl={mine} key="name" label={$t('mod.name')} /><SortTh tbl={mine} key="version" label={$t('mod.version')} /><th style="width:330px">{$t('common.actions')}</th></tr></thead><tbody>{#each mine.page as x (x.name)}<tr><td>{x.name}</td><td>{x.version || '—'}</td><td class="ac"><button class="linkbtn" disabled={!!busy} onclick={() => change(x.name, false)}>{$t('mod.again')}</button>{#if !all}<button class="linkbtn" disabled={!!busy} onclick={() => remove(x.name)}>{$t('smod.uninstall')}</button>{/if}<a href={DOCS[kind] + encodeURIComponent(x.name).replaceAll('%3A', ':')} target="_blank" rel="noopener noreferrer">{$t('smod.docs')} <ExternalLink size={12} /></a></td></tr>{:else}<tr><td colspan="3">{$t(have ? 'smod.none' : 'common.loading')}</td></tr>{/each}</tbody></table><Pager {...{ tbl: mine }} />
</div>{/if}

<style>
	.ch { max-width: 640px; } h3 { font-size: 13.5px; font-weight: 600; margin: 18px 0 8px; } .v { width: 130px; }
	.box { border: 1px solid var(--border); background: var(--card); padding: 4px 16px 6px; margin: 18px 0; } .fd { display: flex; gap: 14px; align-items: center; flex-wrap: wrap; margin: 8px 0 16px; }
	pre { background: var(--card); border: 1px solid var(--border); border-radius: 4px; padding: 10px 12px; margin: 8px 0 16px; white-space: pre-wrap; overflow-wrap: anywhere; max-height: 320px; overflow: auto; } .c { font-weight: 400; } .ac { white-space: nowrap; } .ac > * { margin-right: 16px; }
</style>
