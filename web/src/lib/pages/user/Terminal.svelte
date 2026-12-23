<script>
	import { sessionBase } from '$lib/nav.js';
	import { Terminal as TermIcon, Power } from '@lucide/svelte';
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
	load();
</script>

<PageHead title={$t('devx.term_title')} desc={$t('devx.term_desc')} icon={TermIcon} />
{#if st}
	{#if !st.shell_access}
		<div class="card pad warn" role="status">{$t('devx.term_no_shell')}</div>
	{:else if !st.session}
		<div class="card pad warn" role="status">{$t('devx.term_no_token')}</div>
	{:else}
		<div class="row gap">
			{#if !connected}<button class="btn primary" onclick={connect}><TermIcon size={14} /> {$t('devx.term_connect')}</button>
			{:else}<button class="btn" onclick={disconnect}><Power size={14} /> {$t('devx.term_disconnect')}</button>{/if}
		</div>
		{#if connected}<TermView url={sessionBase() + '/api/v1/user/terminal/ws?cols=100&rows=30'} onclose={disconnect} />{/if}
		<p class="small muted">{$t('devx.term_help', { minutes: Math.round(st.idle_timeout_seconds / 60) })}</p>
	{/if}
{/if}
<Modal bind:open={reauth} title={$t('devx.term_reauth')}>
	<form onsubmit={confirmReauth}>
		<p class="small">{$t('errors.reauth_required')}</p>
		<label class="field"><span>{$t('common.password')}</span><input type="password" bind:value={pw} required autocomplete="current-password" /></label>
		<button class="btn primary">{$t('usagex.confirm')}</button>
	</form>
</Modal>

