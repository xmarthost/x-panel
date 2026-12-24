<script>
	// The pages of the Resellers group: center, IP addresses, reset, accounts, usage.
	import { Users, ChevronLeft, ChevronRight, CircleCheck, CircleX } from '@lucide/svelte';
	import { page } from '$app/state';
	import { api } from '$lib/api.js';
	import { u, goto } from '$lib/nav.js';
	import { session } from '$lib/stores.js';
	import { allAccounts } from '$lib/accounts.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, errText, ok, ask, qs } from '$lib/util.js';
	import { showLimit } from '$lib/limits.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import NotFound from '$lib/pages/NotFound.svelte';
	let { params } = $props();
	const TASKS = { center: 'reseller_center', ips: 'reseller_ips', 'shared-ip': 'reseller_main_ip', reset: 'reset_resellers', accounts: 'reseller_accounts', usage: 'reseller_usage' };
	const task = params.task;
	const needsOne = ['ips', 'shared-ip', 'usage'].includes(task);
	let list = $state(null); // resellers
	let accounts = $state([]);
	let id = $state(qs('id') || '');
	let pick = $state(qs('id') || '');
	let busy = $state(false);
	let msg = $state('');
	let cur = $derived((list ?? []).find((r) => String(r.id) === String(id)));
	const name = (r) => r.username + (r.domain ? ' (' + r.domain + ')' : '');
	async function load() {
		try {
			[list, accounts] = await Promise.all([api.get('/admin/resellers'), allAccounts()]);
			if (!pick || !list.some((r) => String(r.id) === String(pick))) pick = String(list[0]?.id ?? '');
			if (id && needsOne) await open();
		} catch (e) { showErr(e); }
	}
	if (TASKS[task]) load();
	async function act(fn) { if (busy) return; busy = true; try { await fn(); } catch (e) { showErr(e); } busy = false; }

	// ---- center
	let add = $state(''), own = $state(false), rem = $state('');
	let normal = $derived(accounts.filter((a) => a.role === 'user' && a.system_user && a.status !== 'terminating'));
	const grant = () => act(async () => {
		const a = normal.find((x) => String(x.id) === add);
		await api.post('/admin/accounts/' + add + '/reseller', { own_self: own });
		msg = $t('rsl.granted', { user: a.username }); add = ''; own = false; await load(); pick = String(a.id);
	});
	const revoke = () => {
		const r = list.find((x) => String(x.id) === rem);
		if (!ask('rsl.remove_confirm', { user: r.username, n: r.accounts })) return;
		act(async () => { await api.del('/admin/accounts/' + rem + '/reseller'); msg = $t('rsl.removed', { user: r.username }); rem = ''; await load(); });
	};
	const LINKS = [['/edit-reseller?id=', 'edit_reseller'], ['/multi-fn/owner?from=', 'multi_owner'], ['/resellers/usage?id=', 'reseller_usage'], ['/resellers/ips?id=', 'reseller_ips'], ['/resellers/shared-ip?id=', 'reseller_main_ip']];
	const login = () => act(async () => { const r = await api.post('/admin/accounts/' + pick + '/login'); window.open(r.url, '_blank', 'noopener'); });

	// ---- one reseller: addresses, usage
	let lim = $state(null), ips = $state([]), month = $state(new Date().toISOString().slice(0, 7)), bw = $state({});
	let mine = $derived(accounts.filter((a) => a.owner_id === cur?.id));
	async function open() {
		if (task === 'usage') return loadBw();
		const [l, n] = await Promise.all([api.get('/admin/resellers/' + id + '/limits'), api.get('/admin/ips')]);
		lim = l;
		const used = Object.fromEntries((n.assignments ?? []).map((x) => [x.ip, x.username]));
		ips = n.interfaces.filter((i) => i.name !== 'lo').flatMap((i) => i.addrs).filter((a) => a.family === 'ipv4').map((a) => ({ ip: a.ip, used: used[a.ip] }));
	}
	const saveIPs = (body) => act(async () => { lim.limits = (await api.put('/admin/resellers/' + id + '/limits', body)).limits; ok('common.saved'); });
	async function loadBw() {
		const r = await api.get('/admin/bandwidth?month=' + month), m = {};
		for (const x of r.domains) m[x.username] = (m[x.username] ?? 0) + x.bytes;
		bw = m;
	}
	const step = (n) => { const [y, m] = month.split('-').map(Number), d = new Date(Date.UTC(y, m - 1 + n, 1)); month = d.toISOString().slice(0, 7); loadBw().catch(showErr); };
	let now = new Date().toISOString().slice(0, 7);
	let results = $state([]), killMain = $state(false), phrase = $state(''), killing = $state(false);
	const PHRASE = $derived($t('rsl.phrase', { user: cur?.username ?? '' }));
	async function each(rows, job, text) {
		busy = true; results = [];
		for (const a of rows) { try { await job(a); results.push({ a, ok: true, text }); } catch (e) { results.push({ a, ok: false, text: errText(e) }); } }
		busy = false; await load();
	}
	const others = $derived(mine.filter((a) => a.id !== cur?.id));
	const suspendAll = () => ask('rsl.suspend_confirm', { n: others.length, user: cur.username }) && each(others.filter((a) => a.status === 'active'), (a) => api.post('/admin/accounts/' + a.id + '/suspend', { reason: '' }), $t('fn.suspended'));
	const unsuspendAll = () => each(others.filter((a) => a.status === 'suspended'), (a) => api.post('/admin/accounts/' + a.id + '/unsuspend'), $t('fn.active'));
	async function killAll() {
		const main = accounts.find((a) => a.id === cur.id);
		killing = false; phrase = '';
		await each(killMain && main ? [...others, main] : others, (a) => api.del('/admin/accounts/' + a.id), $t('ter.gone'));
	}
	let sum = $derived({ disk: mine.reduce((n, a) => n + Math.max(0, a.disk_bytes), 0), bw: mine.reduce((n, a) => n + (bw[a.username] ?? 0), 0) });

	// ---- reset
	let sel = $state([]);
	const reset = () => act(async () => { await api.post('/admin/resellers/reset', { ids: sel }); msg = $t('rsl.reset_done', { n: sel.length }); sel = []; });
	let owned = $derived((list ?? []).flatMap((r) => accounts.filter((a) => a.owner_id === r.id).map((a) => ({ r, a }))));
