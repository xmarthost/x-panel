<script>
	// Manage AutoSSL: who issues the free certificates, for which accounts, and what happened.
	import { ShieldCheck, RefreshCw, Play, Search } from '@lucide/svelte';
	import { onDestroy } from 'svelte';
	import { api } from '$lib/api.js';
	import { waitJob } from '$lib/jobs.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	import { TableState } from '$lib/table.svelte.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import Tabs from '$lib/components/Tabs.svelte';
	import SortTh from '$lib/components/SortTh.svelte';
	import Pager from '$lib/components/Pager.svelte';
	const TELL = ['all', 'warn', 'fail', 'none'], MODES = ['on', 'off', 'default'];
	let alive = true; onDestroy(() => (alive = false));
	let tab = $state('providers'), d = $state(null), acc = $state(null), users = $state(null), runs = $state(null), busy = $state('');
	let prov = $state(''), agree = $state(false), renew = $state(false), details = $state(false), o = $state({}), q = $state(''), pick = $state([]), sel = $state(''), log = $state(null);
	const take = (r) => { d = r; prov = r.provider; o = { tell_user: r.tell_user, tell_admin: r.tell_admin, replace_own: r.replace_own }; };
	const get = () => api.get('/admin/autossl').then(take).catch(showErr);
	const account = () => api.get('/admin/autossl/account').then((r) => (acc = r)).catch(() => (acc = {}));
	const loadUsers = () => api.get('/admin/autossl/users').then((r) => (users = r.users ?? [])).catch((e) => { users = []; showErr(e); });
	const loadRuns = () => api.get('/admin/autossl/logs').then((r) => (runs = r.runs ?? [])).catch((e) => { runs = []; showErr(e); });
	get(); account(); loadUsers(); loadRuns();
	const tbl = new TableState(() => (users ?? []).filter((x) => x.username.includes(q.trim().toLowerCase())), { key: 'username' });
	$effect(() => { q; tbl.reset(); });
	async function act(what, fn, msg = 'common.saved') { busy = what; try { await fn(); if (msg) ok(msg); } catch (e) { showErr(e); } busy = ''; }
	const saveProv = (e) => { e.preventDefault(); act('prov', async () => { take(await api.put('/admin/autossl', { provider: prov, agree, renew: renew && prov !== '' })); renew = agree = false; account(); }); };
	const saveOpts = (e) => { e.preventDefault(); act('opts', async () => take(await api.put('/admin/autossl', o))); };
	const setMode = (ids, mode) => act('mode', async () => { users = (await api.put('/admin/autossl/users', { ids, mode })).users; pick = []; });
	const run = (id) => act('run' + id, async () => {
		const { job } = await api.post('/admin/autossl/run', { user_id: id });
		ok('as.started'); d.running ||= !id;
		waitJob(job, { alive: () => alive }).then((j) => { if (!j) return; j.status === 'failed' ? showErr({ code: j.error }) : ok('as.done'); get(); loadUsers(); loadRuns(); }).catch(showErr);
	}, '');
	const view = () => act('view', async () => (log = await api.get('/admin/autossl/logs/' + sel)), '');
	const all = $derived(tbl.page.length > 0 && tbl.page.every((x) => pick.includes(x.id)));
	const when = (s) => $fmt.date(s);
</script>

