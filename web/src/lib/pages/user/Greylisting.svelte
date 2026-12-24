<script>
	// Configure Greylisting: on or off for each mail domain.
	import { Hourglass, Search, Settings } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	import { TableState } from '$lib/table.svelte.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import PageKeys from '$lib/components/PageKeys.svelte';
	import SortTh from '$lib/components/SortTh.svelte';

	let data = $state(null), search = $state(''), busy = $state(''), menu = $state(false);
	const list = $derived(data?.domains ?? []);
	const tbl = new TableState(() => list.filter((d) => d.domain.includes(search.trim().toLowerCase())), { key: 'domain', size: 20, get: { enabled: (d) => (d.enabled ? 0 : 1) } });
	async function load() { try { data = await api.get('/user/email/greylisting'); } catch (e) { data = { domains: [], spam_enabled: true }; showErr(e); } }
	load();
	async function set(domains, enabled) {
		busy = domains.join(); menu = false;
		try { data = await api.put('/user/email/greylisting', { domains, enabled }); ok('common.saved'); } catch (e) { showErr(e); }
		busy = '';
	}
</script>

<PageHead title={$t('tools.greylisting')} icon={Hourglass} />
<div class="cl">
	<p>{$t('gry.lead')}</p>
	{#if data && !data.spam_enabled}<p class="badge amber" role="status">{$t('gry.spam_off')}</p>{/if}
	<div class="bar"><div class="ig sr"><input type="search" bind:value={search} placeholder={$t('common.search')} aria-label={$t('common.search')} /><span class="at"><Search size={13} /></span></div><PageKeys {tbl} /></div>
	<p class="cnt">{$t('gry.shown', { from: tbl.from, to: tbl.to, total: tbl.total })}</p>
	<div class="tw"><table class="ct">
		<thead><tr><SortTh {tbl} key="domain" label={$t('gry.domains')} /><SortTh {tbl} key="enabled" label={$t('common.status')} /><th class="g"><button class="btn" aria-label={$t('gry.all')} aria-expanded={menu} onclick={() => (menu = !menu)}><Settings size={14} /></button>
			{#if menu}<div class="mn"><button onclick={() => set(list.map((d) => d.domain), true)}>{$t('gry.all_on')}</button><button onclick={() => set(list.map((d) => d.domain), false)}>{$t('gry.all_off')}</button></div>{/if}</th></tr></thead>
		<tbody>{#each tbl.page as d (d.domain)}<tr><td>{d.domain}</td>
			<td colspan="2"><span class="pair" role="group" aria-label={d.domain}><button class:on={d.enabled} aria-pressed={d.enabled} disabled={!!busy} onclick={() => !d.enabled && set([d.domain], true)}>{$t('common.on')}</button><button class:off={!d.enabled} aria-pressed={!d.enabled} disabled={!!busy} onclick={() => d.enabled && set([d.domain], false)}>{$t('common.off')}</button></span></td></tr>
		{:else}<tr><td colspan="3" class="none">{$t(data ? 'gry.none' : 'common.loading')}</td></tr>{/each}</tbody>
	</table></div>
</div>

<style>
	.bar { display: flex; justify-content: space-between; align-items: center; margin: 10px 0 6px; } .sr { width: 359px; } .sr .at { padding: 0 13px; } .cnt { text-align: right; margin: 0 0 8px; }
	.g { width: 60px; text-align: right; position: relative; } .mn { position: absolute; right: 0; top: 38px; z-index: 5; background: var(--card); border: 1px solid #ccc; display: grid; width: 220px; box-shadow: 0 4px 10px rgb(0 0 0 / .15); }
	.mn button { background: none; border: 0; padding: 9px 12px; text-align: left; cursor: pointer; color: inherit; font: inherit; } .mn button:hover { background: #eee; color: #333; }
	.pair { display: inline-flex; } .pair button { border: 1px solid #ccc; background: #fff; color: #333; padding: 5px 13px; cursor: pointer; font: inherit; } .pair button:first-child { border-radius: 4px 0 0 4px; } .pair button:last-child { border-radius: 0 4px 4px 0; border-left: 0; }
	.pair .on { background: #0d76bd; border-color: #0d76bd; color: #fff; } .pair .off { background: #6b6b6b; border-color: #6b6b6b; color: #fff; }
</style>
