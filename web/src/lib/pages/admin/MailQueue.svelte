<script>
	// v1.1: Mail Queue Manager — Postfix queue: search, view, delete, hold, release, requeue, deliver, flush.
	import { Inbox } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import { TableState } from '$lib/table.svelte.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import ListBar from '$lib/components/ListBar.svelte';
	import SortTh from '$lib/components/SortTh.svelte';
	import Modal from '$lib/components/Modal.svelte';
	let data = $state(null);
	let q = $state('');
	let sel = $state({});
	let view = $state(null);
	let busy = $state(false);
	const tbl = new TableState(() => data?.messages ?? [], { key: 'arrival', dir: 'desc', size: 50 });
	const ids = () => Object.keys(sel).filter((k) => sel[k]);
	async function load() { try { data = await api.get('/admin/mail-queue' + (q ? '?q=' + encodeURIComponent(q) : '')); sel = {}; } catch (e) { showErr(e); } }
	async function act(action, all = false) {
		const list = ids();
		if (action === 'delete' && !ask(all ? 'v11.mq_delete_all_confirm' : 'v11.mq_delete_confirm', { n: list.length })) return;
		busy = true;
		try { const r = await api.post('/admin/mail-queue/action', { action, ids: all ? [] : list, all }); ok('v11.mq_done', { n: r.affected ?? 0 }); load(); } catch (e) { showErr(e); }
		busy = false;
	}
	async function show(m) { try { view = { id: m.id, ...(await api.get('/admin/mail-queue/' + encodeURIComponent(m.id))) }; } catch (e) { showErr(e); } }
	const when = (u) => (u ? $fmt.date(u) : '—');
	load();
</script>

<PageHead title={$t('tools.mail_queue')} icon={Inbox} />
<p>{$t('v11.mq_desc')}</p>
{#if data?.status === 'not_installed'}<div class="callout">{$t('v11.not_installed')} {data.reason}</div>{/if}
{#if data}
	<ListBar {tbl} bind:search={q} onsearch={load} onreload={load} label={$t('v11.search')} />
	<div class="ops">
		{#each ['deliver', 'hold', 'release', 'requeue'] as a}<button class="btn" disabled={busy || !ids().length} onclick={() => act(a)}>{$t('v11.mq_' + a)}</button>{/each}
		<button class="btn danger" disabled={busy || !ids().length} onclick={() => act('delete')}>{$t('v11.mq_delete')}</button>
		<span class="gap"></span>
		<button class="btn" disabled={busy || !data.messages.length} onclick={() => act('flush')}>{$t('v11.mq_flush')}</button>
		<button class="btn danger" disabled={busy || !data.messages.length} onclick={() => act('delete', true)}>{$t('v11.mq_delete_all')}</button>
	</div>
	<div class="tw"><table class="lt">
		<thead><tr><th style="width:36px"><input type="checkbox" aria-label={$t('common.select_all')} checked={tbl.page.length > 0 && tbl.page.every((m) => sel[m.id])} onchange={(e) => { for (const m of tbl.page) sel[m.id] = e.currentTarget.checked; }} /></th>
			<SortTh {tbl} key="id" label="ID" /><SortTh {tbl} key="queue" label={$t('v11.queue')} /><SortTh {tbl} key="sender" label={$t('v11.sender')} /><th>{$t('v11.recipients')}</th><SortTh {tbl} key="size" label={$t('v11.size')} /><SortTh {tbl} key="arrival" label={$t('v11.arrival')} /><th></th></tr></thead>
		<tbody>
			{#each tbl.page as m (m.id)}
				<tr class:warn={m.queue === 'deferred'}><td><input type="checkbox" bind:checked={sel[m.id]} aria-label={m.id} /></td><td>{m.id}</td><td>{m.queue}</td><td>{m.sender || '<>'}</td>
					<td>{#each m.recipients as r}<div>{r.address}{#if r.reason}<div class="muted small">{r.reason}</div>{/if}</div>{/each}</td><td>{$fmt.bytes(m.size)}</td><td>{when(m.arrival)}</td>
					<td style="white-space:nowrap"><button class="linkbtn" onclick={() => show(m)}>{$t('v11.view')}</button></td></tr>
			{:else}<tr><td colspan="8" class="empty">{$t('v11.mq_empty')}</td></tr>{/each}
		</tbody></table></div>
{:else}<p class="muted">{$t('common.loading')}</p>{/if}

<Modal bind:open={() => !!view, (v) => { if (!v) view = null; }} title={view?.id ?? ''}>
	{#if view}{#if view.truncated}<p>{$t('v11.truncated')}</p>{/if}<pre class="mono small pre">{view.text}</pre>{/if}
	{#snippet footer()}<button class="btn" onclick={() => (view = null)}>{$t('v11.close')}</button>{/snippet}
</Modal>

<style>.ops { display: flex; flex-wrap: wrap; gap: 8px; margin-bottom: 14px; } .gap { flex: 1; } .pre { max-height: 60vh; overflow: auto; white-space: pre-wrap; margin: 0; }</style>
