<script>
	// Step-up confirmation for every page: the API answers reauth_required for sensitive actions when
	// the last login is older than a few minutes; api.js waits for this dialog and repeats the request.
	import { t } from '$lib/i18n/index.js';
	import { api, setReauthHandler } from '$lib/api.js';
	import { showErr } from '$lib/util.js';
	import Modal from './Modal.svelte';
	let open = $state(false);
	let pw = $state('');
	let busy = $state(false);
	let pending = null, done = null;
	setReauthHandler(() => (pending ??= new Promise((r) => { done = r; pw = ''; open = true; })));
	function finish(ok) { const d = done; pending = done = null; pw = ''; open = false; d?.(ok); }
	$effect(() => { if (!open && done) finish(false); }); // closed without confirming
	async function submit(e) {
		e.preventDefault();
		busy = true;
		try { await api.post('/account/reauth', /^\d{6}$/.test(pw) ? { totp: pw } : { password: pw }); finish(true); } catch (err) { showErr(err); }
		busy = false;
	}
</script>

<Modal bind:open title={$t('usagex.tok_reauth')} width={420}>
	<form id="reauth" onsubmit={submit}>
		<p>{$t('errors.reauth_required')}</p>
		<label class="field"><span>{$t('common.password')}</span><input type="password" bind:value={pw} required autocomplete="current-password" /></label>
	</form>
	{#snippet footer()}<button type="button" class="btn" onclick={() => (open = false)}>{$t('common.cancel')}</button><button class="btn primary" form="reauth" disabled={busy}>{$t('usagex.confirm')}</button>{/snippet}
</Modal>
