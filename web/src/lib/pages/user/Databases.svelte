<script>
	// Manage My Databases (and PostgreSQL Databases, with pg): create, check and repair, the lists, users, privileges; and the Database Wizard.
	import { Trash2, Pencil, KeyRound, ArrowDown, ArrowUp, CircleArrowLeft, CheckCircle2, XCircle } from '@lucide/svelte';
	import { tick } from 'svelte';
	import { api } from '$lib/api.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, ok, ask, qs, errText } from '$lib/util.js';
	import { TableState } from '$lib/table.svelte.js';
	import { dbUserMax, dbNameMax, dbUserSuffixProblem } from '$lib/validate.js';
	import { customValidity, maxLen } from '$lib/a11y.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import PageKeys from '$lib/components/PageKeys.svelte';
	import Modal from '$lib/components/Modal.svelte';
	import PasswordPair from '$lib/components/PasswordPair.svelte';

	let { pg = false } = $props();
	const DB = pg ? '/user/postgresql' : '/user/databases', US = pg ? DB + '/users' : '/user/db-users', GR = pg ? DB + '/grants' : '/user/db-grants';
	const PRIVS = ['ALTER', 'ALTER ROUTINE', 'CREATE', 'CREATE ROUTINE', 'CREATE TEMPORARY TABLES', 'CREATE VIEW', 'DELETE', 'DROP', 'EVENT', 'EXECUTE', 'INDEX', 'INSERT', 'LOCK TABLES', 'REFERENCES', 'SELECT', 'SHOW VIEW', 'TRIGGER', 'UPDATE'];
	const wizard = qs('wizard') === '1';
	let data = $state(null);
	let view = $state(wizard ? 'wizard' : 'main'); // main | privs | result | wizard
	let name = $state(''), user = $state(''), pw = $state('');
	let chk = $state(''), rep = $state(''), add = $state({ user: '', db: '' });
	let typed = $state(''), search = $state(''), busy = $state(''); // busy names the button that is working
	let p = $state({ db: null, user: null, set: [], had: [] }), result = $state(null);
	let ren = $state({ open: false, kind: '', id: 0, old: '', name: '' }), pwd = $state({ open: false, id: 0, name: '', pw: '' });
	let wiz = $state({ step: 1, db: '', user: '', pw: '', set: [] }), wizErr = $state(null);
	let pre = $derived(data?.prefix ?? ''), nMax = $derived(pg ? 63 - pre.length : dbNameMax(pre)), uMax = $derived(pg ? nMax : dbUserMax(pre));
	const missing = $derived(pg && data?.status && data.status.status !== 'ok');
	const suffix = (x) => (pg ? '' : dbUserSuffixProblem(x));

	async function load() {
		try {
			data = await api.get(DB);
			const d = data.databases, us = data.users;
			for (const [o, k, l] of [[add, 'db', d], [add, 'user', us]]) if (!l.some((x) => x.id === o[k])) o[k] = l[0]?.id ?? '';
			if (!d.some((x) => x.id === chk)) chk = d[0]?.id ?? ''; if (!d.some((x) => x.id === rep)) rep = d[0]?.id ?? '';
		} catch (e) { data ??= { databases: [], users: [], prefix: '' }; showErr(e); }
	}
	load();
	const tbl = new TableState(() => (data?.databases ?? []).filter((d) => d.name.toLowerCase().includes(search)), { key: 'name', size: 10 });
	async function run(what, fn) { if (busy) return; busy = what; try { await fn(); } catch (e) { showErr(e); } busy = ''; }
	const createDB = (e) => { e.preventDefault(); run('db', async () => { const r = await api.post(DB, { name }); ok('db.created', { name: r.name }); name = ''; await load(); }); };
	const createUser = (e) => { e.preventDefault(); run('user', async () => { const r = await api.post(US, { name: user, password: pw }); ok('db.user_created', { name: r.name }); user = pw = ''; await load(); add.user = r.id; }); };
	const check = (e, repair) => { e.preventDefault(); run(repair ? 'repair' : 'check', async () => { result = { repair, ...(await api.post(`/user/databases/${repair ? rep : chk}/${repair ? 'repair' : 'check'}`)) }; view = 'result'; scrollTo(0, 0); }); };
	function privs(db, us) {
		if (pg) return run('privs', async () => { await api.post(GR, { db_id: db.id, user_id: us.id }); ok('db.granted_to', { user: us.name, db: db.name }); await load(); });
		run('privs', async () => {
			const r = await api.get(`/user/db-grants/${db.id}/${us.id}`);
			const set = r.privileges.includes('ALL') ? [...PRIVS] : r.privileges;
			p = { db, user: us, set, had: [...set] }; view = 'privs'; scrollTo(0, 0);
		});
	}
	const addTo = (e) => { e.preventDefault(); privs(data.databases.find((x) => x.id === add.db), data.users.find((x) => x.id === add.user)); };
	const all = (s) => s.length === PRIVS.length;
	const list = (s) => (all(s) ? ['ALL'] : s);
	const savePrivs = (e) => { e.preventDefault(); if (!p.set.length) return revoke(p.db, p.user); run('save', async () => { await api.post(GR, { db_id: p.db.id, user_id: p.user.id, privileges: list(p.set) }); ok('db.granted_to', { user: p.user.name, db: p.db.name }); view = 'main'; await load(); }); };
	const revoke = (d, u) => ask('db.confirm_revoke', { user: u.name, db: d.name }) && run('rev', async () => { await api.del(`${GR}/${d.id}/${u.id}`); ok('db.revoked'); view = 'main'; await load(); });
	const delDB = (d) => ask('db.confirm_delete', { name: d.name }) && run('del', async () => { await api.del(DB + '/' + d.id); ok('common.deleted'); await load(); });
	const delUser = (u) => ask('db.confirm_delete_user', { name: u.name }) && run('del', async () => { await api.del(US + '/' + u.id); ok('common.deleted'); await load(); });
	const rename = (kind, x) => (ren = { open: true, kind, id: x.id, old: x.name, name: x.name.startsWith(pre) ? x.name.slice(pre.length) : x.name });
	const doRename = (e) => { e.preventDefault(); run('ren', async () => { const r = await api.put(`${ren.kind === 'db' ? DB : US}/${ren.id}/name`, { name: ren.name }); ok('db.renamed', { old: ren.old, name: r.name }); ren.open = false; await load(); }); };
	const setPw = (e) => { e.preventDefault(); run('pw', async () => { await api.put(`${US}/${pwd.id}/password`, { password: pwd.pw }); ok('db.pw_changed', { name: pwd.name }); pwd.open = false; }); };
	const sync = () => run('sync', async () => { const r = await api.post(DB + '/sync'); ok('dbx.pg_synced', { n: r.grants }); });
	const names = (d) => (d.users ? d.users.split(',') : []).map((n) => data.users.find((x) => x.name === n)).filter(Boolean);
	function toggle(o, x) { o.set = o.set.includes(x) ? o.set.filter((y) => y !== x) : [...o.set, x]; }

	// The wizard is all-or-nothing: one request creates the database, the user and the privileges,
	// and the server undoes the earlier steps when a later one fails.
	const STEPS = ['db.wiz_1', 'db.wiz_2', 'db.wiz_3', 'db.wiz_4'];
	async function step(n) { wiz.step = n; await tick(); scrollTo(0, 0); document.getElementById('wh')?.focus(); }
	function next(e) {
		e.preventDefault(); wizErr = null;
		if (wiz.step < 3) return step(wiz.step + 1);
		if (!pg && !wiz.set.length) { wizErr = $t('db.privs_required'); return; }
		run('wiz', async () => {
			try {
				const r = await api.post(pg ? DB + '/wizard' : '/user/db-wizard', { name: wiz.db, user: wiz.user, password: wiz.pw, privileges: list(wiz.set) });
				wiz = { step: 4, db: r.db.name, user: r.user.name, pw: '', set: [] }; ok('db.wizard_done', { db: r.db.name, user: r.user.name }); step(4); load();
			} catch (err) {
				wizErr = $t(err.code === 'rollback_incomplete' ? 'db.wizard_partial' : 'db.wizard_rolled_back') + ' ' + errText(err);
				step({ db: 1, user: 2 }[err.data?.step] ?? 3);
			}
		});
	}
