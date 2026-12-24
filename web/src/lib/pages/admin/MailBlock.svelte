<script>
	// Which countries and which sender domains may not send mail to this server.
	import { Globe, Filter } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t, locale } from '$lib/i18n/index.js';
	import { countries } from '$lib/countries.js';
	import { norm } from '$lib/search.js';
	import { showErr, ok } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import Switch from '$lib/components/Switch.svelte';
	let { params } = $props();
	const land = $derived(params.what === 'countries');
	const key = $derived(land ? 'mc_block_countries' : 'mc_block_domains');
	let list = $state(null), text = $state(''), busy = $state(false), sel = $state([]), q = $state(''), only = $state('all');
	function take(r) { list = (r.settings.find((x) => x.key === key)?.value ?? '').split('\n').filter(Boolean); text = list.join('\n'); sel = []; }
	$effect(() => { key; list = null; api.get('/admin/mail-config').then(take).catch(showErr); });
	const all = $derived(countries($locale).map((c) => ({ id: c[0], name: c[1] })));
	const shown = $derived(all.filter((c) => (only === 'all' || (only === 'no') === list?.includes(c.id)) && (!q.trim() || norm(c.name + ' ' + c.id).includes(norm(q)))));
	async function put(l) {
		if (busy) return;
		busy = true;
		try { take(await api.put('/admin/mail-config', { values: { [key]: l.join('\n') } })); ok('tw.saved'); } catch (e) { showErr(e); }
		busy = false;
	}
	const block = (ids) => put([...new Set([...list, ...ids])].sort());
	const allow = (ids) => put(list.filter((x) => !ids.includes(x)));
</script>

<PageHead title={$t(land ? 'tools.mail_countries' : 'tools.mail_domains')} icon={land ? Globe : Filter} />
<p class="lead">{$t(land ? 'mbl.countries_text' : 'mbl.domains_text')}</p>
{#if !list}<p class="muted">{$t('common.loading')}</p>
{:else if land}
	<div class="bar"><input type="search" bind:value={q} placeholder={$t('tw.find')} aria-label={$t('tw.find')} /> <span>{$t('mbl.filter')}</span>{#each ['all', 'yes', 'no'] as o}<label><input type="radio" name="only" value={o} bind:group={only} /> {$t('mbl.f_' + o)}</label>{/each}</div>
	<div class="bar"><button type="button" class="btn sm" disabled={busy || !sel.length} aria-busy={busy} onclick={() => block(sel)}>{$t('mbl.block_sel')}</button> <button type="button" class="btn sm" disabled={busy || !sel.length} onclick={() => allow(sel)}>{$t('mbl.allow_sel')}</button></div>
	<table class="lt"><thead><tr><th class="n"><input type="checkbox" aria-label={$t('grl.all')} checked={shown.length > 0 && shown.every((c) => sel.includes(c.id))} onchange={(e) => (sel = e.currentTarget.checked ? shown.map((c) => c.id) : [])} /></th><th>{$t('mbl.country')}</th><th class="n">{$t('mbl.allowed')}</th></tr></thead><tbody>
		{#each shown as c (c.id)}<tr><td class="n"><input type="checkbox" value={c.id} bind:group={sel} aria-label={c.name} /></td><td>{c.name} ({c.id})</td><td class="n"><Switch on={!list.includes(c.id)} label={c.name} disabled={busy} onchange={(x) => (x ? allow([c.id]) : block([c.id]))} /></td></tr>
		{:else}<tr><td colspan="3" class="empty">{$t('tw.nothing')}</td></tr>{/each}
	</tbody></table>
{:else}
	<p>{$t('mbl.star')}</p>
	<form onsubmit={(e) => { e.preventDefault(); put(text.split(/[\s,]+/).filter(Boolean)); }}>
		<label for="bd">{$t('mbl.domains')}</label>
		<textarea id="bd" rows="14" spellcheck="false" bind:value={text} placeholder={'example.com\n*.example.net'}></textarea>
		<p class="muted">{$t('mbl.lines')}</p>
		<button class="btn primary" disabled={busy} aria-busy={busy}>{$t('common.save')}</button>
	</form>
{/if}

<style>
	.lead { max-width: 90ch; } .bar { display: flex; flex-wrap: wrap; gap: 10px; align-items: center; margin: 12px 0; } .bar label { font-weight: 400; margin: 0; } .bar input[type='search'] { width: 240px; }
	.n { width: 1%; white-space: nowrap; } textarea { width: 100%; max-width: 640px; display: block; } form > label { font-weight: 600; }
</style>
