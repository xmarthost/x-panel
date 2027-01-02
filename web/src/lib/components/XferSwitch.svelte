<script>
	// A switch that says its state beside it.
	import { t } from '$lib/i18n/index.js';
	let { on = $bindable(), label } = $props();
</script>

<button type="button" class="sw" role="switch" aria-checked={!!on} aria-label={label} onclick={() => (on = !on)}><i></i><span>{$t(on ? 'xfer.enabled' : 'xfer.disabled')}</span></button>

<style>
	.sw { display: inline-flex; align-items: center; gap: 9px; background: none; border: 0; padding: 2px 0; font-size: 13.5px; color: inherit; cursor: pointer; }
	i { position: relative; width: 42px; height: 22px; border-radius: 11px; background: #8b919a; transition: background 0.15s; } i::after { content: ''; position: absolute; left: 3px; top: 3px; width: 16px; height: 16px; border-radius: 50%; background: #fff; transition: left 0.15s; }
	[aria-checked='true'] i { background: #3c8c3c; } [aria-checked='true'] i::after { left: 23px; } @media (prefers-reduced-motion: reduce) { i, i::after { transition: none; } }
</style>
