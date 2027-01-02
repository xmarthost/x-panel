<script>
	// Second step of the Transfer Tool: what is taken over from the scanned server.
	import { ArrowRightLeft, ChevronRight, Search, Download, Cog } from '@lucide/svelte';
	import { page } from '$app/state';
	import { api } from '$lib/api.js';
	import { goto, u } from '$lib/nav.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { norm } from '$lib/search.js';
	import { showErr, ask } from '$lib/util.js';
	import { TableState } from '$lib/table.svelte.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import PageNums from '$lib/components/PageNums.svelte';
	import SortTh from '$lib/components/SortTh.svelte';
	import Tabs from '$lib/components/Tabs.svelte';
	import XferOptions from '$lib/components/XferOptions.svelte';
	import XferSwitch from '$lib/components/XferSwitch.svelte';
	import ARecords from '$lib/components/ARecords.svelte';
	const id = page.url.searchParams.get('session') ?? '';
	const fresh = () => ({ package_id: 0, make_package: true, a_records: 'all', live: true });
	let d = $state(null), gone = $state(false), tab = $state('accounts'), busy = $state(false), open = $state('');
	let rows = $state({}), q = $state(''), by = $state('all'), pq = $state(''), psel = $state([]), csel = $state([]), bulk = $state('no'), told = $state('');
	async function load() {
		try {
			const r = await api.get('/admin/xfer/sessions/' + id);
			if (r.state === 'expired') { gone = true; return; }
			if (r.state !== 'pending') { goto('/transfer-session?session=' + id, { replaceState: true }); return; }
			for (const a of r.accounts) rows[a.username] ??= { on: false, name: a.username, ip: false, over: 'no', o: fresh() };
			d = r;
		} catch (e) { if (e.status === 404) gone = true; else showErr(e); }
	}
	load();
	const has = (q, l) => { const n = norm(q.trim()); return !n || l.some((v) => norm(v ?? '').includes(n)); };
	const A = new TableState(() => (d?.accounts ?? []).filter((a) => has(q, by === 'all' ? [a.domain, a.username, a.owner, ...(a.domains ?? [])] : [a[by]])), { key: 'domain', size: 10 });
	const P = new TableState(() => (d?.packages ?? []).filter((p) => has(pq, [p.name, p.features])), { key: 'name', size: 10 });
	let sel = $derived((d?.accounts ?? []).filter((a) => rows[a.username]?.on));
	let none = $derived(!sel.length && !psel.length && !csel.length);
	const mark = (list, on) => { for (const a of list) rows[a.username].on = on; };
	const plain = (x) => JSON.stringify(x) === JSON.stringify(fresh()) || !Object.entries(x).some(([k, v]) => (v || false) !== (fresh()[k] || false));
	const OVER = ['no', 'merge', 'yes'];
	// the panel of an account: its choices for every other selected account
	function toOthers(a) {
		const r = rows[a.username], l = sel.filter((x) => x.username !== a.username);
		for (const x of l) { rows[x.username].o = { ...$state.snapshot(r.o) }; if (x.exists === 'account') rows[x.username].over = r.over; }
		told = $t('xfer.applied', { n: l.length });
	}
	const open1 = (a) => { told = ''; open = open === a.username ? '' : a.username; };
	let live = $derived(sel.filter((a) => rows[a.username].o.live).length);
	async function rescan() {
		busy = true;
		try { await api.post(`/admin/xfer/sessions/${id}/scan`, {}); await load(); } catch (e) { showErr(e); }
		busy = false;
	}
	async function copy() {
		const gone = sel.filter((a) => rows[a.username].over === 'yes');
		if (gone.length && !(await ask('xfer.over_confirm', { names: gone.map((a) => rows[a.username].name).join(', ') }))) return;
		busy = true;
		try {
			await api.post(`/admin/xfer/sessions/${id}/start`, {
				accounts: sel.map((a) => { const r = rows[a.username]; return { username: a.username, new_name: r.name.trim(), options: { ...r.o, overwrite: r.over !== 'no', merge: r.over === 'merge', dedicated_ip: r.ip } }; }),
				packages: psel, configs: csel
			});
			goto('/transfer-session?session=' + id);
		} catch (e) { showErr(e); }
		busy = false;
	}
	const size = (mb) => (mb < 0 ? '—' : $fmt.bytes(mb * 1048576));
</script>

