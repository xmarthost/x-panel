<script>
	// One icon of the File Manager, as high as its text.
	import { FA } from '$lib/fa.js';
	let { name, size = 14, cls = '' } = $props();
	let i = $derived(FA[name]);
</script>

<svg class="fa {cls}" height={size} width={(size * i[0]) / 512} viewBox="0 0 {i[0]} 512" fill="currentColor" aria-hidden="true"><path d={i[1]} /></svg>

<style>
	svg { flex: none; }
</style>
