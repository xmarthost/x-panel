<script>
	// Track Delivery: what became of the mail to and from the account's domains.
	import { Truck, CircleCheck, CircleX, Clock, LoaderCircle, Info, List } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, qs } from '$lib/util.js';
	import { TableState } from '$lib/table.svelte.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import SortTh from '$lib/components/SortTh.svelte';
	import Modal from '$lib/components/Modal.svelte';
	const TYPES = { success: ['sent'], deferred: ['deferred'], failure: ['bounced', 'rejected', 'expired', 'undeliverable'], progress: ['active'] };
	const COLS = ['event', 'from', 'time', 'score', 'to', 'result'];
	const typeOf = (d) => Object.keys(TYPES).find((k) => TYPES[k].includes(d.status)) ?? 'progress';
	const icons = { success: CircleCheck, deferred: Clock, failure: CircleX, progress: LoaderCircle };
	let res = $state(null), q = $state(qs('recipient') ?? ''), busy = $state(false), one = $state(null), pick = $state(false);
	let show = $state({ success: false, deferred: false, failure: true, progress: false });
	let hidden = $state({}), max = $state(250);
	async function load(e) {
		e?.preventDefault(); busy = true;
		try { res = await api.get('/user/email/track?limit=500&q=' + encodeURIComponent(q.trim())); } catch (err) { showErr(err); }
		busy = false;
	}
	load();
	function all(failed) { q = ''; show = { success: !failed, deferred: !failed, failure: true, progress: !failed }; load(); }
	const when = (d) => { const s = d.sent_at || d.time; const x = new Date(/^\d/.test(s) ? s : s.replace(/^(\w+\s+\d+) /, '$1 ' + new Date().getFullYear() + ' ')); return isNaN(x) ? 0 : x > Date.now() + 864e5 ? x.setFullYear(x.getFullYear() - 1) : +x; };
	const result = (d) => (d.status === 'sent' ? $t('trk.accepted') : d.status === 'active' ? $t('trk.in_progress') : d.detail || d.status);
	let rows = $derived.by(() => { const n = {}; return (res?.entries ?? []).filter((d) => { const k = typeOf(d); return show[k] && (n[k] = (n[k] ?? 0) + 1) <= max; }); });
	const tbl = new TableState(() => rows, { key: 'time', dir: -1, paged: false, get: { event: typeOf, time: when, score: (d) => (d.score ? Number(d.score) : null), result } });
	const details = (d) => [['trk.event', $t('trk.' + typeOf(d))], ['trk.from', d.from || '<>'], ['trk.to', d.to], ['trk.sent', $fmt.date(when(d) / 1000)], ['trk.last', d.time], ['trk.score', d.score], ['trk.size', d.size ? $fmt.bytes(d.size) : ''], ['trk.router', d.relay], ['trk.dsn', d.dsn], ['trk.delay', d.delay ? d.delay + ' s' : ''], ['trk.id', d.queue_id], ['trk.result', result(d)], ['trk.answer', d.detail]].filter(([, v]) => v);
</script>