</script>

{#if !TASKS[task]}<NotFound />{:else}
<PageHead title={$t('tools.' + TASKS[task])} icon={Users} />
{#if msg}<div class="alert ok" role="status"><CircleCheck size={18} /><div>{msg}</div></div>{/if}
{#if !list}<p aria-busy="true">{$t('common.loading')}</p>
{:else if task === 'center'}
	<div class="alert info"><div>{$t('rsl.center_note')}</div></div>
	<div class="cols">
		<section class="pn"><h3>{$t('rsl.add')}</h3><div>
			<div class="ln"><select bind:value={add} aria-label={$t('rsl.account')}><option value="">{$t('rsl.choose')}</option>{#each normal as a}<option value={String(a.id)}>{a.username} ({a.primary_domain})</option>{/each}</select><button class="btn primary" disabled={!add || busy} onclick={grant}>{$t('rsl.add_btn')}</button></div>
			<label class="ck"><input type="checkbox" bind:checked={own} /> {$t('rsl.own_self')}</label>
		</div></section>
		{#if list.length}<section class="pn"><h3>{$t('rsl.remove')}</h3><div>
			<div class="ln"><select bind:value={rem} aria-label={$t('rsl.reseller')}><option value="">{$t('rsl.choose')}</option>{#each list as r}<option value={String(r.id)}>{name(r)}</option>{/each}</select><button class="btn primary" disabled={!rem || busy} onclick={revoke}>{$t('rsl.remove_btn')}</button></div>
			<p class="hint">{$t('rsl.remove_hint')}</p>
		</div></section>{/if}
	</div>
	{#if list.length}
		<section class="pn"><h3>{$t('rsl.mail_owner')}</h3><div class="btns"><a class="btn" href={u('/account-fn/owner')}>{$t('tools.change_owner')}</a><a class="btn" href={u('/announce?to=resellers')}>{$t('tools.email_all_resellers')}</a><a class="btn" href={u('/resellers/reset')}>{$t('rsl.reset_link')}</a></div></section>
		<section class="pn"><h3><label for="rs-act">{$t('rsl.actions_for')}</label> <select id="rs-act" bind:value={pick}>{#each list as r}<option value={String(r.id)}>{name(r)}</option>{/each}</select></h3>
			<div class="btns">{#each LINKS as [to, tool]}<a class="btn" href={u(to + pick)}>{$t('tools.' + tool)}</a>{/each}<button class="btn" disabled={busy} onclick={login}>{$t('rsl.login')}</button></div></section>
	{/if}
{:else if task === 'reset'}
	<h2 class="sub">{$t('rsl.reset_title')}</h2><p>{$t('rsl.reset_desc')}</p>
	{#if list.length}<table class="gr"><thead><tr><th><input type="checkbox" aria-label={$t('common.select_all')} checked={sel.length === list.length} onchange={(e) => (sel = e.currentTarget.checked ? list.map((r) => r.id) : [])} /></th><th>{$t('shellx.user')}</th><th>{$t('domains.domain')}</th></tr></thead>
		<tbody>{#each list as r}<tr><td><input type="checkbox" bind:group={sel} value={r.id} aria-label={r.username} /></td><td>{r.username}</td><td>{r.domain}</td></tr>{/each}</tbody></table>
		<button class="btn primary" disabled={!sel.length || busy} onclick={reset}>{$t('rsl.reset_btn')}</button>
	{:else}<p>{$t('rsl.nobody')}</p>{/if}
{:else if task === 'accounts'}
	<table class="gr wide"><thead><tr><th>{$t('rsl.reseller')}</th><th>{$t('shellx.user')}</th><th>{$t('domains.domain')}</th><th>{$t('acc.package')}</th></tr></thead>
		<tbody>{#each owned as { r, a }}<tr><td>{r.username}</td><td>{a.username}</td><td>{a.primary_domain}</td><td>{a.package_name || '—'}</td></tr>{:else}<tr><td colspan="4">{$t('rsl.none_owned')}</td></tr>{/each}</tbody></table>
	<p><b>{$t('rsl.total', { n: owned.length })}</b></p>
{:else if !list.length}<p>{$t('rsl.nobody')}</p>
{:else if !cur}
	<form class="ln" onsubmit={(e) => { e.preventDefault(); goto('/resellers/' + task + '?id=' + pick); }}><label for="rs-one">{$t('rsl.reseller')}</label><select id="rs-one" bind:value={pick}>{#each list as r}<option value={String(r.id)}>{name(r)}</option>{/each}</select><button class="btn primary">{$t('rsl.go')}</button></form>
{:else if task === 'ips'}
	{#if lim}<h2 class="sub">{$t('rsl.ips_for', { user: cur.username })}</h2>
	<form onsubmit={(e) => { e.preventDefault(); saveIPs({ ips_on: lim.limits.ips_on, ips: lim.limits.ips }); }}>
		<label class="ck"><input type="radio" bind:group={lim.limits.ips_on} value={false} /> <span><b>{$t('rsl.open')}</b><br />{$t('rsl.open_desc')}</span></label>
		<label class="ck"><input type="radio" bind:group={lim.limits.ips_on} value={true} /> <span><b>{$t('rsl.limited')}</b><br />{$t('rsl.limited_desc')}</span></label>
		<fieldset class="ips" disabled={!lim.limits.ips_on}><legend class="sr-only">{$t('rsl.limited')}</legend>{#each ips as i}<label class="ck"><input type="checkbox" bind:group={lim.limits.ips} value={i.ip} /> <span>{i.ip}{#if i.ip === lim.server_ip}{' ('}{$t('rsl.server_ip')}){/if}{#if i.ip === (lim.limits.main_ip || lim.server_ip)}{' ('}{$t('rsl.their_ip', { user: cur.username })}){/if}{#if i.used}{' ('}{$t('rsl.used_by', { user: i.used })}){/if}</span></label>{/each}</fieldset>
		<button class="btn primary" disabled={busy}>{$t('common.save')}</button>
	</form>{/if}
{:else if task === 'shared-ip'}
	{#if lim}<h2 class="sub">{$t('rsl.main_for', { user: cur.username })}</h2><p>{$t('rsl.main_desc')}</p><div class="alert info"><div>{$t('rsl.main_note')}</div></div>
	<form class="ln" onsubmit={(e) => { e.preventDefault(); saveIPs({ main_ip: lim.limits.main_ip === lim.server_ip ? '' : lim.limits.main_ip }); }}>
		<select aria-label={$t('rsl.main_ip')} bind:value={lim.limits.main_ip}><option value="">{lim.server_ip} ({$t('rsl.server_ip')})</option>{#each ips.filter((i) => i.ip !== lim.server_ip) as i}<option value={i.ip}>{i.ip}{i.used ? ' (' + $t('rsl.used_by', { user: i.used }) + ')' : ''}</option>{/each}</select><button class="btn primary" disabled={busy}>{$t('common.save')}</button>
	</form>{/if}
{:else if task === 'usage'}
	<h2 class="sub">{$t('rsl.usage_for', { user: cur.username })}</h2>
	<dl class="kv"><dt>{$t('rsl.main_domain')}</dt><dd>{cur.domain || '—'}</dd><dt>{$t('shellx.user')}</dt><dd>{cur.username}</dd><dt>{$t('rsl.number')}</dt><dd>{mine.length}</dd></dl>
	<div class="btns"><button class="btn" disabled={busy || !others.length} onclick={suspendAll}>{$t('rsl.suspend_all')}</button><button class="btn" disabled={busy || !others.length} onclick={unsuspendAll}>{$t('rsl.unsuspend_all')}</button><button class="btn danger" disabled={busy || !mine.length && !cur} onclick={() => (killing = !killing)}>{$t('rsl.kill_all')}</button></div>
	{#if killing}<form class="alert warn kill" onsubmit={(e) => { e.preventDefault(); killAll(); }}><div>
		<p>{$t('rsl.kill_warn', { n: others.length + (killMain ? 1 : 0) })}</p>
		<label class="ck"><input type="checkbox" bind:checked={killMain} /> {$t('rsl.kill_main', { user: cur.username })}</label>
		<label for="rs-ph">{$t('rsl.kill_type')} <code>{PHRASE}</code></label><div class="ln"><input id="rs-ph" bind:value={phrase} autocomplete="off" /><button class="btn danger" disabled={phrase !== PHRASE || busy}>{$t('rsl.kill_all')}</button></div>
	</div></form>{/if}
	{#if busy || results.length}<div class="res" role="status" aria-busy={busy}>{#each results as r}<div>{#if r.ok}<CircleCheck size={16} color="var(--green)" />{:else}<CircleX size={16} color="var(--red)" />{/if} <b>{r.a.username}</b>: {r.text}</div>{/each}{#if busy}<div>{$t('sys.working')}</div>{/if}</div>{/if}
	<div class="mon"><button class="btn sm" aria-label={$t('rsl.prev_month')} onclick={() => step(-1)}><ChevronLeft size={16} /></button><b>{month}</b><button class="btn sm" aria-label={$t('rsl.next_month')} disabled={month >= now} onclick={() => step(1)}><ChevronRight size={16} /></button></div>
	<div class="tw"><table class="gr wide"><thead><tr><th>{$t('shellx.user')}</th><th>{$t('domains.domain')}</th><th>{$t('acc.package')}</th><th>{$t('fn.suspended')}</th><th>{$t('rsl.disk_used')}</th><th>{$t('rsl.disk_limit')}</th><th>{$t('rsl.bw_used')}</th><th>{$t('rsl.bw_limit')}</th></tr></thead>
		<tbody>{#each mine as a}<tr class:sus={a.status === 'suspended'}><td>{a.username}</td><td>{a.primary_domain}</td><td>{a.package_name || '—'}</td><td>{$t(a.status === 'suspended' ? 'fn.yes' : 'fn.no')}</td><td class="n">{a.disk_bytes < 0 ? '—' : $fmt.bytes(a.disk_bytes)}</td><td class="n">{showLimit(a.quota_mb, 'MB')}</td><td class="n">{$fmt.bytes(bw[a.username] ?? 0)}</td><td class="n">{showLimit(a.bandwidth_mb, 'MB')}</td></tr>{:else}<tr><td colspan="8">{$t('rsl.none_owned')}</td></tr>{/each}</tbody>
		<tfoot><tr><th colspan="4">{$t('rsl.sum')}</th><th class="n">{$fmt.bytes(sum.disk)}</th><th></th><th class="n">{$fmt.bytes(sum.bw)}</th><th></th></tr></tfoot></table></div>
{/if}
{/if}

<style>
	.cols { display: grid; grid-template-columns: repeat(auto-fit, minmax(340px, 1fr)); gap: 20px; }
	.pn { border: 1px solid #ddd; border-radius: 4px; background: var(--card); margin-bottom: 20px; }
	.pn > h3 { margin: 0; padding: 10px 15px; background: #f5f5f5; border-bottom: 1px solid #ddd; font-size: 16px; font-weight: 400; display: flex; gap: 8px; align-items: center; flex-wrap: wrap; }
	.pn > div { padding: 15px; }
	.pn > h3 select { width: auto; min-width: 240px; }
	:global(:root[data-theme='dark']) .pn, :global(:root[data-theme='dark']) .pn > h3 { background: var(--card-2); border-color: var(--border); }
	.ln { display: flex; gap: 10px; align-items: center; flex-wrap: wrap; margin-bottom: 12px; }
	.ln select, .ln input { max-width: 330px; min-width: 200px; }
	.ck { display: flex; gap: 8px; align-items: flex-start; margin: 0 0 12px; font-size: 14px; }
	.hint { font-size: 13px; color: var(--muted); margin: 0; }
	.btns { display: flex; flex-wrap: wrap; gap: 8px; }
	.sub { font-size: 20px; font-weight: 400; margin: 6px 0 14px; }
	.ips { border: 0; padding: 0; margin: 0 0 16px 24px; }
	.ips:disabled { opacity: 0.55; }
	.gr { border-collapse: collapse; background: var(--card); font-size: 13.5px; margin-bottom: 16px; }
	.gr.wide { width: 100%; }
	.gr :is(th, td) { border: 1px solid var(--border-strong); padding: 7px 9px; text-align: left; }
	.gr th { background: var(--card-2); }
	.gr tbody tr:nth-child(even) { background: var(--card-2); }
	.gr .n { text-align: right; }
	.gr .sus td { color: var(--red-text); }
	.kv { display: grid; grid-template-columns: max-content 1fr; gap: 6px 18px; margin: 0 0 16px; font-size: 14px; }
	.kv dt { font-weight: 600; } .kv dd { margin: 0; }
	.kill { margin-top: 14px; }
	.res { margin-top: 14px; font-size: 14px; display: grid; gap: 4px; }
	.mon { display: flex; gap: 10px; align-items: center; margin: 20px 0 10px; }
</style>
