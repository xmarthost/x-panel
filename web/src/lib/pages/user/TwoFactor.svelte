<script>
	// Two-Factor Authentication of the account.
	import { CircleCheck, TriangleAlert } from '@lucide/svelte';
	import QRCode from 'qrcode';
	import { api } from '$lib/api.js';
	import { session, loadSession } from '$lib/stores.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	import { digitsOnly } from '$lib/a11y.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let setup = $state(null), qr = $state(''), code = $state(''), busy = $state(false);
	const on = $derived(!!$session?.user?.totp_enabled);
	async function run(fn) { busy = true; try { await fn(); } catch (e) { showErr(e); } busy = false; }
	const start = () => run(async () => { setup = await api.post('/account/totp/setup'); qr = await QRCode.toDataURL(setup.url, { margin: 1, width: 200 }); });
	const send = (what, msg) => (e) => { e.preventDefault(); run(async () => { await api.post('/account/totp/' + what, { code }); setup = null; code = ''; await loadSession(); ok(msg); }); };
</script>

{#snippet box(id)}<label for={id}><b>{$t('login.totp_code')}</b></label><input {id} class="c gap" bind:value={code} inputmode="numeric" use:digitsOnly maxlength="12" pattern={'[0-9]{6}'} data-err="val.totp" autocomplete="one-time-code" placeholder="123456" required />{/snippet}

<PageHead title={$t('tools.two_factor')} />
<div class="cl">
	<p>{$t('security.two_factor_desc')}</p>
	{#if on}
		<div class="alert ok"><CircleCheck size={18} /><div><b>{$t('tfa.on')}</b></div></div>
		<h2>{$t('tfa.remove')}</h2><p>{$t('tfa.remove_text')}</p>
		<form onsubmit={send('disable', 'security.totp_disabled')}>{@render box('c1')}<button class="btn primary sh" disabled={busy} aria-busy={busy}>{$t('security.disable_2fa')}</button></form>
	{:else if setup}
		<h2 class="first">{$t('tfa.step1')}</h2><p>{$t('security.step1')}</p>
		<img src={qr} alt={$t('security.qr_alt')} width="200" height="200" />
		<p>{$t('security.manual_key')} <code>{setup.secret}</code></p>
		<h2>{$t('tfa.step2')}</h2><p>{$t('security.step2')}</p>
		<form onsubmit={send('enable', 'security.totp_enabled')}>{@render box('c2')}<button class="btn primary sh" disabled={busy} aria-busy={busy}>{$t('security.verify_enable')}</button> <button type="button" class="linkbtn" onclick={() => { setup = null; code = ''; }}>{$t('common.cancel')}</button></form>
	{:else}
		<div class="alert warn"><TriangleAlert size={18} /><div><b>{$t('tfa.off')}</b></div></div>
		<button class="btn primary sh" disabled={busy} aria-busy={busy} onclick={start}>{$t('security.setup_2fa')}</button>
	{/if}
</div>

<style>.c { width: 160px; height: 34px; } img { border: 1px solid var(--border); background: #fff; margin-bottom: 12px; } code { overflow-wrap: anywhere; }</style>
