<script>
	// Name servers a reseller's new zones use.
	import { Network } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import NsInputs from '$lib/components/NsInputs.svelte';
	let d = $state(null);
	let busy = $state(false);
	api.get('/admin/my-nameservers').then((r) => (d = r)).catch(showErr);
	async function save(e) {
		e.preventDefault(); busy = true;
		try { d = await api.put('/admin/my-nameservers', { nameservers: d.nameservers }); ok('common.saved'); } catch (err) { showErr(err); }
		busy = false;
	}
</script>

<PageHead title={$t('tools.my_nameservers')} desc={$t('rsl.ns_desc')} icon={Network} />
{#if d}<form onsubmit={save}><NsInputs bind:value={d.nameservers} server={d.server} /><button class="btn primary" disabled={busy} aria-busy={busy}>{$t('common.save')}</button></form>{/if}
