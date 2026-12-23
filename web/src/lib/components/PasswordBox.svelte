<script>
	// Password field of the account pages: show/hide, generator with its options, five strength bars.
	import { Eye, EyeOff, ChevronDown } from '@lucide/svelte';
	import { t } from '$lib/i18n/index.js';
	import { passwordProblem } from '$lib/validate.js';
	import { customValidity } from '$lib/a11y.js';
	let { value = $bindable(''), id = 'pwb', label = '', required = true } = $props();
	let show = $state(false);
	let touched = $state(false);
	let open = $state(false);
	let len = $state(16);
	let kinds = $state({ upper: true, lower: true, digits: true, signs: true });
	const SETS = { upper: 'ABCDEFGHJKLMNPQRSTUVWXYZ', lower: 'abcdefghijkmnpqrstuvwxyz', digits: '23456789', signs: '-_+=!.,%@' };
	const rnd = (n) => { const lim = Math.floor(2 ** 32 / n) * n; const a = new Uint32Array(1); do crypto.getRandomValues(a); while (a[0] >= lim); return a[0] % n; };
	const pick = (s) => s[rnd(s.length)];
	function gen() {
		const use = Object.keys(SETS).filter((k) => kinds[k]);
		const all = use.map((k) => SETS[k]).join('');
		const n = Math.max(10, Math.min(64, Number(len) || 16));
		const out = use.map((k) => pick(SETS[k])); // at least one of each kind
		while (out.length < n) out.push(pick(all));
		for (let i = out.length - 1; i > 0; i--) { const j = rnd(i + 1); [out[i], out[j]] = [out[j], out[i]]; }
		value = out.join(''); show = true; touched = true;
	}
	let problem = $derived(value ? passwordProblem(value) : null);
	let score = $derived.by(() => {
		if (!value) return 0;
		if (problem) return 1;
		return Math.min(5, 1 + (value.length >= 12) + (value.length >= 16) + (/[a-z]/.test(value) && /[A-Z]/.test(value) && /\d/.test(value)) + /[^A-Za-z0-9]/.test(value));
	});
</script>

<div class="pb">
	{#if label}<label for={id}>{label}</label>{/if}
	<div class="pwr">
		<input {id} type={show ? 'text' : 'password'} bind:value {required} placeholder={$t('pwb.enter')} autocomplete="new-password" minlength="10" maxlength="256" use:customValidity={problem} onblur={() => (touched = true)} aria-invalid={touched && problem ? 'true' : undefined} aria-describedby={id + '-h'} />
		<button type="button" aria-label={$t(show ? 'common.hide_password' : 'common.show_password')} aria-pressed={show} onclick={() => (show = !show)}>{#if show}<Eye size={17} />{:else}<EyeOff size={17} />{/if}</button>
		<button type="button" class="gen" onclick={gen}>{$t('common.generate')}</button>
		<button type="button" aria-label={$t('pwb.options')} aria-expanded={open} onclick={() => (open = !open)}><ChevronDown size={13} /></button>
	</div>
	<div class="bars s{score}" aria-hidden="true">{#each [1, 2, 3, 4, 5] as i}<i class:on={i <= score}></i>{/each}</div>
	<div id={id + '-h'} class="h" class:err={touched && problem}>{#if touched && problem}{$t(problem)}{:else if value}{$t('common.strength')}: {$t('common.strength_' + Math.min(4, score))}{/if}</div>
	{#if open}<div class="opt" role="group" aria-label={$t('pwb.options')}>
		<label>{$t('pwb.length')} <input type="number" min="10" max="64" bind:value={len} /></label>
		{#each Object.keys(SETS) as k}<label><input type="checkbox" bind:checked={kinds[k]} disabled={kinds[k] && Object.values(kinds).filter(Boolean).length === 1} /> {$t('pwb.' + k)}</label>{/each}
	</div>{/if}
</div>

<style>
	.pb > label { display: block; font-weight: 600; font-size: 14px; margin-bottom: 6px; }
	.pwr { display: flex; }
	.pwr input { flex: 1; min-width: 0; height: 34px; border-radius: 4px 0 0 4px; border-color: #ccc; }
	.pwr button { min-width: 40px; display: grid; place-items: center; background: #eee; border: 1px solid #ccc; border-left: 0; font: inherit; font-size: 14px; color: var(--text); cursor: pointer; }
	.pwr .gen { padding: 0 12px; }
	.pwr button:last-child { border-radius: 0 4px 4px 0; }
	.bars { display: flex; gap: 10px; padding: 9px 5px 0; }
	.bars i { flex: 1; height: 4px; border-radius: 2px; background: #ddd; }
	.s1 .on { background: #c9302c; } .s2 .on { background: #e08e0b; } .s3 .on { background: #e0c40b; } .s4 .on, .s5 .on { background: #4a9b4f; }
	.h { min-height: 18px; padding: 4px 5px 0; font-size: 12px; color: var(--muted); }
	.h.err { color: var(--red-text); }
	.opt { display: grid; gap: 6px; padding: 10px; margin-top: 4px; border: 1px solid var(--border); border-radius: 4px; background: var(--card-2); font-size: 13px; }
	.opt label { display: flex; gap: 6px; align-items: center; }
	.opt input[type='number'] { width: 70px; }
	:global(:root[data-theme='dark']) .pwr button { background: var(--card-2); border-color: var(--border-strong); }
	:global(:root[data-theme='dark']) .bars i:not(.on) { background: var(--border); }
</style>
