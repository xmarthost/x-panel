<script>
	// Password & Security and Contact Information of a mailbox.
	import { CircleArrowLeft } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { bare, goto } from '$lib/nav.js';
	import { showErr, ok } from '$lib/util.js';
	import { webbox } from '$lib/stores.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import PasswordBox from '$lib/components/PasswordBox.svelte';
	const pw = bare(location.pathname) === '/password';
	let cur = $state(''), next = $state(''), contact = $state($webbox?.contact ?? ''), busy = $state(false);
	async function save(e) {
		e.preventDefault(); busy = true;
		try {
			if (pw) { await api.post('/webmail/password', { current: cur, new: next }); cur = next = ''; ok('wm.password_saved'); }
			else { await api.put('/webmail/settings', { contact }); webbox.update((b) => ({ ...b, contact })); ok('common.saved'); }
		} catch (err) { showErr(err); }
		busy = false;
	}
</script>

<PageHead title={$t(pw ? 'tools.wm_password' : 'tools.wm_contact')} />
<div class="cl">
	<p>{$t(pw ? 'wm.password_text' : 'wm.contact_text')}</p>
	<form onsubmit={save}>
		{#if pw}<label for="cp"><b>{$t('wm.current')}</b></label><input id="cp" class="w" type="password" bind:value={cur} required autocomplete="current-password" />
			<div class="np"><PasswordBox id="np" label={$t('login.new_password')} bind:value={next} /></div>
		{:else}<label for="cm"><b>{$t('wm.contact')}</b></label><input id="cm" class="w" type="email" bind:value={contact} maxlength="254" />{/if}
		<p class="b"><button class="btn primary sh" disabled={busy}>{$t('common.save')}</button></p>
	</form>
	<p class="back"><button type="button" class="linkbtn" onclick={() => goto('/')}><CircleArrowLeft size={14} /> {$t('dlv.back')}</button></p>
</div>

<style>input { display: block; } .np { margin-top: 20px; max-width: 553px; } .b { margin-top: 20px; }</style>
