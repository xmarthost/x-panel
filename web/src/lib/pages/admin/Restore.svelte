<script>
	// Choose backups of accounts, collect them in a queue and restore them one after the other.
	import { onDestroy } from 'svelte';
	import { History, Search, Settings, ChevronDown, Trash2 } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { allAccounts } from '$lib/accounts.js';
	import { norm } from '$lib/search.js';
	import { showErr, ask, errText } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import Tabs from '$lib/components/Tabs.svelte';
	import Calendar from '$lib/components/Calendar.svelte';
	let tab = $state('account'), accounts = $state([]), dests = $state([]), q = $state('');
	let acc = $state(0), day = $state(''), from = $state(0), points = $state(null), runs = $state([]), time = $state('');
	let home = $state(true), mail = $state(true), databases = $state(true);
	let queue = $state(null), running = $state(false), busy = $state(''), menu = $state(false), timer, seq = 0;
	const dayOf = (s) => { const d = new Date(s * 1000); return d.getFullYear() + '-' + String(d.getMonth() + 1).padStart(2, '0') + '-' + String(d.getDate()).padStart(2, '0'); };
	allAccounts().then((a) => (accounts = a.filter((x) => x.system_user))).catch(showErr);
	api.get('/admin/backups/targets').then((r) => (dests = r.targets)).catch(showErr);
	function take(r) { queue = r.queue; running = r.running; clearTimeout(timer); if (running) timer = setTimeout(poll, 3000); }
	const poll = () => api.get('/admin/restore/queue').then(take).catch(showErr);
	poll();
	onDestroy(() => { clearTimeout(timer); seq = -1; });
	function month(d) { const a = new Date(d.getFullYear(), d.getMonth(), -7) / 1000, b = new Date(d.getFullYear(), d.getMonth() + 1, 8) / 1000; api.get(`/admin/restore/runs?from=${a}&to=${b}`).then((r) => (runs = r.runs)).catch(showErr); }
	month(new Date());
	async function pick(id) {
		acc = id; points = null; const n = ++seq;
		if (tab === 'account') day = '';
		try { const r = await api.get(`/admin/restore/points?account=${id}&target=${from}`); if (n === seq) points = r.points; } catch (e) { if (n === seq) { points = []; showErr(e); } }
	}
	function mode() { acc = 0; day = ''; points = null; q = ''; seq++; }
	const ofDay = $derived((points ?? []).filter((x) => dayOf(x.time) === day));
	$effect(() => { time = ofDay[0]?.snapshot ?? ''; });
	const users = $derived(accounts.filter((a) => (tab === 'account' || runs.some((r) => r.account_id === a.id && dayOf(r.time) === day)) && (!q || norm(a.username + ' ' + a.primary_domain).includes(norm(q)))));
	const point = $derived(ofDay.find((x) => x.snapshot === time));
	async function add() {
		busy = 'add';
		try { take(await api.post('/admin/restore/queue', { account_id: acc, target: from, snapshot: time, home, mail, databases })); mode(); } catch (e) { showErr(e); }
		busy = '';
	}
	const clear = (arg) => { menu = false; return api.del('/admin/restore/queue?' + arg).then(take).catch(showErr); };
	async function start() {
		if (!ask('bka.restore_confirm')) return;
		busy = 'start';
		try { await api.post('/admin/restore/start'); await poll(); } catch (e) { showErr(e); }
		busy = '';
	}
	const parts = (x) => [x.home && $t('bka.opt_home'), x.mail && $t('bka.opt_mail'), ...x.databases].filter(Boolean).join(', ');
	const why = (e) => e.split(', ').map((p) => { const [a, b] = p.split(': '); return b ? a + ': ' + errText({ code: b }) : errText({ code: a }); }).join(' ');
	const waiting = $derived((queue ?? []).filter((x) => x.status === 'pending').length);
</script>

