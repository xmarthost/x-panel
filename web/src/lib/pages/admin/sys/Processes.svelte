<script>
	import { Activity } from '@lucide/svelte';
	import { page } from '$app/state';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import Modal from '$lib/components/Modal.svelte';
	// /processes = Process Manager (may end processes); /processes?view=1 = Show Current Running Processes
	let viewOnly = $derived(page.url.searchParams.get('view') === '1');
	let rows = $state(null);
	let user = $state('');
	let trace = $state(null);
	let traceOpen = $state(false);
	const load = () => api.get('/admin/processes').then((r) => { rows = r.processes; if (!users.includes(user)) user = users[0] ?? ''; }).catch(showErr);
	load();
	let users = $derived([...new Set((rows ?? []).map((p) => p.user))].filter((x) => x !== 'root').sort());
	let top = $derived(Math.max(1, ...(rows ?? []).map((p) => p.cpu)));
	async function kill(pid, u) {
		if (!ask(pid ? 'sys.kill_confirm' : 'sys.kill_user_confirm', { pid, user: u })) return;
		try { const r = await api.post('/admin/processes/kill', { pid, user: u }); ok('sys.killed', { n: r.killed }); load(); } catch (e) { showErr(e); }
	}
	async function follow(p) {
		trace = { pid: p.pid, output: null }; traceOpen = true;
		try { const r = await api.post('/admin/processes/trace', { pid: p.pid, user: p.user }); if (trace?.pid === p.pid) trace = { pid: p.pid, ...r }; } catch (e) { traceOpen = false; showErr(e); }
	}
</script>

<PageHead title={$t(viewOnly ? 'tools.running_processes' : 'tools.process_manager')} icon={Activity} />
{#if rows}
	{#if !viewOnly}
		<form class="kill" onsubmit={(e) => { e.preventDefault(); if (user) kill(0, user); }}>
			<label for="pu">{$t('sys.kill_all_of')}</label>
			<select id="pu" bind:value={user}>{#each users as u}<option value={u}>{u}</option>{/each}</select>
			<button class="btn primary" disabled={!user}>{$t('sys.kill_all')}</button>
		</form>
	{/if}
	<div class="tw"><table class="pt">
		<thead><tr><th>{$t('sys.pid')}</th><th>{$t('sys.owner')}</th><th>{$t('sys.priority')}</th><th class="cpu">{$t('sys.cpu')}</th><th class="mem">{$t('sys.mem')}</th><th>{$t('sys.command')}</th></tr></thead>
		<tbody>{#each rows as p (p.pid)}<tr>
			<td class="nw">{p.pid}{#if !viewOnly}{' '}(<button class="linkbtn" onclick={() => follow(p)}>{$t('sys.trace')}</button>) (<button class="linkbtn" onclick={() => kill(p.pid, p.user)}>{$t('sys.kill')}</button>){/if}</td>
			<td>{p.user}</td><td>{p.nice}</td>
			<td class="nw"><i class="bar" style="width:{(p.cpu / top) * 78}%"></i> {p.cpu.toFixed(2)}</td>
			<td class="nw"><i class="bar" style="width:{Math.min(50, p.mem)}%"></i> {p.mem.toFixed(2)}</td>
			<td class="cmd">{p.command}</td>
		</tr>{/each}</tbody>
	</table></div>
{/if}

<Modal bind:open={traceOpen} title={trace ? $t('sys.trace_title', { pid: trace.pid }) : ''} width={980}>
	{#if trace?.output == null}<p class="muted">{$t('sys.trace_wait')}</p>
	{:else}{#if trace.ended}<p class="small muted">{$t('sys.trace_ended')}</p>{/if}<pre class="out">{trace.output || $t('sys.trace_none')}</pre>{/if}
	{#snippet footer()}<button class="btn" onclick={() => (traceOpen = false)}>{$t('common.close')}</button>{/snippet}
</Modal>

<style>
	.kill { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; margin-bottom: 18px; }
	.kill select { width: 150px; }
	.pt { border-collapse: collapse; width: 100%; font-size: 13px; background: var(--card); }
	.pt th, .pt td { border: 1px solid var(--border-strong); padding: 3px 5px; text-align: left; vertical-align: top; }
	.pt th { background: var(--card-2); text-align: center; font-weight: 600; }
	.pt tbody tr:nth-child(odd) { background: var(--card-2); }
	.cpu { width: 32%; }
	.mem { width: 90px; }
	.nw { white-space: nowrap; }
	.cmd { overflow-wrap: anywhere; min-width: 260px; }
	.bar { display: inline-block; height: 9px; background: var(--border-strong); vertical-align: middle; min-width: 1px; }
	.out { max-height: 60vh; overflow: auto; background: var(--card-2); padding: 10px; font-size: 12px; margin: 0; }
</style>
