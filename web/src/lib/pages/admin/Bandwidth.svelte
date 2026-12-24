<script>
	// View Bandwidth Usage: what every account transferred in a month, next to its limit.
	import { Activity, Check, SquarePlus, SquareMinus, SquarePen, Lock, CircleCheck, TriangleAlert, OctagonAlert } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { u } from '$lib/nav.js';
	import { t, locale } from '$lib/i18n/index.js';
	import { session } from '$lib/stores.js';
	import { TableState } from '$lib/table.svelte.js';
	import { showErr } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	const MB = 1048576, now = new Date().toISOString().slice(0, 7);
	const isAdmin = $derived($session?.user?.role === 'admin');
	let d = $state(null), month = $state(now), megs = $state(false), only = $state(''), open = $state([]);
	const load = (m) => api.get('/admin/bandwidth?month=' + m).then((r) => { d = r; month = m; }).catch(showErr);
	load(now);
	const step = (m, n) => { const x = new Date(m + '-15T00:00:00Z'); x.setUTCMonth(x.getUTCMonth() + n); return x.toISOString().slice(0, 7); };
	const name = (m) => new Date(m + '-15T00:00:00Z').toLocaleDateString($locale, { month: 'short', year: 'numeric', timeZone: 'UTC' });
	const size = (b) => { if (megs) return (b / MB).toFixed(2); const units = ['MB', 'GB', 'TB']; let i = 0, n = b / MB; while (n >= 1024 && i < 2) { n /= 1024; i++; } return n.toFixed(2) + ' ' + units[i]; };
	const rows = $derived((d?.accounts ?? []).filter((a) => !only || a.owner === only || a.username === only).map((a) => {
		const list = [...d.domains.filter((x) => x.user === a.username), ...(a.ftp_bytes ? [{ domain: 'FTP', bytes: a.ftp_bytes }] : [])], bytes = list.reduce((n, x) => n + x.bytes, 0);
		return { ...a, list, bytes, pct: a.limit_mb > 0 ? Math.round((bytes / MB / a.limit_mb) * 100) : 0 };
	}));
	const tbl = new TableState(() => rows, { key: 'username', paged: false });
	const total = $derived(rows.reduce((n, a) => n + a.bytes, 0));
	const level = (p) => (p >= 85 ? 'l3' : p >= 70 ? 'l2' : 'l1');
	const flip = (id) => (open = open.includes(id) ? open.filter((x) => x !== id) : [...open, id]);
</script>