</script>

{#snippet table(o)}
	<div class="pv">
		<label class="allp"><input type="checkbox" checked={all(o.set)} onchange={(e) => (o.set = e.currentTarget.checked ? [...PRIVS] : [])} /> <b>{$t('db.all_privileges')}</b></label>
		{#each PRIVS as x}<label><input type="checkbox" checked={o.set.includes(x)} onchange={() => toggle(o, x)} /> {x}</label>{/each}
	</div>
{/snippet}

<PageHead title={$t(wizard ? (pg ? 'tools.pg_wizard' : 'tools.db_wizard') : pg ? 'tools.postgresql' : 'tools.mysql_databases')} />
<div class="cl" id="top">
{#if missing}<div class="callout warn" role="status"><p>{$t(data.status.status === 'not_installed' ? 'dbx.pg_not_installed' : 'dbx.pg_unreachable')}</p></div>{/if}
{#if view === 'main'}
	<p>{$t(pg ? 'dbx.pg_desc' : 'db.lead')}</p>{#if pg && !missing && data}<p>{$t('dbx.pg_connect', { port: data.port })}</p>{/if}
	{#if data?.server?.remote}<p class="remote">{$t('db.remote_server', { host: data.server.host, port: data.server.port })}</p>{/if}
	<p class="jump"><a href="#dbusers"><ArrowDown size={13} />{$t('db.jump_users')}</a></p>
	<form onsubmit={createDB}>
		<h2 class="first">{$t('db.create_new')}</h2>
		<label for="nd"><b>{$t('db.new_db')}:</b></label>
		<div class="ig w"><span>{pre}</span><input id="nd" bind:value={name} required pattern="[a-z0-9_]+" use:maxLen={nMax} data-err="errors.invalid_db_name" autocapitalize="off" spellcheck="false" /></div>
		<button class="btn primary sh mt" disabled={!!busy} aria-busy={busy === 'db'}>{$t('db.create_db')}</button>
	</form>
	{#if !pg}
	<h2>{$t('db.modify')}</h2>
	{#each [['ck', 'db.check', false], ['rp', 'db.repair', true]] as [id, label, repair]}
		<form onsubmit={(e) => check(e, repair)}><label for={id}><b>{$t(label)}</b></label>
			<div class="row2">{#if repair}<select {id} class="w" bind:value={rep}>{#each data?.databases ?? [] as d}<option value={d.id}>{d.name}</option>{/each}</select>{:else}<select {id} class="w" bind:value={chk}>{#each data?.databases ?? [] as d}<option value={d.id}>{d.name}</option>{/each}</select>{/if}
				<button class="btn primary sh" disabled={!!busy || !data?.databases.length} aria-busy={busy === (repair ? 'repair' : 'check')}>{$t(label)}</button></div></form>
	{/each}
	{/if}
	<h2>{$t('db.current_dbs')}</h2>
	<form class="row2" role="search" onsubmit={(e) => { e.preventDefault(); search = typed.trim().toLowerCase(); tbl.reset(); }}><input type="search" class="w" bind:value={typed} placeholder={$t('common.search')} aria-label={$t('common.search')} /><button class="btn primary sh">{$t('common.go')}</button></form>
	<div class="tw"><table class="ct">
		<thead><tr><th style="width:25.500%">{$t('db.database')}</th><th style="width:13.500%">{$t('db.size')}</th><th style="width:40%">{$t('db.privileged_users')}</th><th>{$t('common.actions')}</th></tr></thead>
		<tbody>{#each tbl.page as d (d.id)}<tr><td>{d.name}</td><td>{$fmt.bytes(d.size_bytes)}</td>
			<td>{#each names(d) as x (x.id)}<div class="pu">{#if pg}{x.name}{:else}<button class="linkbtn" title={$t('db.privileges')} onclick={() => privs(d, x)}>{x.name}</button>{/if} <button class="linkbtn" aria-label={$t('db.revoke_named', { user: x.name, db: d.name })} title={$t('db.revoke')} onclick={() => revoke(d, x)}><Trash2 size={12} /></button></div>{/each}</td>
			<td class="ac"><button class="linkbtn" onclick={() => rename('db', d)}><Pencil size={13} /> {$t('common.rename')}</button><button class="linkbtn" onclick={() => delDB(d)} aria-label={$t('db.delete_db_named', { name: d.name })}><Trash2 size={13} /> {$t('common.delete')}</button></td></tr>
		{:else}<tr><td colspan="4" class="none">{data ? $t('db.none') : $t('common.loading')}</td></tr>{/each}</tbody>
	</table></div>
	<PageKeys {tbl} />
	<p class="jump"><a href="#top"><ArrowUp size={13} />{$t('db.jump_dbs')}</a></p>

	<h2 id="dbusers" class="first">{$t('db.db_users')}</h2>
	<form onsubmit={createUser}>
		<h2 class="in">{$t('db.add_user')}</h2>
		<label for="nu"><b>{$t('db.username')}</b></label>
		<div class="ig w g"><span>{pre}</span><input id="nu" bind:value={user} required pattern="[a-z0-9_]+" use:maxLen={uMax} data-err="errors.invalid_db_user" autocapitalize="off" spellcheck="false" use:customValidity={suffix(user)} /></div>
		<PasswordPair bind:value={pw} id="up" />
		<button class="btn primary sh" disabled={!!busy} aria-busy={busy === 'user'}>{$t('db.create_user')}</button>
	</form>
	{#if data?.users.length && data.databases.length}
		<form onsubmit={addTo}>
			<h2>{$t('db.add_user_to_db')}</h2>
			<label for="au"><b>{$t('db.user')}</b></label><select id="au" class="w" bind:value={add.user}>{#each data.users as x}<option value={x.id}>{x.name}</option>{/each}</select>
			<label for="ad"><b>{$t('db.database')}</b></label><select id="ad" class="w" bind:value={add.db}>{#each data.databases as x}<option value={x.id}>{x.name}</option>{/each}</select>
			<button class="btn primary sh ab" disabled={!!busy} aria-busy={busy === 'privs'}>{$t('common.add')}</button>
		</form>
	{/if}
	<h2>{$t('db.current_users')}</h2>
	{#if pg && data?.users.length}<p><button class="btn sh" disabled={!!busy || missing} aria-busy={busy === 'sync'} onclick={sync}>{$t('dbx.pg_sync')}</button> <span class="note">{$t('dbx.pg_sync_help')}</span></p>{/if}
	<div class="tw"><table class="ct"><thead><tr><th style="width:68%">{$t('db.users')}</th><th>{$t('common.actions')}</th></tr></thead>
		<tbody>{#each data?.users ?? [] as x (x.id)}<tr><td>{x.name}</td><td class="ac"><button class="linkbtn" onclick={() => (pwd = { open: true, id: x.id, name: x.name, pw: '' })}><KeyRound size={13} /> {$t('ftp.change_pw')}</button><button class="linkbtn" onclick={() => rename('user', x)}><Pencil size={13} /> {$t('common.rename')}</button><button class="linkbtn" onclick={() => delUser(x)} aria-label={$t('db.delete_user_named', { name: x.name })}><Trash2 size={13} /> {$t('common.delete')}</button></td></tr>
		{:else}<tr><td colspan="2" class="none">{data ? $t('db.none_users') : $t('common.loading')}</td></tr>{/each}</tbody></table></div>
{:else if view === 'privs'}
	<h2 class="first">{$t('db.manage_privs')}</h2>
	<form onsubmit={savePrivs}>
		<p>{$t('db.user')}: <b>{p.user.name}</b><br />{$t('db.database')}: <b>{p.db.name}</b></p>
		{@render table(p)}
		<button class="btn primary sh" disabled={!!busy} aria-busy={busy === 'save'}>{$t('db.grant')}</button> <button type="button" class="btn sh" onclick={() => (p.set = [...p.had])}>{$t('common.reset')}</button>
	</form>
{:else if view === 'result'}
	<h2 class="first">{$t(result.repair ? 'db.repair_result' : 'db.check_result', { name: result.name })}</h2>
	<div class="tw"><table class="ct"><thead><tr><th style="width:45%">{$t('db.table')}</th><th>{$t('common.status')}</th></tr></thead>
		<tbody>{#each result.tables as x (x.table)}<tr><td>{x.table}</td><td class:bad={x.failed}>{#if x.failed}<XCircle size={15} />{:else}<CheckCircle2 size={15} />{/if} {x.no_repair ? $t('db.no_repair') : x.text}</td></tr>
		{:else}<tr><td colspan="2" class="none">{$t('db.no_tables')}</td></tr>{/each}</tbody></table></div>
{:else}
	<h2 class="first" id="wh" tabindex="-1">{$t('db.step_n', { n: wiz.step })}: {$t(STEPS[wiz.step - 1])}</h2>
	{#if wizErr}<div class="alert error" role="alert">{wizErr}</div>{/if}
	<form onsubmit={next}>
		{#if wiz.step === 1}
			<p>{$t('db.wiz_lead')}</p>
			<label for="wd"><b>{$t('db.new_db')}:</b></label>
			<div class="ig w g"><span>{pre}</span><input id="wd" bind:value={wiz.db} required pattern="[a-z0-9_]+" use:maxLen={nMax} data-err="errors.invalid_db_name" autocapitalize="off" spellcheck="false" /></div>
			<button class="btn primary sh">{$t('db.next')}</button>
		{:else if wiz.step === 2}
			<label for="wu"><b>{$t('db.username')}:</b></label>
			<div class="ig w g"><span>{pre}</span><input id="wu" bind:value={wiz.user} required pattern="[a-z0-9_]+" use:maxLen={uMax} data-err="errors.invalid_db_user" autocapitalize="off" spellcheck="false" use:customValidity={suffix(wiz.user)} /></div>
			<PasswordPair bind:value={wiz.pw} id="wp" />
			<button class="btn primary sh">{$t('db.create_user')}</button>
		{:else if wiz.step === 3}
			<p>{$t('db.user')}: <b>{pre}{wiz.user}</b><br />{$t('db.database')}: <b>{pre}{wiz.db}</b></p>
			{#if pg}<p>{$t('dbx.pg_grant_all')}</p>{:else}{@render table(wiz)}{/if}
			<button class="btn primary sh" disabled={!!busy} aria-busy={busy === 'wiz'}>{$t('db.finish')}</button>
			<p class="mt">{$t('db.wizard_atomic')}</p>
		{:else}
			<p>{$t('db.wizard_done', { db: wiz.db, user: wiz.user })}</p>
			<p><button type="button" class="linkbtn" onclick={() => { wiz = { step: 1, db: '', user: '', pw: '', set: [] }; }}>{$t('db.wiz_again')}</button></p>
			<p><button type="button" class="linkbtn" onclick={() => (view = 'main')}>{$t(pg ? 'tools.postgresql' : 'tools.mysql_databases')}</button></p>
		{/if}
	</form>
{/if}
{#if view === 'privs' || view === 'result'}<p class="back"><button class="linkbtn" onclick={() => (view = 'main')}><CircleArrowLeft size={14} /> {$t('dlv.back')}</button></p>
{:else if view === 'wizard' && wiz.step > 1 && wiz.step < 4}<p class="back"><button class="linkbtn" onclick={() => step(wiz.step - 1)}><CircleArrowLeft size={14} /> {$t('dlv.back')}</button></p>{/if}
</div>

<Modal bind:open={ren.open} title={$t(ren.kind === 'db' ? 'db.rename_db' : 'db.rename_user')}>
	<form id="rn" onsubmit={doRename}><p>{ren.old}</p>
		{#if ren.kind === 'db'}<p class="note">{$t('db.rename_warn')}</p>{/if}
		<label for="rnn"><b>{$t('db.new_name')}</b></label><div class="ig"><span>{pre}</span><input id="rnn" bind:value={ren.name} required pattern="[a-z0-9_]+" use:maxLen={ren.kind === 'db' ? nMax : uMax} autocapitalize="off" spellcheck="false" /></div></form>
	{#snippet footer()}<button class="btn primary" form="rn" disabled={!!busy} aria-busy={busy === 'ren'}>{$t('db.proceed')}</button><button class="btn" onclick={() => (ren.open = false)}>{$t('common.cancel')}</button>{/snippet}
</Modal>
<Modal bind:open={pwd.open} title={$t('db.change_password_for', { name: pwd.name })} width={600}>
	<form id="pwf" onsubmit={setPw}><PasswordPair bind:value={pwd.pw} id="cp" /></form>
	{#snippet footer()}<button class="btn primary" form="pwf" disabled={!!busy}>{$t('ftp.change_pw')}</button><button class="btn" onclick={() => (pwd.open = false)}>{$t('common.cancel')}</button>{/snippet}
</Modal>

<style>
	.mt { margin-top: 14px; } .g { margin-bottom: 20px; } .in { margin: 18px 0 9px; }
	.jump { text-align: right; margin: 0 0 12px !important; } .jump a { display: inline-flex; align-items: center; gap: 2px; }
	.row2 { display: flex; gap: 30px; align-items: center; margin: 0 0 16px; } .row2 select { margin: 0 !important; }
	.ac .linkbtn { margin-right: 18px; } .ab { display: block; } .pu { display: flex; gap: 8px; padding: 1px 0; }
	.pv { display: grid; grid-template-columns: 1fr 1fr; max-width: 740px; border: 1px solid var(--border); margin: 0 0 20px; background: var(--card); }
	.pv label { padding: 8px 12px; border-top: 1px solid var(--border); display: flex; gap: 8px; align-items: center; } .pv .allp { grid-column: 1 / -1; border-top: 0; background: #f6f6f6; justify-content: center; }
	:global(:root[data-theme='dark']) .pv .allp { background: var(--card-2); }
	td :global(svg) { vertical-align: -2px; } td > :global(svg) { color: var(--green); } td.bad > :global(svg) { color: var(--red); }
	h2:focus { outline: none; }
	@media (max-width: 760px) { .row2 { flex-wrap: wrap; gap: 8px; } .pv { grid-template-columns: minmax(0, 1fr); } }
</style>
