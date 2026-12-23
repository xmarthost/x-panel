<script>
	import { sessionBase } from '$lib/nav.js';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import TermView from '$lib/components/TermView.svelte';
	import Modal from '$lib/components/Modal.svelte';

	// v0.4 devx: browser terminal. The panel bridges a WebSocket to a PTY the
	// agent runs as the account inside its cage.
	let st = $state(null);
	let connected = $state(false);
	let reauth = $state(false);
	let pw = $state('');
	async function load() {
		try { st = await api.get('/user/terminal'); } catch (e) { showErr(e); }
	}
	// the warning is shown once in this browser
	let agreed = $state(localStorage.getItem('xp_term_ok') === '1');
	function agree() { agreed = true; localStorage.setItem('xp_term_ok', '1'); connect(); }
	function connect() {
		if (!st?.recent_auth) { reauth = true; return; }
		connected = true;
	}
	function disconnect() { connected = false; load(); }
	async function confirmReauth(ev) {
		ev.preventDefault();
		try {
			await api.post('/account/reauth', /^\d{6}$/.test(pw) ? { totp: pw } : { password: pw });
			reauth = false; pw = '';
			await load();
			connect();
		} catch (e) { showErr(e); }
	}
	load().then(() => { if (agreed && st?.shell_access && st.session) connect(); });
</script>

<PageHead title={$t('devx.term_title')} />
{#if st}
	<p class="small">{$t('devx.term_desc')}</p>
	{#if !st.shell_access}
		<div class="alert warn" role="status">{$t('devx.term_no_shell')}</div>
	{:else if !st.session}
		<div class="alert warn" role="status">{$t('devx.term_no_token')}</div>
	{:else if connected}
		<TermView url={sessionBase() + '/api/v1/user/terminal/ws?cols=100&rows=30'} onclose={disconnect} />
		<p class="small muted">{$t('devx.term_help', { minutes: Math.round(st.idle_timeout_seconds / 60) })}</p>
	{:else if !agreed}
		<div class="caution"><h2>{$t('devx.term_warn_title')}</h2><p class="small">{$t('devx.term_warn')}</p>
			<button class="btn primary" onclick={agree}>{$t('devx.term_proceed')}</button></div>
	{:else}
		<p class="small">{$t('devx.term_closed')}</p>
		<button class="btn primary" onclick={connect}>{$t('devx.term_connect')}</button>
	{/if}
{/if}
<Modal bind:open={reauth} title={$t('devx.term_reauth')}>
	<form onsubmit={confirmReauth}>
		<p class="small">{$t('errors.reauth_required')}</p>
		<label class="field"><span>{$t('common.password')}</span><input type="password" bind:value={pw} required autocomplete="current-password" /></label>
		<button class="btn primary">{$t('usagex.confirm')}</button>
	</form>
</Modal>

<style>
	.caution { background: var(--amber-soft); border-left: 3px solid var(--amber); padding: 16px 20px; margin-top: 18px; }
	.caution h2 { font-size: 16px; font-weight: 400; margin: 0 0 6px; }
</style>
