<script>
	// Password Generator dialog: length, kinds of characters, and a copy check before it is used.
	import { untrack } from 'svelte';
	import { t } from '$lib/i18n/index.js';
	import { passwordProblem } from '$lib/validate.js';
	import Modal from './Modal.svelte';
	let { open = $bindable(false), onuse } = $props();
	let len = $state(16);
	let k = $state({ up: true, low: true, num: true, sym: true });
	let more = $state(false);
	let pw = $state('');
	let copied = $state(false);
	// without the characters that look alike; ':' is refused by the server
	const SETS = { up: 'ABCDEFGHJKLMNPQRSTUVWXYZ', low: 'abcdefghijkmnpqrstuvwxyz', num: '23456789', sym: '!@#$%^&*()-_=+[]{};,.?~' };
	const rnd = (n) => { const a = new Uint32Array(1), top = Math.floor(2 ** 32 / n) * n; do crypto.getRandomValues(a); while (a[0] >= top); return a[0] % n; };
	function make() {
		const on = Object.keys(SETS).filter((x) => k[x]);
		if (!on.length) return;
		const all = on.map((x) => SETS[x]).join('');
		do {
			const c = on.map((x) => SETS[x][rnd(SETS[x].length)]);
			while (c.length < len) c.push(all[rnd(all.length)]);
			for (let i = c.length - 1; i > 0; i--) { const j = rnd(i + 1); [c[i], c[j]] = [c[j], c[i]]; }
			pw = c.join('');
		} while (passwordProblem(pw) && on.filter((x) => x !== 'sym').length > 1);
		copied = false;
	}
	$effect(() => { if (open) untrack(() => { make(); more = false; }); });
	let bad = $derived(passwordProblem(pw));
</script>

<Modal bind:open title={$t('pwgen.title')} width={400}>
	<div class="input-group"><input class="mono" readonly value={pw} aria-label={$t('common.password')} onfocus={(e) => e.currentTarget.select()} /></div>
	{#if bad}<small class="field-err">{$t(bad)}</small>{/if}
	<div class="row" style="margin:10px 0"><button type="button" class="btn" onclick={make}>{$t('pwgen.make')}</button><button type="button" class="linkbtn" onclick={() => (more = !more)} aria-expanded={more}>{$t('pwgen.more')}</button></div>
	{#if more}
		<label class="field"><span>{$t('pwgen.length')}</span><input type="number" min="10" max="64" bind:value={len} onchange={() => { len = Math.min(64, Math.max(10, Number(len) || 16)); make(); }} /></label>
		{#each ['up', 'low', 'num', 'sym'] as x}<label class="ck"><input type="checkbox" bind:checked={k[x]} onchange={make} /> {$t('pwgen.' + x)}</label>{/each}
	{/if}
	<label class="ck"><input type="checkbox" bind:checked={copied} /> {$t('pwgen.copied')}</label>
	{#snippet footer()}<button type="button" class="btn primary" disabled={!copied || !!bad} onclick={() => { onuse(pw); open = false; }}>{$t('pwgen.use')}</button><button type="button" class="btn" onclick={() => (open = false)}>{$t('common.cancel')}</button>{/snippet}
</Modal>

<style>.ck { display: flex; gap: 8px; align-items: center; margin: 6px 0; font-size: 13px; }</style>
