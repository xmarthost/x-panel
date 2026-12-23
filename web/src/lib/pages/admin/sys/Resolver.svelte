<script>
	import { Network } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let d = $state(null);
	let ns = $state(['', '', '']);
	let search = $state('');
	const take = (r) => { d = r; ns = [0, 1, 2].map((i) => r.servers[i] ?? ''); search = r.search.join(' '); };
	api.get('/admin/resolver').then(take).catch(showErr);
	async function save(e) {
		e.preventDefault();
		if (!ask('sys.resolver_confirm')) return;
		try { take(await api.put('/admin/resolver', { servers: ns.map((x) => x.trim()).filter(Boolean), search: search.split(/\s+/).filter(Boolean) })); ok('common.saved'); } catch (err) { showErr(err); }
	}
</script>

<PageHead title={$t('tools.resolver')} desc={$t('sys.resolver_desc')} icon={Network} />
{#if d}
	<form class="card" onsubmit={save}><div class="card-body" style="max-width:520px">
		{#each ['sys.primary_resolver', 'sys.secondary_resolver', 'sys.tertiary_resolver'] as k, i}
			<label class="field"><span>{$t(k)}</span><input class="mono" bind:value={ns[i]} required={i === 0} maxlength="45" /></label>
		{/each}
		<label class="field"><span>{$t('sys.search_domains')}</span><input class="mono" bind:value={search} /></label>
		<button class="btn primary">{$t('common.save')}</button>
	</div></form>
{/if}
