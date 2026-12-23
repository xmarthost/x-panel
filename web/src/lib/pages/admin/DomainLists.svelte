<script>
	// List Subdomains, List Parked Domains, Show Accounts Over Quota: /list/<what>
	import { ListChecks } from '@lucide/svelte';
	import { allAccounts, allDomains } from '$lib/accounts.js';
	import { TableState } from '$lib/table.svelte.js';
	import { u } from '$lib/nav.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import SortTh from '$lib/components/SortTh.svelte';
	import Pager from '$lib/components/Pager.svelte';
	let { params } = $props();
	const what = params.what;
	const TITLE = { subdomains: 'list_subdomains', parked: 'list_parked', 'over-quota': 'over_quota' };
	let rows = $state(null);
	if (what === 'over-quota') allAccounts().then((a) => (rows = a.filter((x) => x.quota_mb >= 0 && x.disk_bytes > x.quota_mb * 1048576).map((x) => ({ user_id: x.id, name: x.primary_domain, username: x.username, used: x.disk_bytes, quota: x.quota_mb * 1048576 })))).catch(showErr);
	else allDomains('kind=' + (what === 'parked' ? 'alias' : 'sub')).then((d) => (rows = d.map((x) => ({ ...x, sub: x.name.slice(0, -x.parent.length - 1) })))).catch(showErr);
	let q = $state('');
	const has = (r) => [r.name, r.username, r.parent ?? ''].some((v) => v.toLowerCase().includes(q.trim().toLowerCase()));
	const tbl = new TableState(() => (rows ?? []).filter(has), { key: what === 'over-quota' ? 'used' : 'parent', dir: what === 'over-quota' ? -1 : 1 });
</script>

<PageHead title={$t('tools.' + (TITLE[what] ?? 'list_subdomains'))} icon={ListChecks} />
{#if rows}
	<div class="card">
		<div class="toolbar"><input type="search" bind:value={q} oninput={() => tbl.reset()} placeholder={$t('common.search')} aria-label={$t('common.search')} /><span class="grow"></span><span class="small muted">{$t('fn.total', { n: tbl.total })}</span></div>
		<div class="tw"><table class="table small">
			<thead><tr>
				{#if what === 'over-quota'}<SortTh {tbl} key="username" label={$t('acc.username')} /><SortTh {tbl} key="used" label={$t('fn.space_used')} /><SortTh {tbl} key="quota" label={$t('fn.quota')} />
				{:else if what === 'parked'}<SortTh {tbl} key="parent" label={$t('acc.domain')} /><SortTh {tbl} key="username" label={$t('acc.username')} /><SortTh {tbl} key="name" label={$t('fn.parked_domain')} />
				{:else}<SortTh {tbl} key="parent" label={$t('acc.domain')} /><SortTh {tbl} key="username" label={$t('acc.username')} /><SortTh {tbl} key="name" label={$t('fn.subdomain')} /><SortTh {tbl} key="docroot" label={$t('domains.docroot')} />{/if}
			</tr></thead>
			<tbody>{#each tbl.page as r}<tr>
				{#if what === 'over-quota'}<td><a href={u('/modify-account?id=' + r.user_id)}>{r.username}</a></td><td>{$fmt.bytes(r.used)}</td><td>{$fmt.bytes(r.quota)}</td>
				{:else if what === 'parked'}<td>{r.parent}</td><td>{r.username}</td><td>{r.name}</td>
				{:else}<td>{r.parent}</td><td>{r.username}</td><td>{r.sub}</td><td class="mono">{r.docroot}</td>{/if}
			</tr>{:else}<tr><td colspan="4" class="empty">{$t('sys.none')}</td></tr>{/each}</tbody>
		</table></div>
		<Pager {tbl} />
	</div>
{/if}
