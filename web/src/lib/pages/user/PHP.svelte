<script>
	import { CircleCheck, Info, Search } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import SortTh from '$lib/components/SortTh.svelte';
	import Pager from '$lib/components/Pager.svelte';
	import { TableState } from '$lib/table.svelte.js';
	let data = $state(null);
	let busy = $state(false);
	let pick = $state('');
	let sel = $state([]);
	let q = $state('');
	async function load() { try { data = await api.get('/user/php'); } catch (e) { showErr(e); } }
	load();
	let shown = $derived((data?.domains ?? []).filter((d) => d.domain.includes(q.trim().toLowerCase())));
	const tbl = new TableState(() => shown, { key: 'domain' });
	$effect(() => { q; tbl.reset(); });
	let all = $derived(tbl.page.length > 0 && tbl.page.every((d) => sel.includes(d.id)));
	async function apply() {
		busy = true;
		let n = 0;
		try { for (const id of sel) { await api.put('/user/domains/' + id, { php_version: pick }); n++; } } catch (e) { showErr(e); }
		if (n) ok('php.changed_n', { n });
		sel = []; busy = false; load();
	}
</script>

<PageHead title={$t('tools.multiphp')} />
{#if data}
	<h2>{$t('php.system_version')}</h2>
	<p class="small">{$t('php.system_help')}<br />{$t('php.inherit_help')}</p>
	<p class="sys">PHP {data.default}</p>
	<h2>{$t('php.per_domain')}</h2>
	<div class="top"><p class="small">{$t('php.per_domain_help')}</p>
		<div class="ap"><label for="pv">{$t('php.version')}</label>
			<select id="pv" bind:value={pick}><option value="">{$t('domains.inherit')}</option>{#each data.versions.filter((v) => v.installed) as v}<option value={v.version}>PHP {v.version}</option>{/each}</select>
			<button class="btn primary" disabled={busy || !sel.length} onclick={apply}>{$t('ini.apply')}</button></div></div>
	<div class="srch"><input type="search" bind:value={q} placeholder={$t('common.search')} aria-label={$t('common.search')} /><Search size={15} /></div>
	<div class="top small"><span>{$t('php.selected')} <span class="badge blue">{sel.length}</span></span><span>{$t('common.range', { from: tbl.from, to: tbl.to, total: tbl.total })}</span></div>
	<div class="tw"><table class="table">
		<thead><tr><th style="width:40px"><input type="checkbox" checked={all} aria-label={$t('fm.select_all')} onchange={() => (sel = all ? [] : tbl.page.map((d) => d.id))} /></th><SortTh {tbl} key="domain" label={$t('domains.domain')} /><SortTh {tbl} key="version" label={$t('php.version')} /><th>PHP-FPM</th></tr></thead>
		<tbody>{#each tbl.page as r (r.id)}<tr>
			<td><input type="checkbox" value={r.id} bind:group={sel} aria-label={r.domain} /></td><td>{r.domain}</td>
			<td>PHP {r.version} {#if r.inherited}<span class="badge"><Info size={11} /> {$t('php.inherited')}</span>{/if}</td>
			<td><CircleCheck size={17} color="var(--green, #15803d)" aria-label={$t('ini.enabled')} /></td></tr>
		{:else}<tr><td colspan="4" class="empty">{$t('common.none')}</td></tr>{/each}</tbody>
	</table></div>
	<Pager {tbl} />
{/if}

<style>
	h2 { border-bottom: 1px solid var(--border); padding-bottom: 8px; margin: 18px 0 10px; }
	.sys { font-weight: 700; font-size: 15px; margin: 14px 24px; }
	.top { display: flex; justify-content: space-between; align-items: center; flex-wrap: wrap; gap: 10px; margin-bottom: 8px; }
	.ap { display: flex; align-items: center; gap: 8px; }
	.ap select { width: 200px; }
	.srch { position: relative; max-width: 460px; margin-bottom: 8px; }
	.srch :global(svg) { position: absolute; right: 12px; top: 10px; pointer-events: none; }
</style>
