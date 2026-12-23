<script>
	import { Activity, RefreshCw } from '@lucide/svelte';
	import { page } from '$app/state';
	import { api } from '$lib/api.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	// /processes = Process Manager (may end processes); /processes?view=1 = Show Current Running Processes
	let viewOnly = $derived(page.url.searchParams.get('view') === '1');
	let rows = $state(null);
	let q = $state('');
	let sort = $state('cpu');
	let user = $state('');
	const load = () => api.get('/admin/processes').then((r) => (rows = r.processes)).catch(showErr);
	load();
	let users = $derived([...new Set((rows ?? []).map((p) => p.user))].sort());
	let shown = $derived((rows ?? []).filter((p) => !q || (p.user + ' ' + p.command + ' ' + p.pid).toLowerCase().includes(q.toLowerCase()))
		.toSorted((a, b) => (typeof a[sort] === 'number' && sort !== 'pid' ? b[sort] - a[sort] : a[sort] > b[sort] ? 1 : -1)));
	async function kill(pid, u) {
		if (!ask(pid ? 'sys.kill_confirm' : 'sys.kill_user_confirm', { pid, user: u })) return;
		try { const r = await api.post('/admin/processes/kill', { pid, user: u }); ok('sys.killed', { n: r.killed }); load(); } catch (e) { showErr(e); }
	}
	const cols = [['pid', 'sys.pid'], ['user', 'sys.owner'], ['nice', 'sys.priority'], ['cpu', 'sys.cpu'], ['mem', 'sys.mem'], ['command', 'sys.command']];
</script>

<PageHead title={$t(viewOnly ? 'tools.running_processes' : 'tools.process_manager')} desc={$t(viewOnly ? 'sys.proc_view_desc' : 'sys.proc_desc')} icon={Activity} />
{#if rows}
	{#if !viewOnly}
		<form class="card" style="margin-bottom:16px" onsubmit={(e) => { e.preventDefault(); if (user) kill(0, user); }}><div class="card-body row" style="flex-wrap:wrap">
			<label for="pu">{$t('sys.kill_all_of')}</label>
			<select id="pu" bind:value={user} style="width:220px"><option value="">—</option>{#each users as u}<option value={u}>{u}</option>{/each}</select>
			<button class="btn danger" disabled={!user}>{$t('sys.kill_all')}</button>
		</div></form>
	{/if}
	<div class="row" style="margin-bottom:10px"><input type="search" bind:value={q} placeholder={$t('common.search')} aria-label={$t('common.search')} style="max-width:320px" /><button class="btn" onclick={load}><RefreshCw size={14} /> {$t('sys.refresh')}</button></div>
	<div class="card tw"><table class="table small">
		<thead><tr>{#each cols as [k, l]}<th aria-sort={sort === k ? 'descending' : undefined}><button class="linkbtn" onclick={() => (sort = k)}>{$t(l)}</button></th>{/each}{#if !viewOnly}<th></th>{/if}</tr></thead>
		<tbody>{#each shown as p (p.pid)}<tr>
			<td class="mono">{p.pid}</td><td>{p.user}</td><td>{p.nice}</td><td>{p.cpu.toFixed(1)}</td><td>{p.mem.toFixed(1)}</td><td class="mono cmd">{p.command}</td>
			{#if !viewOnly}<td class="right"><button class="linkbtn danger" onclick={() => kill(p.pid, p.user)}>{$t('sys.kill')}</button></td>{/if}
		</tr>{/each}</tbody>
	</table></div>
{/if}

<style>.cmd { overflow-wrap: anywhere; max-width: 640px; } th .linkbtn { color: inherit; text-transform: inherit; font-weight: inherit; letter-spacing: inherit; }</style>
