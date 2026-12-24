<script>
	import { t } from '$lib/i18n/index.js';
	let { value = $bindable('all') } = $props();
</script>

<div role="radiogroup" aria-label={$t('xfer.a_records')}>{#each ['all', 'basic'] as v}<label><input type="radio" name="a-records" bind:group={value} value={v} /> {$t('xfer.a_' + v)}</label>{/each}</div>

<style>label { display: flex; gap: 8px; align-items: baseline; margin: 6px 0; font-size: 13.5px; }</style>