<PageHead title={$t('tools.transfer_tool')} icon={ArrowRightLeft} />
{#if gone}<div class="callout">{$t('xfer.session_gone')} <a href={u('/transfer')}>{$t('xfer.new_session')}</a></div>
{:else if !d}<p class="muted">{$t('common.loading')}</p>
{:else}
<div class="callout info src">
	<div>{$t('xfer.source')}: “<b>{d.source.host}</b>” {$t('xfer.version')} “<b>{d.source.version || '—'}</b>”</div>
	<div>{$t('xfer.target')}: “<b>{d.target.host}</b>” {$t('xfer.version')} “<b>{d.target.version}</b>”</div>
	<button class="btn primary" disabled={busy} aria-busy={busy} onclick={rescan}><Download size={14} /> {$t('xfer.rescan')}</button>
</div>
{#if !d.free_ip}<div class="callout box"><b>{$t('xfer.warning')}:</b> {$t('xfer.no_ips')}</div>{/if}
<Tabs items={[['accounts', $t('xfer.accounts'), sel.length], ['packages', $t('xfer.packages'), psel.length], ['configs', $t('xfer.configs'), csel.length]]} bind:value={tab} label={$t('tools.transfer_tool')} />
{#if tab === 'accounts'}
	<div class="bar"><div class="ig s"><input type="search" bind:value={q} placeholder={$t('common.search')} aria-label={$t('common.search')} /><span class="mg" aria-hidden="true"><Search size={15} /></span><select bind:value={by} aria-label={$t('xfer.search_in')}><option value="all">{$t('xfer.in_all')}</option><option value="domain">{$t('acc.domain')}</option><option value="username">{$t('xfer.user_col')}</option><option value="owner">{$t('xfer.reseller')}</option></select></div><PageNums tbl={A} /></div>
	<div class="cnt"><span class="n">{$t('xfer.records', { n: A.total })}</span><span class="n g">{$t('xfer.selected_acc', { n: sel.length })}</span></div>
	<div class="bulk"><label class="btn"><input type="checkbox" checked={A.page.length > 0 && A.page.every((a) => rows[a.username].on)} onchange={(e) => mark(A.page, e.currentTarget.checked)} aria-label={$t('xfer.sel_page')} /></label><select aria-label={$t('xfer.select')} onchange={(e) => { const v = e.currentTarget.value; e.currentTarget.value = ''; if (v === 'all') mark(A.sorted, true); if (v === 'page') mark(A.page, true); if (v === 'none') mark(d.accounts, false); }}><option value="">{$t('xfer.select')}</option><option value="page">{$t('xfer.sel_page')}</option><option value="all">{$t('xfer.sel_all')}</option><option value="none">{$t('xfer.sel_none')}</option></select>
		<select disabled={!sel.length} bind:value={bulk} onchange={() => { for (const a of sel) if (a.exists === 'account') rows[a.username].over = bulk; }} aria-label={$t('xfer.over_col')}>{#each OVER as v}<option value={v}>{$t('xfer.over_' + v)}</option>{/each}</select></div>
	<div class="scroll"><table class="lt"><thead><tr><th class="c"></th><th class="c"></th><SortTh tbl={A} key="domain" label={$t('acc.domain')} /><SortTh tbl={A} key="username" label={$t('xfer.user_col')} /><SortTh tbl={A} key="disk_mb" label={$t('xfer.disk')} /><SortTh tbl={A} key="owner" label={$t('xfer.reseller')} /><th><label><input type="checkbox" disabled={!d.free_ip || !sel.length} checked={sel.length > 0 && sel.every((a) => rows[a.username].ip)} onchange={(e) => { for (const a of sel) rows[a.username].ip = e.currentTarget.checked; }} /> {$t('xfer.dip')}</label></th><th>{$t('xfer.config')}</th><th title={$t('xfer.over_h')}>{$t('xfer.over_col')}</th></tr></thead><tbody>
		{#each A.page as a (a.username)}{@const r = rows[a.username]}
			<tr><td class="c"><input type="checkbox" bind:checked={r.on} aria-label={a.username} /></td><td class="c"><button class="iconbtn" class:on={open === a.username} aria-expanded={open === a.username} aria-label={$t('xfer.details')} onclick={() => open1(a)}><ChevronRight size={16} /></button></td>
				<td>{a.domain}{#if a.suspended}<small>{$t('xfer.suspended')}</small>{/if}{#if a.exists === 'domain'}<small class="w">{$t('xfer.domain_here')}</small>{:else if a.exists === 'account' && r.name === a.username}<small class="w">{$t('xfer.user_here')}</small>{/if}</td>
				<td><input class="u" bind:value={r.name} disabled={!r.on} maxlength="32" autocomplete="off" spellcheck="false" aria-label={$t('xfer.user_of', { user: a.username })} /></td><td class="nw">{size(a.disk_mb)}</td><td>{a.owner}</td>
				<td><input type="checkbox" disabled={!r.on || !d.free_ip} bind:checked={r.ip} aria-label={$t('xfer.dip')} /></td>
				<td><button class="linkbtn cf" aria-expanded={open === a.username} onclick={() => open1(a)}>{$t(plain(r.o) ? 'xfer.cfg_default' : 'xfer.cfg_own')} <Cog size={14} /></button></td>
				<td>{#if a.exists === 'account'}<select bind:value={r.over} onchange={() => (r.on = true)} aria-label={$t('xfer.over_col')}>{#each OVER as v}<option value={v}>{$t('xfer.over_' + v)}</option>{/each}</select>{/if}</td></tr>
			{#if open === a.username}<tr class="d"><td colspan="2"></td><td colspan="7"><div class="pn">
				<section><h3>{$t('xfer.details')}</h3><dl><dt>{$t('xfer.package')}</dt><dd>{a.plan || '—'}</dd><dt>{$t('xfer.ip')}</dt><dd>{a.ip || '—'}</dd><dt>{$t('xfer.other_domains')}</dt><dd>{a.domains?.length ? a.domains.join(', ') : '—'}</dd></dl></section>
				<section><h3>{$t('xfer.what')}</h3><p>{$t('xfer.what_h')}</p><XferOptions bind:o={r.o} remote /></section>
				{#if a.exists === 'account'}<section><h3>{$t('xfer.over_col')}</h3><select bind:value={r.over} onchange={() => (r.on = true)} aria-label={$t('xfer.over_col')}>{#each OVER as v}<option value={v}>{$t('xfer.over_' + v)}</option>{/each}</select><p><b>{$t('xfer.over_merge')}:</b> {$t('xfer.over_merge_h')}</p><p><b>{$t('xfer.over_yes')}:</b> {$t('xfer.over_h')}</p></section>{/if}
				<section><h3>{$t('xfer.live')}</h3><XferSwitch bind:on={r.o.live} label={$t('xfer.live')} /><p>{$t('xfer.live_h')}</p></section>
				<section><h3>{$t('xfer.zone')}</h3><XferSwitch bind:on={() => !r.o.skip_dns, (v) => (r.o.skip_dns = !v)} label={$t('xfer.zone')} /><p>{$t('xfer.zone_h')}</p>{#if !r.o.skip_dns}<ARecords bind:value={r.o.a_records} />{/if}</section>
				<section class="two"><div><h3>{$t('xfer.this_acc')}</h3><button class="btn primary" onclick={() => { r.on = true; open = ''; }}>{$t('xfer.apply')}</button> <button class="btn" onclick={() => { r.o = fresh(); r.over = 'no'; }}>{$t('xfer.reset')}</button></div>
				<div><h3>{$t('xfer.other_acc')}</h3><button class="btn" disabled={!sel.some((x) => x.username !== a.username)} onclick={() => toOthers(a)}>{$t('xfer.apply_others', { n: sel.filter((x) => x.username !== a.username).length })}</button> <span role="status">{told}</span></div></section>
			</div></td></tr>{/if}
		{:else}<tr><td colspan="9" class="empty">{$t('xfer.no_accounts')}</td></tr>{/each}</tbody></table></div>
{:else if tab === 'packages'}
	<div class="bar"><div class="ig s"><input type="search" bind:value={pq} placeholder={$t('common.search')} aria-label={$t('common.search')} /><span class="mg" aria-hidden="true"><Search size={15} /></span></div><PageNums tbl={P} /></div>
	<div class="cnt"><span class="n">{$t('xfer.records', { n: P.total })}</span><span class="n g">{$t('xfer.selected', { n: psel.length })}</span></div>
	<table class="lt"><thead><tr><th class="c"></th><SortTh tbl={P} key="name" label={$t('xfer.pkg_name')} /><SortTh tbl={P} key="features" label={$t('xfer.pkg_features')} /></tr></thead><tbody>
		<tr class="allrow"><td class="c"><input type="checkbox" checked={P.page.length > 0 && P.page.every((p) => p.exists || psel.includes(p.name))} onchange={(e) => { const l = P.page.filter((p) => !p.exists).map((p) => p.name); psel = e.currentTarget.checked ? [...new Set([...psel, ...l])] : psel.filter((n) => !l.includes(n)); }} aria-label={$t('xfer.sel_page')} /></td><td colspan="2"></td></tr>
		{#each P.page as p (p.name)}<tr><td class="c"><input type="checkbox" bind:group={psel} value={p.name} disabled={p.exists} aria-label={p.name} /></td><td>{p.name}{#if p.exists}<small>{$t('xfer.pkg_here')}</small>{/if}</td><td>{p.features}</td></tr>
		{:else}<tr><td colspan="3" class="empty">{$t('xfer.no_packages')}</td></tr>{/each}</tbody></table>
{:else}
	<div class="callout box">{$t('xfer.cfg_text')}</div>
	<table class="lt"><thead><tr><th class="c"></th><th>{$t('xfer.cfg_name')}</th><th>{$t('xfer.analysis')}</th></tr></thead><tbody>
		{#each d.configs as c (c.id)}<tr><td class="c"><input type="checkbox" bind:group={csel} value={c.id} disabled={!c.new} aria-label={$t('xfer.cfg_' + c.id)} /></td><td><b>{$t('xfer.cfg_' + c.id)}</b></td><td>{$t('xfer.cfg_' + c.id + '_local', { v: c.local || '—' })}<br />{$t('xfer.cfg_' + c.id + '_remote', { v: c.remote || '—' })}<br />{$t('xfer.cfg_' + c.id + '_new', { n: c.new })}</td></tr>
		{:else}<tr><td colspan="3" class="empty">{$t('xfer.no_configs')}</td></tr>{/each}</tbody></table>
{/if}
{#if !none}<div class="callout info sumbox"><p>{$t('xfer.will_copy')}</p><ul>{#if sel.length}<li>{$t('xfer.n_accounts', { n: sel.length })}</li>{/if}{#if psel.length}<li>{$t('xfer.n_packages', { n: psel.length })}</li>{/if}{#if csel.length}<li>{$t('xfer.n_configs', { n: csel.length })}</li>{/if}</ul>{#if live}<p>{$t('xfer.live_sum', { n: live })}</p>{/if}</div>{/if}
<p class="go"><button class="btn primary" disabled={none || busy} aria-busy={busy} onclick={copy}>{$t('xfer.copy_btn')}</button></p>
{/if}

<style>
	.src { display: grid; gap: 8px; justify-items: start; } .src .btn { margin-top: 8px; display: inline-flex; gap: 5px; align-items: center; } .box { border: 1px solid #f0c040; padding: 11px 14px; } .go { margin-top: 28px; }
	.bar { display: flex; gap: 14px; flex-wrap: wrap; align-items: center; } .s { width: 420px; max-width: 100%; display: flex; } .s input { flex: 1; min-width: 0; } .mg { display: inline-flex; align-items: center; padding: 0 10px; border: 1px solid var(--border-strong); border-left: 0; } .s select { width: auto; border-left: 0; }
	.cnt { display: flex; gap: 4px; margin: 4px 0 8px; } .n { background: #428bca; color: #fff; font-weight: 700; font-size: 11px; padding: 2px 6px; border-radius: 3px; } .n.g { background: #449d44; }
	.sumbox { margin-top: 24px; } .sumbox p { margin: 0 0 6px; } .sumbox ul { margin: 0 0 6px; padding-left: 22px; }
	.pn { display: grid; gap: 18px; padding: 8px 0 12px; max-width: 620px; } .pn h3 { font-size: 15px; font-weight: 600; margin: 0 0 8px; } .pn p { margin: 6px 0; font-size: 13px; color: var(--text-2); } .two { display: flex; gap: 40px; flex-wrap: wrap; border-top: 1px solid var(--border); padding-top: 14px; }
	.bulk { display: flex; gap: 6px; margin-bottom: 14px; } .bulk select { width: auto; } .scroll { overflow-x: auto; } .c { width: 30px; text-align: center; padding-left: 8px !important; padding-right: 4px !important; } small { display: block; font-size: 12px; color: var(--text-2); } small.w { color: var(--amber-text); }
	.u { width: 190px; max-width: 100%; } .nw { white-space: nowrap; } td select { min-width: 190px; } td:nth-child(3) { min-width: 170px; } .cf { display: inline-flex; gap: 4px; align-items: center; } .iconbtn.on :global(svg) { transform: rotate(90deg); } .d td { background: var(--card-2); } dl { display: grid; grid-template-columns: max-content 1fr; gap: 4px 18px; margin: 0; font-size: 13.5px; } dt { font-weight: 600; } dd { margin: 0; } .allrow td { background: var(--card-2); }
</style>