<PageHead title={$t('tools.track_delivery')} icon={Truck} />
<div class="cl">
	<p>{$t('trk.lead')}</p>
	<form onsubmit={load}>
		<label for="rq"><b>{$t('trk.recipient')}</b></label>
		<div class="run"><input id="rq" bind:value={q} maxlength="100" placeholder={$t('trk.optional')} /><button class="btn primary" disabled={busy}>{$t('trk.run')}</button></div>
		<button type="button" class="btn sh" onclick={() => all(false)}>{$t('trk.show_all')}</button> <button type="button" class="btn sh" onclick={() => all(true)}>{$t('trk.show_failed')}</button>
	</form>
	<h2>{$t('trk.report')}</h2>
	<p class="n">{res?.status === 'not_installed' ? $t('mailx.log_not_installed') + ' ' + res.reason : $t('trk.matches', { n: rows.length })}</p>
	<div class="bx">
		<div class="cp"><button class="btn" aria-expanded={pick} aria-label={$t('trk.columns')} title={$t('trk.columns')} onclick={() => (pick = !pick)}><List size={16} /></button>
			{#if pick}<div class="mn">{#each COLS as c}<label><input type="checkbox" checked={!hidden[c]} onchange={() => (hidden[c] = !hidden[c])} /> {$t('trk.c_' + c)}</label>{/each}</div>{/if}</div>
		<div class="ck">{#each Object.keys(TYPES) as k}<label><input type="checkbox" bind:checked={show[k]} /> <b>{$t('trk.show_' + k)}</b></label>{/each}</div>
		<div class="ck"><label><b>{$t('trk.max')}</b> <select bind:value={max}>{#each [10, 50, 100, 250, 500] as n}<option value={n}>{n}</option>{/each}</select></label></div>
		<div class="tw"><table>
			<thead><tr>{#each COLS as c}{#if !hidden[c]}<SortTh {tbl} key={c} label={$t('trk.c_' + c)} />{/if}{/each}<th>{$t('common.actions')}</th></tr></thead>
			<tbody>{#each tbl.page as d}{@const k = typeOf(d)}{@const Icon = icons[k]}<tr>
				{#if !hidden.event}<td class="c"><span class={k} title={$t('trk.' + k)}><Icon size={17} aria-label={$t('trk.' + k)} /></span></td>{/if}
				{#if !hidden.from}<td>{d.from || '<>'}</td>{/if}{#if !hidden.time}<td class="nw">{when(d) ? $fmt.date(when(d) / 1000) : d.time}</td>{/if}
				{#if !hidden.score}<td class="c">{d.score ?? ''}</td>{/if}{#if !hidden.to}<td>{d.to}</td>{/if}{#if !hidden.result}<td>{result(d)}</td>{/if}
				<td class="c"><button class="linkbtn" onclick={() => (one = d)} aria-label={$t('trk.details')} title={$t('trk.details')}><Info size={16} /></button></td></tr>
			{:else}<tr><td colspan="7" class="no">{busy ? $t('common.loading') : $t('trk.none')}</td></tr>{/each}</tbody>
		</table></div>
		<p class="ft">{$t('trk.kept')}</p>
	</div>
</div>
<Modal open={!!one} onclose={() => (one = null)} title={$t('trk.details')}>{#if one}<dl>{#each details(one) as [k, v]}<dt>{$t(k)}</dt><dd>{v}</dd>{/each}</dl>{/if}</Modal>

<style>
	.run { display: flex; width: 553px; max-width: 100%; margin: 0 0 15px; } .run input { flex: 1; height: 34px; border-radius: 4px 0 0 4px; } .run .btn { border-radius: 0; height: 34px; }
	.n { font-size: 12px; margin-bottom: 15px; }
	.bx { background: #f5f5f5; border: 1px solid #e7e7e7; padding: 8px 3px; position: relative; } :global(:root[data-theme='dark']) .bx { background: var(--card-2); border-color: var(--border); }
	.cp { display: flex; justify-content: flex-end; padding-right: 8px; height: 46px; } .cp > .btn { width: 25px; height: 24px; padding: 0; justify-content: center; }
	.mn { position: absolute; z-index: 3; right: 10px; top: 36px; background: var(--card); border: 1px solid var(--border); padding: 8px 12px; display: grid; gap: 4px; }
	.ck { display: flex; flex-wrap: wrap; gap: 13px; padding: 0 9px 14px; } .ck label { display: flex; gap: 4px; align-items: center; } .ck select { width: 90px; height: 24px; padding: 0 6px; }
	table { width: 100%; border-collapse: collapse; background: var(--card); font-size: 13px; border: 1px solid #ddd; margin-top: 6px; }
	table :global(th) { background: #e8e8e8; border: 1px solid #ddd; padding: 6px 8px; text-align: center; font-size: 12px; font-weight: 600; color: #555; } :global(:root[data-theme='dark']) table :global(th) { background: var(--card-2); border-color: var(--border); color: var(--text); }
	td { padding: 5px 8px; border: 1px solid var(--border); overflow-wrap: anywhere; } .c { text-align: center; } .nw { white-space: nowrap; }
	.no { text-align: center; font-style: italic; color: #999; font-size: 14px; }
	.ft { font-size: 12px; margin: 9px 2px 5px; }
	.success { color: #2e8b3d; } .failure { color: #c9302c; } .deferred { color: #e39b1c; } .progress { color: #428bca; }
	dl { display: grid; grid-template-columns: 170px 1fr; gap: 7px 12px; margin: 0; } dt { font-weight: 600; } dd { margin: 0; overflow-wrap: anywhere; }
</style>
