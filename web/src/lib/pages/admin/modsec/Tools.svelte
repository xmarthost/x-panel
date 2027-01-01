<script>
	// Hits List and Rules List.
	import { ShieldAlert } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import { TableState } from '$lib/table.svelte.js';
	import { norm } from '$lib/search.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import Pager from '$lib/components/Pager.svelte';
	import SortTh from '$lib/components/SortTh.svelte';
	import Missing from './Missing.svelte';
	let view = $state('hits'), d = $state(null), hits = $state(null), vendor = $state(null), busy = $state(false), open = $state(null), edit = $state(null);
	const stamp = (u) => { const d = new Date(u * 1000), p = (n) => String(n).padStart(2, '0'); return u ? `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}` : '—'; };
	const load = () => api.get('/admin/modsec').then((r) => (d = r)).catch(showErr);
	const loadHits = () => { hits = null; api.get('/admin/modsec/hits').then((r) => (hits = r.hits.map((h, i) => ({ ...h, i })))).catch((e) => { hits = []; showErr(e); }); };
	load(); loadHits();
	function rules() { view = 'rules'; if (!vendor) api.get('/admin/modsec/rules').then((r) => (vendor = r.rules)).catch(showErr); }
	const list = $derived([...(d?.state.rules ?? []).map((r) => ({ id: r.id, msg: r.text.match(/msg:'((?:[^'\\]|\\.)*)'/i)?.[1] ?? r.text.slice(0, 120), vendor: '', on: r.on, text: r.text })),
		...(vendor ?? []).map((r) => { const v = d?.state.vendors.find((x) => x.id === r.vendor); return { ...r, on: !!v?.on && !v.off.includes(r.file) && !d.state.disabled.includes(r.id), locked: !v?.on || v.off.includes(r.file) }; })]);
	let hq = $state(''), rq = $state('');
	const has = (q, vals) => { const n = norm(q.trim()); return !n || vals.some((v) => norm(String(v ?? '')).includes(n)); };
	const HT = new TableState(() => (hits ?? []).filter((h) => has(hq, [h.host, h.ip, h.rule, h.msg, h.request])), { key: 'time', dir: -1, size: 20 });
	const RT = new TableState(() => list.filter((r) => has(rq, [r.id, r.msg, r.vendor, r.file])), { key: 'vendor' });
	async function run(fn, msg = 'msec.deployed') { busy = true; try { d = await fn(); ok(msg); return true; } catch (e) { showErr(e); } finally { busy = false; } }
	async function save(e) {
		e.preventDefault();
		const body = { text: edit.text, on: edit.on };
		if (await run(() => (edit.id ? api.put('/admin/modsec/rules/' + edit.id, body) : api.post('/admin/modsec/rules', body)))) edit = null;
	}
	const flip = (r) => run(() => (r.vendor ? api.put('/admin/modsec/vendor-rules/' + r.id, { on: !r.on }) : api.put('/admin/modsec/rules/' + r.id, { text: r.text, on: !r.on })));
	const del = (r) => ask('msec.del_sure', { id: r.id }) && run(() => api.del('/admin/modsec/rules/' + r.id));
</script>

<PageHead title={$t('tools.modsec_tools')} icon={ShieldAlert} />
{#if d && !d.available}<Missing {d} />{/if}
{#if edit}
	<h2>{$t(edit.id ? 'msec.edit_rule' : 'msec.add_rule')}</h2>
	<form onsubmit={save}>
		<label for="mr-t"><b>{$t('msec.rule_text')}</b></label><p class="muted">{$t('msec.rule_help')}</p>
		<textarea id="mr-t" rows="9" required spellcheck="false" bind:value={edit.text} placeholder={'SecRule ARGS "@contains example" "id:1000001,phase:2,deny,status:403,msg:\'Example\'"'}></textarea>
		<p><label><input type="checkbox" bind:checked={edit.on} /> {$t('msec.rule_on')}</label></p>
		<button class="btn primary" disabled={busy} aria-busy={busy}>{$t('msec.save_deploy')}</button> <button type="button" class="btn" onclick={() => (edit = null)}>{$t('common.cancel')}</button>
	</form>
{:else}
	<div class="bar">{#if view === 'hits'}<h2>{$t('msec.hits')}</h2><button class="btn" onclick={rules}>{$t('msec.rules')}</button>
		{:else}<h2>{$t('msec.rules')}</h2><span><button class="btn primary" disabled={!d?.available} onclick={() => (edit = { text: '', on: true })}>{$t('msec.add_rule')}</button> <button class="btn" onclick={() => (view = 'hits')}>{$t('msec.hits')}</button></span>{/if}</div>
	{#if view === 'hits'}
		<div class="flt"><input type="search" bind:value={hq} placeholder={$t('common.search')} aria-label={$t('common.search')} /><button class="btn" onclick={loadHits}>{$t('hac.reload')}</button><Pager tbl={HT} sizes={[10, 20, 50, 100]} /></div>
		<table class="lt"><thead><tr>{#each ['time', 'host', 'ip', 'severity', 'status', 'rule'] as k}<SortTh tbl={HT} key={k} label={$t('msec.h_' + k)} />{/each}<th></th></tr></thead><tbody>
			{#each HT.page as h (h.i)}<tr><td class="nw">{stamp(h.time)}</td><td>{h.host || '—'}</td><td>{h.ip}</td><td>{h.severity || '—'}</td><td>{h.status || '—'}</td><td><b>{h.rule}</b>: {h.msg}</td><td><button class="linkbtn" aria-expanded={open === h.i} onclick={() => (open = open === h.i ? null : h.i)}>{$t(open === h.i ? 'msec.less' : 'msec.more')}</button></td></tr>
				{#if open === h.i}<tr class="more"><td colspan="7"><p><b>{$t('msec.request')}</b> <code>{h.request.replace(/ HTTP\/[\d.]+$/, '')}</code></p><p><b>{$t('msec.action')}</b> {h.action || $t(h.blocked ? 'msec.blocked' : 'msec.logged')}</p>{#if h.why}<p><b>{$t('msec.why')}</b> <code>{h.why}</code></p>{/if}{#if h.data}<p><b>{$t('msec.data')}</b> <code>{h.data}</code></p>{/if}</td></tr>{/if}
			{:else}<tr><td class="empty" colspan="7">{$t(hits ? 'msec.no_hits' : 'common.loading')}</td></tr>{/each}</tbody></table>
	{:else}
		<div class="flt"><input type="search" bind:value={rq} placeholder={$t('common.search')} aria-label={$t('common.search')} /><Pager tbl={RT} sizes={[10, 25, 50, 100]} /></div>
		<table class="lt"><thead><tr>{#each ['id', 'msg', 'vendor', 'on'] as k}<SortTh tbl={RT} key={k} label={$t('msec.r_' + k)} />{/each}<th><b>{$t('common.actions')}</b></th></tr></thead><tbody>
			{#each RT.page as r (r.vendor + '/' + (r.file ?? '') + '/' + r.id)}<tr><td>{r.id}</td><td class="m">{r.msg || '—'}</td><td>{r.vendor || $t('msec.own')}</td><td>{$t(r.on ? 'msec.yes' : 'msec.no')}</td>
				<td><div class="acts">{#if r.locked}<span class="muted">{$t('msec.set_off')}</span>{:else}<button class="linkbtn" disabled={busy} onclick={() => flip(r)}>{$t(r.on ? 'msec.disable' : 'msec.enable')}</button>{/if}
					{#if !r.vendor}<button class="linkbtn" onclick={() => (edit = { id: r.id, text: r.text, on: r.on })}>{$t('common.edit')}</button><button class="linkbtn" disabled={busy} onclick={() => del(r)}>{$t('common.delete')}</button>{/if}</div></td></tr>
			{:else}<tr><td class="empty" colspan="5">{$t(vendor ? 'msec.no_rules' : 'common.loading')}</td></tr>{/each}</tbody></table>
	{/if}
{/if}

<style>
	.bar, .flt { display: flex; gap: 10px; align-items: center; justify-content: space-between; margin: 8px 0 12px; flex-wrap: wrap; } h2 { font-size: 17px; font-weight: 400; margin: 0; } .flt input { width: 280px; } .flt { justify-content: flex-start; }
	.nw { white-space: nowrap; } .more td { background: var(--card-2, #f6f6f6); } .more p { margin: 4px 0; } code { word-break: break-all; } textarea { width: 100%; font-family: monospace; font-size: 13px; } form { max-width: 860px; margin-top: 10px; } form p { margin: 6px 0; } .m { word-break: break-word; }
</style>
