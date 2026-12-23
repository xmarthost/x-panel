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
	import Pager from '$lib/components/Pager.svelte';
	const del = page.url.searchParams.get('delete') === '1';
	let rows = $state(null);
	let q = $state('');
	const load = () => allDomains('zones=1&kind=main,addon,alias').then((d) => (rows = d)).catch(showErr);
	load();
	const tbl = new TableState(() => (rows ?? []).filter((r) => (r.name + ' ' + r.username).includes(q.trim().toLowerCase())), { key: 'name' });
	const to = (r, extra = {}, tool = 'zone') => u('/for/' + tool + '?' + new URLSearchParams({ account: r.user_id, domain: r.name, ...extra }));
	async function remove(r) {
		if (!ask('zones.delete_confirm', { zone: r.name })) return;
		try { await api.del('/admin/dns-zones/' + r.name); ok('common.deleted'); load(); } catch (e) { showErr(e); }
	}
</script>

<PageHead title={$t(del ? 'tools.delete_zone' : 'tools.dns_zone_manager')} desc={$t(del ? 'zones.delete_desc' : 'zones.desc')} icon={Network} />
{#if rows}
	<div class="card">
		<div class="toolbar"><input type="search" bind:value={q} oninput={() => tbl.reset()} placeholder={$t('zones.filter')} aria-label={$t('zones.filter')} /><span class="grow"></span><span class="small muted">{$t('common.range', { from: tbl.from, to: tbl.to, total: tbl.total })}</span></div>
		<div class="tw"><table class="table">
			<thead><tr><SortTh {tbl} key="name" label={$t('acc.domain')} /><SortTh {tbl} key="username" label={$t('acc.owner')} /><th class="right">{$t('common.actions')}</th></tr></thead>
			<tbody>{#each tbl.page as r (r.id)}<tr><td><a href={to(r)}>{r.name}</a></td><td>{r.username === 'root' ? $t('zones.server') : r.username}</td><td><div class="actions">
				{#if del}<button class="btn sm danger" onclick={() => remove(r)}>{$t('common.delete')}</button>
				{:else}
					{#each ['A', 'CNAME', 'MX'] as ty}<a class="btn sm" href={to(r, { add: ty })}>+ {$t('zones.record', { type: ty })}</a>{/each}
					<a class="btn sm" href={to(r, {}, 'dnsx')}>DNSSEC</a>
					<a class="btn sm" href={to(r)}><Settings2 size={13} /> {$t('common.manage')}</a>
				{/if}</div></td></tr>{:else}<tr><td colspan="3" class="empty">{$t('sys.none')}</td></tr>{/each}</tbody>
		</table></div>
		<Pager {tbl} />
	</div>
{/if}
