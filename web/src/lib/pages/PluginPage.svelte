<script>
	// The page of a plugin, inside the panel. Plugins are opened at the address they expect.
	import { page } from '$app/state';
	import { bare } from '$lib/nav.js';
	import { t } from '$lib/i18n/index.js';
	import { session } from '$lib/stores.js';
	import NotFound from './NotFound.svelte';
	let name = $derived(decodeURIComponent(bare(page.url.pathname).split('/')[2] ?? ''));
	let item = $derived(($session?.plugins ?? []).find((x) => x.name === name));
	let base = $derived(page.url.pathname.match(/^\/xpsess(\d+)/)?.[1]);
	let busy = $state(true);
	let frame = $state();
	// Shown as soon as it can be read: pictures from other servers may take long.
	$effect(() => {
		if (!frame || !busy) return;
		const id = setInterval(() => {
			const d = frame.contentDocument;
			if (d && d.URL !== 'about:blank' && d.readyState !== 'loading') busy = false;
		}, 100);
		return () => clearInterval(id);
	});
</script>

{#if item}
	<iframe bind:this={frame} class="plg" title={item.title} src={(base ? '/cpsess' + base : '') + item.entry} aria-busy={busy} onload={() => (busy = false)}></iframe>
	{#if busy}<p class="wait" role="status">{$t('common.loading')}</p>{/if}
{:else}
	<NotFound />
{/if}

<style>
	.plg { display: block; width: 100%; height: calc(100vh - 130px); min-height: 480px; border: 0; background: #fff; }
	.plg[aria-busy='true'] { visibility: hidden; height: 0; min-height: 0; }
	.wait { padding: 24px; color: var(--muted); }
</style>
