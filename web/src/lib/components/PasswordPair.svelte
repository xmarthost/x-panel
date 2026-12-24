<script>
	// Password, the same again, a strength bar and the generator dialog; 553px wide with the button beside it.
	import { Info } from '@lucide/svelte';
	import { t } from '$lib/i18n/index.js';
	import { passwordProblem } from '$lib/validate.js';
	import { customValidity } from '$lib/a11y.js';
	import PasswordGen from './PasswordGen.svelte';
	let { value = $bindable(''), id = 'pp', optional = false, label = '', again_label = '' } = $props();
	let again = $state('');
	let gen = $state(false);
	let why = $state(false);
	let problem = $derived(value ? passwordProblem(value) : null);
	let differs = $derived(!!again && again !== value);
	$effect(() => { if (!value) again = ''; });
	// 0-100: length and kinds of characters; a password the server refuses never gets above 30
	let score = $derived.by(() => {
		if (!value) return 0;
		const kinds = [/[a-z]/, /[A-Z]/, /\d/, /[^A-Za-z0-9]/].filter((r) => r.test(value)).length;
		const s = Math.min(100, Math.round(Math.min(value.length, 16) * 3.75 + kinds * 10) - (new Set(value).size < value.length / 2 ? 30 : 0));
		return Math.max(1, problem ? Math.min(30, s) : s);
	});
	let word = $derived(['very_weak', 'weak', 'ok', 'strong', 'very_strong'][Math.min(4, Math.floor(score / 20))]);
</script>

<div class="pp">
	<label for={id}><b>{label || $t(optional ? 'common.password_opt' : 'common.password')}</b></label>
	<div class="ln"><input {id} class="w" type="password" bind:value required={!optional} minlength="10" maxlength="256" autocomplete="new-password" use:customValidity={problem} />{#if problem}<small class="field-err">{$t(problem)}</small>{/if}</div>
	<label for="{id}-2"><b>{again_label || $t('common.password_again')}</b></label>
	<div class="ln"><input id="{id}-2" class="w" type="password" bind:value={again} required={!optional || !!value} maxlength="256" autocomplete="new-password" use:customValidity={differs ? 'errors.passwords_differ' : null} />{#if differs}<small class="field-err">{$t('errors.passwords_differ')}</small>{/if}</div>
	<div><b>{$t('common.strength')}</b> <button type="button" class="i" aria-label={$t('common.strength')} aria-expanded={why} onclick={() => (why = !why)}><Info size={14} fill="#333" color="#fff" /></button></div>
	{#if why}<p class="hint">{$t('newacc.why_text')}</p>{/if}
	<div class="ln s"><div class="meter w"><i class={word} style="width:{score}%"></i><span>{$t('newacc.str_' + word)} ({score}/100)</span></div>
		<button type="button" class="btn sh g" onclick={() => (gen = true)}>{$t('pwgen.title')}</button></div>
</div>
<PasswordGen bind:open={gen} onuse={(p) => { value = p; again = p; }} />

<style>
	.pp > label { display: block; margin: 0 0 5px; }
	.ln { display: flex; align-items: center; gap: 30px; margin-bottom: 20px; }
	.w { width: 553px; max-width: 100%; height: 34px; }
	.s { margin: 6px 0 14px; min-height: 36px; }
	.meter { position: relative; height: 21px; border: 1px solid #ccc; background: var(--card); }
	.meter i { position: absolute; inset: 0 auto 0 0; background: #e27a75; }
	.meter .ok { background: #f0c869; } .meter .strong, .meter .very_strong { background: #8fcf8a; }
	.meter span { position: absolute; inset: 0; text-align: center; line-height: 19px; }
	.g { flex: none; background: #ebebeb; border-color: #c8c8c8; }
	:global(:root[data-theme='dark']) .g { background: var(--card-2); border-color: var(--border); }
	.i { background: none; border: 0; padding: 0; cursor: pointer; vertical-align: -2px; } .hint { color: var(--muted); max-width: 553px; margin: 4px 0; }
	@media (max-width: 760px) { .ln { flex-wrap: wrap; gap: 6px; } }
</style>
