<script>
	// Create Support Ticket: a request for help by e-mail.
	import { Mail } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let f = $state({ to: '', contact: '', subject: '', severity: 'normal', text: '', report: true });
	let busy = $state(false), sent = $state('');
	api.get('/admin/support/ticket').then((r) => { f.to = r.to; f.contact = r.contact.split(', ')[0]; }).catch(showErr);
	async function send(e) {
		e.preventDefault();
		busy = true;
		try { await api.post('/admin/support/ticket', f); sent = f.to; f.subject = f.text = ''; } catch (x) { showErr(x); }
		busy = false;
	}
</script>

<PageHead title={$t('tools.support_ticket')} desc={$t('support.ticket_desc')} icon={Mail} />
{#if sent}<div class="callout good" role="status">{$t('support.ticket_sent', { to: sent })}</div>{/if}
<form class="wform" onsubmit={send}>
	<div class="wbox">
		<div class="wrow"><label class="l" for="s-to">{$t('support.to')}</label><div><input class="t" id="s-to" type="email" required bind:value={f.to} /><p class="muted">{$t('support.to_hint')}</p></div></div>
		<div class="wrow"><label class="l" for="s-me">{$t('support.contact')}</label><div><input class="t" id="s-me" type="email" required bind:value={f.contact} /></div></div>
		<div class="wrow"><label class="l" for="s-sub">{$t('support.subject')}</label><div><input class="t" id="s-sub" maxlength="200" required bind:value={f.subject} /></div></div>
		<div class="wrow"><label class="l" for="s-sev">{$t('support.severity')}</label><div><select id="s-sev" bind:value={f.severity}>{#each ['low', 'normal', 'high', 'critical'] as x}<option value={x}>{$t('support.sev_' + x)}</option>{/each}</select></div></div>
		<div class="wrow"><label class="l" for="s-text">{$t('support.text')}</label><div><textarea id="s-text" rows="10" maxlength="20000" required bind:value={f.text}></textarea></div></div>
		<div class="wrow"><span class="l">{$t('support.report')}</span><div><label class="wchk"><input type="checkbox" bind:checked={f.report} /> {$t('support.with_report')}</label></div></div>
	</div>
	<button class="btn primary" disabled={busy} aria-busy={busy}>{$t('support.send')}</button>
</form>

<style>
	textarea { width: 100%; max-width: 620px; }
</style>
