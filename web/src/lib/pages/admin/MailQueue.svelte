<script>
	// Mail Queue Manager: a report over the Postfix queue; view, deliver, release and delete messages.
	import { Inbox, Search, Eye, Send, Play, Trash2, Columns3 } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import { TableState } from '$lib/table.svelte.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import Pager from '$lib/components/Pager.svelte';
	import SortTh from '$lib/components/SortTh.svelte';
	import Modal from '$lib/components/Modal.svelte';
	const COLS = ['arrival', 'sender', 'id', 'recipients', 'size', 'queue'];
	const local = (d) => new Date(d - d.getTimezoneOffset() * 60000).toISOString().slice(0, 16);
	const day = (n) => { const d = new Date(); d.setHours(n ? 23 : 0, n ? 59 : 0, 0, 0); if (!n) d.setDate(d.getDate() - 7); return local(d); };
	let f = $state({ q: '', in: '', match: 'partial', from: day(0), to: day(1) });
	let open = $state(true), data = $state(null), busy = $state(false), find = $state(''), sel = $state([]), view = $state(null), hide = $state([]), menu = $state(false);
	let shown = $derived((data?.messages ?? []).filter((m) => { const s = find.trim().toLowerCase(); return !s || (m.id + ' ' + m.sender + ' ' + m.recipients.map((r) => r.address).join(' ')).toLowerCase().includes(s); }));
	const tbl = new TableState(() => shown, { key: 'arrival', dir: 'desc', size: 25 });
	const on = (c) => !hide.includes(c);
	const secs = (v) => (v ? Math.floor(new Date(v).getTime() / 1000) : 0);
	async function load() {
		busy = true;
		const p = new URLSearchParams({ q: f.q.trim(), in: f.in, match: f.match, from: secs(f.from), to: f.to ? secs(f.to) + 59 : 0 });
		try { data = await api.get('/admin/mail-queue?' + p); sel = []; tbl.reset(); } catch (e) { showErr(e); }
		busy = false;
	}
	async function act(action, ids, all = false) {
		if (action === 'delete' && !ask(all ? 'v11.mq_delete_all_confirm' : 'v11.mq_delete_confirm', { n: ids.length })) return;
		busy = true;
		try { const r = await api.post('/admin/mail-queue/action', { action, ids, all }); ok('v11.mq_done', { n: r.affected ?? 0 }); await load(); } catch (e) { showErr(e); }
		busy = false;
	}
	async function show(m) { try { view = { id: m.id, ...(await api.get('/admin/mail-queue/' + encodeURIComponent(m.id))) }; } catch (e) { showErr(e); } }
	load();
</script>

