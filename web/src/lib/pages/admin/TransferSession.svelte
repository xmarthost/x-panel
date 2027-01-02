<script>
	// The queue of a transfer session while it runs, and its summary afterwards.
	import { ArrowRightLeft, CircleCheck, TriangleAlert, CircleX, RefreshCw, SquareArrowOutUpRight, Clock, CircleMinus } from '@lucide/svelte';
	import { onDestroy, tick } from 'svelte';
	import { page } from '$app/state';
	import { api } from '$lib/api.js';
	import { goto, u } from '$lib/nav.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, ask } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	const id = page.url.searchParams.get('session') ?? '';
	const ICON = { ok: CircleCheck, warnings: TriangleAlert, failed: CircleX, aborted: CircleMinus, pending: Clock };
	let d = $state(null), gone = $state(false), logs = $state({}), busy = $state(false), timer, over = false;
	let live = $derived(!!d && ['running', 'paused', 'aborting'].includes(d.state));
	const list = (phase) => (d?.items ?? []).filter((i) => i[phase] !== 'none');
	const pct = (phase) => { const l = list(phase); return l.length ? Math.floor(l.reduce((n, i) => n + (['aborted', 'failed'].includes(i[phase]) ? 100 : i[phase + '_pct']), 0) / l.length) : 100; };
	const to = (i, phase) => u(`/transfer-log?session=${id}&item=${i.id}&phase=${phase}`);
	const count = (phase, ...s) => list(phase).filter((i) => s.includes(i[phase])).length;
	const label = (i) => $t('xfer.item_' + i.kind) + ' “' + (i.kind === 'config' ? $t('xfer.cfg_' + i.name) : i.name) + '”';
	let bad = $derived(['transfer', 'restore'].flatMap((p) => list(p).map((i) => ({ i, p, l: (i.notes ?? []).filter((n) => n.phase === p) }))).filter((x) => x.l.length || x.i[x.p] === 'failed'));
	async function load() {
		clearTimeout(timer);
		try {
			const r = await api.get('/admin/xfer/sessions/' + id);
			if (r.state === 'pending') { goto('/transfer-selection?session=' + id, { replaceState: true }); return; }
			const now = {};
			await Promise.all(r.items.flatMap((i) => ['transfer', 'restore'].filter((p) => i[p] === 'running').map(async (p) => { now[i.id + p] = (await api.get(`/admin/xfer/sessions/${id}/log?item=${i.id}&phase=${p}&tail=1`)).lines; })));
			logs = now; d = r;
			await tick();
			for (const e of document.querySelectorAll('.live')) e.scrollTop = e.scrollHeight;
		} catch (e) { if (e.status === 404) { gone = true; return; } if (!d) showErr(e); }
		if (!over && (!d || live)) timer = setTimeout(load, 1200);
	}
	load();
	onDestroy(() => { over = true; clearTimeout(timer); });
	async function steer(what) {
		if (what === 'abort' && !(await ask('xfer.abort_confirm'))) return;
		busy = true;
		try { await api.post(`/admin/xfer/sessions/${id}/${what}`, {}); await load(); } catch (e) { showErr(e); }
		busy = false;
	}
</script>

