<script>
	import { ShieldAlert } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import Missing from './Missing.svelte';
	let d = $state(null), f = $state(null), busy = $state(false);
	const take = (r) => { d = r; const { engine, audit, plain, httpbl, pcre, pcre_rec } = r.state; f = { engine, audit, plain, httpbl, pcre, pcre_rec }; };
	api.get('/admin/modsec').then(take).catch(showErr);
	const radios = [['audit', ['On', 'RelevantOnly', 'Off']], ['engine', ['On', 'DetectionOnly', 'Off']]];
	async function save(e) {
		e.preventDefault(); busy = true;
		try { take(await api.put('/admin/modsec/config', f)); ok('common.saved'); } catch (err) { showErr(err); }
		busy = false;
	}
</script>

<PageHead title={$t('tools.modsec_config')} icon={ShieldAlert} />
{#if !d}<p class="muted">{$t('common.loading')}</p>{:else if !d.available}<Missing {d} />{:else}
<h2>{$t('msec.global')}</h2>
<form onsubmit={save}>
	{#each radios as [k, vals]}<div class="r" role="radiogroup" aria-labelledby="ms-{k}"><div><b id="ms-{k}">{$t('msec.' + k)}</b><p>{$t('msec.' + k + '_help')}</p></div>
		<div>{#each vals as v}<label><input type="radio" name={k} value={v} bind:group={f[k]} /> {$t(`msec.${k}_${v}`)}</label>{/each}</div></div>{/each}
	<div class="r"><div><b>{$t('msec.plain')}</b><p>{$t('msec.plain_help')}</p></div><div>
		<label><input type="radio" name="plain" checked={f.plain} onchange={() => (f.plain = true)} /> {$t('msec.plain_on')}</label><label><input type="radio" name="plain" checked={!f.plain} onchange={() => (f.plain = false)} /> {$t('msec.plain_off')}</label></div></div>
	<div class="r"><div><label for="ms-bl"><b>{$t('msec.httpbl')}</b></label><p>{$t('msec.httpbl_help')}</p></div><div><input id="ms-bl" bind:value={f.httpbl} maxlength="12" pattern={'[a-z]{12}'} autocomplete="off" /></div></div>
	{#each ['pcre', 'pcre_rec'] as k}<div class="r"><div><label for="ms-{k}"><b>{$t('msec.' + k)}</b></label><p>{$t('msec.' + k + '_help')}</p></div><div><input id="ms-{k}" type="number" min="100" max="10000000" required bind:value={f[k]} /></div></div>{/each}
	<button class="btn primary" disabled={busy} aria-busy={busy}>{$t('common.save')}</button>
</form>{/if}

<style>
	h2 { font-size: 17px; font-weight: 400; } .r { display: grid; grid-template-columns: minmax(0, 5fr) minmax(0, 6fr); gap: 8px 32px; padding: 14px 0; border-bottom: 1px solid var(--border); font-size: 14px; } .r p { margin: 4px 0 0; color: var(--muted); font-size: 13px; }
	.r label { display: block; font-weight: 400; margin: 0 0 6px; } input:not([type='radio']) { max-width: 260px; } form > button { margin-top: 18px; }
	@media (max-width: 760px) { .r { grid-template-columns: minmax(0, 1fr); } }
</style>
