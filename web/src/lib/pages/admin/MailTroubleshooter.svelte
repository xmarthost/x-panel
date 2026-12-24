<script>
	// v1.1: Mail Troubleshooter — how would this server route an address (Postfix maps + DNS).
	import { Stethoscope } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let address = $state('');
	let res = $state(null);
	let busy = $state(false);
	async function run(e) {
		e.preventDefault(); busy = true;
		try { res = await api.get('/admin/mail-troubleshooter?address=' + encodeURIComponent(address)); } catch (err) { showErr(err); }
		busy = false;
	}
	const label = (c) => { const k = 'v11.chk_' + c; const s = $t(k); return s === k ? c : s; };
</script>

<PageHead title={$t('tools.mail_troubleshooter')} icon={Stethoscope} />
<div class="cl">
	<p>{$t('v11.mt_desc')}</p>
	<form onsubmit={run}>
		<label for="mt"><b>{$t('v11.mt_email')}</b></label>
		<input id="mt" class="mid" bind:value={address} required placeholder="user@example.com" maxlength="254" autocapitalize="off" spellcheck="false" />
		<button class="btn primary" disabled={busy} aria-busy={busy}>{$t('v11.mt_submit')}</button> <button type="button" class="btn" onclick={() => { address = ''; res = null; }}>{$t('v11.mt_reset')}</button>
	</form>
	{#if res}
		{#if res.status === 'not_installed'}<div class="callout">{$t('v11.not_installed')} {res.reason}</div>{/if}
		<div class="tw out"><table class="ct"><tbody>
			{#each res.steps as s}<tr><td><b>{label(s.check)}</b></td><td><span class="badge" class:green={s.result === 'pass'} class:red={s.result === 'fail'} class:amber={s.result === 'info'}>{$t('v11.res_' + s.result)}</span></td><td class="mono">{s.detail ?? ''}</td></tr>{/each}
		</tbody></table></div>
	{/if}
</div>

<style>.mid { display: block; width: 366px; max-width: 100%; height: 34px; margin-bottom: 16px; } .out { margin-top: 26px; }</style>
