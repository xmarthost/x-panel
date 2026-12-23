<script>
	// One limit in a boxed form: ( ) number  ( ) Unlimited. value is { unl, n } as in $lib/limits.js.
	import { t } from '$lib/i18n/index.js';
	let { id, label, value = $bindable({ unl: true, n: 0 }), min = 0, max = undefined, allowUnlimited = true, wide = false, help = '' } = $props();
</script>

<div class="wrow">
	<div class="l">{label}{#if help}<small>{help}</small>{/if}</div>
	<div class="wlim" class:w={wide} role="group" aria-label={label}>
		{#if allowUnlimited}<input type="radio" name={id + '-m'} value={false} bind:group={value.unl} aria-label={$t('limits.set_named', { name: label })} />{/if}
		<input {id} type="number" {min} {max} step="1" bind:value={value.n} disabled={value.unl} required={!value.unl} aria-label={label} />
		{#if allowUnlimited}<label><input type="radio" name={id + '-m'} value={true} bind:group={value.unl} aria-label={$t('common.unlimited_named', { name: label })} /> {$t('common.unlimited')}</label>{/if}
	</div>
</div>
