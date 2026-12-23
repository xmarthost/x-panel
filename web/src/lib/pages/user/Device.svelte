<script>
	// Connect Devices: "Set Up Mail Client" for one mailbox.
	import { CircleArrowLeft } from '@lucide/svelte';
	import { api, apiPath } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { goto } from '$lib/nav.js';
	import { showErr, ok } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let { params, realm } = $props();
	let d = $state(null), plain = $state(false), to = $state(''), busy = $state(false), how = $state('');
	const path = '/user/email/device/' + (params.id ?? 0);
	api.get(path).then((r) => (d = r), showErr);
	async function send(e) {
		e.preventDefault(); busy = true;
		try { await api.post(path, { to }); ok('dev.sent', { to }); to = ''; } catch (err) { showErr(err); }
		busy = false;
	}
	const APPS = [['Mail for Windows', 'discover'], ['Microsoft Outlook', 'discover'], ['iOS, iPadOS, macOS Mail', 'apple'], ['Mozilla Thunderbird', 'config'], ['KDE KMail', 'config'], ['Android', 'android']];
</script>

{#snippet box(ssl)}<table class="set" class:plain={!ssl}>
	<thead><tr><th colspan="2">{$t(ssl ? 'dev.ssl' : 'dev.nossl')}</th></tr></thead><tbody>
	<tr><th scope="row">{$t('dev.user')}</th><td>{d.email}</td></tr>
	<tr><th scope="row">{$t('dev.password')}</th><td><i>{$t('dev.password_text')}</i></td></tr>
	<tr><th scope="row">{$t('dev.incoming')}</th><td>{d.host}<br /><b>IMAP {$t('dev.port')}:</b> {ssl ? d.imaps : d.imap} <b>POP3 {$t('dev.port')}:</b> {ssl ? d.pop3s : d.pop3}</td></tr>
	<tr><th scope="row">{$t('dev.outgoing')}</th><td>{d.host}<br /><b>SMTP {$t('dev.port')}:</b> {ssl ? d.smtps : d.smtp}</td></tr>
	<tr><td colspan="2">{$t(ssl ? 'dev.auth' : 'dev.auth_starttls')}</td></tr></tbody></table>{/snippet}

<PageHead title={d ? $t('dev.title', { email: d.email }) : $t('email.connect_devices')} />
{#if d}
<div class="cl">
	<p>{$t('dev.lead')} <b>{$t('dev.manual')}</b></p>
	<h2>{$t('dev.auto')}</h2>
	<p>{$t('dev.auto_text')}</p>
	<div class="tw"><table class="ct"><thead><tr><th style="width:37.4%">{$t('dev.app')}</th><th>{$t('dev.protocols')}</th></tr></thead>
		<tbody>{#each APPS as [name, k]}<tr><td>{name}</td><td class="pr">
			{#if k === 'apple'}<a href={apiPath(path + '/profile')} download><b>{$t('dev.imap_ssl')}</b></a>
			{:else}<button class="linkbtn" aria-expanded={how === name} onclick={() => (how = how === name ? '' : name)}><b>{$t('dev.k_' + k)}</b></button>{/if}
			{#if how === name}<p class="how">{$t('dev.how_' + k, { email: d.email })}</p>{/if}</td></tr>{/each}</tbody></table></div>
	<h2 class="near">{$t('dev.manual')}</h2>
	<p>{$t('dev.manual_text')}</p>
	{@render box(true)}
	<p><button class="linkbtn" aria-expanded={plain} onclick={() => (plain = !plain)}>{$t(plain ? 'dev.hide_plain' : 'dev.show_plain')}</button></p>
	{#if plain}{@render box(false)}{/if}
	<h2>{$t('dev.mail')}</h2>
	<form onsubmit={send}>
		<label for="dto">{$t('dev.mail_text', { email: d.email })}</label>
		<div class="find"><input id="dto" type="email" class="w" bind:value={to} required maxlength="254" /><button class="btn primary sh" disabled={busy}>{$t('dev.send')}</button></div>
	</form>
	<h3>{$t('dev.notes')}</h3>
	<ul><li>{$t('dev.n_imap')}</li><li>{$t('dev.n_pop')}</li><li>{$t('dev.n_smtp')}</li><li>{$t('dev.n_ssl')}</li></ul>
	<p class="back"><button type="button" class="linkbtn" onclick={() => goto(realm === 'webmail' ? '/' : '/email/accounts')}><CircleArrowLeft size={14} /> {$t('dlv.back')}</button></p>
</div>
{/if}

<style>
	.pr { display: flex; flex-wrap: wrap; gap: 4px 17px; } .how { flex-basis: 100%; margin: 4px 0; }
	.near { margin-top: 26px; }
	.set { width: 554px; max-width: 100%; border-collapse: collapse; border: 1px solid #5389c7; background: var(--card); margin: 28px 0 14px; }
	.set thead th { background: #5389c7; color: #fff; text-align: left; font-weight: 400; padding: 10px 14px; } .set.plain { border-color: var(--border); } .plain thead th { background: var(--card-2); color: var(--text); }
	.set tbody th { width: 120px; text-align: left; font-weight: 400; vertical-align: top; } .set tbody th, .set td { padding: 9px 8px; border-top: 1px solid var(--border); } .set b { font-weight: 600; }
	ul { padding-left: 20px; } li { margin-bottom: 6px; } h3 { font-size: 14px; font-weight: 600; margin-top: 24px; }
</style>
