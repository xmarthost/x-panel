<script>
	// DNS Zone Manager: every zone of the server. ?delete=1 = Delete a DNS Zone.
	import { Network, Settings2 } from '@lucide/svelte';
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
	let q = $state('');
	const load = () => allDomains('zones=1&kind=main,addon,alias').then((d) => (rows = d)).catch(showErr);
	load();
	const tbl = new TableState(() => (rows ?? []).filter((r) => (r.name + ' ' + r.username).includes(q.trim().toLowerCase())), { key: 'name', size: 50 });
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
{#if rows}
	{#if del}<div class="callout">{$t('zones.delete_warn')}</div>{/if}
	<ListBar {tbl} bind:search={q} label={$t('zones.filter')} onreload={load} />
	<div class="tw"><table class="lt">
		<thead><tr>{#if del}<th style="width:36px"><input type="checkbox" aria-label={$t('common.select_all')} checked={tbl.page.length > 0 && tbl.page.every((r) => pick.includes(r.name))} onchange={(e) => { const n = tbl.page.map((r) => r.name); pick = e.currentTarget.checked ? [...new Set([...pick, ...n])] : pick.filter((x) => !n.includes(x)); }} /></th>{/if}<SortTh {tbl} key="name" label={$t('acc.domain')} /><SortTh {tbl} key="username" label={$t('acc.owner')} />{#if !del}<th></th>{/if}</tr></thead>
		<tbody>{#each tbl.page as r (r.id)}<tr>{#if del}<td><input type="checkbox" bind:group={pick} value={r.name} aria-label={r.name} /></td>{/if}<td>{#if del}{r.name}{:else}<a href={to(r)}>{r.name}</a>{/if}</td><td>{r.username}</td>
			{#if !del}<td><div class="acts">
				{#each ['A', 'CNAME', 'MX'] as ty}<a href={to(r, { add: ty })}>+ {$t('zones.record', { type: ty })}</a>{/each}
				<a href={to(r, {}, 'dnsx')}>DNSSEC</a>
				<a class="btn sm" href={to(r)}><Settings2 size={13} /> {$t('common.manage')}</a></div></td>{/if}</tr>
		{:else}<tr><td colspan="4" class="empty">{$t('sys.none')}</td></tr>{/each}</tbody>
	</table></div>
	{#if del}<button class="btn danger solid" style="margin-top:18px" disabled={busy || !pick.length} aria-busy={busy} onclick={remove}>{$t('common.delete')}</button>{/if}
{:else}<p class="muted">{$t('common.loading')}</p>{/if}
