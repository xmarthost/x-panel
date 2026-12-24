<script>
	import { Puzzle, Search, ShieldCheck, ExternalLink, CheckCircle2, X, Download, Info } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import AppLogo from '$lib/components/AppLogo.svelte';

	// Application Installer (v1.2): free, open-source apps with pinned versions and
	// verified checksums; searchable, grouped by category, EN/TR descriptions.
	let { only = '' } = $props();
	let catalog = $state([]);
	let installs = $state([]);
	let domains = $state([]);
	let pick = $state(null);
	let form = $state({ domain_id: 0, path: '' });
	let busy = $state(false);
	let result = $state(null);
	let q = $state('');
	let cat = $state('');
	let formEl = $state(null);

	// a translated text when the key exists, the server's English text otherwise
	const tx = (key, fallback) => { const s = $t(key); return s === key ? fallback : s; };
	let base = $derived(catalog.filter((c) => !only || c.id === only));
	let cats = $derived([...new Set(base.map((c) => c.category).filter(Boolean))]);
	let shown = $derived(base.filter((c) => (!cat || c.category === cat) && (!q.trim() || (c.name + ' ' + tx('appx.desc_' + c.id, '') + ' ' + c.category).toLowerCase().includes(q.trim().toLowerCase()))));
	let installedIds = $derived(new Set(installs.map((i) => i.app)));
	let info = $state(null);

	async function load() {
		try {
			catalog = (await api.get('/user/installer/catalog')).apps;
			installs = (await api.get('/user/installer/installs')).installs;
			const d = await api.get('/user/domains');
			domains = (d.domains || d || []).filter((x) => x.kind !== 'alias' && !x.redirect);
			if (domains.length && !form.domain_id) form.domain_id = domains[0].id;
		} catch (e) { showErr(e); }
	}
	function choose(c) {
		pick = c;
		info = null;
		result = null;
		queueMicrotask(() => formEl?.scrollIntoView({ behavior: 'smooth', block: 'center' }));
	}
	async function install(e) {
		e.preventDefault();
		busy = true;
		result = null;
		try {
			result = { ...(await api.post('/user/installer/install', { app: pick.id, domain_id: Number(form.domain_id), path: pick.root_only ? '' : form.path })), name: pick.name };
			ok('appx.installed', { name: pick.name });
			pick = null;
			load();
		} catch (err) { showErr(err); }
		busy = false;
	}
	async function forget(i) {
		if (!ask('appx.confirm_forget')) return;
		try { await api.del('/user/installer/installs/' + i.id); load(); } catch (err) { showErr(err); }
	}
	load();
</script>

<PageHead title={$t('appx.installer_title')} desc={$t('appx.installer_desc')} icon={Puzzle} />