{#snippet cal()}<div><h3>{$t('bka.dates')}</h3><Calendar days={tab === 'account' ? (points ?? []).map((x) => dayOf(x.time)) : runs.map((r) => dayOf(r.time))} bind:value={day} onmonth={tab === 'date' ? month : null} />
	{#if acc && points && !points.length}<p class="muted">{$t('bka.no_backups')}</p>{/if}
	{#if ofDay.length > 1}<label class="tm">{$t('bka.time')} <select bind:value={time}>{#each ofDay as x}<option value={x.snapshot}>{new Date(x.time * 1000).toLocaleTimeString()}</option>{/each}</select></label>{/if}</div>{/snippet}
{#snippet list()}<div><h3>{$t('bka.select_user')}</h3><div class="q"><Search size={13} /><input type="search" bind:value={q} placeholder={$t('bka.filter_accounts')} aria-label={$t('bka.filter_accounts')} /></div>
	<div class="ul" role="listbox" aria-label={$t('bka.select_user')}>{#each users as a (a.id)}<button type="button" role="option" aria-selected={acc === a.id} onclick={() => pick(a.id)}>{a.username} ({a.primary_domain})</button>{/each}</div></div>{/snippet}

<svelte:window onclick={() => (menu = false)} onkeydown={(e) => e.key === 'Escape' && (menu = false)} />
<PageHead title={$t('tools.backup_restore')} icon={History} />
<p>{$t('bka.restore_text')}</p>
<Tabs items={[['account', $t('bka.by_account')], ['date', $t('bka.by_date')]]} bind:value={tab} label={$t('tools.backup_restore')} onpick={mode} />
<div class="g">
	{#if tab === 'account'}{@render list()}{@render cal()}{:else}{@render cal()}{@render list()}{/if}
	<div><h3>{$t('bka.options')}</h3>
		<label class="o"><input type="checkbox" bind:checked={home} /> {$t('bka.opt_home')}</label>
		<label class="o"><input type="checkbox" bind:checked={mail} /> {$t('bka.opt_mail')}</label>
		<label class="o"><input type="checkbox" bind:checked={databases} /> {$t('bka.opt_databases')}{#if point?.dumps.length} ({point.dumps.length}){/if}</label>
		<label class="o">{$t('bka.from')} <select bind:value={from} onchange={() => acc && pick(acc)}><option value={0}>{$t('bka.local')}</option>{#each dests as d}<option value={d.id}>{d.name}</option>{/each}</select></label>
		<button class="btn add" disabled={!acc || !time || !!busy || !(home || mail || databases)} aria-busy={busy === 'add'} onclick={add}>{$t('bka.add')}</button></div>
</div>

<h2>{$t('bka.queue')}</h2>
<table class="lt"><thead><tr>{#each ['q_account', 'q_date', 'q_source', 'q_parts', 'q_status'] as k}<th><b>{$t('bka.' + k)}</b></th>{/each}<th class="mt"><button class="gear" aria-haspopup="true" aria-expanded={menu} aria-label={$t('common.actions')} onclick={(e) => { e.stopPropagation(); menu = !menu; }}><Settings size={14} /><ChevronDown size={11} /></button>
	{#if menu}<div class="l">{#each ['pending', 'done', 'failed', 'all'] as k}<button onclick={() => clear('what=' + k)}>{$t('bka.clear_' + k)}</button>{/each}</div>{/if}</th></tr></thead><tbody>
	{#each queue ?? [] as x (x.id)}<tr class:warn={x.status === 'failed'}><td>{x.username}</td><td>{$fmt.date(x.taken_at)}</td><td>{x.source || $t('bka.local')}</td><td>{parts(x)}</td><td>{$t('bka.st_' + x.status)}{#if x.error}: {why(x.error)}{/if}</td>
		<td>{#if x.status !== 'running'}<button class="iconbtn" aria-label={$t('common.delete') + ' ' + x.username} onclick={() => clear('id=' + x.id)}><Trash2 size={14} /></button>{/if}</td></tr>
	{:else}<tr><td colspan="6" class="empty">{$t(queue ? 'bka.queue_empty' : 'common.loading')}</td></tr>{/each}</tbody></table>
<p class="end"><button class="btn primary" disabled={!waiting || running || !!busy} aria-busy={running || busy === 'start'} onclick={start}>{$t(running ? 'bka.restoring' : 'bka.restore')}</button></p>

<style>
	p { font-size: 13.5px; } h2 { font-size: 15px; font-weight: 400; margin: 34px 0 8px; padding-bottom: 14px; border-bottom: 1px solid var(--border); } h3 { font-size: 13.5px; font-weight: 400; margin: 0 0 8px; }
	.g { display: grid; grid-template-columns: 298px 205px 300px; gap: 24px 60px; align-items: start; } .g:has(> div:first-child :global(.cal)) { grid-template-columns: 205px 298px 300px; }
	.q { position: relative; } .q :global(svg) { position: absolute; left: 8px; top: 9px; } .q input { padding-left: 26px; }
	.ul { height: 200px; overflow-y: auto; border: 1px solid var(--border-strong); border-radius: 0 0 4px 4px; background: var(--card); } .ul button { display: block; width: 100%; padding: 4px 8px; border: 0; background: none; text-align: left; font: inherit; font-size: 13px; color: var(--text); cursor: pointer; overflow-wrap: anywhere; }
	.ul button:hover { background: var(--card-2); } .ul button[aria-selected='true'] { background: var(--primary); color: #fff; }
	.o { display: flex; align-items: center; gap: 7px; margin: 0 0 8px; font-weight: 400; font-size: 13.5px; } .o select { width: 190px; } .add { margin-top: 22px; } .tm { display: flex; align-items: center; gap: 8px; margin-top: 10px; font-weight: 400; } .tm select { width: 130px; }
	.mt { position: relative; width: 70px; } .gear { display: inline-flex; align-items: center; gap: 2px; height: 26px; padding: 0 8px; background: #eee; border: 1px solid #ccc; border-radius: 3px; color: #333; cursor: pointer; }
	.l { position: absolute; z-index: 10; right: 0; top: 36px; min-width: 210px; padding: 5px 0; background: var(--card); border: 1px solid var(--border-strong); border-radius: 4px; box-shadow: var(--shadow-lg); } .l button { display: block; width: 100%; padding: 6px 16px; border: 0; background: none; text-align: left; font: inherit; font-size: 13.5px; font-weight: 400; color: var(--text); cursor: pointer; } .l button:hover { background: var(--card-2); }
	.end { margin-top: 30px; } @media (max-width: 1150px) { .g, .g:has(> div:first-child :global(.cal)) { grid-template-columns: minmax(0, 1fr); } }
</style>
