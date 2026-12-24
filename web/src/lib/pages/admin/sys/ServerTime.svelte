<script>
	import { Clock } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let d = $state(null), zone = $state(''), busy = $state('');
	const take = (r) => { d = r; zone = r.timezone; };
	api.get('/admin/time').then(take).catch(showErr);
	async function put(what, body, msg) {
		busy = what;
		try { take(await api.put('/admin/time', body)); ok(msg); } catch (e) { showErr(e); }
		busy = '';
	}
</script>

<PageHead title={$t('tools.server_time')} icon={Clock} />
<div class="alert info">{$t('sys.time_reboot')}</div>
{#if d}
	<h4>{$t('sys.current_time')}</h4>
	<p>{d.local}{#if !d.synchronized} <span class="muted">({$t('sys.not_synced')})</span>{/if}</p>
	<form onsubmit={(e) => { e.preventDefault(); put('zone', { timezone: zone, sync: false }, 'common.saved'); }}>
		<h4><label for="tz">{$t('sys.conf_zone')}</label></h4>
		<select id="tz" bind:value={zone}>{#if !d.timezones.includes(zone)}<option value={zone}>{zone}</option>{/if}{#each d.timezones as z}<option value={z}>{z}</option>{/each}</select>
		<button class="btn primary" disabled={!!busy || zone === d.timezone} aria-busy={busy === 'zone'}>{$t('sys.change_zone')}</button>
	</form>
	<button class="btn primary" disabled={!!busy} aria-busy={busy === 'sync'} onclick={() => put('sync', { timezone: '', sync: true }, 'sys.sync_done')}>{$t('sys.sync_now')}</button>
{:else}<p class="muted">{$t('common.loading')}</p>{/if}

<style>h4 { margin: 20px 0 2px; font-size: 14px; font-weight: 700; } h4 label { font: inherit; margin: 0; } p { margin: 0 0 55px; } select { width: 250px; } form { margin-bottom: 5px; }</style>
