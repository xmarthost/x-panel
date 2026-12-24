<script>
	// Visitors: the latest requests of one domain.
	import { Search, Settings, RefreshCw, ArrowLeft } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr } from '$lib/util.js';
	import { TableState } from '$lib/table.svelte.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import SortTh from '$lib/components/SortTh.svelte';
	import PageKeys from '$lib/components/PageKeys.svelte';
	let doms = $state(null), dom = $state(''), rows = $state(null), search = $state(''), menu = $state(false);
	const COLS = ['ip', 'url', 'time', 'size', 'status', 'method', 'referrer', 'agent'];
	let on = $state({ ip: true, url: true, time: true, size: true, status: false, method: false, referrer: true, agent: true });
	api.get('/user/stats/programs').then((d) => (doms = d.domains)).catch((e) => { doms = []; showErr(e); });
	const list = new TableState(() => doms ?? [], { key: 'domain', size: 100 });
	const tbl = new TableState(() => { const q = search.trim().toLowerCase(); return (rows ?? []).filter((r) => !q || COLS.some((c) => on[c] && String(c === 'time' ? when(r.time) : r[c]).toLowerCase().includes(q))); }, { key: 'time', dir: -1, size: 50 });
	const when = (s) => new Date(s * 1000).toLocaleString(undefined, { timeZone: 'UTC' });
	const sent = $derived((rows ?? []).reduce((a, r) => a + r.size, 0));
	const span = $derived((rows ?? []).length ? [Math.min(...rows.map((r) => r.time)), Math.max(...rows.map((r) => r.time))] : null);
	async function show(d) { dom = d; rows = null; menu = false; try { rows = (await api.get('/user/stats/latest?domain=' + encodeURIComponent(d))).rows; } catch (e) { rows = []; showErr(e); } }
</script>

<PageHead title={$t('tools.visitors')} />
<div class="cl">
	{#if !dom}
		<p>{$t('met.vis_intro')}</p>
		<h2>{$t('met.select_domain')}</h2>
		<table class="ct"><thead><tr><SortTh tbl={list} key="domain" label={$t('domains.domain')} /><th style="width:30%">{$t('met.view')}</th></tr></thead>
			<tbody>{#each list.page as d (d.domain)}<tr><td>{d.domain}</td><td><button class="linkbtn" onclick={() => show(d.domain)} aria-label={$t('met.view_x', { x: d.domain })}><Search size={15} /></button></td></tr>
			{:else}<tr><td colspan="2" class="none">{$t(doms ? 'zed.no_domains' : 'common.loading')}</td></tr>{/each}</tbody></table>
	{:else}
		<p>{$t('met.vis_of', { x: dom })}</p>
		{#if span}<p>{$t('met.period', { from: when(span[0]), to: when(span[1]) })}<br />{$t('met.sent', { n: sent.toLocaleString() })}</p>{/if}
		<div class="bar"><input type="search" bind:value={search} oninput={() => tbl.go(1)} placeholder={$t('common.search')} aria-label={$t('common.search')} /><span>{$t('met.matches', { n: tbl.total })}</span>
			<div class="g"><button class="ib" onclick={() => (menu = !menu)} aria-expanded={menu} aria-label={$t('met.columns')}><Settings size={16} /></button><button class="ib" onclick={() => show(dom)} aria-label={$t('zed.refresh')}><RefreshCw size={16} /></button>
				{#if menu}<div class="mn">{#each COLS as c}<label><input type="checkbox" bind:checked={on[c]} /> {$t('met.c_' + c)}</label>{/each}</div>{/if}</div></div>
		<div class="tw"><table class="ct vt"><thead><tr>{#each COLS as c}{#if on[c]}<SortTh {tbl} key={c} label={$t('met.c_' + c)} />{/if}{/each}</tr></thead>
			<tbody>{#each tbl.page as r}<tr>{#each COLS as c}{#if on[c]}<td class={c}>{c === 'time' ? when(r.time) : c === 'size' ? r.size.toLocaleString() : r[c]}</td>{/if}{/each}</tr>
			{:else}<tr><td colspan="8" class="none">{$t(rows ? 'met.no_visits' : 'common.loading')}</td></tr>{/each}</tbody></table></div>
		{#if rows?.length}<PageKeys {tbl} sizes={[20, 50, 100, 500, 1000]} />{/if}
		<p class="gb"><button class="linkbtn" onclick={() => (dom = '')}><ArrowLeft size={14} /> {$t('common.go_back')}</button></p>
	{/if}
</div>

<style>
	.bar { display: flex; align-items: center; gap: 14px; padding: 8px 10px; border: 1px solid var(--border); border-bottom: 0; background: linear-gradient(var(--card), var(--card-2)); } .bar input[type='search'] { width: 260px; height: 32px; }
	.g { margin-left: auto; display: flex; gap: 4px; position: relative; } .ib { border: 1px solid var(--border); background: var(--card); height: 32px; width: 34px; display: grid; place-items: center; cursor: pointer; color: var(--text); }
	.mn { position: absolute; right: 0; top: 36px; z-index: 5; background: var(--card); border: 1px solid var(--border); box-shadow: 0 2px 8px rgb(0 0 0 / .2); padding: 10px 14px; display: grid; gap: 8px; white-space: nowrap; }
	.vt { font-size: 13px; } .vt td.url, .vt td.referrer, .vt td.agent { max-width: 260px; } .vt td.time, .vt td.ip { white-space: nowrap; } .gb { text-align: center; margin-top: 30px !important; } .gb .linkbtn { display: inline-flex; gap: 5px; align-items: center; }
</style>
