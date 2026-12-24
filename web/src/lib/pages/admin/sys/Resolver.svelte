<script>
	// Two steps: what it does, then the addresses.
	import { Network } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let step = $state(1), busy = $state(false), done = $state(null);
	let ns = $state(['', '', '']), search = $state('');
	const take = (r) => { ns = [0, 1, 2].map((i) => r.servers[i] ?? ''); search = r.search.join(' '); };
	async function next() {
		busy = true;
		try { take(await api.get('/admin/resolver')); step = 2; } catch (e) { showErr(e); }
		busy = false;
	}
	async function save(e) {
		e.preventDefault();
		if (!ask('sys.resolver_confirm')) return;
		busy = true;
		try {
			const r = await api.put('/admin/resolver', { servers: ns.map((x) => x.trim()).filter(Boolean), search: search.split(/\s+/).filter(Boolean) });
			take(r); done = r; step = 3; ok('common.saved');
		} catch (err) { showErr(err); }
		busy = false;
	}
</script>

<PageHead title={$t('tools.resolver')} icon={Network} />
{#if step === 1}
	<p>{$t('sys.resolver_intro')}</p>
	<button class="btn primary" disabled={busy} aria-busy={busy} onclick={next}>{$t('common.proceed')}</button>
{:else if step === 2}
	<p>{$t('sys.resolver_desc')}</p>
	<form onsubmit={save}>
		{#each ['sys.primary_resolver', 'sys.secondary_resolver', 'sys.tertiary_resolver'] as k, i}
			<label for="r{i}"><b>{$t(k)}</b></label><input id="r{i}" bind:value={ns[i]} required={i === 0} maxlength="45" />
		{/each}
		<label for="rs"><b>{$t('sys.search_domains')}</b></label><input id="rs" bind:value={search} />
		<button class="btn primary" disabled={busy} aria-busy={busy}>{$t('common.save')}</button>
	</form>
{:else}
	<div class="alert ok">{$t('sys.resolver_done')}</div>
	<ul>{#each done.servers as s}<li>{s}</li>{/each}</ul>
	<button class="linkbtn" onclick={() => (step = 2)}>{$t('common.edit')}</button>
{/if}

<style>form label { display: block; margin: 0 0 5px; } form input { display: block; width: 330px; max-width: 100%; margin-bottom: 15px; }</style>