{#if result}
	<div class="alert ok result" role="status">
		<CheckCircle2 size={18} aria-hidden="true" />
		<div class="grow">
			<p class="rt"><strong>{$t('appx.installed', { name: result.name })}</strong> <a href={result.url} target="_blank" rel="noopener noreferrer">{result.url} <ExternalLink size={12} aria-hidden="true" /></a></p>
			{#if result.db_name}
				<dl class="creds">
					<dt>{$t('appx.database')}</dt><dd><code>{result.db_name}</code></dd>
					<dt>{$t('appx.db_user')}</dt><dd><code>{result.db_user}</code></dd>
					{#if result.db_password}<dt>{$t('appx.db_password')}</dt><dd><code>{result.db_password}</code> <small class="warn">{$t('appx.shown_once')}</small></dd>{/if}
					{#if result.db_host}<dt>{$t('appx.db_host')}</dt><dd><code>{result.db_host}</code></dd>{/if}
				</dl>
			{/if}
			<p class="small"><strong>{$t('appx.next_steps')}:</strong> {tx('appx.post_' + result.app, result.post_install)}</p>
		</div>
		<button class="btn ghost sm" aria-label={$t('common.cancel')} onclick={() => (result = null)}><X size={14} /></button>
	</div>
{/if}

{#if pick}
	<form class="card pad installform" bind:this={formEl} onsubmit={install}>
		<div class="row fh">
			<AppLogo id={pick.id} size={64} />
			<div class="grow"><h2>{$t('appx.install')} {pick.name} <span class="muted ver">{pick.version}</span></h2>
				<p class="muted small">{tx('appx.desc_' + pick.id, '')}</p></div>
		</div>
		<div class="grid2">
			<label class="field"><span>{$t('appx.domain')}</span>
				<select bind:value={form.domain_id}>{#each domains as d}<option value={d.id}>{d.name}</option>{/each}</select></label>
			{#if pick.root_only}
				<div class="field"><span class="lbl">{$t('appx.subdir')}</span><p class="small muted">{$t('appx.root_only_hint')}</p></div>
			{:else}
				<label class="field"><span>{$t('appx.subdir')}</span><input bind:value={form.path} placeholder="blog" spellcheck="false" />
					<small>{$t('appx.subdir_help')}</small></label>
			{/if}
		</div>
		<p class="small muted">{pick.needs_db ? $t('appx.install_help') : $t('appx.install_help_nodb')}</p>
		<div class="row">
			<button class="btn primary" disabled={busy || !domains.length}>{busy ? $t('appx.installing') : $t('appx.install')}</button>
			<button type="button" class="btn" onclick={() => (pick = null)}>{$t('common.cancel')}</button>
		</div>
	</form>
{/if}

{#if info}
	<section class="card pad installform">
		<div class="row fh"><AppLogo id={info.id} size={64} /><div class="grow"><h2>{info.name}</h2><p class="muted small">{tx('appx.desc_' + info.id, '')}</p></div>
			<button class="btn ghost sm" aria-label={$t('common.close')} onclick={() => (info = null)}><X size={14} /></button></div>
		<dl class="creds">
			<dt>{$t('appx.version')}</dt><dd>{info.version}</dd>
			<dt>{$t('appx.license')}</dt><dd>{info.license}</dd>
			<dt>PHP</dt><dd>≥ {info.min_php || '—'}</dd>
			<dt>{$t('appx.database')}</dt><dd>{info.needs_db ? 'MySQL' : $t('appx.no_db')}</dd>
			<dt>{$t('appx.source')}</dt><dd><a href={info.homepage} target="_blank" rel="noopener noreferrer">{info.homepage} <ExternalLink size={12} aria-hidden="true" /></a></dd>
			{#if info.sha256}<dt><ShieldCheck size={13} aria-hidden="true" /> SHA-256</dt><dd><code>{info.sha256}</code></dd>{/if}
		</dl>
		{#if info.enabled}<button class="btn primary" onclick={() => choose(info)}><Download size={14} /> {$t('appx.install')}</button>{:else}<p class="small warn">{$t('appx.disabled')}: {info.disabled_reason}</p>{/if}
	</section>
{/if}

<div class:lay={!only}>
{#if !only}
	<aside>
		<label class="search"><Search size={15} aria-hidden="true" /><input type="search" bind:value={q} placeholder={$t('appx.search')} aria-label={$t('appx.search')} /></label>
		<div class="cats" role="group" aria-label={$t('appx.categories')}>
			<button class:on={!cat} aria-pressed={!cat} onclick={() => (cat = '')}><span>{$t('appx.cat_all')}</span> <i>{base.length}</i></button>
			{#each cats as c}<button class:on={cat === c} aria-pressed={cat === c} onclick={() => (cat = c)}><span>{tx('appx.cat_' + c, c)}</span> <i>{base.filter((x) => x.category === c).length}</i></button>{/each}
		</div>
	</aside>
{/if}
<div class="apps">
	{#each shown as c (c.id)}
		<article class="app" class:off={!c.enabled}>
			<AppLogo id={c.id} size={72} />
			<div class="tx"><h3>{c.name}</h3>{#if installedIds.has(c.id)}<span class="badge green">{$t('appx.installed_badge')}</span>{/if}
				<p>{tx('appx.desc_' + c.id, '')}</p>
				{#if !c.enabled}<p class="small warn">{$t('appx.disabled')}: {c.disabled_reason}</p>{/if}
				<div class="bt"><button class="btn primary sm" disabled={!c.enabled} onclick={() => choose(c)} aria-label={$t('appx.install') + ' ' + c.name}><Download size={13} /> {$t('appx.install')}</button><button class="btn sm" onclick={() => { pick = null; info = c; scrollTo({ top: 0, behavior: 'smooth' }); }} aria-label={$t('appx.overview') + ' ' + c.name}><Info size={13} /> {$t('appx.overview')}</button></div></div>
		</article>
	{:else}
		<p class="none">{$t('appx.no_match')}</p>
	{/each}
</div>
</div>

<section class="card installs">
	<div class="card-head"><h2>{$t('appx.installs_title')}</h2></div>
	<div class="tw">
		<table class="table">
			<thead><tr><th>{$t('appx.app')}</th><th>{$t('appx.url')}</th><th>{$t('appx.database')}</th><th></th></tr></thead>
			<tbody>
				{#each installs.filter((i) => !only || i.app === only) as i}
					<tr><td><span class="nm"><AppLogo id={i.app} size={24} /> {catalog.find((c) => c.id === i.app)?.name ?? i.app} <span class="muted">{i.version}</span></span></td><td><a href={i.url} target="_blank" rel="noopener noreferrer">{i.url}</a></td><td>{i.db_name || '—'}</td>
						<td class="right"><button class="btn sm" onclick={() => forget(i)}>{$t('appx.forget')}</button></td></tr>
				{:else}
					<tr><td colspan="4" class="muted">{$t('appx.no_installs')}</td></tr>
				{/each}
			</tbody>
		</table>
	</div>
</section>

<style>
	.lay { display: grid; grid-template-columns: 220px minmax(0, 1fr); gap: 20px; align-items: start; }
	.search { position: relative; display: flex; align-items: center; margin-bottom: 12px; } .search :global(svg) { position: absolute; left: 10px; color: var(--muted); } .search input { padding-left: 32px; width: 100%; }
	.cats { border: 1px solid var(--border); border-radius: 4px; background: var(--card); overflow: hidden; } .cats button { display: flex; justify-content: space-between; gap: 8px; width: 100%; padding: 9px 12px; border: 0; border-bottom: 1px solid var(--border); background: none; color: var(--text); font: inherit; text-align: left; cursor: pointer; } .cats button:last-child { border-bottom: 0; } .cats button:hover { background: var(--card-2); } .cats .on { background: var(--primary); color: var(--primary-text); } .cats i { font-style: normal; opacity: .7; }
	.apps { display: grid; grid-template-columns: repeat(auto-fill, minmax(330px, 1fr)); gap: 14px; margin-bottom: 18px; }
	.app { display: flex; gap: 16px; padding: 16px; background: var(--card); border: 1px solid var(--border); border-radius: 4px; } .app:hover { box-shadow: 0 1px 6px rgb(0 0 0 / .18); } .app.off { opacity: .7; }
	.tx { flex: 1; min-width: 0; display: flex; flex-direction: column; align-items: flex-start; } .tx h3 { margin: 0 0 4px; font-size: 17px; font-weight: 600; } .tx p { margin: 0 0 10px; font-size: 13px; line-height: 1.45; } .bt { display: flex; gap: 6px; margin-top: auto; }
	.nm { display: inline-flex; gap: 8px; align-items: center; }
	.installform { margin-bottom: 16px; border-color: color-mix(in srgb, var(--primary) 45%, var(--border)); }
	.installform .fh { margin-bottom: 14px; align-items: flex-start; }
	.installform h2 { margin: 0; }
	.installform .ver { font-weight: 400; }
	.lbl { display: block; font-weight: 600; font-size: 13px; margin-bottom: 5px; }
	.result { align-items: flex-start; }
	.result .rt { margin: 0 0 6px; display: flex; gap: 8px; flex-wrap: wrap; }
	.creds { display: grid; grid-template-columns: max-content 1fr; gap: 2px 14px; margin: 4px 0 8px; font-size: 13px; }
	.creds dt { color: var(--muted); }
	.creds dd { margin: 0; }
	.installs .table td:first-child { white-space: nowrap; }
	.creds dd { overflow-wrap: anywhere; }
	@media (max-width: 860px) { .lay { grid-template-columns: 1fr; } }
</style>
