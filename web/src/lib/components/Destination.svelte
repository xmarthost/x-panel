<script>
	// Where mail goes: another address, a refusal with a message, the account's own mailbox, a program, nowhere.
	// value is the text form of the API: address | ":fail: text" | ":system:" | "|program" | ":blackhole:"
	import { ChevronDown, House } from '@lucide/svelte';
	import { t } from '$lib/i18n/index.js';
	import { session } from '$lib/stores.js';
	let { value = $bindable(''), order = ['address', 'fail'], user = '' } = $props();
	const uid = 'dst-' + Math.random().toString(36).slice(2, 7);
	const kindOf = (v) => (v.startsWith(':fail:') ? 'fail' : v === ':system:' ? 'system' : v === ':blackhole:' ? 'blackhole' : v.startsWith('|') ? 'pipe' : v ? 'address' : '');
	let kind = $state(kindOf(value) || order[0]);
	let adv = $state(['system', 'pipe', 'blackhole'].includes(kindOf(value)));
	let addr = $state(kind === 'address' ? value : '');
	let msg = $state(kind === 'fail' ? value.slice(6).trim() || $t('dst.fail_default') : $t('dst.fail_default'));
	let prog = $state(kind === 'pipe' ? value.slice(1) : '');
	$effect(() => { value = kind === 'address' ? addr.trim() : kind === 'fail' ? ':fail: ' + msg.trim() : kind === 'pipe' ? '|' + prog.trim() : ':' + kind + ':'; });
</script>

{#snippet radio(k, text)}<label class="r"><input type="radio" name={uid} value={k} bind:group={kind} /> <b>{text}</b></label>{/snippet}
<div class="d">
	{#each order as k}
		{#if k === 'address'}
			{@render radio('address', $t('dst.address'))}
			<div class="in ad"><input type="email" bind:value={addr} disabled={kind !== 'address'} required={kind === 'address'} maxlength="254" aria-label={$t('dst.address')} /></div>
		{:else}
			{@render radio('fail', $t('dst.fail'))}
			<div class="in"><label for={uid + 'f'}><b>{$t('dst.fail_text')}</b></label><input id={uid + 'f'} bind:value={msg} disabled={kind !== 'fail'} required={kind === 'fail'} maxlength="200" pattern="[ -~]+" title={$t('dst.fail_ascii')} /></div>
		{/if}
	{/each}
	<button type="button" class="linkbtn a" aria-expanded={adv} onclick={() => (adv = !adv)}><b>{$t('dst.advanced')}</b> <ChevronDown size={12} /></button>
	{#if adv}
		{@render radio('system', $t('dst.system', { user: user || $session?.user?.username }))}
		<div class="sp"></div>
		{@render radio('pipe', $t('dst.pipe'))}
		<div class="in"><label for={uid + 'p'}><House size={14} />/</label><input id={uid + 'p'} bind:value={prog} disabled={kind !== 'pipe'} required={kind === 'pipe'} maxlength="200" spellcheck="false" autocapitalize="off" /><small>{$t('dst.pipe_help')}</small></div>
		{@render radio('blackhole', $t('dst.blackhole'))}
	{/if}
</div>

<style>
	.d { font-size: 14px; }
	.r { display: flex; gap: 5px; align-items: center; margin: 0; }
	b { font-weight: 600; }
	.in { margin: 0 0 22px 98px; max-width: 561px; }
	.ad { padding-top: 6px; }
	.r input { margin: 0; }
	.in input { width: 100%; height: 34px; }
	.in label { display: flex; align-items: center; margin-bottom: 3px; }
	.in input:disabled { background: #eee; }
	:global(:root[data-theme='dark']) .in input:disabled { background: var(--card-2); }
	small { display: block; color: var(--muted); font-size: 13px; line-height: 18px; margin-top: 5px; }
	.a { display: inline-flex; gap: 4px; align-items: center; margin: 0 0 16px; }
	.sp { height: 20px; }
	@media (max-width: 600px) { .in { margin-left: 22px; } }
</style>
