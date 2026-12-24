<script>
	// Choose one account: search by user or domain, then one list of "user (domain)".
	import { Search } from '@lucide/svelte';
	import { t } from '$lib/i18n/index.js';
	// accounts: rows of /admin/accounts; first: extra rows on top, e.g. { id: 0, username: 'root' }
	let { accounts, value = $bindable(''), first = [], id = 'pick' } = $props();
	let q = $state('');
	let by = $state('all');
	let shown = $derived.by(() => {
		const s = q.trim().toLowerCase();
		return [...first, ...accounts].filter((a) => !s || (by !== 'domains' && a.username.toLowerCase().includes(s)) || (by !== 'users' && (a.primary_domain ?? '').toLowerCase().includes(s)));
	});
</script>

<div class="ap">
	<div class="s"><input type="search" bind:value={q} placeholder={$t('common.search')} aria-label={$t('ter.search')} /><span aria-hidden="true"><Search size={16} /></span></div>
	<div class="by" role="group" aria-label={$t('pick.by')}><b>{$t('pick.by')}:</b>{#each ['all', 'users', 'domains'] as k}<button type="button" aria-pressed={by === k} onclick={() => (by = k)}>{$t('pick.' + k)}</button>{/each}</div>
	<div class="list" role="radiogroup" aria-label={$t('pick.one')}>
		{#each shown as a (a.id)}<label><input type="radio" name={id} value={String(a.id)} bind:group={value} /> <b>{a.username}{a.primary_domain ? ` (${a.primary_domain})` : ''}</b>{#if a.status === 'suspended'}<span class="badge amber">{$t('fn.suspended')}</span>{/if}</label>
		{:else}<p class="muted">{$t('sys.none')}</p>{/each}
	</div>
</div>

<style>
	.ap { max-width: 920px; }
	.s { display: flex; }
	.s input { flex: 1; min-width: 0; height: 34px; border-radius: 4px 0 0 4px; }
	.s span { display: grid; place-items: center; width: 40px; border: 1px solid var(--border-strong); border-left: 0; border-radius: 0 4px 4px 0; background: var(--card); }
	.by { display: flex; gap: 14px; align-items: center; margin: 12px 4px 26px; font-size: 14px; }
	.by button { border: 0; background: none; color: var(--link); font: inherit; font-size: 12.5px; padding: 2px 5px; border-radius: 3px; cursor: pointer; }
	.by button[aria-pressed='true'] { background: #428bca; color: #fff; }
	.list { height: 350px; overflow-y: auto; border: 1px solid var(--border-strong); border-radius: 3px; background: var(--card); }
	.list label { display: flex; align-items: center; gap: 12px; padding: 7px 14px; min-height: 34px; border-bottom: 1px solid var(--border); font-size: 14px; cursor: pointer; }
	.list label:nth-child(even) { background: var(--card-2); }
	.list label:hover { background: var(--blue-soft); }
	.list b { font-weight: 700; overflow-wrap: anywhere; }
	.list p { padding: 14px; margin: 0; }
</style>
