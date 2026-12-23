<script>
	// One host security switch per page: /host/compilers, /host/smtp_restrict …
	import { Shield } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import NotFound from '$lib/pages/NotFound.svelte';
	let { params } = $props();
	const PAGES = { compilers: 'compiler_access', traceroute: 'traceroute_tweak', forkbomb: 'fork_bomb', smtp_restrict: 'smtp_restrictions', ssh_password: 'ssh_password_auth' };
	let key = $derived(params.key);
	let list = $state(null);
	let busy = $state(false);
	let shown = $derived((list ?? []).filter((x) => x.key === key || (key === 'ssh_password' && x.key === 'ssh_root_login')));
	api.get('/admin/host-tweaks').then((r) => (list = r.tweaks)).catch(showErr);
	async function set(k, on) {
		busy = true;
		try { list = (await api.put('/admin/host-tweaks', { key: k, on })).tweaks; ok('common.saved'); } catch (e) { showErr(e); }
		busy = false;
	}
</script>

{#if PAGES[key]}
	<PageHead title={$t('tools.' + PAGES[key])} desc={$t('sys.sw_' + key + '_desc')} icon={Shield} />
	{#each shown as x}
		<section class="card" style="margin-bottom:16px"><div class="card-body">
			<p>{$t('sys.sw_' + x.key)}: <span class="badge {x.on ? 'green' : ''}">{x.on ? $t('sys.enabled') : $t('sys.disabled')}</span></p>
			{#if x.available}
				<button class="btn primary" disabled={busy} onclick={() => set(x.key, !x.on)}>{x.on ? $t('sys.disable') : $t('sys.enable')}</button>
			{:else}<p class="muted">{$t('sys.sw_unavailable')}</p>{/if}
		</div></section>
	{/each}
{:else}<NotFound />{/if}
