<script>
	// The settings of one service as a plain form: name, field, explanation.
	// save(values) sends what changed and returns the fresh list.
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	let { settings, save: send, ciphers = [] } = $props();
	let items = $state(null), v = $state({}), busy = $state(false);
	const take = (l) => { items = l; v = Object.fromEntries(l.map((i) => [i.key, i.value])); };
	$effect(() => { take(settings); });
	const text = (k, p) => $t('tw.' + p + '_' + k);
	const now = (i) => String(v[i.key] ?? '').trim();
	const changed = $derived((items ?? []).filter((i) => now(i) !== i.value));
	async function save(e) {
		e.preventDefault();
		if (busy) return;
		if (!changed.length) return ok('tw.same');
		busy = true;
		try { take(await send(Object.fromEntries(changed.map((i) => [i.key, now(i)])))); ok('tw.saved'); }
		catch (err) { showErr(err); if (err.field) document.getElementById('p-' + err.field)?.focus(); }
		busy = false;
	}
</script>

{#if items}
<form onsubmit={save}>
	{#each items as i (i.key)}
		<div class="f">
			{#if i.kind === 'bool'}
				<span class="n" id="n-{i.key}">{text(i.key, 'n')}</span>
				<div class="rd" role="radiogroup" aria-labelledby="n-{i.key}">{#each ['1', '0'] as o}<label><input type="radio" name={i.key} value={o} bind:group={v[i.key]} /> {$t(o === '1' ? 'common.yes' : 'common.no')}{#if o === i.default}&nbsp;<em>({$t('tw.default')})</em>{/if}</label>{/each}</div>
			{:else}
				<label class="n" for="p-{i.key}">{text(i.key, 'n')}</label>
				{#if i.kind === 'enum'}
					<select id="p-{i.key}" bind:value={v[i.key]}>{#each i.options as o}<option value={o}>{i.key.endsWith('min_tls') ? 'TLSv' + o : $t('tw.o_' + o)}{o === i.default ? ' (' + $t('tw.default') + ')' : ''}</option>{/each}</select>
				{:else if i.kind === 'int'}
					<input id="p-{i.key}" type="number" min={i.min} max={i.max} required={!i.off} bind:value={v[i.key]} placeholder={i.off ? $t('tw.off_' + i.off) : ''} /> {i.unit ? $t('tw.u_' + i.unit) : ''}
				{:else}
					<input id="p-{i.key}" class="w" maxlength={i.max} spellcheck="false" bind:value={v[i.key]} placeholder={i.off ? $t('tw.off_' + i.off) : ''} />
				{/if}
			{/if}
			<p>{text(i.key, 'h')}{#if i.of === 'goCiphers'} <span class="mono">{ciphers.join(' ')}</span>{/if}{#if i.kind === 'int'} {$t('tw.range', { min: $fmt.num(i.min), max: $fmt.num(i.max) })}. {#if i.default}{$t('tw.std', { v: i.default })}{/if}{/if}</p>
		</div>
	{/each}
	<div class="bt">
		<button class="btn primary" disabled={busy} aria-busy={busy}>{$t('tw.save_changes')}</button>
		<button type="button" class="btn" disabled={busy} onclick={() => { for (const i of items) v[i.key] = i.default; }}>{$t('tw.use_defaults')}</button>
		<button type="button" class="btn" disabled={busy} onclick={() => take(items)}>{$t('tw.reset_form')}</button>
	</div>
</form>
{/if}

<style>
	form { max-width: 820px; }
	.f { margin-bottom: 20px; } .n { display: block; margin: 0 0 5px; font-weight: 700; }
	.f input:not([type='radio']), select { width: 300px; max-width: 100%; } .f input.w { width: 100%; }
	.rd { display: flex; gap: 24px; } .rd label { font-weight: 400; margin: 0; } em { font-style: normal; color: var(--muted); }
	.f p { margin: 5px 0 0; color: var(--text-2); font-size: 13px; line-height: 19px; } .mono { overflow-wrap: anywhere; font-size: 12px; }
	.bt { display: flex; gap: 8px; flex-wrap: wrap; margin-top: 26px; }
</style>
