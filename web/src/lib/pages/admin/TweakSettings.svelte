<script>
	// Tweak Settings: every server setting in sections; the default is always one click away.
	import { SlidersHorizontal, ChevronLeft, ChevronRight } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { loadSession } from '$lib/stores.js';
	import { norm } from '$lib/search.js';
	import { showErr, ok } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let items = $state(null), v = $state({}), tab = $state('all'), q = $state(''), help = $state({}), busy = $state(false), strip = $state();
	// how: 'std' the default, 'none' the empty value, 'own' the typed one
	const how = (i) => (i.value === i.default ? 'std' : i.value === '' ? 'none' : 'own');
	const take = (r) => { items = r.settings; v = Object.fromEntries(items.map((i) => [i.key, { how: how(i), own: i.value || i.default || (i.min ? String(i.min) : ''), pick: i.value }])); };
	api.get('/admin/tweak-settings').then(take).catch(showErr);
	const typed = (i) => i.kind === 'int' || i.kind === 'string';
	const now = (i) => { const x = v[i.key]; return !typed(i) ? x.pick : x.how === 'std' ? i.default : x.how === 'none' ? '' : String(x.own ?? '').trim(); };

	function name(k) {
		const bw = /^bandwidth_warn_(\d+)$/.exec(k);
		return bw ? $t('tw.n_bandwidth_warn', { n: bw[1] }) : $t('tw.n_' + k);
	}
	const hint = (k) => (k.startsWith('bandwidth_warn_') ? $t('tw.h_bandwidth_warn') : $t('tw.h_' + k));
	const option = (i, o) => (i.key === 'ssl_key_type' ? o.toUpperCase().replace('-', ' ') : $t('tw.o_' + o));
	const unit = (i) => (i.unit ? $t('tw.u_' + i.unit) : '');
	const groups = $derived([...new Set((items ?? []).map((i) => i.group))]);
	const hit = (i) => !q.trim() || norm(name(i.key) + ' ' + hint(i.key)).includes(norm(q));
	const shown = $derived((items ?? []).filter((i) => (tab === 'all' || i.group === tab) && hit(i)));
	const sections = $derived(groups.filter((g) => shown.some((i) => i.group === g)));
	const changed = $derived((items ?? []).filter((i) => now(i) !== i.value));

	async function save(e) {
		e.preventDefault();
		if (busy) return;
		if (!changed.length) return ok('tw.same');
		busy = true;
		try { take(await api.put('/admin/tweak-settings', { values: Object.fromEntries(changed.map((i) => [i.key, now(i)])) })); ok('tw.saved'); await loadSession(); }
		catch (err) { showErr(err); if (err.field) { tab = 'all'; q = ''; requestAnimationFrame(() => document.getElementById('s-' + err.field)?.scrollIntoView({ block: 'center' })); } }
		busy = false;
	}
</script>

