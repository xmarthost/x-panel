<script>
	import { KeyRound } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import PasswordField from '$lib/components/PasswordField.svelte';
	let pw = $state('');
	let again = $state('');
	let busy = $state(false);
	async function save(e) {
		e.preventDefault();
		busy = true;
		try { await api.post('/admin/root-password', { new: pw }); ok('sys.rootpw_done'); pw = again = ''; } catch (err) { showErr(err); }
		busy = false;
	}
</script>

<PageHead title={$t('tools.change_root_password')} desc={$t('sys.rootpw_desc')} icon={KeyRound} />
<form class="card" onsubmit={save}><div class="card-body" style="max-width:520px">
	<PasswordField bind:value={pw} label={$t('sys.new_password')} id="rootpw" />
	<label class="field"><span>{$t('sys.confirm_password')}</span><input type="password" bind:value={again} autocomplete="new-password" required />
		{#if again && again !== pw}<small style="color:var(--red-text)">{$t('sys.password_mismatch')}</small>{/if}</label>
	<button class="btn primary" disabled={busy || !pw || pw !== again}>{$t('sys.change_password')}</button>
</div></form>
