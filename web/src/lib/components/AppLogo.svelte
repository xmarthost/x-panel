<script module>
	const FILES = import.meta.glob('../assets/apps/*.{png,svg}', { eager: true, query: '?url', import: 'default' });
	export const LOGOS = Object.fromEntries(Object.entries(FILES).map(([p, u]) => [p.split('/').pop().replace(/\.\w+$/, ''), u]));
</script>

<script>
	// The logo of an application in the installer; decorative, the name stands beside it.
	import { AppWindow } from '@lucide/svelte';
	let { id, size = 48 } = $props();
</script>

{#if LOGOS[id]}<img src={LOGOS[id]} width={size} height={size} alt="" />{:else}<AppWindow {size} strokeWidth={1.2} aria-hidden="true" />{/if}

<style>
	img { object-fit: contain; flex: none; border-radius: 6px; }
</style>
