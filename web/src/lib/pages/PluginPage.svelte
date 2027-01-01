<script>
	// The page of a plugin, inside the panel. Plugins are opened at the address they expect.
	import { page } from '$app/state';
	import { bare } from '$lib/nav.js';
	import { t } from '$lib/i18n/index.js';
	import { session } from '$lib/stores.js';
	import { fullPage } from '$lib/tools.js';
	import NotFound from './NotFound.svelte';
	let name = $derived(decodeURIComponent(bare(page.url.pathname).split('/')[2] ?? ''));
	let item = $derived(($session?.plugins ?? []).find((x) => x.name === name));
	let base = $derived(page.url.pathname.match(/^\/xpsess(\d+)/)?.[1]);
	$effect(() => { if (item?.full) location.replace(fullPage(item)); });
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
	// The frame is as high as its page, so only the browser scrolls. A page that always
	// fills its window would grow without end: after some steps it keeps the usual height.
	let high = $state(0), ro, tid, wait;
	function stop() { ro?.disconnect(); clearInterval(tid); clearTimeout(wait); wait = null; }
	function fit() {
		busy = false; high = 0; stop();
		const d = frame?.contentDocument;
		if (!d?.body) return;
		let grown = 0, last = 0;
		const set = () => {
			if (!frame?.contentDocument || grown > 12) return;
			const e = d.documentElement, over = e.scrollHeight - e.clientHeight;
			if (over > 0) {
				grown = Math.abs(over - last) < 4 ? grown + 1 : 0; last = over;
				if (grown > 12) high = 0; else high = Math.min(e.scrollHeight + (d.defaultView.innerHeight - e.clientHeight) + 1, 30000); // with the bar at the bottom of a page that is too wide; + 1: the height is rounded, and half a pixel is enough for a second scroll bar
			} else if (high && d.body.offsetTop + d.body.scrollHeight < high - 40) high = d.body.offsetTop + d.body.scrollHeight + 20;
		};
		// Not at every picture: a box that opens slowly must not look like a page without end.
		const soon = () => { wait ??= setTimeout(() => { wait = null; set(); }, 200); };
		ro = new ResizeObserver(soon); ro.observe(d.body); ro.observe(d.documentElement);
		tid = setInterval(set, 700); // menus and boxes that change no size of the body
		set();
	}
	$effect(() => stop);
</script>

{#if item?.full}
	<p class="wait" role="status">{$t('common.loading')}</p>
{:else if item}
	<iframe bind:this={frame} class="plg" title={item.title} src={(base ? '/cpsess' + base : '') + item.entry} aria-busy={busy} style:height={high ? high + 'px' : null} onload={fit}></iframe>
	{#if busy}<p class="wait" role="status">{$t('common.loading')}</p>{/if}
{:else}
	<NotFound />
{/if}

<style>
	.plg { display: block; width: 100%; height: calc(100vh - 130px); min-height: 480px; border: 0; background: #fafafa; }
	.plg[aria-busy='true'] { visibility: hidden; height: 0; min-height: 0; }
	.wait { padding: 24px; color: var(--muted); }
</style>
