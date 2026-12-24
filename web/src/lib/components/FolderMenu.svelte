<script>
	// The settings button over a folder list.
	import { Settings } from '@lucide/svelte';
	import { t } from '$lib/i18n/index.js';
	let { hidden = $bindable(false) } = $props();
	let open = $state(false);
</script>

<div class="st"><button class="btn sh" aria-expanded={open} onclick={() => (open = !open)}><Settings size={13} /> {$t('prv.settings')}</button>{#if open}<div class="pop"><label><input type="checkbox" bind:checked={hidden} /> {$t('prv.hidden')}</label></div>{/if}</div>

<style>.st { position: relative; } .pop { position: absolute; right: 0; top: 40px; z-index: 5; background: var(--card); border: 1px solid var(--border-strong); padding: 12px; white-space: nowrap; box-shadow: var(--shadow-lg); }</style>
