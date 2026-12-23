<script>
	// Email All Users / Email All Resellers
	import { Mail } from '@lucide/svelte';
	import { page } from '$app/state';
	import { api } from '$lib/api.js';
	import { waitJob } from '$lib/jobs.js';
	import { t } from '$lib/i18n/index.js';
	import { meta } from '$lib/stores.js';
	import { showErr, ask } from '$lib/util.js';
	import { onDestroy } from 'svelte';
	import PageHead from '$lib/components/PageHead.svelte';
	const to = page.url.searchParams.get('to') === 'resellers' ? 'resellers' : 'users';
	let f = $state({ from: 'root@' + ($meta?.hostname || location.hostname), subject: '', body: '' });
	let busy = $state(false);
	let res = $state(null);
	let alive = true;
	onDestroy(() => (alive = false));
	async function send(e) {
		e.preventDefault();
		if (!ask('fn.announce_confirm')) return;
		busy = true; res = null;
		try {
			const j = await waitJob((await api.post('/admin/announce', { to, ...f })).job, { alive: () => alive });
			if (j?.status === 'succeeded') res = j.result; else if (j) throw { code: 'job_failed' };
		} catch (err) { showErr(err); }
		busy = false;
	}
</script>

<PageHead title={$t(to === 'users' ? 'tools.email_all_users' : 'tools.email_all_resellers')} desc={$t('fn.announce_desc')} icon={Mail} />
<form class="card" onsubmit={send}><div class="card-body" style="max-width:720px">
	<label class="field"><span>{$t('fn.from')}</span><input type="email" bind:value={f.from} required /></label>
	<label class="field"><span>{$t('fn.subject')}</span><input bind:value={f.subject} required maxlength="200" /></label>
	<label class="field"><span>{$t('fn.message')}</span><textarea rows="10" bind:value={f.body} required></textarea></label>
	<button class="btn primary" disabled={busy}>{busy ? $t('sys.working') : $t('fn.send')}</button>
</div></form>
{#if res}<div class="alert {res.failed.length ? 'warn' : 'ok'}" style="margin-top:14px">{$t('fn.sent', { n: res.sent, failed: res.failed.length })} {res.failed.join(', ')}</div>{/if}
