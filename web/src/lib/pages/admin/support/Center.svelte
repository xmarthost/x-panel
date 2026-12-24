<script>
	// Support Center: the state of the server as text, to read or to send.
	import { LifeBuoy } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { u } from '$lib/nav.js';
	import { showErr, ok } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let text = $state(''), busy = $state(false);
	async function make() {
		busy = true;
		try { text = (await api.get('/admin/support/report')).text; } catch (e) { showErr(e); }
		busy = false;
	}
	function save() {
		const a = document.createElement('a');
		a.href = URL.createObjectURL(new Blob([text], { type: 'text/plain' }));
		a.download = 'server-report.txt';
		a.click();
		setTimeout(() => URL.revokeObjectURL(a.href), 1000);
	}
</script>

<PageHead title={$t('tools.support_center')} desc={$t('support.center_desc')} icon={LifeBuoy} />
<h2>{$t('support.report')}</h2>
<p>{$t('support.report_desc')}</p>
<p class="line"><button class="btn primary" onclick={make} disabled={busy} aria-busy={busy}>{$t('support.report_make')}</button>
	{#if text}<button class="btn" onclick={() => navigator.clipboard.writeText(text).then(() => ok('common.copied')).catch(showErr)}>{$t('common.copy')}</button> <button class="btn" onclick={save}>{$t('common.download')}</button>{/if}</p>
{#if text}<textarea class="input" rows="24" readonly aria-label={$t('support.report')}>{text}</textarea>{/if}
<h2>{$t('support.help')}</h2>
<ul>
	<li><a href={u('/support/ticket')}>{$t('tools.support_ticket')}</a></li>
	<li><a href={u('/support/access')}>{$t('tools.support_access')}</a></li>
	<li><a href={u('/process-log')}>{$t('tools.process_log')}</a></li>
	<li><a href={u('/changelog')}>{$t('tools.changelog')}</a></li>
</ul>

<style>
	textarea { width: 100%; font-family: monospace; font-size: 12px; white-space: pre; margin-top: 12px; }
</style>
