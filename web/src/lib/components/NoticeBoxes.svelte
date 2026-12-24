<script>
	// The "tell me when" checkboxes; a notice that is off also greys its second line.
	import { t } from '$lib/i18n/index.js';
	import { NOTICES } from '$lib/prefs.js';
	let { value = $bindable({}) } = $props();
</script>

<div class="nb" role="group" aria-label={$t('cinf.when')}>
	{#each NOTICES as n}
		<label><input type="checkbox" bind:checked={value[n.id]} /> {$t('cinf.n_' + n.id)}</label>
		{#if n.more}<label class="in"><input type="checkbox" disabled={!value[n.id]} bind:checked={value[n.more]} /> {$t('cinf.n_' + n.more)}</label>{/if}
		{#if n.off}<label class="in"><input type="checkbox" bind:checked={value[n.off]} /> {$t('cinf.n_' + n.off)}</label>{/if}
	{/each}
</div>

<style>.nb { margin: 0 0 20px; } label { display: flex; gap: 8px; align-items: flex-start; margin: 9px 0; line-height: 18px; } input { margin: 2px 0 0; } .in { margin-left: 22px; }</style>