<PageHead title={$t('tools.manage_autossl')} icon={ShieldCheck} />
<p>{$t('as.intro')}</p>
{#if d}
	<div class="callout info">
		<div>{$t('as.current')} <b>{d.provider ? 'Let’s Encrypt™' : $t('as.disabled')}</b></div>
		{#if d.provider}{#if acc?.uri}<div>{$t('as.account')} <a href={acc.uri} target="_blank" rel="noreferrer noopener">{acc.uri}</a></div>{/if}
			<div>{d.running ? $t('as.running') : $t('as.next', { when: when(d.next) })}</div>
			<button class="btn primary sh" disabled={!!busy || d.running} aria-busy={busy === 'run0' || d.running} onclick={() => run(0)}>{$t('as.run_all')}</button>{/if}
	</div>
{/if}
<Tabs items={[['providers', $t('as.t_providers')], ['options', $t('as.t_options')], ['logs', $t('as.t_logs')], ['users', $t('as.t_users')]]} bind:value={tab} label={$t('tools.manage_autossl')} />

{#if !d}<p class="muted">{$t('common.loading')}</p>
{:else if tab === 'providers'}
	<h2>{$t('as.t_providers')}</h2>
	<form onsubmit={saveProv}>
		<p>{$t('as.choose')} (<button type="button" class="linkbtn" aria-expanded={details} onclick={() => (details = !details)}>{$t(details ? 'as.hide' : 'as.show')}</button>)</p>
		<div class="tw"><table class="ct pv"><thead><tr><th></th><th>{$t('as.t_provider')}</th>{#if details}{#each ['method', 'names', 'time', 'valid', 'redirects', 'wildcard'] as k}<th>{$t('as.c_' + k)}</th>{/each}{/if}</tr></thead><tbody>
			<tr><td><input id="p0" type="radio" name="prov" value="" bind:group={prov} /></td><td><label for="p0">{$t('as.disabled')}</label></td>{#if details}<td colspan="6">{$t('as.disabled_text')}</td>{/if}</tr>
			<tr><td><input id="p1" type="radio" name="prov" value="letsencrypt" bind:group={prov} /></td><td><label for="p1">Let’s Encrypt™</label></td>{#if details}<td>HTTP-01</td><td>100</td><td>{$t('as.c_time_v')}</td><td>{$t('as.c_valid_v')}</td><td>10</td><td>{$t('common.no')}</td>{/if}</tr>
		</tbody></table></div>
		{#if prov}
			<h3>{$t('as.terms')}</h3>
			<p>{$t('as.terms_text')} <a href={acc?.terms || 'https://letsencrypt.org/repository/'} target="_blank" rel="noreferrer noopener">{acc?.terms || 'https://letsencrypt.org/repository/'}</a></p>
			<label class="ck"><input type="checkbox" bind:checked={agree} /> {$t('as.agree')}</label>
			<label class="ck"><input type="checkbox" bind:checked={renew} /> {$t('as.renew')}</label><p class="muted small in">{$t('as.renew_text')}</p>
		{/if}
		<button class="btn primary sh" disabled={!!busy || (prov !== '' && !agree)} aria-busy={busy === 'prov'}>{$t('common.save')}</button>
	</form>
{:else if tab === 'options'}
	<form onsubmit={saveOpts}>
		{#each ['tell_user', 'tell_admin'] as k}<fieldset class="pnl"><legend>{$t('as.' + k)}</legend>{#each TELL as x}<label class="ck"><input type="radio" name={k} value={x} bind:group={o[k]} /> {$t('as.tell_' + x)}</label>{/each}</fieldset>{/each}
		<h3>{$t('as.own')}</h3>
		<label class="ck"><input type="checkbox" bind:checked={o.replace_own} /> {$t('as.own_label')}</label><p class="muted small in">{$t('as.own_text')}</p>
		<button class="btn primary sh" disabled={!!busy} aria-busy={busy === 'opts'}>{$t('common.save')}</button>
	</form>
{:else if tab === 'logs'}
	<h2>{$t('as.logs')} <button class="btn sm" onclick={loadRuns}><RefreshCw size={13} /> {$t('common.refresh')}</button></h2>
	<label for="lg">{$t('as.pick_log')}</label>
	<select id="lg" class="lg" size="10" bind:value={sel} ondblclick={view}>{#each runs ?? [] as r (r.id)}<option value={r.id}>{when(r.started)} — {r.account || $t('as.all_users')} — Let’s Encrypt™{r.finished ? '' : ' — ' + $t('as.unfinished')}</option>{/each}</select>
	{#if runs && !runs.length}<p class="muted">{$t('as.no_logs')}</p>{/if}
	<p><button class="btn primary sh" disabled={!sel || !!busy} aria-busy={busy === 'view'} onclick={view}>{$t('as.view_log')}</button></p>
	{#if log}<div class="out" role="log">{#each log.lines ?? [] as l}<div class={l.level}><time>{when(l.at)}</time> {#if l.account}<b>{l.account}</b>{/if} {l.text}</div>{/each}</div>
		<p class="muted small">{log.run.finished ? $t('as.log_done', { when: when(log.run.finished) }) : $t('as.log_open')}</p>{/if}
{:else}
	<h2>{$t('as.t_users')}</h2>
	<div class="row bar"><div class="find"><input type="search" placeholder={$t('common.search')} aria-label={$t('common.search')} bind:value={q} /><span class="btn" aria-hidden="true"><Search size={14} /></span></div><Pager {tbl} /></div>
	<div class="row bar">{#each MODES as m}<button class="btn sh {m === 'on' ? 'good' : 'danger'}" disabled={!pick.length || !!busy} onclick={() => setMode(pick, m)}>{$t('as.bulk_' + m, { n: pick.length })}</button>{/each}</div>
	<div class="tw"><table class="ct mid"><thead><tr><th class="cb"><input type="checkbox" aria-label={$t('common.select_all')} checked={all} onchange={() => (pick = all ? [] : tbl.page.map((x) => x.id))} /></th><SortTh {tbl} key="username" label={$t('as.user')} /><SortTh {tbl} key="good" label={$t('as.sites')} /><th>{$t('as.toggle')}</th><th></th></tr></thead>
		<tbody>{#each tbl.page as x (x.id)}<tr><td class="cb"><input type="checkbox" aria-label={x.username} value={x.id} bind:group={pick} /></td><td>{x.username}</td><td>{$t('as.good_of', { n: x.good, all: x.sites })}</td>
			<td>{#each MODES as m}<label class="ck"><input type="radio" name={'m' + x.id} value={m} checked={x.mode === m} disabled={!!busy} onchange={() => setMode([x.id], m)} /> {$t('as.m_' + m)}</label>{/each}<span class="muted small">{$t('as.default_hint')}</span></td>
			<td><button class="btn" disabled={!!busy || !d.provider || x.mode === 'off'} aria-busy={busy === 'run' + x.id} onclick={() => run(x.id)}><Play size={13} /> {$t('as.check', { user: x.username })}</button></td></tr>
		{:else}<tr><td colspan="5" class="none">{$t(users ? 'common.none' : 'common.loading')}</td></tr>{/each}</tbody></table></div>
{/if}

<style>
	h2 { font-size: 21px; font-weight: 600; margin: 22px 0 10px; } h3 { font-size: 16px; font-weight: 600; margin: 20px 0 8px; }
	.callout > div { margin-bottom: 6px; } .callout .btn { margin-top: 6px; } .pv { width: auto; min-width: 420px; } .pv label { margin: 0; font-weight: 400; } .ck { display: block; font-weight: 400; margin: 6px 0; } .ck input { margin-right: 6px; } .in { margin: 0 0 14px 22px; max-width: 80ch; }
	fieldset { margin: 18px 0; padding: 10px 16px; max-width: 760px; } legend { font-weight: 600; padding: 0 6px; }
	.lg { display: block; width: 640px; max-width: 100%; height: auto; margin: 6px 0 12px; } .out { font: 12px/19px monospace; background: var(--card); border: 1px solid var(--border); padding: 10px 12px; max-height: 480px; overflow: auto; overflow-wrap: anywhere; } .out time { color: var(--muted); }
	.out .ok { color: #2d7a32; } .out .warn { color: #8a5a00; } .out .error { color: #b3261e; } :global([data-theme='dark']) .out .ok { color: #7ecb83; } :global([data-theme='dark']) .out .warn { color: #e5b85c; } :global([data-theme='dark']) .out .error { color: #f28b82; }
	.bar { margin: 12px 0; justify-content: space-between; } .find { display: flex; } .find input { width: 260px; } .bar:has(.good) { justify-content: flex-start; } .good { background: #4a9b4f; color: #fff; border-color: #3f8744; } .mid td { vertical-align: middle; } .cb { width: 34px; }
</style>
