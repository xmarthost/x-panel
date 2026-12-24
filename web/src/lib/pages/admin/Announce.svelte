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
	let to = $derived(page.url.searchParams.get('to') === 'resellers' ? 'resellers' : 'users');
	let f = $state({ name: 'root', from: 'root@' + ($meta?.hostname || location.hostname), subject: '', body: '', all: false });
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

<PageHead title={$t(to === 'users' ? 'tools.email_all_users' : 'tools.email_all_resellers')} icon={Mail} />
<form class="cl" onsubmit={send}>
	<p>{$t(to === 'users' ? 'fn.mail_users' : 'fn.mail_resellers')}</p>
	{#if res}<div class="callout" class:good={!res.failed.length} role="status">{$t('fn.sent', { n: res.sent, failed: res.failed.length })} {res.failed.join(', ')}</div>{/if}
	<label for="an-n"><b>{$t('fn.sender_name')}</b></label><input id="an-n" bind:value={f.name} maxlength="100" />
	<label for="an-f"><b>{$t('fn.sender_mail')}</b></label><input id="an-f" type="email" bind:value={f.from} required />
	<label for="an-s"><b>{$t('fn.subject')}</b></label><input id="an-s" bind:value={f.subject} required maxlength="200" />
	<label for="an-b"><b>{$t('fn.body')}</b></label><textarea id="an-b" bind:value={f.body} required></textarea>
	{#if to === 'users'}<label class="chk"><input type="checkbox" bind:checked={f.all} /> {$t('fn.mail_all')}</label>{/if}
	<button class="btn primary" disabled={busy} aria-busy={busy}>{busy ? $t('sys.working') : $t('fn.send')}</button>
</form>

<style>
	input:not([type='checkbox']), textarea { display: block; width: 443px; max-width: 100%; height: 34px; margin-bottom: 16px; }
	textarea { height: 400px; }
	.chk { display: flex; gap: 8px; align-items: center; margin-bottom: 16px; }
</style>
