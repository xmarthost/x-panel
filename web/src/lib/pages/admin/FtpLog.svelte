<script>
	// The FTP log of one account.
	import { FileText } from '@lucide/svelte';
	import { api, apiPath } from '$lib/api.js';
	import { allAccounts } from '$lib/accounts.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import AccountPicker from '$lib/components/AccountPicker.svelte';
	let accounts = $state([]), sel = $state(''), busy = $state(false);
	allAccounts().then((r) => (accounts = r)).catch(showErr);
	async function get() {
		busy = true;
		try {
			const r = await fetch(apiPath('/admin/accounts/' + sel + '/ftp-log'));
			if (!r.ok) throw Object.assign(new Error(), await r.json().then((x) => x.error ?? x).catch(() => ({ code: 'server_error' })));
			const a = document.createElement('a');
			a.href = URL.createObjectURL(await r.blob());
			a.download = accounts.find((x) => String(x.id) === String(sel)).username + '-ftp.log.gz';
			a.click(); setTimeout(() => URL.revokeObjectURL(a.href), 1000);
		} catch (e) { showErr(e); }
		busy = false;
	}
</script>

<PageHead title={$t('tools.raw_ftp_log')} icon={FileText} />
<div class="cl">
	<div class="callout">{$t('ftl.warn')}</div>
	<p>{$t('ftl.intro')}</p>
	<AccountPicker {accounts} bind:value={sel} />
	<button class="btn primary" disabled={!sel || busy} aria-busy={busy} onclick={get}>{$t('common.download')}</button>
</div>

<style>.btn { margin-top: 14px; }</style>