<svelte:window onclick={() => (menu = false)} />
<PageHead title={$t('tools.mail_queue')} icon={Inbox} />
<div class="cl">
<p>{$t('v11.mq_desc')}</p>
{#if data?.status === 'not_installed'}<div class="callout">{$t('v11.not_installed')} {data.reason}</div>{/if}
<section class="bx">
	<header><b>{$t('tools.mail_queue')}</b><button class="linkbtn" aria-expanded={open} onclick={() => (open = !open)}>{$t(open ? 'v11.mq_hide' : 'v11.mq_show')}</button></header>
	{#if open}<form onsubmit={(e) => { e.preventDefault(); load(); }}>
		<div class="rw"><label for="mq-q">{$t('common.search')}</label><input id="mq-q" type="search" bind:value={f.q} autocapitalize="off" spellcheck="false" /></div>
		<div class="rw"><label for="mq-in">{$t('v11.mq_query')}</label><select id="mq-in" bind:value={f.in}>{#each ['', 'sender', 'recipient', 'id'] as x}<option value={x}>{$t('v11.mq_in_' + (x || 'all'))}</option>{/each}</select></div>
		<div class="rw" role="radiogroup" aria-label={$t('v11.mq_type')}><span>{$t('v11.mq_type')}</span><div class="ra">{#each ['begins', 'exact', 'partial'] as x}<label><input type="radio" bind:group={f.match} value={x} /> {$t('v11.mq_' + x)}</label>{/each}</div></div>
		<div class="rw"><label for="mq-f">{$t('v11.mq_from')}</label><input id="mq-f" type="datetime-local" bind:value={f.from} /></div>
		<div class="rw"><label for="mq-t">{$t('v11.mq_to')}</label><input id="mq-t" type="datetime-local" bind:value={f.to} /></div>
		<button class="btn primary" disabled={busy} aria-busy={busy}>{$t('v11.mq_run')}</button>
	</form>{/if}
</section>
{#if data}
	<p>{$t('v11.mq_match', { n: data.messages.length })}</p>
	<Pager {tbl} />
	<section class="bx">
		<div class="top"><div class="ig"><input type="search" bind:value={find} oninput={() => tbl.reset()} placeholder={$t('common.search')} aria-label={$t('v11.search')} /><span class="at"><Search size={14} /></span></div>
			<div class="cm"><button type="button" class="btn sh" aria-expanded={menu} onclick={(e) => { e.stopPropagation(); menu = !menu; }}><Columns3 size={14} /> {$t('v11.mq_columns')}</button>
				{#if menu}<div class="mn" role="group" aria-label={$t('v11.mq_columns')}>{#each COLS as c}<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions --><label onclick={(e) => e.stopPropagation()}><input type="checkbox" checked={on(c)} onchange={() => (hide = on(c) ? [...hide, c] : hide.filter((x) => x !== c))} /> {$t('v11.mq_c_' + c)}</label>{/each}</div>{/if}</div></div>
		<div class="ops">
			<button class="btn" disabled={busy || !sel.length} onclick={() => act('deliver', sel)}>{$t('v11.mq_deliver_sel')}</button><button class="btn" disabled={busy || !sel.length} onclick={() => act('delete', sel)}>{$t('v11.mq_delete_sel')}</button>
			<span class="gap"></span>
			<button class="btn" disabled={busy || !data.total} onclick={() => act('flush', [])}>{$t('v11.mq_deliver_all')}</button><button class="btn" disabled={busy || !data.total} onclick={() => act('delete', [], true)}>{$t('v11.mq_delete_all')}</button>
		</div>
		<div class="tw"><table class="lt">
			<thead><tr><th style="width:34px"><input type="checkbox" aria-label={$t('common.select_all')} checked={tbl.page.length > 0 && tbl.page.every((m) => sel.includes(m.id))} onchange={(e) => { const n = tbl.page.map((m) => m.id); sel = e.currentTarget.checked ? [...new Set([...sel, ...n])] : sel.filter((x) => !n.includes(x)); }} /></th>
				{#each COLS as c}{#if on(c)}{#if c === 'recipients'}<th>{$t('v11.mq_c_recipients')}</th>{:else}<SortTh {tbl} key={c} label={$t('v11.mq_c_' + c)} />{/if}{/if}{/each}<th>{$t('common.actions')}</th></tr></thead>
			<tbody>
				{#each tbl.page as m (m.id)}<tr class:warn={m.queue === 'deferred'}>
					<td><input type="checkbox" bind:group={sel} value={m.id} aria-label={m.id} /></td>
					{#if on('arrival')}<td>{m.arrival ? $fmt.date(m.arrival) : '—'}</td>{/if}{#if on('sender')}<td>{m.sender || '<>'}</td>{/if}{#if on('id')}<td>{m.id}</td>{/if}
					{#if on('recipients')}<td>{#each m.recipients as r}<div>{r.address}{#if r.reason}<div class="muted small">{r.reason}</div>{/if}</div>{/each}</td>{/if}
					{#if on('size')}<td>{$fmt.bytes(m.size)}</td>{/if}{#if on('queue')}<td>{$t('v11.mq_s_' + m.queue)}</td>{/if}
					<td class="ic"><button class="iconbtn" title={$t('v11.view')} aria-label={$t('v11.view') + ' ' + m.id} onclick={() => show(m)}><Eye size={15} /></button><button class="iconbtn" title={$t('v11.mq_deliver')} aria-label={$t('v11.mq_deliver') + ' ' + m.id} disabled={busy} onclick={() => act('deliver', [m.id])}><Send size={15} /></button><button class="iconbtn" title={$t('v11.mq_release')} aria-label={$t('v11.mq_release') + ' ' + m.id} disabled={busy || m.queue !== 'hold'} onclick={() => act('release', [m.id])}><Play size={15} /></button><button class="iconbtn" title={$t('v11.mq_delete')} aria-label={$t('v11.mq_delete') + ' ' + m.id} disabled={busy} onclick={() => act('delete', [m.id])}><Trash2 size={15} /></button></td></tr>
				{:else}<tr><td colspan={8 - hide.length} class="empty">{$t(data.total ? 'v11.mq_nothing' : 'v11.mq_empty')}</td></tr>{/each}
			</tbody></table></div>
	</section>
{:else}<p class="muted">{$t('common.loading')}</p>{/if}
</div>

<Modal bind:open={() => !!view, (v) => { if (!v) view = null; }} title={view?.id ?? ''}>
	{#if view}{#if view.truncated}<p>{$t('v11.truncated')}</p>{/if}<pre class="mono small pre">{view.text}</pre>{/if}
	{#snippet footer()}<button class="btn" onclick={() => (view = null)}>{$t('v11.close')}</button>{/snippet}
</Modal>

<style>
	.bx { border: 1px solid var(--border-strong); border-radius: 4px; background: var(--card); margin-bottom: 18px; } .bx > :not(header) { padding: 14px 16px; }
	.bx > header { display: flex; justify-content: space-between; padding: 10px 16px; background: var(--card-2); border-bottom: 1px solid var(--border-strong); }
	.rw { display: grid; grid-template-columns: 190px 1fr; align-items: center; margin-bottom: 12px; font-weight: 700; } .rw input:not([type='radio']), .rw select { width: 366px; max-width: 100%; height: 34px; } .rw label { margin: 0; }
	.ra { display: flex; gap: 18px; font-weight: 400; } .ra label { display: flex; gap: 6px; align-items: center; }
	.top { display: flex; justify-content: space-between; gap: 12px; } .top .ig { width: 366px; max-width: 100%; } .cm { position: relative; }
	.mn { position: absolute; right: 0; top: 100%; z-index: 5; min-width: 190px; padding: 8px 12px; background: var(--card); border: 1px solid var(--border-strong); border-radius: 4px; box-shadow: 0 4px 12px #0002; } .mn label { display: flex; gap: 8px; margin: 4px 0; }
	.ops { display: flex; flex-wrap: wrap; gap: 8px; } .bx > .ops { padding-top: 0; } .gap { flex: 1; } .bx > .tw { padding-top: 0; } .ic { white-space: nowrap; }
	.pre { max-height: 60vh; overflow: auto; white-space: pre-wrap; margin: 0; }
	@media (max-width: 640px) { .rw { grid-template-columns: minmax(0, 1fr); gap: 4px; } }
</style>
