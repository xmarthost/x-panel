<script>
	// Four name server fields; empty = the server's own.
	import { t } from '$lib/i18n/index.js';
	let { value = $bindable([]), server = [] } = $props();
	const set = (i, v) => { const l = [0, 1, 2, 3].map((n) => value[n] ?? ''); l[i] = v.trim(); while (l.length && !l[l.length - 1]) l.pop(); value = l; };
</script>

<div class="ns">{#each [0, 1, 2, 3] as i}<label for={'ns' + i}>{$t('rsl.ns_n', { n: i + 1 })}</label><input id={'ns' + i} value={value[i] ?? ''} placeholder={server[i] ?? ''} autocomplete="off" spellcheck="false" oninput={(e) => set(i, e.currentTarget.value)} />{/each}</div>

<style>
	.ns { display: grid; grid-template-columns: 110px minmax(0, 300px); gap: 8px 12px; align-items: center; margin: 0 0 16px; font-size: 14px; }
</style>
