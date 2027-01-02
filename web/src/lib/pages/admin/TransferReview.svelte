<script>
	// Transfers, restores, conversions and exports with what became of every part.
	import { History, ChevronRight } from '@lucide/svelte';
	import { onDestroy } from 'svelte';
	import { api } from '$lib/api.js';
	import { u } from '$lib/nav.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { norm } from '$lib/search.js';
	import { showErr, errText, ask, ok } from '$lib/util.js';
	import { TableState } from '$lib/table.svelte.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import ListBar from '$lib/components/ListBar.svelte';
	import PageNums from '$lib/components/PageNums.svelte';
	import SortTh from '$lib/components/SortTh.svelte';
	let runs = $state(null), sess = $state([]), q = $state(''), open = $state(0), timer;
	const COLOR = { ok: 'green', done: 'green', failed: 'red', skipped: 'gray', queued: 'gray', running: 'amber', action_required: 'amber' };
	const tbl = new TableState(() => (runs ?? []).filter((r) => !q || norm(r.username + ' ' + r.archive).includes(norm(q))), { key: 'id', dir: -1, size: 20 });
	async function load() {
		clearTimeout(timer);
		try { runs = (await api.get('/admin/xfer/imports')).runs; } catch (e) { showErr(e); return; }
		if (runs.some((r) => r.status === 'queued' || r.status === 'running')) timer = setTimeout(load, 2500);
	}
	load();
	api.get('/admin/xfer/sessions').then((r) => (sess = r.sessions)).catch(showErr);
	const S = new TableState(() => sess, { key: 'created_at', dir: -1, size: 10 });
	const sent = $derived((runs ?? []).filter((r) => r.kind === 'push'));
	const waiting = $derived(sent.filter((r) => r.status === 'queued').length);
	async function stop() {
		if (!(await ask('xfer.push_stop_confirm', { n: waiting }))) return;
		try { await api.post('/admin/xfer/remote/push/stop'); ok('xfer.push_stopped'); load(); } catch (e) { showErr(e); }
	}
	onDestroy(() => clearTimeout(timer));
	const left = (r) => (r.report?.steps ?? []).filter((s) => s.status === 'action_required' || s.status === 'failed').length;
</script>

<PageHead title={$t('tools.transfer_review')} icon={History} />
<p>{$t('xfer.review_text')}</p>
{#if sess.length}
<h2>{$t('xfer.sessions')}</h2>
{#if sess.length > 10}<PageNums tbl={S} />{/if}
<table class="lt"><thead><tr><SortTh tbl={S} key="created_at" label={$t('xfer.when')} /><SortTh tbl={S} key="host" label={$t('xfer.source')} /><SortTh tbl={S} key="names" label={$t('xfer.session_items')} /><SortTh tbl={S} key="state" label={$t('xfer.status')} /></tr></thead><tbody>
	{#each S.page as x (x.id)}<tr><td>{$fmt.date(x.started_at)}</td><td><a href={u('/transfer-session?session=' + x.id)}>{x.host}</a><small>{x.id}</small></td><td>{x.names.length > 120 ? x.names.slice(0, 120) + ' …' : x.names}</td><td><span class="badge {x.state === 'completed' ? (x.failed ? 'red' : x.warnings ? 'amber' : 'green') : x.state === 'aborted' ? 'gray' : 'blue'}">{$t('xfer.ss_' + x.state)}</span></td></tr>{/each}</tbody></table>
<h2>{$t('xfer.single')}</h2>
{/if}
{#if runs && !runs.length}<div class="callout info">{$t('xfer.review_empty')} <a href={u('/transfer')}>{$t('tools.transfer_tool')}</a> · <a href={u('/transfer-restore')}>{$t('tools.transfer_restore')}</a></div>
{:else}
{#if waiting}<div class="callout info">{$t('xfer.push_waiting', { n: waiting, all: sent.filter((r) => r.status === 'running').length })} <button class="btn sm" onclick={stop}>{$t('xfer.push_stop')}</button></div>{/if}
<ListBar {tbl} bind:search={q} onreload={load} />
<table class="lt"><thead><tr><th class="c"></th><SortTh {tbl} key="id" label={$t('xfer.when')} /><SortTh {tbl} key="kind" label={$t('xfer.kind')} /><SortTh {tbl} key="username" label={$t('xfer.account')} /><SortTh {tbl} key="status" label={$t('xfer.status')} /></tr></thead><tbody>
	{#each tbl.page as r (r.id)}
		<tr><td class="c"><button class="iconbtn" class:on={open === r.id} aria-expanded={open === r.id} aria-label={$t('xfer.details')} onclick={() => (open = open === r.id ? 0 : r.id)}><ChevronRight size={15} /></button></td><td>{$fmt.date(r.created_at)}</td><td>{$t('xfer.kind_' + r.kind)}<small>{r.archive}</small></td><td>{r.username}</td><td><span class="badge {COLOR[r.status] ?? 'gray'}">{$t('xfer.st_' + r.status)}</span>{#if r.status === 'done' && left(r)}<small>{$t('xfer.to_do', { n: left(r) })}</small>{/if}</td></tr>
		{#if open === r.id}<tr class="d"><td></td><td colspan="4">
			{#if r.report?.steps?.length}<table><tbody>{#each r.report.steps as s}<tr><td><span class="badge {COLOR[s.status] ?? 'gray'}">{$t('xfer.st_' + s.status)}</span></td><td>{$t('xfer.p_' + s.part)}</td><td>{s.item ?? ''}<small>{s.detail ?? ''}</small></td></tr>{/each}</tbody></table>
			{:else if r.report?.error}{errText({ code: r.report.error })}{:else if r.kind === 'export' && r.status === 'done'}{$t('xfer.exported', { files: r.report?.files ?? 0, size: $fmt.bytes(r.report?.bytes ?? 0) })}{:else}{$t('xfer.job_running')}{/if}
			{#each r.report?.conflicts ?? [] as c}<p>{$t('xfer.conflict_' + c.kind)}: <b>{c.value}</b></p>{/each}
			{#if r.report?.unsupported?.length}<p><b>{$t('xfer.unsupported')}:</b> {r.report.unsupported.map((x) => x.part + ' (' + x.reason + ')').join('; ')}</p>{/if}
		</td></tr>{/if}
	{:else}<tr><td colspan="5" class="empty">{$t('common.loading')}</td></tr>{/each}</tbody></table>
{/if}

<style>
	h2 { font-size: 17px; font-weight: 400; margin: 24px 0 12px; }
	p { font-size: 13.5px; } .c { width: 34px; } small { display: block; color: var(--text-2); font-size: 12px; word-break: break-all; }
	.iconbtn.on :global(svg) { transform: rotate(90deg); } .d table { width: 100%; } .d table td { padding: 5px 10px 5px 0; border: 0; vertical-align: top; font-size: 13px; } .d table td:first-child { width: 130px; } .d table td:nth-child(2) { width: 160px; }
</style>
