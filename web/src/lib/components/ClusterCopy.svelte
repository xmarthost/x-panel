<script>
	// "Copy to the servers of the cluster" below a page of settings; nothing without a cluster.
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	let { group } = $props();
	let n = $state(0), busy = $state(false);
	api.get('/admin/config-cluster').then((r) => (n = r.servers.length)).catch(() => {});
	async function copy() {
		busy = true;
		try {
			const r = (await api.post('/admin/config-cluster/copy', { groups: [group] })).results;
			const bad = r.filter((x) => x.failed[group]);
			if (bad.length) showErr({ code: 'cc_answer', message: bad.map((x) => x.server + ': ' + x.failed[group]).join('; ') });
			else ok('cc.copied', { n: r.length });
		} catch (e) { showErr(e); }
		busy = false;
	}
</script>

{#if n}<p class="cc"><button type="button" class="btn" disabled={busy} aria-busy={busy} onclick={copy}>{$t('cc.copy_here', { n })}</button> <span class="small muted">{$t('cc.copy_here_help')}</span></p>{/if}

<style>.cc { margin: 22px 0 0; }</style>
