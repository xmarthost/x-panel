<script>
	// A DMARC record for every domain that has none.
	import { MailCheck, ShieldCheck, Stethoscope } from '@lucide/svelte';
	import { onDestroy } from 'svelte';
	import { api } from '$lib/api.js';
	import { waitJob } from '$lib/jobs.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ask, errText } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import SideHelp from '$lib/components/SideHelp.svelte';
	let policy = $state('none'), busy = $state(false), res = $state(null), alive = true;
	onDestroy(() => (alive = false));
	async function apply(e) {
		e.preventDefault();
		if (policy !== 'none' && !(await ask('edr.confirm', { p: policy }))) return;
		busy = true;
		try {
			const j = await waitJob((await api.post('/admin/mail-dmarc', { policy })).job, { alive: () => alive });
			if (j?.status === 'succeeded') res = j.result.domains; else if (j) throw { code: 'job_failed' };
		} catch (err) { showErr(err); }
		busy = false;
	}
	const count = (s) => res.filter((r) => r.dmarc === s).length;
</script>

<PageHead title={$t('tools.email_dns')} icon={MailCheck} />
<p>{$t('edr.intro')}</p>
<div class="two">
	<form class="pnl" onsubmit={apply}><h2>{$t('edr.bulk')}</h2><div>
		<p>{$t('edr.text')}</p><p>{$t('edr.keep')}</p>
		<fieldset><legend>{$t('edr.policy')}</legend>{#each ['none', 'quarantine', 'reject'] as p}<label><input type="radio" bind:group={policy} value={p} /> <span><code>p={p}</code> {$t('edr.p_' + p)}</span></label>{/each}</fieldset>
		<button class="btn primary" disabled={busy} aria-busy={busy}>{$t('edr.apply')}</button>
		{#if res}<div class="callout good" role="status">{$t('edr.done', { added: count('added'), kept: count('present') })}</div>
			{#each res.filter((r) => r.dmarc !== 'added' && r.dmarc !== 'present') as r}<div class="callout">{r.domain}: {errText({ code: r.dmarc })}</div>{/each}{/if}
	</div></form>
	<SideHelp links={[{ to: '/dns-tasks/mail-auth', text: $t('tools.dkim_spf_global'), icon: ShieldCheck }, { to: '/email-deliverability', text: $t('tools.email_deliverability'), icon: Stethoscope }]} help={['dmarc', 'dkim', 'spf', 'ptr'].map((k) => [$t('edr.q_' + k), $t('edr.a_' + k)])} />
</div>

<style>p { font-size: 13.5px; } fieldset { border: 0; padding: 0; margin: 0 0 16px; } legend { font-weight: 600; font-size: 13px; padding: 0; } label { display: flex; gap: 8px; align-items: baseline; margin: 7px 0; font-size: 13.5px; }</style>
