<script>
	import { u } from '$lib/nav.js';
	// List Accounts: search box, numbered pager, one row per account, and an inline panel
	// (+ / −) with the account's actions. Every list operation runs on the server.
	import { onDestroy } from 'svelte';
	import { ListChecks, Plus, Minus, X, ArrowUp, ArrowDown, CircleHelp, Loader2 } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { session, toast } from '$lib/stores.js';
	import { showErr, showWarnings, errText, ok, qs } from '$lib/util.js';
	import { passwordProblem } from '$lib/validate.js';
	import { fromApi, toApi } from '$lib/limits.js';
	import { waitJob } from '$lib/jobs.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import Logo from '$lib/components/Logo.svelte';
	import Modal from '$lib/components/Modal.svelte';
	import LimitInput from '$lib/components/LimitInput.svelte';

	const BY = ['user_domain', 'domain', 'username', 'owner', 'package', 'ip'];
	const MAX = 1000; // rows per request
	let isAdmin = $derived($session?.user?.role === 'admin');
	const role = qs('role') === 'reseller' ? 'reseller' : '';
	const action = ['suspend', 'terminate', 'password'].includes(qs('action')) ? qs('action') : '';

	let form = $state({ q: qs('q') || '', by: BY.includes(qs('by')) ? qs('by') : 'user_domain', status: qs('status') === 'suspended' ? 'suspended' : '' });
	let used = $state({ q: '', by: 'user_domain', status: '' }); // the search on screen
	let sort = $state({ key: 'domain', dir: 'asc' });
	const per = $session?.ui?.accounts_per_page ?? 30; // 0: all (Tweak Settings)
	let size = $state(per || 30);
	let sizeInput = $state(per || 30);
	let page = $state(1);
	let all = $state(per === 0);
	let rows = $state([]);
	let total = $state(0);
	let loading = $state(true);
	let openId = $state(null);
	let p = $state({}); // inputs of the open panel
	let busy = $state(false);
	let jobs = $state({}); // account id -> what is running
	let alive = true;
	onDestroy(() => { alive = false; clearTimeout(poll); });

	let pages = $derived(all ? 1 : Math.max(1, Math.ceil(total / size)));
	// 1 2 3 4 5 6 … 17, moving with the current page
	let pageList = $derived.by(() => {
		if (pages <= 8) return Array.from({ length: pages }, (_, i) => i + 1);
		const from = Math.max(1, Math.min(page - 2, pages - 6));
		const out = Array.from({ length: 6 }, (_, i) => from + i).filter((n) => n < pages);
		if (from > 1) out.unshift(...(from > 2 ? [1, 0] : [1]));
		if (out[out.length - 1] < pages - 1) out.push(-1);
		out.push(pages);
		return out;
	});

	let poll, seq = 0;
	function params(limit, offset) {
		const s = new URLSearchParams({ limit: String(limit), offset: String(offset), sort: sort.key, dir: sort.dir, by: used.by });
		if (used.q) s.set('q', used.q);
		if (used.status) s.set('status', used.status);
		if (role) s.set('role', role);
		return s;
	}
	async function fetchAll() {
		let out = [], tot = 0;
		do {
			const r = await api.page('/admin/accounts?' + params(MAX, out.length));
			tot = r.total ?? 0;
			if (!r.data?.length) break;
			out = out.concat(r.data);
		} while (out.length < tot);
		return { data: out, total: tot };
	}
	async function load() {
		const n = ++seq;
		clearTimeout(poll);
		try {
			const r = all ? await fetchAll() : await api.page('/admin/accounts?' + params(size, (page - 1) * size));
			if (n !== seq || !alive) return;
			rows = r.data ?? [];
			total = r.total ?? rows.length;
			if (!rows.length && page > 1) { page = pages; return load(); }
			// disk usage is measured in the background; running moves change the row
			const waiting = rows.some((a) => a.busy) || (tries < 6 && rows.some((a) => a.system_user && a.disk_bytes < 0));
			if (waiting) { tries++; poll = setTimeout(load, 5000); }
		} catch (e) { if (n === seq) showErr(e); }
		loading = false;
	}
	let tries = 0;
	function apply(e) {
		e?.preventDefault();
		used = { q: form.q.trim(), by: form.by, status: form.status };
		page = 1; openId = null; tries = 0;
		load();
	}
	apply();
	function go(n) { all = false; page = Math.max(1, Math.min(n, Math.max(1, Math.ceil(total / size)))); openId = null; load(); }
	function showAll() { all = true; page = 1; openId = null; load(); }
	function setSize() {
		const n = Math.round(Number(sizeInput));
		sizeInput = size = Number.isFinite(n) ? Math.min(MAX, Math.max(1, n)) : size;
		go(1);
	}
	function sortBy(key) { sort = { key, dir: sort.key === key && sort.dir === 'asc' ? 'desc' : 'asc' }; page = 1; load(); }

	const pad = (n) => String(n).padStart(2, '0');
	function stamp(sec) {
		if (!sec) return '';
		const d = new Date(sec * 1000);
		return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
	}
	const mb = (b) => (b < 0 ? '…' : Math.round(b / 1048576) + ' MB');
	const part = (h) => (h || '').replace(/^\//, '');

	// ---- inline panel ----
	function toggle(a) {
		if (openId === a.id) { openId = null; return; }
		openId = a.id;
		p = { password: '', email: a.email ?? '', reason: a.suspend_reason ?? '', lock: !!a.suspend_locked };
	}
	async function act(fn, key, prm) {
		if (busy) return false;
		busy = true;
		let done = false;
		try { const r = await fn(); showWarnings(r); ok(key, prm); done = true; await load(); } catch (e) { showErr(e); }
		busy = false;
		return done;
	}
	async function changePassword(e, a) {
		e.preventDefault();
		const bad = passwordProblem(p.password);
		if (!p.password || bad) { toast($t(bad || 'common.password_rules'), 'error', 6000); return; }
		if (await act(() => api.post(`/admin/accounts/${a.id}/password`, { password: p.password }), 'acc.password_changed', { user: a.username })) p.password = '';
	}
	function changeEmail(e, a) {
		e.preventDefault();
		act(() => api.put(`/admin/accounts/${a.id}/modify`, { email: p.email.trim() }), 'acc.email_changed', { user: a.username });
	}
	function suspend(e, a) {
		e.preventDefault();
		act(() => api.post(`/admin/accounts/${a.id}/suspend`, { reason: p.reason.trim(), lock: p.lock }), 'acc.suspended_ok', { user: a.username });
	}
	function unsuspend(e, a) {
		e.preventDefault();
		act(() => api.post(`/admin/accounts/${a.id}/unsuspend`), 'acc.unsuspended', { user: a.username });
	}
	async function loginAs(a) {
		// opened before the request: browsers block windows opened later
		const w = window.open('about:blank', '_blank');
		try {
			const r = await api.post(`/admin/accounts/${a.id}/login`);
			if (w) { w.opener = null; w.location.replace(r.url); } else location.assign(r.url);
		} catch (e) { w?.close(); showErr(e); }
	}

	// ---- action dialogs ----
	let dlg = $state(null);
	let dlgOpen = $state(false);
	async function open(kind, a) {
		const d = { kind, a, loading: false };
		dlg = d; dlgOpen = true;
		try {
			if (kind === 'partition') { dlg.loading = true; const r = await api.get('/admin/partitions'); dlg.parts = r.partitions ?? []; }
			if (kind === 'ip') {
				dlg.loading = true;
				const r = await api.get('/admin/ips');
				const taken = new Map((r.assignments ?? []).map((x) => [x.ip, x.user_id]));
				const ips = (r.interfaces ?? []).flatMap((i) => (i.addrs ?? []).map((x) => x.ip)).filter((x) => /^\d+\.\d+\.\d+\.\d+$/.test(x) && !x.startsWith('127.') && x !== r.server_ip);
				dlg.shared = r.server_ip;
				dlg.ips = [...new Set(ips)].filter((x) => !taken.has(x) || taken.get(x) === a.id);
				dlg.ip = a.dedicated_ip ? a.ip : '';
			}
			if (kind === 'plan') {
				dlg.loading = true;
				const l = await api.get('/admin/packages');
				dlg.pkgs = isAdmin ? l : l.filter((x) => x.owner_id === $session?.user?.id);
				dlg.package_id = a.package_id;
			}
			if (kind === 'quota') dlg.quota = fromApi(a.quota_mb, 1024);
			if (kind === 'terminate') dlg.confirm = '';
		} catch (e) { showErr(e); dlgOpen = false; }
		if (dlg) dlg.loading = false;
	}
	async function movePartition(to) {
		const a = dlg.a;
		busy = true;
		try {
			const r = await api.post(`/admin/accounts/${a.id}/move`, { partition: to });
			dlgOpen = false;
			track(a, r.job_id, to);
			load();
		} catch (e) { showErr(e); }
		busy = false;
	}
	async function track(a, id, to) {
		jobs[a.id] = true;
		try {
			const j = await waitJob(id, { alive: () => alive });
			if (j?.status === 'succeeded') {
				toast($t('acc.moved', { user: a.username, to }), 'ok', 8000);
				showWarnings({ warnings: (j.result?.warnings ?? []).map((code) => ({ code, detail: a.username })) });
			} else if (j) toast($t('acc.move_failed', { user: a.username, error: errText({ code: String(j.error || 'internal_error').split(':')[0].trim() }) }), 'error', 12000);
		} catch (e) { showErr(e); }
		delete jobs[a.id];
		if (alive) load();
	}
	async function submit(e) {
		e.preventDefault();
		const a = dlg.a, user = a.username;
		let done = false;
		if (dlg.kind === 'ip') done = await act(() => api.put(`/admin/accounts/${a.id}/ip`, { ip: dlg.ip }), 'acc.ip_changed', { user });
		if (dlg.kind === 'plan') done = await act(() => api.put(`/admin/accounts/${a.id}/package`, { package_id: Number(dlg.package_id) }), 'acc.plan_changed', { user });
		if (dlg.kind === 'quota') done = await act(() => api.put(`/admin/accounts/${a.id}/modify`, { limits: { disk_mb: toApi(dlg.quota) } }), 'acc.quota_changed', { user });
		if (dlg.kind === 'terminate') {
			if (dlg.confirm.trim() !== user) return;
			done = await act(() => api.del('/admin/accounts/' + a.id), 'acc.terminated', { user });
			if (done) openId = null;
		}
		if (done) dlgOpen = false;
	}

	async function csv() {
		try {
			const { data } = await fetchAll();
			// a leading = + - @ would run as a formula in a spreadsheet
			const esc = (v) => '"' + String(v ?? '').replace(/^([=+\-@\t\r])/, "'$1").replace(/"/g, '""') + '"';
			const head = ['domain', 'ip', 'username', 'role', 'email', 'created', 'partition', 'quota_mb', 'disk_used_mb', 'package', 'theme', 'owner', 'suspended', 'reason'];
			const body = data.map((a) => [a.primary_domain, a.ip, a.username, a.role, a.email, stamp(a.created_at), part(a.partition), a.quota_mb < 0 ? 'unlimited' : a.quota_mb,
				a.disk_bytes < 0 ? '' : Math.round(a.disk_bytes / 1048576), a.package_name, a.theme, a.owner_name, a.status === 'suspended' ? stamp(a.suspended_at) || 'yes' : '', a.suspend_reason].map(esc).join(','));
			const url = URL.createObjectURL(new Blob([[head.join(','), ...body].join('\r\n') + '\r\n'], { type: 'text/csv' }));
			const el = document.createElement('a');
			el.href = url; el.download = 'accounts.csv'; el.click();
			setTimeout(() => URL.revokeObjectURL(url), 1000);
		} catch (e) { showErr(e); }
	}

	// ---- horizontal scroll: a second scrollbar that stays at the bottom of the window ----
	let wrap = $state(), bar = $state();
	let tableW = $state(0), wrapW = $state(0);
	const sync = (from, to) => { if (from && to && Math.abs(from.scrollLeft - to.scrollLeft) > 1) to.scrollLeft = from.scrollLeft; };

	const COLS = [['domain', 'domain'], [null, 'quick'], ['ip', 'ip'], ['username', 'username'], ['email', 'contact'], ['created', 'setup'], ['partition', 'partition'],
		['quota', 'quota'], ['disk', 'disk_used'], ['package', 'package'], ['theme', 'theme'], ['owner', 'reseller_owner'], ['suspended', 'suspended']];
	const listTitle = $derived(role && isAdmin ? $t('tools.list_resellers') : used.status === 'suspended' && qs('status') ? $t('tools.list_suspended') : $t('acc.title'));
</script>

<PageHead title={listTitle} icon={ListChecks} crumbsBelow
	crumbs={{ label: $t('shell.breadcrumbs'), items: [{ href: '/', text: $t('nav.home') }, { text: $t(role && isAdmin ? 'groups.resellers' : 'groups.account_info') }] }} />

<p class="new"><a class="btn primary" href={u(role && isAdmin ? '/accounts/new?role=reseller' : '/accounts/new')}>{role && isAdmin ? $t('tools.create_reseller') : $t('tools.create_account')}</a></p>

{#if action}<div class="alert info" role="status">{$t('acc.pick_' + action)}</div>{/if}

<form class="find" onsubmit={apply}>
	<div class="fr"><label class="k" for="acc-q">{$t('acc.search_for')}</label>
		<div class="v"><input id="acc-q" type="search" bind:value={form.q} maxlength="253" autocapitalize="off" spellcheck="false" /> <button class="btn primary">{$t('acc.find')}</button></div></div>
	<div class="fr" role="radiogroup" aria-labelledby="acc-by"><span class="k" id="acc-by">{$t('acc.search_by')}</span>
		<div class="v">{#each BY as b}<label class="rad"><input type="radio" name="by" value={b} bind:group={form.by} /> {$t('acc.by_' + b)}</label>{/each}</div></div>
	<div class="fr" role="radiogroup" aria-labelledby="acc-flt"><span class="k" id="acc-flt">{$t('acc.filter_by')}</span>
		<div class="v"><label class="rad"><input type="radio" name="flt" value="" bind:group={form.status} /> {$t('acc.filter_none')}</label>
			<label class="rad"><input type="radio" name="flt" value="suspended" bind:group={form.status} /> {$t('acc.suspended')}</label></div></div>
	<div class="fr"><span class="k"></span><div class="v"><button class="btn primary">{$t('acc.apply_filter')}</button></div></div>
</form>

<nav class="pg" aria-label={$t('common.pagination')}>
	<span>{$t('acc.page')}</span>
	<button type="button" class="pn" disabled={page === 1 && !all} onclick={() => go(1)}>{$t('acc.first')}</button>
	{#each pageList as n}
		{#if n < 1}<span class="dots">…</span>
		{:else}<button type="button" class="pn" class:cur={n === page && !all} aria-current={n === page && !all ? 'page' : undefined} onclick={() => go(n)}>{n}</button>{/if}
	{/each}
	<button type="button" class="pn" disabled={page === pages && !all} onclick={() => go(Math.ceil(total / size))}>{$t('acc.last')}</button>
	<button type="button" class="pn" class:cur={all} onclick={showAll}>{$t('acc.all')}</button>
	<label class="pp">{$t('acc.per_page')} <input type="number" min="1" max={MAX} bind:value={sizeInput} onchange={setSize} /></label>
	<span aria-live="polite">{$t('acc.showing', { n: rows.length, total })}</span>
	<span class="redkey">{$t('acc.red_key')}</span>
	<span class="grow"></span>
	<button type="button" class="linkbtn" onclick={csv} disabled={!total}>{$t('acc.export_csv')}</button>
</nav>

<div class="wrap" bind:this={wrap} bind:clientWidth={wrapW} onscroll={() => sync(wrap, bar)}>
	<table class="la" bind:clientWidth={tableW}>
		<thead><tr>
			<th class="tg"><span class="sr-only">{$t('acc.details')}</span></th>
			{#each COLS as [key, label]}
				<th aria-sort={key ? (sort.key === key ? (sort.dir === 'asc' ? 'ascending' : 'descending') : 'none') : undefined}>
					{#if key}<button type="button" class="sb" onclick={() => sortBy(key)}>{$t('acc.' + label)}{#if sort.key === key}{#if sort.dir === 'asc'}<ArrowUp size={12} aria-hidden="true" />{:else}<ArrowDown size={12} aria-hidden="true" />{/if}{/if}</button>
					{:else}{$t('acc.' + label)}{/if}
				</th>
			{/each}
		</tr></thead>
		<tbody>
			{#each rows as a (a.id)}
				{@const moving = a.busy || jobs[a.id]}
				<tr class:sus={a.status === 'suspended'} class:open={openId === a.id}>
					<td class="tg"><button type="button" class="pm" aria-expanded={openId === a.id} aria-label={$t(openId === a.id ? 'acc.collapse' : 'acc.expand', { user: a.username })} onclick={() => toggle(a)}>{#if openId === a.id}<Minus size={10} strokeWidth={3} />{:else}<Plus size={10} strokeWidth={3} />{/if}</button></td>
					<td class="c">{#if a.primary_domain}<a href={'http://' + a.primary_domain} target="_blank" rel="noopener noreferrer">{a.primary_domain}</a>{/if}</td>
					<td class="c"><button type="button" class="ql" disabled={!a.system_user || moving} onclick={() => loginAs(a)} title={$t('acc.login_as')} aria-label={$t('acc.login_as_named', { user: a.username })}><Logo word={false} size={24} /></button></td>
					<td class="c"><a href={'http://' + a.ip + (a.system_user ? '/~' + a.username + '/' : '')} title={$t('acc.preview')} target="_blank" rel="noopener noreferrer">{a.ip}</a></td>
					<td class="c">{a.username}{#if a.role === 'reseller'} <span class="badge teal">{$t('acc.role_reseller')}</span>{/if}</td>
					<td class="c">{#if a.email}<a href={'mailto:' + a.email}>{a.email}</a>{/if}</td>
					<td class="c">{stamp(a.created_at)}</td>
					<td class="c">{#if moving}<span class="mv" role="status"><Loader2 size={13} class="spin" /> {$t('acc.working')}</span>{:else}{part(a.partition)}{/if}</td>
					<td class="r">{a.quota_mb < 0 ? $t('acc.unlimited') : a.quota_mb + ' MB'}</td>
					<td class="r" title={a.disk_at ? $t('acc.measured', { at: $fmt.date(a.disk_at) }) : $t('acc.measuring')}>{mb(a.disk_bytes)}</td>
					<td class="c pk"><a href={u('/packages')}>{a.package_name}</a></td>
					<td class="c">{a.theme}</td>
					<td class="c">{a.owner_name}</td>
					<td class="c sd" title={a.suspend_reason}>{a.status === 'suspended' ? stamp(a.suspended_at) || $t('acc.suspended') : ''}</td>
				</tr>
				{#if openId === a.id}
					<tr class="panelrow"><td colspan={COLS.length + 1}>
						<div class="panel" style:width={wrapW ? Math.min(wrapW, tableW) - 2 + 'px' : undefined}>
							<button type="button" class="x" onclick={() => (openId = null)} aria-label={$t('common.close')}><X size={12} strokeWidth={3} /></button>
							{#if moving}<p class="alert info" role="status">{$t('acc.busy_note')}</p>{/if}
							<div class="cols">
								<form onsubmit={(e) => changePassword(e, a)}>
									<label for="p-pw">{$t('acc.change_password')}</label>
									<div class="ln"><input id="p-pw" type="password" autocomplete="new-password" bind:value={p.password} maxlength="256" /><button class="btn primary" disabled={busy || moving}>{$t('acc.change')}</button></div>
								</form>
								<form onsubmit={(e) => changeEmail(e, a)}>
									<label for="p-em">{$t('acc.change_contact')}</label>
									<div class="ln"><input id="p-em" type="email" bind:value={p.email} maxlength="254" /><button class="btn primary" disabled={busy || moving}>{$t('acc.change')}</button></div>
								</form>
								{#if a.status === 'suspended'}
									<form onsubmit={(e) => unsuspend(e, a)}>
										<b class="lb">{$t('acc.unsuspend_account')}</b>
										<p class="why">{$t('acc.reason')}: {a.suspend_reason || '—'}</p>
										{#if a.suspend_locked && !isAdmin}<p class="why">{$t('acc.locked_note')}</p>
										{:else}<button class="btn primary" disabled={busy || moving}>{$t('acc.unsuspend')}</button>{#if a.suspend_locked} <span class="badge red">{$t('acc.locked')}</span>{/if}{/if}
									</form>
								{:else}
									<form onsubmit={(e) => suspend(e, a)}>
										<label for="p-re">{$t('acc.suspend_account')}</label>
										<div class="ln"><input id="p-re" bind:value={p.reason} placeholder={$t('acc.reason')} maxlength="500" /><button class="btn primary" disabled={busy || moving}>{$t('acc.suspend')}</button></div>
										{#if isAdmin}<label class="chk"><input type="checkbox" bind:checked={p.lock} /> {$t('acc.prevent')} <span title={$t('acc.prevent_help')}><CircleHelp size={14} aria-hidden="true" /><span class="sr-only">{$t('acc.prevent_help')}</span></span></label>{/if}
									</form>
								{/if}
							</div>
							<div class="acts">
								<b class="lb">{$t('acc.actions')}</b>
								<div class="btns">
									{#if isAdmin}
										<button type="button" class="btn primary" disabled={moving || !a.system_user} onclick={() => open('ip', a)}>{$t('acc.a_ip')}</button>
										<button type="button" class="btn primary" disabled={moving || !a.system_user} onclick={() => open('partition', a)}>{$t('acc.a_partition')}</button>
									{/if}
									<button type="button" class="btn primary" disabled={moving} onclick={() => open('quota', a)}>{$t('acc.a_quota')}</button>
									<button type="button" class="btn primary" disabled={moving} onclick={() => open('plan', a)}>{$t('acc.a_plan')}</button>
									{#if moving}<button type="button" class="btn primary" disabled>{$t('acc.a_modify')}</button>{:else}<a class="btn primary" href={u('/modify-account?id=' + a.id)}>{$t('acc.a_modify')}</a>{/if}
									<button type="button" class="btn primary" disabled={moving} onclick={() => open('terminate', a)}>{$t('acc.a_terminate')}</button>
								</div>
							</div>
						</div>
					</td></tr>
				{/if}
			{:else}<tr><td colspan={COLS.length + 1} class="empty">{loading ? $t('common.loading') : $t('acc.no_match')}</td></tr>{/each}
		</tbody>
	</table>
</div>
{#if tableW > wrapW + 1}
	<div class="hbar" bind:this={bar} onscroll={() => sync(bar, wrap)} aria-hidden="true"><div style:width={tableW + 'px'}></div></div>
{/if}

<Modal bind:open={dlgOpen} title={dlg ? $t('acc.a_' + dlg.kind) + ' — ' + dlg.a.username : ''}>
	{#if dlg?.loading}<p class="muted">{$t('common.loading')}</p>
	{:else if dlg}
		{#if dlg.kind === 'partition'}
			<p>{$t('acc.partition_now', { dir: dlg.a.partition })}</p>
			<ul class="parts">
				{#each dlg.parts ?? [] as x}
					<li><b>{x.path}</b> <span class="muted small grow">{$t('acc.partition_free', { free: $fmt.bytes(x.free_bytes), total: $fmt.bytes(x.total_bytes) })}{#if !x.quota} · {$t('acc.partition_noquota')}{/if}</span>
						{#if x.path === dlg.a.partition}<span class="badge">{$t('acc.partition_current')}</span>
						{:else}<button type="button" class="btn primary sm" disabled={busy || x.free_bytes <= dlg.a.disk_bytes} onclick={() => movePartition(x.path)}>{$t('acc.move_here', { dir: x.path })}</button>{/if}</li>
				{/each}
			</ul>
			<p class="muted small">{(dlg.parts ?? []).length > 1 ? $t('acc.move_help') : $t('acc.partition_only')}</p>
		{:else}
			<form id="accdlg" onsubmit={submit}>
				{#if dlg.kind === 'ip'}
					<label class="field"><span>{$t('acc.ip')}</span><select bind:value={dlg.ip}><option value="">{$t('acc.ip_shared', { ip: dlg.shared })}</option>{#each dlg.ips ?? [] as x}<option value={x}>{x}</option>{/each}</select></label>
					<p class="muted small">{$t('acc.ip_help')}</p>
				{:else if dlg.kind === 'plan'}
					<label class="field"><span>{$t('acc.package')}</span><select bind:value={dlg.package_id}>{#each dlg.pkgs ?? [] as x}<option value={x.id}>{x.name}</option>{/each}</select></label>
					<p class="muted small">{$t('acc.plan_help')}</p>
				{:else if dlg.kind === 'quota'}
					<LimitInput id="q-mb" label={$t('acc.quota')} unit="MB" min={1} bind:value={dlg.quota} allowUnlimited={isAdmin} />
				{:else}
					<p class="alert error">{$t('acc.confirm_terminate', { user: dlg.a.username, domain: dlg.a.primary_domain })}</p>
					<label class="field"><span>{$t('acc.type_user', { user: dlg.a.username })}</span><input bind:value={dlg.confirm} autocomplete="off" autocapitalize="off" spellcheck="false" /></label>
				{/if}
			</form>
		{/if}
	{/if}
	{#snippet footer()}<button class="btn" onclick={() => (dlgOpen = false)}>{$t('common.cancel')}</button>{#if dlg && dlg.kind !== 'partition'}<button class="btn {dlg.kind === 'terminate' ? 'danger' : 'primary'}" form="accdlg" disabled={busy || dlg.loading || (dlg.kind === 'terminate' && dlg.confirm?.trim() !== dlg.a.username)}>{$t(dlg.kind === 'terminate' ? 'acc.terminate' : 'acc.change')}</button>{/if}{/snippet}
</Modal>

<style>
	.new { margin: 0 0 18px; }
	.find { border: 1px solid var(--border-strong); background: var(--card-2); padding: 14px 20px 18px; max-width: 900px; margin: 0 0 22px; }
	.fr { display: flex; gap: 22px; align-items: center; padding: 7px 0; }
	.k { width: 100px; flex: none; text-align: right; font-weight: 700; }
	.v { display: flex; flex-wrap: wrap; gap: 6px 14px; align-items: center; min-width: 0; }
	.v input[type='search'] { width: 190px; }
	.rad { display: inline-flex; align-items: center; gap: 6px; white-space: nowrap; margin: 0; }
	.pg { display: flex; flex-wrap: wrap; align-items: center; gap: 4px; margin-bottom: 10px; }
	.pn { border: 1px solid var(--border); background: var(--card); color: var(--link); font: inherit; min-width: 22px; padding: 2px 6px; cursor: pointer; }
	.pn:disabled { color: var(--muted); cursor: default; opacity: 0.7; }
	.pn.cur { background: var(--primary); border-color: var(--primary); color: var(--primary-text); }
	.dots { padding: 0 3px; }
	.pp { display: inline-flex; align-items: center; gap: 5px; margin: 0 12px 0 6px; }
	.pp input { width: 68px; padding: 3px 6px; }
	.redkey { background: var(--sus); padding: 1px 4px; }
	:global(:root) { --sus: #f8c9d0; }
	:global(:root[data-theme='dark']) { --sus: #5a2029; }
	.wrap { overflow-x: auto; scrollbar-width: none; border-bottom: 1px solid var(--border-strong); }
	.wrap::-webkit-scrollbar { display: none; }
	.hbar { position: sticky; bottom: 0; z-index: 5; overflow-x: scroll; overflow-y: hidden; background: var(--bg); }
	.hbar div { height: 1px; }
	/* always visible, also where the system hides scrollbars */
	.hbar::-webkit-scrollbar { height: 13px; }
	.hbar::-webkit-scrollbar-track { background: var(--card-2); }
	.hbar::-webkit-scrollbar-thumb { background: var(--muted); border-radius: 7px; border: 3px solid var(--card-2); }
	.la { border-collapse: collapse; min-width: 100%; width: max-content; background: var(--card); font-size: 13.5px; }
	.la th { background: var(--card-2); border: 1px solid var(--border-strong); padding: 8px 10px; text-align: center; font-weight: 700; white-space: nowrap; }
	.la td { border: 1px solid var(--border); padding: 5px 9px; vertical-align: middle; white-space: nowrap; }
	.la tbody tr:nth-child(even) > td { background: color-mix(in srgb, var(--card-2) 60%, var(--card)); }
	.la tbody tr.sus > td { background: var(--sus); }
	.la .c { text-align: center; }
	.la .r { text-align: right; }
	.la .pk { white-space: normal; min-width: 130px; max-width: 190px; }
	.la .sd { white-space: normal; min-width: 90px; max-width: 150px; }
	.tg { width: 26px; text-align: center !important; padding: 0 6px !important; }
	.sb { background: none; border: 0; padding: 0; font: inherit; color: inherit; cursor: pointer; display: inline-flex; align-items: center; gap: 5px; }
	.pm { width: 14px; height: 14px; padding: 0; border: 1px solid var(--muted); background: var(--card); color: var(--text); display: inline-grid; place-items: center; cursor: pointer; position: relative; }
	.pm::after { content: ''; position: absolute; inset: -9px; }
	.ql { background: none; border: 0; padding: 2px; cursor: pointer; display: inline-grid; place-items: center; border-radius: 6px; }
	.ql:hover:not(:disabled) { outline: 2px solid var(--link); }
	.ql:disabled { opacity: 0.4; cursor: default; }
	.mv { display: inline-flex; gap: 5px; align-items: center; }
	.la .panelrow > td { padding: 0; white-space: normal; background: var(--card-2) !important; border: 2px solid var(--border-strong); }
	.panel { position: sticky; left: 0; padding: 12px 14px 14px; box-sizing: border-box; }
	.x { position: absolute; top: 8px; right: 10px; width: 20px; height: 20px; border-radius: 50%; border: 0; background: var(--muted); color: var(--card); display: grid; place-items: center; cursor: pointer; padding: 0; }
	.cols { display: flex; flex-wrap: wrap; gap: 14px 0; padding-right: 26px; }
	.cols form { padding: 0 16px; border-left: 1px solid var(--border-strong); min-height: 78px; }
	.cols form:first-child { padding-left: 0; border-left: 0; }
	.cols form > label:first-child, .lb { display: block; font-weight: 700; margin-bottom: 6px; }
	.ln { display: flex; gap: 5px; }
	.ln input { width: 150px; }
	.chk { display: flex; align-items: center; gap: 6px; margin: 8px 0 0; }
	.why { margin: 0 0 6px; max-width: 360px; overflow-wrap: anywhere; }
	.acts { border-top: 1px solid var(--border); margin-top: 12px; padding-top: 10px; }
	.btns { display: flex; flex-wrap: wrap; gap: 5px; }
	.parts { list-style: none; padding: 0; margin: 0 0 10px; }
	.parts li { display: flex; align-items: center; gap: 10px; padding: 9px 0; border-bottom: 1px solid var(--border); }
	@media (max-width: 640px) {
		.fr { flex-direction: column; align-items: flex-start; gap: 5px; }
		.k { width: auto; text-align: left; }
		.cols form { border-left: 0; padding: 0; width: 100%; min-height: 0; }
		.ln input { width: auto; flex: 1; min-width: 0; }
	}
</style>
