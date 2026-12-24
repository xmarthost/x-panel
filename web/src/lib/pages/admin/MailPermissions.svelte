<script>
	import { Wrench } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { waitJob } from '$lib/jobs.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let busy = $state(false), res = $state(null), gone = false;
	$effect(() => () => (gone = true));
	async function run() {
		busy = true; res = null;
		try {
			const j = await waitJob((await api.post('/admin/mail-permissions')).job_id, { alive: () => !gone });
			if (j?.status === 'succeeded') res = j.result.accounts; else if (j) showErr({ code: 'action_failed', message: j.error });
		} catch (e) { showErr(e); }
		busy = false;
	}
	const total = $derived(res?.reduce((n, a) => n + a.fixed, 0) ?? 0);
</script>

<PageHead title={$t('tools.mail_permissions')} icon={Wrench} />
<p>{$t('mad.perms_text')}</p>
<p><button class="btn primary" disabled={busy} aria-busy={busy} onclick={run}>{$t('mad.proceed')}</button></p>
{#if busy}<p class="muted" role="status">{$t('mad.perms_busy')}</p>{/if}
{#if res}<div class="callout good" role="status">{$t(total ? 'mad.perms_fixed' : 'mad.perms_ok', { n: total })}</div>
	<table class="lt"><thead><tr>{#each ['account', 'checked', 'fixed'] as k}<th><b>{$t('mad.' + k)}</b></th>{/each}</tr></thead><tbody>
		{#each res as a (a.user)}<tr class:warn={a.error}><td>{a.user}</td><td>{a.checked}</td><td>{a.error || a.fixed}</td></tr>{/each}</tbody></table>{/if}
<style>p { font-size: 14px; } .lt { max-width: 640px; }</style>
