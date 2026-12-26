<script>
	// Password & Security: change the account password, with advice.
	import { Info } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { session, loadSession, meta } from '$lib/stores.js';
	import { u } from '$lib/nav.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import PasswordPair from '$lib/components/PasswordPair.svelte';
	let cur = $state(''), pw = $state(''), busy = $state(false);
	async function save(e) {
		e.preventDefault(); busy = true;
		try { await api.post('/account/password', { current: cur, new: pw }); ok('security.password_changed'); cur = pw = ''; if ($session.must) await loadSession(); }
		catch (err) { showErr(err?.code === 'invalid_credentials' ? { code: 'wrong_current_password' } : err); }
		busy = false;
	}
</script>

<PageHead title={$t('tools.password_security')} />
<div class="cl">
	<h2 class="first">{$t('security.change_password')}</h2>
	<p>{$t('pws.text')}</p>
	<div class="note"><span><Info size={16} /></span><div>{$t('pws.note')}</div></div>
	<form onsubmit={save}>
		<label for="op"><b>{$t('pws.old')}</b></label><input id="op" class="w gap" type="password" autocomplete="current-password" required maxlength="1024" bind:value={cur} />
		<PasswordPair bind:value={pw} id="np" label={$t('pws.new')} again_label={$t('pws.again')} />
		<button class="btn primary sh" disabled={busy} aria-busy={busy}>{$t('pws.change_now')}</button>
	</form>
	{#if $meta?.external?.length && !$session?.team}<h2>{$t('ext.mine')}</h2><p>{$t('ext.mine_text')}</p><p><a href={u('/external-login')}>{$t('ext.manage')}</a></p>{/if}
	<h2>{$t('pws.protect')}</h2>
	<p>{$t('pws.protect_text')}</p>
	<h2>{$t('pws.hard')}</h2>
	<ul>{#each [1, 2, 3, 4] as n}<li>{$t('pws.tip_' + n)}</li>{/each}</ul>
</div>

<style>ul { margin: 0; padding-left: 20px; } li { margin: 0 0 9px; }</style>
