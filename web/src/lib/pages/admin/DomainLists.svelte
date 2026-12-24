<script>
	// List Subdomains, List Parked Domains, Show Accounts Over Quota: /list/<what>
	import { ListChecks, Trash2, X } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { allAccounts, allDomains } from '$lib/accounts.js';
	import { TableState } from '$lib/table.svelte.js';
	import { u } from '$lib/nav.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import SortTh from '$lib/components/SortTh.svelte';
	import ListBar from '$lib/components/ListBar.svelte';
	import NotFound from '$lib/pages/NotFound.svelte';
	let { params } = $props();
	const what = params.what;
	const TITLE = { subdomains: 'list_subdomains', parked: 'list_parked', 'over-quota': 'over_quota' };
	let rows = $state(null), q = $state(''), busy = $state(0);
	const main = {};
	async function load() {
		try {
			if (what === 'over-quota') { rows = (await allAccounts()).filter((x) => x.quota_mb >= 0 && x.disk_bytes > x.quota_mb * 1048576).map((x) => ({ ...x, quota: x.quota_mb * 1048576 })); return; }
			const list = await allDomains(what === 'parked' ? 'kind=alias' : 'kind=main,addon,sub');
			for (const x of list) if (x.kind === 'main') main[x.user_id] = x.name;
			rows = list.filter((x) => x.kind !== 'main').map((x) => ({ ...x, on: x.kind === 'addon' ? main[x.user_id] ?? '' : x.parent, sub: x.kind === 'sub' ? x.name : '', addon: x.kind === 'addon' ? x.name : '' }));
		} catch (e) { showErr(e); }
	}
	if (TITLE[what]) load();
	async function remove(r) {
		if (!ask(r.kind === 'sub' ? 'fn.remove_sub_q' : 'fn.unpark_q', { name: r.name, user: r.username })) return;
		busy = r.id;
		try { await api.del(`/admin/as/${r.user_id}/user/domains/${r.id}`); ok('domains.deleted', { name: r.name }); await load(); } catch (e) { showErr(e); }
		busy = 0;
	}
	const has = (r) => [r.name, r.username, r.on ?? ''].some((v) => (v ?? '').toLowerCase().includes(q.trim().toLowerCase()));
	const tbl = new TableState(() => (rows ?? []).filter(has), { key: what === 'over-quota' ? 'username' : 'on', size: 10, paged: what === 'subdomains' });
</script>

{#if !TITLE[what]}<NotFound />{:else}
<PageHead title={$t('tools.' + TITLE[what])} icon={ListChecks} />
{#if !rows}<p class="muted">{$t('common.loading')}</p>
{:else if what === 'over-quota'}
	<table class="ct"><thead><tr><th>{$t('bka.user_col')}</th><th>{$t('fn.space_used')}</th><th>{$t('fn.quota')}</th></tr></thead>
		<tbody>{#each tbl.page as r (r.id)}<tr><td><a href={u('/account-fn/quota?id=' + r.id)}>{r.username}</a></td><td>{$fmt.bytes(r.disk_bytes)}</td><td>{$fmt.bytes(r.quota)}</td></tr>{:else}<tr><td colspan="3"><b>{$t('fn.none_over')}</b></td></tr>{/each}</tbody></table>
{:else if what === 'parked'}
	<p>{$t('fn.parked_note')} <a href={u('/list/subdomains')}>{$t('tools.list_subdomains')}</a></p>
	<table class="lt"><thead><tr><SortTh {tbl} key="on" label={$t('fn.primary_domain')} /><SortTh {tbl} key="username" label={$t('bka.user_col')} /><SortTh {tbl} key="name" label={$t('fn.parked_domains')} /></tr></thead>
		<tbody>{#each tbl.page as r (r.id)}<tr><td>{r.on}</td><td>{r.username}</td><td>{r.name} <button class="linkbtn" disabled={!!busy} aria-busy={busy === r.id} onclick={() => remove(r)}><X size={13} /> {$t('fn.unpark')}</button></td></tr>{:else}<tr><td colspan="3" class="empty">{$t('fn.none_parked')}</td></tr>{/each}</tbody></table>
{:else}
	<ListBar {tbl} bind:search={q} onreload={load} />
	<table class="lt"><thead><tr><SortTh {tbl} key="on" label={$t('acc.domain')} /><SortTh {tbl} key="username" label={$t('bka.user_col')} /><SortTh {tbl} key="sub" label={$t('fn.subdomain')} /><th>{$t('fn.addon_or_parked')}</th></tr></thead>
		<tbody>{#each tbl.page as r (r.id)}<tr><td>{r.on}</td><td>{r.username}</td>
			<td>{#if r.sub}{r.sub} <button class="linkbtn" disabled={!!busy} aria-busy={busy === r.id} onclick={() => remove(r)}><Trash2 size={13} /> {$t('fn.remove')}</button>{/if}</td>
			<td>{#if r.addon}{r.addon} <button class="linkbtn" disabled={!!busy} aria-busy={busy === r.id} onclick={() => remove(r)}><X size={13} /> {$t('fn.unpark')}</button>{/if}</td></tr>
		{:else}<tr><td colspan="4" class="empty">{$t('sys.none')}</td></tr>{/each}</tbody></table>
{/if}
{/if}

<style>.lt .linkbtn { margin-inline-start: 10px; }</style>
