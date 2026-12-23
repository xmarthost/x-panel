<script>
	import { Clock, RefreshCw } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let d = $state(null);
	let zone = $state('');
	let busy = $state(false);
	const take = (r) => { d = r; zone = r.timezone; };
	api.get('/admin/time').then(take).catch(showErr);
	async function put(body, msg) {
		busy = true;
		try { take(await api.put('/admin/time', body)); ok(msg); } catch (e) { showErr(e); }
		busy = false;
	}
</script>

<PageHead title={$t('tools.server_time')} desc={$t('sys.time_desc')} icon={Clock} />
{#if d}
	<div class="stack">
		<form class="card" onsubmit={(e) => { e.preventDefault(); put({ timezone: zone, sync: false }, 'common.saved'); }}>
			<div class="card-head"><h2>{$t('sys.timezone')}</h2></div>
			<div class="card-body" style="max-width:520px">
				<p>{$t('sys.current_zone')}: <strong>{d.timezone}</strong></p>
				<label class="field"><span>{$t('sys.timezone')}</span><select bind:value={zone}>{#if !d.timezones.includes(zone)}<option value={zone}>{zone}</option>{/if}{#each d.timezones as z}<option value={z}>{z}</option>{/each}</select></label>
				<button class="btn primary" disabled={busy || zone === d.timezone}>{$t('sys.change_zone')}</button>
			</div>
		</form>
		<section class="card">
			<div class="card-head"><h2>{$t('sys.sync_title')}</h2></div>
			<div class="card-body">
				<p>{$t('sys.current_time')}: <strong class="mono">{d.local}</strong> <span class="badge {d.synchronized ? 'green' : 'amber'}">{d.synchronized ? $t('sys.synced') : $t('sys.not_synced')}</span></p>
				<button class="btn" disabled={busy} onclick={() => put({ timezone: '', sync: true }, 'sys.sync_done')}><RefreshCw size={15} /> {$t('sys.sync_now')}</button>
			</div>
		</section>
	</div>
{/if}
