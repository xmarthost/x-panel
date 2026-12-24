<script>
	import { KeyRound } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import PasswordField from '$lib/components/PasswordField.svelte';
	let pw = $state(''), again = $state(''), busy = $state(false);
	async function save(e) {
		e.preventDefault();
		busy = true;
		try { await api.post('/admin/root-password', { new: pw }); ok('sys.rootpw_done'); pw = again = ''; } catch (err) { showErr(err); }
		busy = false;
	}
</script>

<PageHead title={$t('tools.change_root_password')} icon={KeyRound} />
<form onsubmit={save}>
	<PasswordField bind:value={pw} label={$t('sys.new_root_password')} id="rootpw" />
	<label for="rootpw2"><b>{$t('sys.confirm_password')}</b></label>
	<input id="rootpw2" type="password" bind:value={again} autocomplete="new-password" required />
	{#if again && again !== pw}<small class="field-err">{$t('sys.password_mismatch')}</small>{/if}
	<button class="btn primary" disabled={busy || !pw || pw !== again} aria-busy={busy}>{$t('sys.change_password')}</button>
</form>
<p class="muted">{$t('sys.rootpw_desc')}</p>

<style>form { width: 462px; max-width: 100%; margin-bottom: 24px; } form > label { display: block; margin: 0 0 5px; } form > input { display: block; width: 100%; } form > button { margin-top: 13px; }</style>
