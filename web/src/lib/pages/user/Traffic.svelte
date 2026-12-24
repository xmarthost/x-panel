<script>
	// Bandwidth: what the account's services sent over the past day, week and year.
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import TrafficGraph from '$lib/components/TrafficGraph.svelte';
	let d = $state(null);
	api.get('/user/stats/traffic').then((x) => (d = x)).catch(showErr);
</script>

<PageHead title={$t('tools.bandwidth')} />
<div class="cl">
	<p>{$t('met.bw_intro')}</p>
	<p>{$t('met.timezone', { tz: 'UTC' })}</p>
	{#each [['day', 'met.past_day'], ['week', 'met.past_week'], ['year', 'met.past_year']] as [k, name]}
		<h2>{$t(name)}</h2><hr />
		{#if !d}<p class="mid" aria-busy="true">{$t('common.loading')}</p>
		{:else if d[k].some((p) => p.http || p.ftp)}<TrafficGraph points={d[k]} unit={k} label={$t(name)} />
		{:else}<p class="mid">{$t('met.no_data')}</p>{/if}
	{/each}
</div>

<style>hr { border: 0; border-top: 1px solid var(--border); margin: 0 0 18px; } .mid { text-align: center; } .cl h2 { margin-top: 34px; }</style>
