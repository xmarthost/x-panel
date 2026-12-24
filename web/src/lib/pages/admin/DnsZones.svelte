<script>
	// DNS Zone Manager: every zone of the server. ?delete=1 = Delete a DNS Zone.
	import { Network, Search, Settings2 } from '@lucide/svelte';
	import { page } from '$app/state';
	import { api } from '$lib/api.js';
	import { u } from '$lib/nav.js';
	import { allDomains } from '$lib/accounts.js';
	import { TableState } from '$lib/table.svelte.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import SortTh from '$lib/components/SortTh.svelte';
	import ListBar from '$lib/components/ListBar.svelte';
	const del = page.url.searchParams.get('delete') === '1';
	let rows = $state(null);
	let q = $state(page.url.searchParams.get('q') ?? '');
	let hits = $derived((rows ?? []).filter((r) => (r.name + ' ' + r.username + ' ' + (r.zone_user ?? '')).includes(q.trim().toLowerCase())));
	const load = () => allDomains('zones=1&kind=main,addon,alias').then((d) => (rows = d)).catch(showErr);
	load();
	const tbl = new TableState(() => hits, { key: 'name', size: 50 });
	$effect(() => { q; tbl.reset(); });
	const to = (r, extra = {}, tool = 'zone') => u('/for/' + tool + '?' + new URLSearchParams({ account: r.user_id, domain: r.name, ...extra }));
	let pick = $state([]), busy = $state(false);
	async function remove() {
		if (!ask('zones.delete_many', { n: pick.length, zones: pick.slice(0, 10).join(', ') + (pick.length > 10 ? ' …' : '') })) return;
		busy = true;
		try { for (const z of [...pick]) { await api.del('/admin/dns-zones/' + z); pick = pick.filter((x) => x !== z); } ok('common.deleted'); } catch (e) { showErr(e); }
		await load();
		busy = false;
	}
</script>

<PageHead title={$t(del ? 'tools.delete_zone' : 'tools.dns_zone_manager')} icon={Network} />
<p>{$t(del ? 'zones.delete_desc' : 'zones.desc')}</p>
{#if rows && del}
	<div class="callout">{$t('zones.delete_warn')}</div>
	<div class="ig find"><input type="search" bind:value={q} placeholder={$t('common.search')} aria-label={$t('zones.filter')} /><span class="at"><Search size={14} /></span></div>
	<div class="lst">{#each hits as r (r.id)}<label><input type="checkbox" bind:group={pick} value={r.name} /> <b>{r.name}</b>{#if r.username !== 'root' || r.zone_user} ({r.zone_user || r.username}){/if}</label>{:else}<p class="muted">{$t('sys.none')}</p>{/each}</div>
	<p class="small">{$t('zones.showing', { n: hits.length, total: rows.length })}</p>
	<button class="btn primary" disabled={busy || !pick.length} aria-busy={busy} onclick={remove}>{$t('common.delete')}</button>
{:else if rows}
	<ListBar {tbl} bind:search={q} label={$t('zones.filter')} onreload={load} />
	<div class="tw"><table class="lt">
		<thead><tr><SortTh {tbl} key="name" label={$t('acc.domain')} /><SortTh {tbl} key="username" label={$t('acc.owner')} /><th></th></tr></thead>
		<tbody>{#each tbl.page as r (r.id)}<tr><td><a href={to(r)}>{r.name}</a></td><td>{r.zone_user ? r.zone_user + ' (DNS)' : r.username}</td>
			<td><div class="acts">
				{#each ['A', 'CNAME', 'MX'] as ty}<a href={to(r, { add: ty })}>+ {$t('zones.record', { type: ty })}</a>{/each}
				<a href={to(r, {}, 'dnsx')}>DNSSEC</a>
				<a class="btn sm" href={to(r)}><Settings2 size={13} /> {$t('common.manage')}</a></div></td></tr>
		{:else}<tr><td colspan="4" class="empty">{$t('sys.none')}</td></tr>{/each}</tbody>
	</table></div>
{:else}<p class="muted">{$t('common.loading')}</p>{/if}

<style>
	.find { width: 420px; max-width: 100%; margin-bottom: 10px; }
	.lst { max-width: 920px; height: 240px; overflow-y: auto; border: 1px solid var(--border-strong); border-radius: 3px; background: var(--card); }
	.lst label { display: flex; gap: 10px; align-items: center; min-height: 32px; padding: 6px 12px; margin: 0; }
	.lst label:nth-child(even) { background: var(--card-2); } .lst p { padding: 0 12px; }
</style>