{#snippet column(phase)}
	<section class="col" aria-label={$t('xfer.ph_' + phase)}>
		<div class="hd">{$t('xfer.ph_' + phase)} {pct(phase)}%<div class="pb"><i style:width="{pct(phase)}%"></i></div></div>
		{#each list(phase).filter((i) => i[phase] === 'running') as i (i.id)}<div class="now"><div class="nm"><a href={to(i, phase)}>{$t('xfer.item_' + i.kind)}: “{i.kind === 'config' ? $t('xfer.cfg_' + i.name) : i.name}”</a><RefreshCw size={13} class="spin" /></div><div class="live" role="log">{#each logs[i.id + phase] ?? [] as l (l.id)}<div class={l.level} style:padding-left="{l.indent * 14}px">{l.text}</div>{/each}</div><div class="pb"><i style:width="{i[phase + '_pct']}%"></i></div></div>{/each}
		<ul>{#each list(phase).filter((i) => i[phase] !== 'running') as i (i.id)}{@const I = ICON[i[phase]]}<li class={i[phase]}><I size={14} aria-hidden="true" />{#if ['pending', 'aborted'].includes(i[phase])}<span>{$t('xfer.item_' + i.kind)} “{i.kind === 'config' ? $t('xfer.cfg_' + i.name) : i.name}”: {$t('xfer.is_' + i[phase])}</span>{:else}<a href={to(i, phase)}>{$t('xfer.item_' + i.kind)} “{i.kind === 'config' ? $t('xfer.cfg_' + i.name) : i.name}”: {$t('xfer.is_' + i[phase])} <SquareArrowOutUpRight size={11} /></a>{/if}</li>{/each}</ul>
	</section>
{/snippet}

<PageHead title={$t('xfer.session_title')} icon={ArrowRightLeft} />
{#if gone}<div class="callout">{$t('xfer.session_gone')} <a href={u('/transfer')}>{$t('xfer.new_session')}</a></div>
{:else if !d}<p class="muted">{$t('common.loading')}</p>
{:else}
<div class="state" role="status"><strong>{#if d.state === 'running' || d.state === 'aborting'}<RefreshCw size={13} class="spin" />{/if}{$t('xfer.ss_' + d.state)}</strong>{#if d.state === 'paused'}<button class="btn primary" disabled={busy} onclick={() => steer('resume')}>{$t('xfer.resume')}</button>{:else}<button class="btn primary" disabled={busy || d.state !== 'running'} onclick={() => steer('pause')}>{$t('xfer.pause')}</button>{/if}<button class="btn primary" disabled={busy || !['running', 'paused'].includes(d.state)} onclick={() => steer('abort')}>{$t('xfer.abort')}</button></div>
<div class="cols">{@render column('transfer')}{@render column('restore')}</div>
<div class="callout info note">{$t('xfer.keeps_on')}{' '}<b>/usr/local/cpanel/bin/view_transfer {d.id}</b></div>
<section class="sum"><h2>{$t('xfer.summary', { host: d.host })}</h2><div>{#if live}{$t('xfer.sum_wait')}{:else}
	{#each ['transfer', 'restore'] as p}{#if list(p).length}<p>{$t('xfer.ph_' + p)}: {$t('xfer.sum_counts', { ok: count(p, 'ok', 'warnings'), warnings: count(p, 'warnings'), failed: count(p, 'failed') })}{#if count(p, 'aborted')}{' '}{$t('xfer.sum_aborted', { n: count(p, 'aborted') })}{/if}</p>{/if}{/each}
	{#if d.finished_at}<p>{$t('xfer.sum_time', { from: $fmt.date(d.started_at), to: $fmt.date(d.finished_at) })}</p>{/if}
	{#each bad as x}<div class="bd {x.i[x.p]}">{#if x.i[x.p] === 'failed'}<CircleX size={15} />{:else}<TriangleAlert size={15} />{/if}<div><a href={to(x.i, x.p)}>{$t('xfer.ph_' + x.p)}: {label(x.i)}: {$t('xfer.is_' + x.i[x.p])} <SquareArrowOutUpRight size={11} /></a>{#each x.l as n}<div class="bd {n.level}">{#if n.level === 'error'}<CircleX size={14} />{:else}<TriangleAlert size={14} />{/if}<span>{n.text}</span></div>{/each}</div></div>{/each}{/if}</div></section>
{/if}

<style>
	.state { display: flex; align-items: center; gap: 8px; max-width: 48.5%; min-width: 330px; padding: 14px 18px; border: 1px solid var(--border); background: var(--card-2); margin: 6px 0 16px; } .state strong { flex: 1; font-size: 17px; color: #31708f; display: flex; align-items: center; gap: 4px; }
	.cols { display: grid; grid-template-columns: 1fr 1fr; gap: 24px; align-items: start; } .col { border: 1px solid var(--border); background: var(--card); min-width: 0; } .hd { background: var(--card-2); border-bottom: 1px solid var(--border); padding: 8px 12px 14px; font-size: 13px; }
	.pb { height: 12px; border: 1px solid #888; background: var(--card); margin-top: 2px; } .pb i { display: block; height: 100%; background: #00f; transition: width 0.4s; } :global(:root[data-theme='dark']) .pb i { background: #5b7cfa; }
	ul { list-style: none; margin: 0; padding: 8px 20px; } li { display: flex; gap: 7px; align-items: center; padding: 4px 0; font-size: 13.5px; } li :global(svg) { flex: none; } .ok > :global(svg) { color: #3c9a3c; } .warnings > :global(svg) { color: #d09000; } .failed > :global(svg) { color: #c9302c; }
	.now { margin: 10px 12px; border: 1px solid #333; } .nm { display: flex; justify-content: space-between; align-items: center; background: #fcfbe3; color: #222; padding: 2px 6px; font-size: 13px; border-bottom: 1px solid #999; } .nm a { color: inherit; } .live { height: 84px; overflow-y: auto; padding: 2px 4px; background: var(--card-2); font-size: 12.5px; line-height: 17px; overflow-wrap: anywhere; } .now .pb { border-width: 1px 0 0; margin: 0; height: 9px; }
	.live .head, .live .ok { font-weight: 700; } .live .warn { color: #8a6d00; } .live .error { color: #d40000; font-weight: 700; } .note { border: 1px solid #1b8bc0; margin-top: 18px; } .sum { border: 1px solid #c5dfb8; } .sum h2 { margin: 0; padding: 13px 14px; font-size: 15px; font-weight: 600; background: #dff0d8; color: #3c763d; } .sum div { padding: 10px 14px; min-height: 22px; font-size: 13.5px; } .sum p { margin: 4px 0; }
	.sum .bd { display: flex; gap: 8px; align-items: flex-start; padding: 4px 0 4px 10px; min-height: 0; overflow-wrap: anywhere; } .sum .bd > div { padding: 0; } .bd :global(svg) { flex: none; margin-top: 2px; color: #d09000; } .bd.failed > :global(svg), .bd.error > :global(svg) { color: #c9302c; }
	:global(.spin) { animation: spin 1.4s linear infinite; } @keyframes spin { to { transform: rotate(360deg); } } @media (max-width: 900px) { .cols { grid-template-columns: 1fr; } .state { max-width: none; } } @media (prefers-reduced-motion: reduce) { :global(.spin) { animation: none; } }
</style>
