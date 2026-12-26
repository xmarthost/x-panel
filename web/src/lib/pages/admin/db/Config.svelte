<script>
	// Edit Database Configuration: the settings in groups; saving restarts the server.
	import { Database, Undo2, FileCog, Gauge, CircleHelp, Plus, Minus } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { u } from '$lib/nav.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import Switch from '$lib/components/Switch.svelte';
	let d = $state(null), v = $state({}), reset = $state([]), help = $state({}), all = $state(false), busy = $state(false), why = $state('');
	const take = (r) => { d = r; v = Object.fromEntries(r.vars.map((x) => [x.name, x.value])); reset = []; };
	api.get('/admin/db-config').then(take).catch(showErr);
	const groups = $derived(d ? [...new Set(d.vars.map((x) => x.group))] : []);
	const label = (n) => n.split('_').map((w) => ({ innodb: 'InnoDB', sql: 'SQL', tmp: 'Temporary', rnd: 'Random' })[w] ?? w[0].toUpperCase() + w.slice(1)).join(' ');
	const dirty = $derived(d ? d.vars.filter((x) => reset.includes(x.name) || String(v[x.name]) !== x.value) : []);
	const hints = $derived(d ? d.vars.filter((x) => x.suggest && String(v[x.name]) !== x.suggest) : []);
	const step = (x, s) => { const n = Number(v[x.name]) || 0; v[x.name] = String(Math.min(x.max, Math.max(x.min, n + s))); };
	const undo = (x) => { v[x.name] = x.value; reset = reset.filter((n) => n !== x.name); };
	async function save(body) {
		if (busy || !ask('dbs.conf_confirm')) return;
		busy = true; why = '';
		try { take(await api.put('/admin/db-config', body)); ok('dbs.conf_done'); } catch (e) { showErr(e); if (e.code === 'db_setting_refused') why = e.message; }
		busy = false;
	}
	const submit = () => save({ values: Object.fromEntries(dirty.map((x) => [x.name, reset.includes(x.name) ? '' : String(v[x.name])])) });
	const size = (n) => (/^\d+$/.test(n) && Number(n) >= 1024 ? $fmt.bytes(Number(n)) : '');
</script>

