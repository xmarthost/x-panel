<script>
	// The seven pages of the Locales group: /locales/<what>
	import { Languages, Info } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { u } from '$lib/nav.js';
	import { t, fmt, locale, languages, useLocales, allPhrases, loadPhrases, changedPhrases, setLocale } from '$lib/i18n/index.js';
	import { TableState } from '$lib/table.svelte.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import { toXML, toXLIFF, fromXML, sameMarks } from '$lib/locale-xml.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import SortTh from '$lib/components/SortTh.svelte';
	import Pager from '$lib/components/Pager.svelte';
	let { params } = $props();
	const what = params.what;
	const TITLE = { configure: 'locale_configure', copy: 'locale_copy', delete: 'locale_delete', edit: 'locale_edit', download: 'locale_download', upload: 'locale_upload', view: 'locale_view' };
	let d = $state(null), busy = $state(false), def = $state(''), off = $state([]), code = $state(''), format = $state('xml');
	let copy = $state({ from: 'en', code: '', name: '', dir: 'ltr', numbers: '' });
	function fill(r) {
		d = r; def = r.default; off = r.locales.filter((l) => l.off).map((l) => l.code);
		useLocales(r.locales);
		if (!r.locales.some((l) => l.code === code)) code = what === 'delete' ? '' : r.locales[0].code;
	}
	api.get('/admin/locales').then(fill).catch(showErr);
	const row = (c) => d.locales.find((l) => l.code === c);
	const own = $derived(d?.locales.filter((l) => l.own) ?? []);
	async function run(fn, msg = 'common.saved') { busy = true; try { await fn(); ok(msg); } catch (e) { showErr(e); } busy = false; }
	const save = () => run(async () => fill(await api.put('/admin/locales', { default: def, off })));
	const duplicate = (e) => { e.preventDefault(); run(async () => { fill(await api.post('/admin/locales', copy)); copy = { ...copy, code: '', name: '' }; }, 'loc.copied'); };
	async function remove(e) {
		e.preventDefault();
		if (!ask('loc.delete_ask', { name: row(code).name })) return;
		run(async () => { const was = $locale === code; fill(await api.del('/admin/locales/' + code)); if (was) await setLocale(d.default); }, 'loc.deleted');
	}

	// ---- edit ----
	let edit = $state(null), q = $state(''), only = $state(false), draft = $state({});
	const english = allPhrases('en', true);
	async function openEdit(e) { e?.preventDefault(); busy = true; await loadPhrases(code, true); edit = { code, rows: rowsOf(code) }; draft = {}; busy = false; tbl.reset(); }
	function rowsOf(c) { const ship = allPhrases(c, true), mine = changedPhrases(c); return Object.keys(ship).map((k) => ({ key: k, en: english[k] ?? '', ship: ship[k], text: mine[k] ?? ship[k], changed: k in mine })); }
	const found = $derived.by(() => { const s = q.trim().toLowerCase(); return (edit?.rows ?? []).filter((r) => (!only || r.changed) && (!s || r.key.toLowerCase().includes(s) || r.en.toLowerCase().includes(s) || r.text.toLowerCase().includes(s))); });
	const tbl = new TableState(() => found, { key: 'key', size: 25 });
	const wrong = $derived(Object.entries(draft).filter(([k, v]) => v.trim() && !sameMarks(v, english[k])).map(([k]) => k));
	async function store(c, set, clear) {
		await api.put('/admin/locales/' + c + '/phrases', { set, clear });
		await loadPhrases(c, true);
		fill(await api.get('/admin/locales'));
		if ($locale === c) await setLocale(c, false);
	}
	const saveTexts = () => run(async () => {
		const set = {}, clear = [];
		for (const [k, v] of Object.entries(draft)) { const r = edit.rows.find((x) => x.key === k); if (!v.trim() || v === r.ship) clear.push(k); else set[k] = v; }
		await store(edit.code, set, clear);
		edit = { code: edit.code, rows: rowsOf(edit.code) }; draft = {};
	});

	// ---- files ----
	async function download(e) {
		e.preventDefault();
		await loadPhrases(code, true);
		const m = row(code), p = allPhrases(code), a = document.createElement('a');
		a.href = URL.createObjectURL(new Blob([format === 'xml' ? toXML(m, p) : toXLIFF(m, p, english)], { type: 'application/xml' }));
		a.download = 'xpanel-' + code + (format === 'xml' ? '.xml' : '.xlf'); a.click(); setTimeout(() => URL.revokeObjectURL(a.href), 1000);
	}
	let up = $state(null), ready = $state(0);
	async function read(e) {
		const f = e.currentTarget.files?.[0]; up = null;
		if (!f) return;
		const r = f.size > 5e6 ? null : fromXML(await f.text());
		if (!r || !Object.keys(r.phrases).length) { showErr({ code: 'invalid_locale_file' }); return; }
		if (row(r.code)) code = r.code;
		up = { name: f.name, phrases: r.phrases, from: r.code };
	}
	const plan = $derived.by(() => {
		if (!up || !d || !ready) return null;
		const ship = allPhrases(code, true), now = allPhrases(code), set = {}, clear = []; let unknown = 0, marks = 0;
		for (const [k, v] of Object.entries(up.phrases)) {
			if (!(k in ship)) unknown++;
			else if (!v.trim() || v === now[k]) continue;
			else if (!sameMarks(v, english[k])) marks++;
			else if (v === ship[k]) clear.push(k);
			else set[k] = v;
		}
		return { set, clear, unknown, marks, n: Object.keys(set).length + clear.length };
	});
	const upload = (e) => { e.preventDefault(); run(async () => { await store(code, plan.set, plan.clear); up = null; }, 'loc.uploaded'); };
	$effect(() => { if (what === 'upload' && code) loadPhrases(code).then(() => ready++); });