<PageHead title={$t('tools.tweak_settings')} icon={SlidersHorizontal} />
{#if items}
<form onsubmit={save}>
	<div class="bar">
		<button type="button" class="ar" aria-label={$t('tw.left')} onclick={() => strip.scrollBy({ left: -250, behavior: 'smooth' })}><ChevronLeft size={12} /></button>
		<div class="strip" role="tablist" aria-label={$t('tools.tweak_settings')} bind:this={strip}>
			{#each ['all', ...groups] as g (g)}<button type="button" role="tab" aria-selected={tab === g} onclick={() => (tab = g)}>{$t('tw.g_' + g)}</button>{/each}
		</div>
		<button type="button" class="ar" aria-label={$t('tw.right')} onclick={() => strip.scrollBy({ left: 250, behavior: 'smooth' })}><ChevronRight size={12} /></button>
		<label class="fi">{$t('tw.find')} <input type="search" bind:value={q} /></label>
	</div>
	<div class="box">
		{#each sections as g (g)}
			<h2>{$t('tw.g_' + g)}</h2>
			{#each shown.filter((i) => i.group === g) as i (i.key)}
				<div class="it" id="s-{i.key}" role="group" aria-label={name(i.key)}>
					<div class="l">{name(i.key)}
						{#if i.kind === 'int'}<i>({$t('tw.range', { min: $fmt.num(i.min), max: $fmt.num(i.max) })})</i>{/if}
						<button type="button" class="qm" aria-expanded={!!help[i.key]} aria-label={$t('tw.about', { name: name(i.key) })} onclick={() => (help[i.key] = !help[i.key])}>[?]</button>
						{#if help[i.key]}<p>{hint(i.key)}</p>{/if}
					</div>
					<div class="r">
						{#if i.kind === 'bool'}
							<div class="oo">{#each ['1', '0'] as o}<label><span><input type="radio" name={i.key} value={o} bind:group={v[i.key].pick} /> {$t(o === '1' ? 'tw.on' : 'tw.off')}</span>{#if o === i.default}<em>{$t('tw.default')}</em>{/if}</label>{/each}</div>
						{:else if i.kind === 'enum'}
							{#each i.options as o}<label><input type="radio" name={i.key} value={o} bind:group={v[i.key].pick} /> {option(i, o)} {#if o === i.default}<em>{$t('tw.default')}</em>{/if}</label>{/each}
						{:else}
							{#if i.off}<label><input type="radio" name={i.key} value={i.default === '' ? 'std' : 'none'} bind:group={v[i.key].how} /> {$t('tw.off_' + i.off)} {#if i.default === ''}<em>{$t('tw.default')}</em>{/if}</label>{/if}
							{#if i.default !== ''}<label><input type="radio" name={i.key} value="std" bind:group={v[i.key].how} /> {i.default} {unit(i)} <em>{$t('tw.default')}</em></label>{/if}
							<div class="own"><input type="radio" name={i.key} value="own" bind:group={v[i.key].how} aria-label={$t('tw.own')} />
								{#if i.kind === 'int'}<input type="number" min={i.min} max={i.max} step="1" required={v[i.key].how === 'own'} onfocus={() => (v[i.key].how = 'own')} bind:value={v[i.key].own} aria-label={name(i.key)} />
								{:else}<input type="url" maxlength={i.max} required={v[i.key].how === 'own'} onfocus={() => (v[i.key].how = 'own')} bind:value={v[i.key].own} aria-label={name(i.key)} placeholder="https://" />{/if} {unit(i)}</div>
						{/if}
					</div>
				</div>
			{/each}
		{:else}<p class="no">{$t('tw.nothing')}</p>{/each}
	</div>
	<div class="notes"><b>{$t('tw.notes')}</b><ul><li>{$t('tw.note_stats')}</li><li>{$t('tw.note_off')}</li></ul></div>
	<button class="btn primary sv" disabled={busy} aria-busy={busy}>{$t('common.save')}</button>
</form>
{:else}<p class="muted">{$t('common.loading')}</p>{/if}

<style>
	.bar { display: flex; align-items: center; gap: 2px; margin-top: 26px; }
	.strip { display: flex; gap: 2px; overflow: hidden; flex: 1; min-width: 0; align-self: flex-end; }
	.strip button { font: inherit; font-size: 12px; font-weight: 600; padding: 4px 10px; border: 1px solid #888; border-bottom: 0; background: #aaa; color: #222; white-space: nowrap; cursor: pointer; }
	.strip button:hover { background: #bbb; }
	.strip button[aria-selected='true'] { background: #333; border-color: #333; color: #fff; }
	.ar { display: grid; place-items: center; width: 16px; height: 22px; padding: 0; border: 0; border-radius: 3px; background: none; color: var(--link); cursor: pointer; }
	.ar:hover { background: #dde6f7; }
	.fi { display: flex; align-items: center; gap: 6px; font-size: 12px; margin-left: 10px; font-weight: 400; }
	.fi input { width: 130px; height: 22px; padding: 1px 5px; font-size: 12px; }
	.box { border: 2px solid #ccc; background: var(--card); }
	h2 { font-size: 13px; font-weight: 700; margin: 0; padding: 5px 6px; background: #e4e4e4; color: #333; border-top: 1px solid #ccc; border-bottom: 1px solid #ccc; }
	h2:first-child { border-top: 0; }
	.it { display: grid; grid-template-columns: minmax(0, 1fr) 215px; font-size: 13px; }
	.it:nth-of-type(even) { background: var(--card-2, #f3f3f3); }
	.l { padding: 12px 16px; align-self: center; line-height: 1.5; }
	.l i { font-size: 12px; } .l p { margin: 6px 0 0 32px; max-width: 75ch; }
	.qm { font: inherit; padding: 0 2px; border: 0; background: none; color: var(--link); cursor: pointer; }
	.r { padding: 9px 12px; border-left: 1px solid #ddd; display: flex; flex-direction: column; justify-content: center; gap: 4px; min-width: 0; }
	.r label { font-weight: 400; font-size: 13px; margin: 0; } .r input[type='radio'] { margin: 0 4px 0 0; vertical-align: -1px; }
	.oo { display: flex; gap: 24px; } .oo label { display: flex; flex-direction: column; min-width: 40px; } .oo em { padding-left: 17px; }
	em { font-size: 11px; font-style: italic; }
	.own { display: flex; align-items: center; } .own input:not([type='radio']) { flex: 1; min-width: 0; max-width: 125px; height: 24px; padding: 2px 5px; font-size: 13px; margin-right: 6px; } .own input[type='url'] { max-width: none; }
	.no { padding: 16px; margin: 0; }
	.notes { font-size: 13px; margin: 22px 0 18px; } .notes ul { margin: 8px 0 0; padding-left: 28px; }
	.sv { min-width: 100px; }
	:global([data-theme='dark']) h2 { background: #2a2f3a; color: inherit; border-color: #3a4150; }
	@media (max-width: 700px) { .it { grid-template-columns: 1fr; } .r { border-left: 0; padding-top: 0; } .bar { flex-wrap: wrap; } }
</style>