{#snippet lamp(l)}{#if l === 'l3'}<OctagonAlert size={15} class="red" />{:else if l === 'l2'}<TriangleAlert size={15} class="amber" />{:else}<CircleCheck size={15} class="green" />{/if}{/snippet}
{#snippet head(key, label)}<button onclick={() => tbl.toggle(key)}>{label}</button>{/snippet}

<PageHead title={$t('tools.view_bandwidth')} icon={Activity} />
<div class="bw">
	<section><h2>{$t('bwu.notes')}</h2><ul>
		<li>{$t('bwu.note_what')}</li><li>{$t('bwu.note_parked')}</li>
		{#if isAdmin}<li><a href={u('/bandwidth-exceeders')}>{$t('tools.unsuspend_bandwidth')}</a>: {$t('bwu.note_lift')}</li>
			<li><a href={u('/stats-config')}>{$t('tools.stats_config')}</a>: {$t('bwu.note_stats')}</li>{/if}</ul></section>
	<div class="nav"><button class="linkbtn" onclick={() => load(step(month, -1))}>{$t('bwu.last')} ({name(step(month, -1))})</button><b>{name(month)}</b>
		<button class="linkbtn" disabled={month >= now} onclick={() => load(step(month, 1))}>{$t('bwu.next')} ({name(step(month, 1))})</button></div>
	<button class="btn sm" onclick={() => (megs = !megs)}>{$t(megs ? 'bwu.best' : 'bwu.megs')}</button>
	{#if only}<button class="btn sm" onclick={() => (only = '')}>{$t('bwu.all')}</button>{/if}
	{#if d}<table aria-label={$t('tools.view_bandwidth')}>
		<thead><tr><th>{@render head('username', $t('bka.user_col'))}</th><th>{@render head('domain', $t('acc.domain'))}</th><th class="n">{@render head('bytes', $t('bwu.xfer'))}<br />({$t(megs ? 'bwu.in_megs' : 'bwu.best_fit')})</th>
			<th class="n">{@render head('limit_mb', $t('bwu.limit'))}<br />({$t(megs ? 'bwu.in_megs' : 'bwu.best_fit')})</th><th colspan="2">{@render head('pct', $t('bwu.usage'))}</th></tr></thead>
		<tbody>{#each tbl.page as a (a.id)}
			<tr class={level(a.pct)}><td>{a.username}{#if a.reseller} <button class="ic" title={$t('bwu.lg_reseller')} aria-label={$t('bwu.lg_reseller')} onclick={() => (only = only ? '' : a.username)}><Check size={13} /></button>{/if}</td>
				<td>{a.domain}{#if a.list.length} <button class="ic" aria-expanded={open.includes(a.id)} title={$t('bwu.lg_open')} aria-label={$t('bwu.lg_open')} onclick={() => flip(a.id)}>{#if open.includes(a.id)}<SquareMinus size={13} />{:else}<SquarePlus size={13} />{/if}</button>{/if}</td>
				<td class="n">{size(a.bytes)}</td><td class="n">{#if a.blocked}<Lock size={13} aria-label={$t('bwu.lg_lock')} /> {/if}{a.limit_mb > 0 ? size(a.limit_mb * MB) : $t('bwu.unlimited')} <a class="ic" href={u('/account-fn/bandwidth?id=' + a.id)} title={$t('bwu.lg_edit')} aria-label={$t('bwu.lg_edit')}><SquarePen size={13} /></a></td>
				<td class="g"><i><b style="width:{Math.min(100, a.pct)}%"></b></i></td><td class="n">{$t('bwu.used', { n: a.pct })} {@render lamp(level(a.pct))}</td></tr>
			{#if open.includes(a.id)}{#each a.list as x (x.domain)}<tr class="sub"><td></td><td>{x.domain}</td><td class="n">{size(x.bytes)}</td><td colspan="3"></td></tr>{/each}{/if}
		{:else}<tr><td colspan="6">{$t('sys.none')}</td></tr>{/each}</tbody>
	</table>{:else}<p class="muted">{$t('common.loading')}</p>{/if}
	<section class="lg"><h2>{$t('bwu.legend')}</h2>
		<div><Check size={14} /> {$t('bwu.lg_reseller')}</div><div><SquarePlus size={14} /> {$t('bwu.lg_open')}</div><div><SquarePen size={14} /> {$t('bwu.lg_edit')}</div><div><Lock size={14} /> {$t('bwu.lg_lock')}</div>
		<div class="l1 b">{@render lamp('l1')} {$t('bwu.lg_1')}</div><div class="l2 b">{@render lamp('l2')} {$t('bwu.lg_2')}</div><div class="l3 b">{@render lamp('l3')} {$t('bwu.lg_3')}</div></section>
	<section><h2>{$t('bwu.total')}</h2><p><b>{size(total)}{megs ? ' MB' : ''}</b></p></section>
</div>

<style>
	.bw { max-width: 990px; } section { border: 1px solid var(--border); background: var(--card); margin-bottom: 10px; } h2 { margin: 0; padding: 8px 6px; font-size: 13.5px; background: var(--card-2); border-bottom: 1px solid var(--border); }
	ul { margin: 14px 0; padding-inline-start: 44px; } p { margin: 12px 6px; }
	.nav { display: flex; justify-content: space-between; margin-bottom: 8px; } .nav button:disabled { color: var(--text); text-decoration: none; cursor: default; }
	table { width: 100%; border-collapse: collapse; margin: 12px 0 24px; } th { text-align: start; vertical-align: bottom; padding: 6px 0; } th button { background: none; border: 0; padding: 0; font: inherit; color: inherit; cursor: pointer; }
	td { padding: 3px 0; } tbody tr:nth-child(odd) { background: var(--card-2); } .n { text-align: end; padding-inline-end: 4px; white-space: nowrap; } .g { width: 90px; padding-inline-start: 6px; } th:last-child { padding-inline-start: 6px; } .g i { display: block; height: 17px; border: 1px solid var(--border); background: var(--card); } .g b { display: block; height: 100%; background: var(--primary); }
	.ic { margin-inline-start: 4px; background: none; border: 0; padding: 0; color: inherit; cursor: pointer; vertical-align: -2px; } .sub { color: var(--muted); } td :global(svg) { vertical-align: -2px; }
	tbody tr.l2, .lg .l2 { background: #ffffb0; color: #222; } tbody tr.l3, .lg .l3 { background: #f6abab; color: #222; }
	.lg > div { display: flex; align-items: center; gap: 12px; padding: 4px 8px; } .lg .b { margin: 2px 6px; border: 1px solid var(--border); }
	.bw :global(.green) { color: #3f9c35; } .bw :global(.amber) { color: #a87b00; } .bw :global(.red) { color: #b3261e; }
</style>
