<script>
	// Reset Account Bandwidth Limit: accounts whose own limit differs from the one of their package.
	import { RefreshCw } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	import { showLimit } from '$lib/limits.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let rows = $state(null), busy = $state('');
	const load = () => api.get('/admin/bandwidth').then((r) => (rows = r.accounts.filter((a) => a.limit_mb !== a.plan_mb))).catch(showErr);
	load();
	async function reset(list) {
		busy = list.length > 1 ? 'all' : list[0].id;
		try { for (const a of list) await api.put('/admin/accounts/' + a.id + '/modify', { limits: { bandwidth_mb: null } }); ok('common.saved'); } catch (e) { showErr(e); }
		await load();
		busy = '';
	}
</script>

<PageHead title={$t('tools.reset_bandwidth')} icon={RefreshCw} />
<div class="cl">
	<p>{$t('fn.reset_bw_desc')}</p>
	{#if !rows}<p class="muted">{$t('common.loading')}</p>
	{:else if !rows.length}<p>{$t('fn.reset_bw_none')}</p>
	{:else}
		<div class="tw"><table class="gt">
			<thead><tr><th>{$t('shellx.user')}</th><th>{$t('domains.domain')}</th><th>{$t('fn.limit_now')}</th><th>{$t('fn.limit_pkg')}</th><th></th></tr></thead>
			<tbody>{#each rows as a (a.id)}<tr><td>{a.username}</td><td>{a.domain}</td><td>{showLimit(a.limit_mb, 'MB')}</td><td>{showLimit(a.plan_mb, 'MB')}</td>
				<td><button class="btn primary sm" disabled={!!busy} aria-busy={busy === a.id} onclick={() => reset([a])}>{$t('fn.reset')}</button></td></tr>{/each}</tbody>
		</table></div>
		{#if rows.length > 1}<p style="margin-top:16px"><button class="btn primary" disabled={!!busy} aria-busy={busy === 'all'} onclick={() => reset(rows)}>{$t('fn.reset_all')}</button></p>{/if}
	{/if}
</div>
