<script>
	// NGINX Manager: which accounts have their pages kept by NGINX, and for how long.
	import { Server, Trash2, RefreshCw } from '@lucide/svelte';
	import { onDestroy } from 'svelte';
	import { api } from '$lib/api.js';
	import { waitJob } from '$lib/jobs.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import { TableState } from '$lib/table.svelte.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import Tabs from '$lib/components/Tabs.svelte';
	import ListBar from '$lib/components/ListBar.svelte';
	import SortTh from '$lib/components/SortTh.svelte';
	import Switch from '$lib/components/Switch.svelte';
	let d = $state(null), tab = $state('users'), q = $state(''), sel = $state([]), busy = $state(''), f = $state({ default: false, minutes: 5 }), alive = true;
	onDestroy(() => { alive = false; clearTimeout(timer); });
	let logEl = $state(), timer;
	const fill = (r) => { d = r; if (r.front?.running) follow(); f = { default: r.default, minutes: r.minutes }; };
	const load = () => api.get('/admin/nginx').then(fill).catch(showErr);
	load();
	function follow() { // the web server is being changed: show how far it is
		clearTimeout(timer);
		timer = setTimeout(async () => { if (alive) { try { fill(await api.get('/admin/nginx')); } catch { follow(); } if (logEl) logEl.scrollTop = logEl.scrollHeight; } }, 1500);
	}
	async function change(nginx) {
		if (!ask(nginx ? 'ngx.install_q' : 'ngx.remove_q')) return;
		busy = 'front';
		try { await api.put('/admin/nginx/server', { nginx }); seen = true; d.front = { ...d.front, running: true, log: '', result: '' }; follow(); } catch (e) { showErr(e); }
		busy = '';
	}
	let seen = $state(false);
	const tbl = new TableState(() => (d?.accounts ?? []).filter((a) => !q || (a.username + ' ' + a.domain).toLowerCase().includes(q.toLowerCase())), { key: 'username', size: 20 });
	async function run(k, fn, msg) { busy = k; try { fill(await fn()); ok(msg); } catch (e) { showErr(e); await load(); } busy = ''; }
	const setCache = (ids, s) => run('state', () => api.put('/admin/nginx/accounts', { ids, state: s }), 'common.saved');
	const clear = (ids) => run('clear', () => api.post('/admin/nginx/clear', { ids }), 'ngx.cleared');
	const save = (e) => { e.preventDefault(); run('save', () => api.put('/admin/nginx', { default: f.default, minutes: Number(f.minutes) }), 'common.saved'); };
	async function rebuild(ids) {
		if (!ids.length && !ask('ngx.rebuild_q')) return;
		busy = 'rebuild';
		try {
			const j = await waitJob((await api.post('/admin/nginx/rebuild', { ids })).job, { alive: () => alive });
			if (j?.status === 'succeeded') { const bad = Object.keys(j.result.failed ?? {}); if (bad.length) showErr({ message: $t('ngx.rebuild_bad', { users: bad.join(', ') }) }); else ok('ngx.rebuilt', { n: j.result.done }); } else if (j) throw { code: 'job_failed' };
		} catch (e) { showErr(e); }
		busy = '';
	}
	const shown = $derived(tbl.page.length > 0 && tbl.page.every((a) => sel.includes(a.id)));
</script>

