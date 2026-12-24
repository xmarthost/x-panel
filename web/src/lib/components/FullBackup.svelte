<script>
	// The full backups in the home directory and the form that writes a new one.
	import { onDestroy } from 'svelte';
	import { Trash2, LoaderCircle } from '@lucide/svelte';
	import { api, apiPath } from '$lib/api.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	let d = $state(null), mail = $state(''), tell = $state(true), busy = $state(false), timer;
	async function load() {
		try { const first = !d; d = await api.get('/user/backups/full'); if (first) mail = d.email ?? ''; clearTimeout(timer); if (d.running) timer = setTimeout(load, 4000); } catch (e) { d ??= { backups: [] }; showErr(e); }
	}
	load();
	onDestroy(() => clearTimeout(timer));
	async function start(e) {
		e.preventDefault(); busy = true;
		try { await api.post('/user/backups/full', { email: tell ? mail.trim() : '' }); ok('bkp.started'); await load(); } catch (err) { showErr(err); }
		busy = false;
	}
	async function del(b) {
		if (!ask('bkp.delete_q', { name: b.name })) return;
		try { await api.post('/user/files', { op: 'delete', path: b.name }); await load(); } catch (e) { showErr(e); }
	}
</script>

<h2>{$t('bkp.available')}</h2>
{#if d?.running}<p role="status"><LoaderCircle size={15} class="spin" /> {$t('bkp.running')}</p>{/if}
{#if d?.failed}<p class="field-err" role="alert">{$t('bkp.failed')}</p>{/if}
{#if d?.backups.length}<ul>{#each d.backups as b (b.name)}<li><a href={apiPath('/user/files/download?path=') + encodeURIComponent(b.name)} download={b.name}>{$fmt.date(b.time)}</a> ({$fmt.bytes(b.bytes)}) <button class="linkbtn" onclick={() => del(b)} aria-label={$t('common.delete') + ' ' + b.name}><Trash2 size={13} /> {$t('common.delete')}</button></li>{/each}</ul>
{:else if d && !d.running}<p>{$t('bkp.no_full')}</p>{/if}
<h2>{$t('bkp.generate')}</h2>
<form onsubmit={start}>
	<label for="bd"><b>{$t('bkp.destination')}</b></label>
	<select id="bd" class="w"><option>{$t('bkp.home')}</option></select>
	<label for="bm"><b>{$t('bkp.email')}</b></label>
	<div class="ig w"><span><input type="radio" name="bn" checked={tell} onchange={() => (tell = true)} aria-label={$t('bkp.email')} /></span><input id="bm" type="email" bind:value={mail} required={tell} maxlength="254" onfocus={() => (tell = true)} /></div>
	<label class="no"><input type="radio" name="bn" checked={!tell} onchange={() => (tell = false)} /> {$t('bkp.no_email')}</label>
	<button class="btn primary sh" disabled={busy || d?.running} aria-busy={busy}>{$t('bkp.generate_now')}</button>
</form>

<style>
	ul { list-style: none; padding: 0; margin: 0 0 18px; display: grid; gap: 7px; } li { display: flex; gap: 8px; align-items: center; } li .linkbtn { display: inline-flex; gap: 4px; align-items: center; }
	.no { margin: 14px 0 20px !important; }
</style>
