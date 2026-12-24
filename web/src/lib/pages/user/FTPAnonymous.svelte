<script>
	// Anonymous FTP: the folder public_ftp for visitors without a password.
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	import { u } from '$lib/nav.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let d = $state(null), on = $state(false), uploads = $state(false), message = $state(''), busy = $state('');
	const take = (r) => { d = r; on = r.on; uploads = r.uploads; message = r.message; };
	api.get('/user/ftp/anonymous').then(take).catch(showErr);
	async function save(e, what) {
		e.preventDefault();
		busy = what;
		// each button saves its own part only
		const v = what === 'access' ? { on, uploads: on && uploads, message: d.message } : { on: d.on, uploads: d.uploads, message };
		const other = what === 'access' ? message : null, box = [on, uploads];
		try { take(await api.put('/user/ftp/anonymous', v)); if (other !== null) message = other; else [on, uploads] = box; ok('ftp.an_saved'); } catch (x) { showErr(x); }
		busy = '';
	}
	const host = $derived('ftp://ftp.' + (d?.domain ?? ''));
</script>

<PageHead title={$t('tools.anonymous_ftp')} />
<div class="cl">
	<p>{$t('ftp.an_lead')}</p>
	{#if !d}<p>{$t('common.loading')}</p>
	{:else}
		{#if !d.allowed}<div class="alert warn">{$t('errors.ftp_anonymous_off')}</div>{/if}
		<form onsubmit={(e) => save(e, 'access')}>
			<label class="ck"><input type="checkbox" bind:checked={on} disabled={!d.allowed && !on} /> {$t('ftp.an_access', { url: host })}</label>
			<label class="ck"><input type="checkbox" bind:checked={uploads} disabled={!on || !d.uploads_allowed} /> {$t('ftp.an_uploads', { url: host + '/incoming' })}</label>
			{#if !d.uploads_allowed}<p>{$t('ftp.an_no_uploads')}</p>{/if}
			<p><button class="btn primary" disabled={!!busy} aria-busy={busy === 'access'}>{$t('common.save')}</button></p>
		</form>
		{#if d.on && d.allowed}<div class="callout info"><p><b>{$t('ftp.an_how')}</b></p><p>{$t('ftp.an_login')} <code>{d.login}</code> &nbsp; {$t('ftp.an_pw')}</p>
			{#if d.tls === 'control' || d.tls === 'full'}<p>{$t('ftp.an_tls')}</p>{/if}<p><a href={u('/files?path=public_ftp')}>{$t('ftp.an_open')}</a></p></div>{/if}
		<h2>{$t('ftp.an_msg')}</h2>
		<p>{$t('ftp.an_msg_text')}</p>
		<form onsubmit={(e) => save(e, 'message')}>
			<textarea rows="6" maxlength="4000" bind:value={message} aria-label={$t('ftp.an_msg')}></textarea>
			<p><button class="btn primary" disabled={!!busy} aria-busy={busy === 'message'}>{$t('common.save')}</button></p>
		</form>
	{/if}
</div>

<style>
	.ck { display: flex; gap: 8px; align-items: center; margin: 10px 0; } textarea { width: 100%; max-width: 640px; } .callout { max-width: 640px; }
</style>