</script>

{#snippet pick(id, list = d.locales)}<select {id} class="w" required bind:value={code}>{#each list as l (l.code)}<option value={l.code}>{l.name} ({l.code})</option>{/each}</select>{/snippet}

<PageHead title={$t('tools.' + (TITLE[what] ?? 'locale_view'))} icon={Languages} />
{#if !d}<p class="muted">{$t('common.loading')}</p>
{:else if what === 'configure'}
	<p>{$t('loc.configure')}</p>
	<table class="lt"><thead><tr><th>{$t('loc.provider')}</th><th>{$t('loc.name')}</th><th>{$t('loc.code')}</th><th>{$t('loc.offered')}</th><th>{$t('loc.default')}</th></tr></thead><tbody>
		{#each d.locales as l (l.code)}<tr><td>{l.own ? $t('loc.own') : 'xPanel'}</td><td>{l.name}</td><td>{l.code}</td>
			<td><input type="checkbox" aria-label={$t('loc.offered') + ': ' + l.name} disabled={def === l.code} checked={!off.includes(l.code)} onchange={(e) => (off = e.currentTarget.checked ? off.filter((c) => c !== l.code) : [...off, l.code])} /></td>
			<td><input type="radio" name="def" aria-label={$t('loc.default') + ': ' + l.name} value={l.code} bind:group={def} onchange={() => (off = off.filter((c) => c !== l.code))} /></td></tr>{/each}</tbody></table>
	<button class="btn primary" disabled={busy} aria-busy={busy} onclick={save}>{$t('common.save')}</button>
{:else if what === 'view'}
	<table class="lt"><thead><tr><th>{$t('loc.provider')}</th><th>{$t('loc.name')}</th><th>{$t('loc.code')}</th><th>{$t('loc.changed')}</th></tr></thead><tbody>
		{#each d.locales as l (l.code)}<tr><td>{l.own ? $t('loc.own') : 'xPanel'}</td><td>{l.name}{#if l.off} <span class="badge gray">{$t('loc.not_offered')}</span>{/if}</td><td>{l.code}</td><td>{$fmt.num(l.changed)}</td></tr>{/each}</tbody></table>
	<p><a href={u('/locales/copy')}>{$t('tools.locale_copy')}</a> · <a href={u('/locales/edit')}>{$t('tools.locale_edit')}</a></p>
{:else if what === 'copy'}
	<p>{$t('loc.copy')}</p>
	<form onsubmit={duplicate}>
		<label for="lc-f">{$t('loc.from')}</label><select id="lc-f" class="w" bind:value={copy.from}>{#each d.locales as l (l.code)}<option value={l.code}>{l.name} ({l.code})</option>{/each}</select>
		<label for="lc-c">{$t('loc.new_code')}</label><input id="lc-c" required pattern={'[a-z]{2}(-[A-Z]{2})?'} maxlength="5" placeholder="ur" bind:value={copy.code} /><p class="hint">{$t('loc.new_code_h')}</p>
		<label for="lc-n">{$t('loc.new_name')}</label><input id="lc-n" required maxlength="60" bind:value={copy.name} />
		<label for="lc-d">{$t('loc.dir')}</label><select id="lc-d" class="w" bind:value={copy.dir}><option value="ltr">{$t('loc.ltr')}</option><option value="rtl">{$t('loc.rtl')}</option></select>
		<label for="lc-u">{$t('loc.numbers')}</label><select id="lc-u" class="w" bind:value={copy.numbers}><option value="">{$t('loc.numbers_own')}</option>{#each ['en', 'de', 'fr', 'tr', 'hi', 'ar'] as n}<option value={n}>{n}: {new Intl.NumberFormat(n).format(1234567.89)}</option>{/each}</select>
		<button class="btn primary" disabled={busy} aria-busy={busy}>{$t('loc.duplicate')}</button>
	</form>
{:else if what === 'delete'}
	<p>{$t('loc.delete')}</p>
	{#if own.length}<form onsubmit={remove}><label for="ld">{$t('loc.locale')}</label>{@render pick('ld', own)}<button class="btn danger" disabled={busy || !code} aria-busy={busy}>{$t('common.delete')}</button></form>
	{:else}<div class="alert info"><Info size={18} /><div>{$t('loc.none_own')}</div></div>{/if}
{:else if what === 'edit'}
	{#if !edit}<p>{$t('loc.edit')}</p><form onsubmit={openEdit}><label for="le">{$t('loc.locale')}</label>{@render pick('le')}<button class="btn primary" disabled={busy} aria-busy={busy}>{$t('loc.go')}</button></form>
	{:else}
		<h2>{row(edit.code)?.name} ({edit.code})</h2><p>{$t('loc.edit_h')}</p>
		<div class="bar"><input type="search" bind:value={q} oninput={() => tbl.reset()} placeholder={$t('common.search')} aria-label={$t('common.search')} /><label><input type="checkbox" bind:checked={only} onchange={() => tbl.reset()} /> {$t('loc.only_changed')}</label>
			<span class="grow"></span><button class="btn" onclick={() => (edit = null)}>{$t('loc.other')}</button><button class="btn primary" disabled={busy || !Object.keys(draft).length || wrong.length > 0} aria-busy={busy} onclick={saveTexts}>{$t('common.save')}</button></div>
		<table class="lt ph"><thead><tr><SortTh {tbl} key="key" label={$t('loc.key')} /><th>{$t('loc.english')}</th><th>{$t('loc.text')}</th></tr></thead><tbody>
			{#each tbl.page as r (r.key)}<tr class:warn={wrong.includes(r.key)}><td class="k">{r.key}{#if r.changed}<br /><span class="badge amber">{$t('loc.is_changed')}</span>{/if}</td><td>{r.en}</td>
				<td><textarea rows="2" maxlength="4000" aria-label={r.key} value={draft[r.key] ?? r.text} oninput={(e) => { const v = e.currentTarget.value; if (v === r.text) { const { [r.key]: _, ...rest } = draft; draft = rest; } else draft = { ...draft, [r.key]: v }; }}></textarea>
				{#if wrong.includes(r.key)}<p class="err" role="alert">{$t('loc.marks')}</p>{/if}{#if r.changed}<button class="linkbtn" onclick={() => (draft = { ...draft, [r.key]: r.ship })}>{$t('loc.take_back')}</button>{/if}</td></tr>
			{:else}<tr><td colspan="3" class="empty">{$t('sys.none')}</td></tr>{/each}</tbody></table>
		<Pager {tbl} />
	{/if}
{:else if what === 'download'}
	<p>{$t('loc.download')}</p>
	<form onsubmit={download}><label for="lx">{$t('loc.locale')}</label>{@render pick('lx')}
		<fieldset><legend>{$t('loc.format')}</legend><label><input type="radio" value="xml" bind:group={format} /> XML</label><label><input type="radio" value="xlf" bind:group={format} /> XLIFF</label></fieldset>
		<button class="btn primary">{$t('loc.download_btn')}</button></form>
{:else}
	<p>{$t('loc.upload')}</p>
	<form onsubmit={upload}><label for="lu">{$t('loc.file')}</label><input id="lu" type="file" accept=".xml,.xlf,.xliff" onchange={read} />
		{#if up}<label for="lt">{$t('loc.into')}</label>{@render pick('lt')}{#if up.from && !row(up.from)}<p class="hint">{$t('loc.file_other', { code: up.from })}</p>{/if}
			<ul><li>{$t('loc.will_change', { n: plan.n })}</li>{#if plan.unknown}<li>{$t('loc.unknown', { n: plan.unknown })}</li>{/if}{#if plan.marks}<li>{$t('loc.bad_marks', { n: plan.marks })}</li>{/if}</ul>{/if}
		<button class="btn primary" disabled={busy || !plan?.n} aria-busy={busy}>{$t('loc.upload_btn')}</button></form>
{/if}

<style>
	p { font-size: 13.5px; margin: 8px 0 14px; } form { max-width: 460px; } form > input, .w { width: 100%; margin: 4px 0 14px; } label { font-size: 13.5px; } form > label, legend { font-weight: 600; } .hint { margin: -8px 0 14px; color: var(--muted); }
	h2 { font-size: 17px; font-weight: 400; margin: 6px 0; } .lt { margin-bottom: 16px; } .bar { display: flex; gap: 12px; align-items: center; margin-bottom: 12px; flex-wrap: wrap; } .bar input[type='search'] { width: 320px; } .grow { flex: 1; }
	.ph { table-layout: fixed; } .ph td { vertical-align: top; overflow-wrap: anywhere; } .ph .k { font-family: var(--mono); font-size: 12px; } .ph textarea { width: 100%; } .err { color: var(--red-text); margin: 2px 0; } fieldset { border: 0; padding: 0; margin: 0 0 14px; } fieldset label { margin-right: 18px; } ul { font-size: 13.5px; padding-left: 20px; }
</style>
