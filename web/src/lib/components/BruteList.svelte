<script>
	// Whitelist or blacklist of the brute-force protection: add many at the left, the list at the right.
	import { Trash2, Pencil, Settings } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import { TableState } from '$lib/table.svelte.js';
	import { norm } from '$lib/search.js';
	import ListBar from './ListBar.svelte';
	import SortTh from './SortTh.svelte';
	import Modal from './Modal.svelte';
	let { list, ip = '', listed = true, onchanged = null } = $props();
	const url = $derived('/admin/brute-force/lists/' + list);
	let rows = $state(null), lines = $state(''), busy = $state(false), search = $state(''), sel = $state({}), menu = $state(false), edit = $state({ id: 0, ip: '', note: '' }), open = $state(false);
	const shown = $derived((rows ?? []).filter((r) => norm(r.ip + ' ' + r.note).includes(norm(search))));
	const tbl = new TableState(() => shown, { key: 'ip', size: 20 });
	const picked = $derived(shown.filter((r) => sel[r.id]));
	const take = (r) => { rows = r.entries; sel = {}; onchanged?.(); return r; };
	$effect(() => { rows = null; api.get(url).then((r) => (rows = r.entries)).catch(showErr); });
	async function send(what, done) { busy = true; try { const r = take(await what()); done?.(r); } catch (e) { showErr(e); } busy = false; }
	const post = (text) => send(() => api.post(url, { lines: text }), (r) => { lines = r.refused.join('\n'); ok(r.refused.length ? 'brf.added_some' : 'brf.added', { n: r.added, m: r.refused.length }); });
	const add = (e) => { e.preventDefault(); post(lines); };
	const del = (l) => l.length && ask(l.length === 1 ? 'brf.sure_one' : 'brf.sure_many', { ip: l[0].ip, n: l.length }) && send(() => api.post(url + '/delete', { ids: l.map((r) => r.id) }), () => ok('brf.removed'));
	const save = (e) => { e.preventDefault(); send(() => api.put(url + '/' + edit.id, { ip: edit.ip, note: edit.note }), () => { open = false; ok('common.saved'); }); };
	function download() {
		const a = document.createElement('a');
		a.href = URL.createObjectURL(new Blob([rows.map((r) => r.ip + (r.note ? ' # ' + r.note : '')).join('\n') + '\n'], { type: 'text/plain' }));
		a.download = list === 'allow' ? 'whitelist.txt' : 'blacklist.txt'; a.click(); setTimeout(() => URL.revokeObjectURL(a.href), 1000);
	}
</script>

<svelte:window onclick={() => (menu = false)} />
<h2>{$t('brf.' + list)}</h2>
<div class="callout info"><b>{$t('sys.note')}</b> {$t('brf.' + list + '_note')}</div>
{#if list === 'allow' && !listed}<div class="alert warn">{$t('brf.own_missing', { ip })} <button class="linkbtn" disabled={busy} onclick={() => post(ip + ' # ' + $t('brf.my_address'))}>{$t('brf.add_own')}</button></div>{/if}
<div class="cols">
	<form onsubmit={add}>
		<label for="bl-n"><b>{$t('brf.' + list + '_new')}</b></label>
		<textarea id="bl-n" rows="9" bind:value={lines} placeholder={$t('brf.one_per_line')} required></textarea>
		<p class="small">{$t('brf.comment')}</p>
		<p class="small"><b>{$t('brf.example')}</b> <code>192.0.2.10 # {$t('brf.example_note')}</code></p>
		<p class="small">{$t('brf.paste')}</p>
		<button class="btn primary" disabled={busy || !lines.trim()} aria-busy={busy}>{$t('common.add')}</button>
	</form>
	<div>
		<ListBar {tbl} bind:search label={$t('brf.' + list)} sizes={[20, 50, 100, 10000]} />
		<table class="lt"><thead><tr>
			<th class="ck"><input type="checkbox" aria-label={$t('common.select_all')} checked={picked.length > 0 && picked.length === shown.length} onchange={(e) => (sel = e.currentTarget.checked ? Object.fromEntries(shown.map((r) => [r.id, true])) : {})} /></th>
			<SortTh {tbl} key="ip" label={$t('brf.ip')} /><SortTh {tbl} key="note" label={$t('brf.note')} /><th>{$t('common.actions')}</th>
			<th class="ck mw"><button class="iconbtn" aria-haspopup="true" aria-expanded={menu} aria-label={$t('brf.more')} onclick={(e) => { e.stopPropagation(); menu = !menu; }}><Settings size={15} /></button>
				{#if menu}<div class="mn"><button disabled={!picked.length} onclick={() => del(picked)}>{$t('brf.del_sel')}</button><button disabled={!rows?.length} onclick={() => del(rows)}>{$t('brf.del_all')}</button><button disabled={!rows?.length} onclick={download}>{$t('brf.download')}</button></div>{/if}</th>
		</tr></thead><tbody>
			{#each tbl.page as r (r.id)}<tr><td class="ck"><input type="checkbox" aria-label={r.ip} bind:checked={sel[r.id]} /></td><td>{r.ip}</td><td class="nt">{r.note}</td>
				<td class="ac" colspan="2"><button class="linkbtn" disabled={busy} onclick={() => del([r])}><Trash2 size={13} /> {$t('common.delete')}</button> <button class="linkbtn" onclick={() => { edit = { id: r.id, ip: r.ip, note: r.note }; open = true; }}><Pencil size={13} /> {$t('common.edit')}</button></td></tr>
			{:else}<tr><td colspan="5">{rows ? $t('brf.' + list + '_empty') : $t('common.loading')}</td></tr>{/each}
		</tbody></table>
	</div>
</div>

<Modal bind:open title={$t('brf.edit')}>
	<form onsubmit={save}>
		<label for="bl-i">{$t('brf.ip')}</label><input id="bl-i" bind:value={edit.ip} required maxlength="49" />
		<label for="bl-c">{$t('brf.note')}</label><input id="bl-c" bind:value={edit.note} maxlength="200" />
		<p class="row"><button class="btn primary" disabled={busy} aria-busy={busy}>{$t('common.save')}</button><button type="button" class="btn" onclick={() => (open = false)}>{$t('common.cancel')}</button></p>
	</form>
</Modal>

<style>
	h2 { font-size: 17px; font-weight: 400; } .cols { display: grid; grid-template-columns: minmax(260px, 2fr) 3fr; gap: 24px; margin-top: 18px; align-items: start; }
	textarea { width: 100%; font-size: 13px; } form p { margin: 6px 0; } .ck { width: 1%; } .nt { overflow-wrap: anywhere; } .ac { white-space: nowrap; } .ac .linkbtn { margin-right: 10px; }
	.mw { position: relative; } .mn { position: absolute; right: 0; top: 30px; z-index: 5; min-width: 200px; background: var(--card); border: 1px solid var(--border-strong); border-radius: 4px; box-shadow: var(--shadow-lg); padding: 5px 0; }
	.mn button { display: block; width: 100%; padding: 7px 14px; border: 0; background: none; text-align: left; font: inherit; font-size: 13px; color: var(--text); cursor: pointer; } .mn button:hover:enabled { background: var(--card-2); } .mn button:disabled { color: var(--muted); cursor: default; }
	@media (max-width: 900px) { .cols { grid-template-columns: minmax(0, 1fr); } }
</style>
