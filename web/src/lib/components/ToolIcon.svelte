<script>
	// Our own drawing for a tool or group (glyphs.js); anything else shows the given line icon.
	import { DRAW, MARK, ICONS, GROUPS } from '$lib/glyphs.js';
	let { icon: Icon = null, id = '', size = 30 } = $props();
	import { session } from '$lib/stores.js';
	import { page } from '$app/state';
	let img = $derived(id.startsWith('x:') ? ($session?.plugins ?? []).find((x) => 'x:' + x.name === id)?.icon : '');
	let base = $derived(page.url.pathname.match(/^\/xpsess\d+/)?.[0] ?? '');
	let g = $derived(ICONS[id]);
	let grp = $derived(id.startsWith('g:') ? GROUPS[id.slice(2)] : null);
</script>

{#if grp}
	<svg class="xi" width={size} height={size} viewBox="0 0 40 40" aria-hidden="true"><path class="part" d={grp[1]} /><path class="thick" style:stroke-width={grp[2]} d={DRAW[grp[0]]} /></svg>
{:else if g}
	<svg class="xi" width={size} height={size} viewBox="0 0 40 40" aria-hidden="true">
		<path class:cut={g[1]} d={DRAW[g[0]]} />
		{#if g[1]}<path class="mark" transform="translate(25.5 25.5)" d={MARK[g[1]]} />{/if}
	</svg>
{:else if img}
	<img src={img.startsWith('/') ? base + img : img} width={size} height={size} alt="" />
{:else if Icon}
	<span class="ti" style="--s:{size}px"><Icon size={size * 0.8} strokeWidth={1.3} /></span>
{/if}

<style>
	.xi { flex: none; overflow: visible; }
	.xi path { fill: none; stroke: var(--icon, var(--text)); stroke-width: 1.35; stroke-linejoin: round; stroke-linecap: round; }
	.xi .cut { clip-path: path(evenodd, 'M-2 -2H42V42H-2zM23.500 23.500H42V42H23.500z'); }
	.xi .mark { stroke: #ef6820; stroke-width: 1.3; }
	.xi .part { fill: #ff6c2c; stroke: none; }
	.xi .thick { stroke-width: 2; }
	.ti { display: inline-grid; place-items: center; width: var(--s); height: var(--s); color: var(--text); flex: none; }
</style>
