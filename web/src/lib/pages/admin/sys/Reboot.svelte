<script>
	import { Power } from '@lucide/svelte';
	import { page } from '$app/state';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ask } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let force = $derived(page.url.searchParams.get('force') === '1');
	let started = $state(false);
	async function go() {
		if (!ask(force ? 'sys.reboot_force_confirm' : 'sys.reboot_confirm')) return;
		try { await api.post('/admin/reboot', { force }); started = true; } catch (e) { showErr(e); }
	}
</script>

<PageHead title={$t(force ? 'tools.reboot_force' : 'tools.reboot_graceful')} icon={Power} />
<section class="cl"><div>
	{#if started}
		<div class="callout good" role="status">{$t('sys.reboot_started')}</div>
	{:else}
		<div class="callout">{$t(force ? 'sys.reboot_force_desc' : 'sys.reboot_desc')}</div>
		<button class="btn primary" onclick={go}><Power size={15} /> {$t('sys.reboot_go')}</button>
	{/if}
</div></section>