<PageHead title={$t('tools.db_config')} icon={Database} />
<p>{$t('dbs.conf_desc')}</p>
{#if d}
<div class="cols">
	<section class="pnl"><h2>{$t('dbs.conf_for', { name: d.engine + ' ' + d.version.split('-')[0] })}</h2><div>
		<p class="r"><button class="linkbtn" aria-pressed={all} onclick={() => (all = !all)}>{$t(all ? 'dbs.help_hide' : 'dbs.help_show')} <CircleHelp size={14} /></button></p>
		<h3 class="f">{$t('dbs.optimize')}</h3><p>{$t(hints.length ? 'dbs.optimize_some' : 'dbs.optimize_none', { n: hints.length })}</p>
		{#if hints.length}<button class="btn primary" onclick={() => hints.forEach((x) => { v[x.name] = x.suggest; })}><Gauge size={15} /> {$t('dbs.use_hints')}</button>{/if}
		<form onsubmit={(e) => { e.preventDefault(); submit(); }}>
		{#each groups as g}
			<h3 id="g-{g}">{$t('dbs.g_' + g)}</h3>
			{#each d.vars.filter((x) => x.group === g) as x (x.name)}
				<div class="fld" class:ch={dirty.includes(x)}>
					<div class="top"><label for="v-{x.name}"><b>{label(x.name)}</b> <i>({x.name})</i></label><button type="button" class="ic q" aria-expanded={all || !!help[x.name]} aria-label={$t('dbs.help_show')} onclick={() => (help[x.name] = !help[x.name])}><CircleHelp size={16} /></button><span class="grow"></span>
						<button type="button" class="ic" title={$t('dbs.undo')} aria-label={$t('dbs.undo') + ': ' + x.name} disabled={!dirty.includes(x)} onclick={() => undo(x)}><Undo2 size={16} /></button>
						<button type="button" class="ic" title={$t('dbs.to_default')} aria-label={$t('dbs.to_default') + ': ' + x.name} disabled={!x.changed || reset.includes(x.name)} onclick={() => { reset = [...reset, x.name]; }}><FileCog size={16} /></button>
						<button type="button" class="ic" title={x.suggest ? $t('dbs.why_' + x.why, { v: size(x.suggest) || x.suggest }) : $t('dbs.no_hint')} aria-label={$t('dbs.optimize') + ': ' + x.name} disabled={!x.suggest || v[x.name] === x.suggest} onclick={() => (v[x.name] = x.suggest)}><Gauge size={16} /></button></div>
					{#if reset.includes(x.name)}<p class="muted">{$t('dbs.will_default')}</p>
					{:else if x.kind === 'switch'}<div class="sw"><Switch on={v[x.name] === 'ON'} label={x.name} onchange={() => (v[x.name] = v[x.name] === 'ON' ? 'OFF' : 'ON')} /> {$t(v[x.name] === 'ON' ? 'common.enabled' : 'common.disabled')}</div>
					{:else if x.kind === 'choice'}<div class="ch3">{#each x.choices as c}<label><input type="radio" name={x.name} value={c} checked={v[x.name] === c} onchange={() => (v[x.name] = c)} /> {c}</label>{/each}</div>
					{:else if x.kind === 'modes'}<textarea id="v-{x.name}" rows="2" bind:value={v[x.name]} spellcheck="false"></textarea>
					{:else}<div class="inp"><input id="v-{x.name}" bind:value={v[x.name]} required pattern={x.kind === 'size' ? '[0-9]+[KMGkmg]?' : x.kind === 'int' ? '[0-9]+' : x.kind === 'float' ? '[0-9]+(\\.[0-9]+)?' : undefined} spellcheck="false" />{#if x.kind === 'int'}<button type="button" class="pm" aria-label={$t('dbs.more') + ': ' + x.name} onclick={() => step(x, 1)}><Plus size={15} /></button><button type="button" class="pm" aria-label={$t('dbs.less') + ': ' + x.name} onclick={() => step(x, -1)}><Minus size={15} /></button>{:else if x.kind === 'size' && size(v[x.name])}<span class="muted small">{size(v[x.name])}</span>{/if}</div>{/if}
					{#if all || help[x.name]}<p class="hp">{$t('dbvar.' + x.name)}</p>{/if}
				</div>
			{/each}
		{/each}
		{#if why}<div class="alert error"><div>{$t('errors.db_setting_refused')}<pre style="white-space:pre-wrap;margin:8px 0 0;font-size:12.5px">{why}</pre></div></div>{/if}
		<div class="end"><button class="btn primary" disabled={busy || !dirty.length} aria-busy={busy}>{$t('dbs.submit')}</button><button type="button" class="linkbtn" disabled={!dirty.length} onclick={() => take(d)}>{$t('dbs.undo')}</button><span class="grow"></span><button type="button" class="linkbtn" disabled={busy || !d.vars.some((x) => x.changed)} onclick={() => save({ values: {}, reset: true })}>{$t('dbs.all_default')}</button></div>
		</form>
	</div></section>
	<aside class="aside"><section><h2>{$t('dbs.sections')}</h2><ul>{#each groups as g}<li><a href="#g-{g}" onclick={(e) => { e.preventDefault(); document.getElementById('g-' + g)?.scrollIntoView({ behavior: 'smooth' }); }}>{$t('dbs.g_' + g)}</a></li>{/each}</ul></section>
		<section><h2>{$t('dbs.want')}</h2><ul><li><a href={u('/database/upgrade')}>{$t('tools.db_upgrade')}</a></li><li><a href={u('/database/phpmyadmin')}>{$t('dbs.pma_open')}</a></li></ul></section></aside>
</div>
{:else}<p class="muted">{$t('common.loading')}</p>{/if}

<style>
	.cols { display: grid; grid-template-columns: minmax(0, 1fr) 262px; gap: 30px; align-items: start; margin-top: 16px; } .aside { position: sticky; top: 120px; }
	@media (max-width: 1000px) { .cols { grid-template-columns: minmax(0, 1fr); } .aside { display: none; } }
	.r { text-align: right; margin: 0; } .f { margin-top: 6px !important; }
	.fld { margin-bottom: 18px; } .fld.ch { box-shadow: -3px 0 0 var(--primary); } .top { display: flex; align-items: center; gap: 6px; margin-bottom: 5px; }
	.ic { background: none; border: 0; padding: 2px; color: var(--link); cursor: pointer; display: inline-flex; } .ic:disabled { opacity: 0.35; cursor: default; }
	.inp { position: relative; display: flex; align-items: center; } .inp input { flex: 1; padding-right: 76px; } .inp span { position: absolute; right: 12px; }
	.pm { position: absolute; right: 38px; width: 25px; height: 23px; border: 1px solid var(--border-strong); border-radius: 3px; background: var(--card-2); display: grid; place-items: center; padding: 0; cursor: pointer; } .pm + .pm { right: 8px; }
	textarea { width: 100%; } .sw, .ch3 { display: flex; gap: 10px; align-items: center; flex-wrap: wrap; } .ch3 label { display: flex; gap: 5px; margin-right: 10px; } .hp { font-size: 13px; color: var(--text-2); margin: 6px 0 0; }
	.end { display: flex; gap: 16px; align-items: center; margin-top: 26px; }
</style>