<PageHead title={$t('tools.nginx_manager')} icon={Server} />
<p>{$t('ngx.intro')} {#if d?.version}<span class="muted">{$t('ngx.version', { v: d.version })}</span>{/if}</p>
{#if !d || d.front.running || seen || !d.front.nginx}{:else}<Tabs items={[['users', $t('ngx.users')], ['system', $t('ngx.system')]]} bind:value={tab} label={$t('tools.nginx_manager')} />{/if}
{#if !d}<p class="muted">{$t('common.loading')}</p>
{:else if d.front.running || seen}
	<h2>{$t(d.front.running ? 'ngx.changing' : 'ngx.last_log')}</h2>
	{#if d.front.running}<div class="callout info" aria-busy="true">{$t('ngx.changing_t')}</div>{:else if d.front.result}<div class="callout {d.front.result === 'ok' ? 'good' : 'warn'}">{$t('ngx.res_' + d.front.result)}</div>{/if}
	<pre class="log" bind:this={logEl}>{d.front.log || '…'}</pre>
	{#if !d.front.running}<button class="btn primary" onclick={() => (seen = false)}>{$t(d.front.nginx ? 'ngx.go' : 'ngx.back')}</button>{/if}
{:else if !d.front.nginx}
	<div class="pnl"><h2>{$t('ngx.install')}</h2><div><p>{$t('ngx.install_t')}</p><button class="btn primary" disabled={!!busy} aria-busy={busy === 'front'} onclick={() => change(true)}>{$t('ngx.install')}</button>{#if d.front.log}<button class="linkbtn" onclick={() => (seen = true)}>{$t('ngx.last_log')}</button>{/if}</div></div>
{:else if tab === 'users'}
	<ListBar {...{ tbl }} bind:search={q} label={$t('ngx.search')} onreload={load}>
		{#snippet left()}<button class="btn sh" disabled={!sel.length || !!busy} onclick={() => setCache(sel, 'on')}>{$t('ngx.on')}</button><button class="btn sh" disabled={!sel.length || !!busy} onclick={() => setCache(sel, 'off')}>{$t('ngx.off')}</button><button class="btn sh" disabled={!sel.length || !!busy} onclick={() => setCache(sel, 'default')}>{$t('ngx.to_default')}</button><button class="btn sh" disabled={!sel.length || !!busy} onclick={() => clear(sel)}>{$t('ngx.clear')}</button>{/snippet}
	</ListBar>
	<table class="lt"><thead><tr><th style="width:34px"><input type="checkbox" checked={shown} aria-label={$t('common.all')} onchange={(e) => (sel = e.currentTarget.checked ? [...new Set([...sel, ...tbl.page.map((a) => a.id)])] : sel.filter((i) => !tbl.page.some((a) => a.id === i)))} /></th><SortTh {tbl} key="username" label={$t('bka.user_col')} /><SortTh {tbl} key="domain" label={$t('acc.domain')} /><SortTh {tbl} key="enabled" label={$t('ngx.caching')} /><SortTh {tbl} key="bytes" label={$t('ngx.size')} /><th>{$t('common.actions')}</th></tr></thead><tbody>
		{#each tbl.page as a (a.id)}<tr><td><input type="checkbox" value={a.id} bind:group={sel} aria-label={a.username} /></td><td>{a.username}</td><td>{a.domain}</td>
			<td><span class="sw"><Switch on={a.enabled} disabled={!!busy} label={$t('ngx.caching') + ' ' + a.username} onchange={() => setCache([a.id], a.enabled ? 'off' : 'on')} /> {#if a.state === 'default'}<small class="muted">{$t('ngx.default_mark')}</small>{/if}</span></td>
			<td>{$fmt.bytes(a.bytes)}</td><td class="ac"><button class="linkbtn" disabled={!!busy || !a.bytes} onclick={() => clear([a.id])}><Trash2 size={13} /> {$t('ngx.clear')}</button><button class="linkbtn" disabled={!!busy} onclick={() => rebuild([a.id])}><RefreshCw size={13} /> {$t('ngx.rebuild')}</button></td></tr>
		{:else}<tr class="empty"><td colspan="6">{$t('ngx.none')}</td></tr>{/each}
	</tbody></table>
{:else}
	<form class="pnl" onsubmit={save}><h2>{$t('ngx.settings')}</h2><div>
		<label class="c"><input type="checkbox" bind:checked={f.default} /> {$t('ngx.default')}</label><p class="small muted">{$t('ngx.default_help')}</p>
		<label for="ng-m">{$t('ngx.minutes')}</label><input id="ng-m" type="number" min="1" max="1440" required bind:value={f.minutes} /><p class="small muted">{$t('ngx.minutes_help')}</p>
		<button class="btn primary" disabled={!!busy} aria-busy={busy === 'save'}>{$t('common.save')}</button></div></form>
	<div class="pnl"><h2>{$t('ngx.clear_all')}</h2><div><p>{$t('ngx.clear_text')}</p><button class="btn" disabled={!!busy} aria-busy={busy === 'clear'} onclick={() => clear([])}>{$t('ngx.clear_all')}</button></div></div>
	<div class="pnl"><h2>{$t('ngx.rebuild_all')}</h2><div><p>{$t('ngx.rebuild_text')}</p><button class="btn" disabled={!!busy} aria-busy={busy === 'rebuild'} onclick={() => rebuild([])}>{$t('ngx.rebuild_all')}</button></div></div>
	{#if d.front.choice}<div class="pnl"><h2>{$t('ngx.remove')}</h2><div><p>{$t('ngx.remove_t')}</p><button class="btn danger" disabled={!!busy} aria-busy={busy === 'front'} onclick={() => change(false)}>{$t('ngx.remove')}</button>{#if d.front.log}<button class="linkbtn" onclick={() => (seen = true)}>{$t('ngx.last_log')}</button>{/if}</div></div>{/if}
{/if}

<style>p { font-size: 13.5px; } .pnl { max-width: 720px; margin-bottom: 18px; } .c { font-weight: 400; } #ng-m { width: 120px; display: block; margin: 4px 0; } .sw { display: inline-flex; gap: 10px; align-items: center; } .ac { white-space: nowrap; } .ac button { margin-right: 14px; } .log { background: var(--card); border: 1px solid var(--border); padding: 10px 12px; height: 420px; overflow: auto; font-size: 12.5px; white-space: pre-wrap; overflow-wrap: anywhere; } .pnl .linkbtn { margin-left: 14px; }</style>
