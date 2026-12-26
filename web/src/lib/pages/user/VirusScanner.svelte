<script>
	// Virus Scanner: scan a part of the account now, watch it, and see everything found so far.
	import { onDestroy } from 'svelte';
	import { api } from '$lib/api.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let scope = $state('home'), d = $state(null), busy = $state(false), timer;
	let items = $state([]), total = $state(0), offset = $state(0);
	const scopes = $derived(['mail', 'home', 'web', 'ftp'].filter((x) => !d || d.scopes.includes(x)));
	$effect(() => { if (d && !scopes.includes(scope)) scope = scopes[0] ?? ''; });
	const limit = 50, run = $derived(d?.scan?.status === 'running');
	async function list() { try { const r = await api.get(`/user/shield/detections?limit=${limit}&offset=${offset}`); items = r.items; total = r.total; } catch (e) { showErr(e); } }
	async function load() {
		clearTimeout(timer); const was = run;
		try { d = await api.get('/user/virus-scan'); if (d.scan && !was && !busy) scope = d.scan.scope; } catch (e) { showErr(e); return; }
		if (d.scan?.status === 'running') timer = setTimeout(load, 1500); else if (was) list();
	}
	load(); list(); onDestroy(() => clearTimeout(timer));
	async function start(e) { e.preventDefault(); busy = true; try { await api.post('/user/virus-scan', { scope }); await load(); } catch (err) { showErr(err); } busy = false; }
	async function stop() { busy = true; try { await api.del('/user/virus-scan'); await load(); } catch (e) { showErr(e); } busy = false; }
	async function request(x) { try { await api.post(`/user/shield/detections/${x.id}/request-restore`); ok('shield.restore_request_sent'); list(); } catch (e) { showErr(e); } }
	const page = (n) => { offset = Math.max(0, offset + n * limit); list(); };
	const when = (ts) => new Date(ts * 1000).toLocaleString();
	const s = $derived(d?.scan), pct = $derived(s?.total ? Math.min(100, Math.floor(((s.files + s.skipped) / s.total) * 100)) : 0);
</script>

<PageHead title={$t('tools.malware_scans')} />
<div class="cl">
	<p>{$t('vsc.intro')}</p>
	{#if run}
		<h2 class="first">{$t('vsc.running')}</h2>
		<div class="bar" role="progressbar" aria-valuenow={pct} aria-valuemin="0" aria-valuemax="100" aria-label={$t('vsc.running')}><i style="width:{pct}%"></i><span>{pct}%</span></div>
		<p class="cur">{s.total ? $t('vsc.at', { n: $fmt.num(s.files + s.skipped), total: $fmt.num(s.total) }) : $t('vsc.counting')}{#if s.current}<br /><code>{s.current}</code>{/if}</p>
		<button class="btn sh" disabled={busy} aria-busy={busy} onclick={stop}>{$t('vsc.stop')}</button>
	{:else}
		<h2 class="first">{$t('vsc.new')}</h2>
		<form onsubmit={start}>{#each scopes as x}<label class="ck"><input type="radio" name="sc" value={x} checked={scope === x} onchange={() => (scope = x)} /> {$t('vsc.s_' + x)}</label>{/each}
			{#if d && !scopes.length}<p>{$t('errors.scan_not_allowed')}</p>{/if}<button class="btn primary sh" disabled={busy || !scope} aria-busy={busy}>{$t('vsc.start')}</button></form>
	{/if}
	{#if s}
		<h2>{$t(run ? 'vsc.so_far' : 'vsc.last')}</h2>
		<table class="ct sm"><tbody><tr><td>{$t('vsc.what')}</td><td>{$t('vsc.s_' + s.scope)}</td></tr><tr><td>{$t('vsc.status')}</td><td>{$t('vsc.st_' + s.status)}{#if s.error}: {$t('errors.' + s.error)}{/if}</td></tr><tr><td>{$t('vsc.time')}</td><td>{when(s.finished || s.started)}</td></tr><tr><td>{$t('vsc.files')}</td><td>{$fmt.num(s.files)} ({$fmt.bytes(s.bytes)})</td></tr><tr><td>{$t('vsc.skipped')}</td><td>{$fmt.num(s.skipped)}</td></tr><tr><td>{$t('vsc.found')}</td><td>{$fmt.num(d.found.length)}</td></tr></tbody></table>
		{#if d.found.length}<div class="alert error"><div>{$t('vsc.found_text')}</div></div><table class="ct"><thead><tr><th>{$t('shield.path')}</th><th>{$t('shield.signature')}</th><th>{$t('shield.result')}</th></tr></thead><tbody>{#each d.found as x}<tr><td>{x.path}</td><td>{x.signature || '—'}</td><td>{$t(x.quarantine_id ? 'vsc.moved' : 'vsc.reported')}</td></tr>{/each}</tbody></table>
		{:else if s.status === 'done'}<div class="alert ok"><div>{$t('vsc.clean')}</div></div>{/if}
	{/if}
	<h2>{$t('vsc.history')}</h2>
	<p>{$t('shield.user_banner')}</p>
	<table class="ct"><thead><tr><th>{$t('shield.time')}</th><th>{$t('shield.source')}</th><th>{$t('shield.path')}</th><th>{$t('shield.signature')}</th><th>{$t('shield.result')}</th><th>{$t('common.actions')}</th></tr></thead>
		<tbody>{#each items as x (x.id)}<tr><td>{when(x.ts)}</td><td>{$t('shield.src.' + x.source)}</td><td>{x.path}</td><td>{x.signature || '—'}</td><td>{$t('shield.outcome.' + x.outcome)}</td><td>{#if x.quarantine_id}{#if x.restore_requested_at}{$t('shield.restore_requested')}{:else}<button class="linkbtn" onclick={() => request(x)}>{$t('shield.request_restore')}</button>{/if}{/if}</td></tr>
		{:else}<tr><td colspan="6" class="none">{$t('shield.no_detections_user')}</td></tr>{/each}</tbody></table>
	{#if total > limit}<p class="pg"><button class="btn sm" disabled={offset === 0} onclick={() => page(-1)} aria-label={$t('common.prev_page')}>‹</button> {offset + 1}–{Math.min(offset + limit, total)} / {total} <button class="btn sm" disabled={offset + limit >= total} onclick={() => page(1)} aria-label={$t('common.next_page')}>›</button></p>{/if}
</div>

<style>
	.ck { margin: 0 0 10px !important; } .ck:last-of-type { margin-bottom: 18px !important; } .sm { max-width: 760px; margin-bottom: 16px; } .sm td:first-child { width: 40%; font-weight: 600; } .pg { margin-top: 12px; }
	.bar { position: relative; height: 22px; max-width: 760px; border: 1px solid #ccc; background: var(--card); margin: 12px 0; } .bar i { position: absolute; inset: 0 auto 0 0; background: #9cc7ea; transition: width .4s; } .bar span { position: absolute; inset: 0; text-align: center; line-height: 20px; } .cur code { overflow-wrap: anywhere; } .alert { margin-top: 14px; }
</style>
