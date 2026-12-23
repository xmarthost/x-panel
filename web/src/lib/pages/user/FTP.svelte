<script>
	// FTP Accounts: create, the list with its actions, and the account's own login.
	import { KeyRound, Trash2, Pencil, Settings, UserRound, Download } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	import { TableState } from '$lib/table.svelte.js';
	import { FTP_LOGIN_PATTERN, ftpLoginProblem, relPathProblem } from '$lib/validate.js';
	import { customValidity, maxLen } from '$lib/a11y.js';
	import { isUnlimited } from '$lib/limits.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import SortTh from '$lib/components/SortTh.svelte';
	import PasswordPair from '$lib/components/PasswordPair.svelte';

	let data = $state(null);
	let domains = $state([]);
	let f = $state({ login: '', domain: '', password: '', dir: '', touched: false, unl: true, mb: 2000 });
	// same rules as a document root (no ~/etc, ~/mail, … — they hold private files)
	let dirProblem = $derived(f.dir ? relPathProblem(f.dir, { allowHome: true }) : null);
	let typed = $state(''), search = $state(''), busy = $state(false);
	let open = $state({ id: 0, what: '' }); // the row whose form is open: pw | quota | del | client
	let e1 = $state({ pw: '', unl: true, mb: 2000, files: false });

	async function load() {
		try {
			const [d, l] = await Promise.all([api.get('/user/ftp'), api.get('/user/domains')]);
			data = d; domains = l.filter((x) => x.kind !== 'alias').map((x) => x.name); f.domain ||= domains[0] ?? '';
		} catch (e) { data ??= { accounts: [], used: {} }; showErr(e); }
	}
	load();
	$effect(() => { if (!f.touched) f.dir = f.login ? (f.domain || '') + '/' + f.login : ''; });
	const MB = 1048576;
	const used = (a) => (data.used?.[a.dir] ?? 0) / MB;
	const tbl = new TableState(() => (data?.accounts ?? []).filter((a) => (a.login + ' ' + a.dir).toLowerCase().includes(search)), { key: 'login', size: 10, get: { usage: used, quota: (a) => (isUnlimited(a.quota_mb) ? Infinity : a.quota_mb) } });
	async function run(fn, done, args) { busy = true; try { await fn(); if (done) ok(done, args); open = { id: 0, what: '' }; await load(); return true; } catch (e) { showErr(e); return false; } finally { busy = false; } }
	async function create(e) {
		e.preventDefault(); if (dirProblem) return;
		const login = f.login.trim().toLowerCase() + '@' + f.domain;
		if (await run(() => api.post('/user/ftp', { login: f.login.trim(), domain: f.domain, password: f.password, dir: f.dir.trim().replace(/^\/+/, ''), quota_mb: f.unl ? -1 : Number(f.mb) }), 'ftp.created', { login }))
			f = { ...f, login: '', password: '', dir: '', touched: false };
	}
	function show(id, what, a) { open = open.id === id && open.what === what ? { id: 0, what: '' } : { id, what }; e1 = { pw: '', unl: !a || isUnlimited(a.quota_mb), mb: a && !isUnlimited(a.quota_mb) ? a.quota_mb : 2000, files: false }; }
	const setPw = (e, a) => { e.preventDefault(); run(() => api.put(`/user/ftp/${a.id}/password`, { password: e1.pw }), 'ftp.pw_changed', { login: a.login }); };
	const setQuota = (e, a) => { e.preventDefault(); run(() => api.put(`/user/ftp/${a.id}/quota`, { quota_mb: e1.unl ? -1 : Number(e1.mb) }), 'ftp.quota_changed', { login: a.login }); };
	const del = (e, a) => { e.preventDefault(); run(() => api.del('/user/ftp/' + a.id + (e1.files ? '?files=1' : '')), 'ftp.deleted', { login: a.login }); };

	// settings files for the two free programs people use most
	const esc = (s) => String(s).replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' })[c]);
	function save(name, text) { const a = document.createElement('a'); a.href = URL.createObjectURL(new Blob([text], { type: 'application/xml' })); a.download = name; a.click(); setTimeout(() => URL.revokeObjectURL(a.href), 5000); }
	const file = (l, ext) => l.replace(/[^a-z0-9.@_-]/gi, '_') + ext;
	const filezilla = (l, sftp) => save(file(l, sftp ? '-sftp.xml' : '-ftp.xml'), `<?xml version="1.0" encoding="UTF-8"?>\n<FileZilla3>\n\t<Servers>\n\t\t<Server>\n\t\t\t<Host>${esc(data.server)}</Host>\n\t\t\t<Port>${sftp ? data.sftp_port : data.ftp_port}</Port>\n\t\t\t<Protocol>${sftp ? 1 : 4}</Protocol>\n\t\t\t<Type>0</Type>\n\t\t\t<User>${esc(l)}</User>\n\t\t\t<Logontype>2</Logontype>\n\t\t\t<Name>${esc(l)}</Name>\n\t\t</Server>\n\t</Servers>\n</FileZilla3>\n`);
	const duck = (l, sftp) => save(file(l, sftp ? '-sftp.duck' : '-ftp.duck'), `<?xml version="1.0" encoding="UTF-8"?>\n<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">\n<plist version="1.0">\n<dict>\n\t<key>Protocol</key>\n\t<string>${sftp ? 'sftp' : 'ftps'}</string>\n\t<key>Nickname</key>\n\t<string>${esc(l)}</string>\n\t<key>Hostname</key>\n\t<string>${esc(data.server)}</string>\n\t<key>Port</key>\n\t<string>${sftp ? data.sftp_port : data.ftp_port}</string>\n\t<key>Username</key>\n\t<string>${esc(l)}</string>\n</dict>\n</plist>\n`);
</script>

{#snippet usage(n, q)}
	{@const p = isUnlimited(q) || !q ? 0 : Math.min(100, (n / q) * 100)}
	<span>{$fmt.num(Math.round(n * 100) / 100)} / {isUnlimited(q) ? '∞' : $fmt.num(q)} <small>MB</small></span><div class="ub" class:hot={p >= 80}><i style="width:{p}%"></i></div>
{/snippet}
{#snippet quota(o, id)}
	<div class="q"><label><input type="radio" name={id} checked={!o.unl} onchange={() => (o.unl = false)} aria-label={$t('ftp.quota')} /></label><input type="number" min="1" max="1000000000" bind:value={o.mb} onfocus={() => (o.unl = false)} required={!o.unl} aria-label="MB" /> MB</div>
	<label class="q"><input type="radio" name={id} checked={o.unl} onchange={() => (o.unl = true)} /> <b>{$t('common.unlimited')}</b></label>
{/snippet}
{#snippet client(l, main)}
	<b>{$t('ftp.manual')}</b>
	<div class="well"><div>{$t('ftp.c_user')} <b>{l}</b></div><div>{$t('ftp.c_server')} <b>{data.server}</b></div><div>{$t('ftp.c_port')} <b>{data.ftp_port}</b></div>{#if main}<div>{$t('ftp.c_sftp')} <b>{data.sftp_port}</b></div>{/if}</div>
	<b>{$t('ftp.files')}</b>
	<div class="well two">
		{#each [['FileZilla', $t('ftp.fz_for'), filezilla], ['Cyberduck', $t('ftp.cd_for'), duck]] as [n, os, fn]}
			<div><p><b>{n}</b> {os}</p>
				<button type="button" class="btn primary sh" onclick={() => fn(l, false)}><Download size={15} /> {$t('ftp.file_ftp')}</button>
				{#if main}<button type="button" class="btn sh" onclick={() => fn(l, true)}><Download size={15} /> {$t('ftp.file_sftp')}</button>{/if}</div>
		{/each}
	</div>
	<button type="button" class="linkbtn" onclick={() => (open = { id: 0, what: '' })}>{$t('common.cancel')}</button>
{/snippet}

<PageHead title={$t('ftp.title')} />
<div class="cl">
	<p>{$t('ftp.desc')}</p>
	<form onsubmit={create}>
		<h2 class="first">{$t('ftp.add')}</h2>
		<label for="fl"><b>{$t('ftp.log_in')}</b></label>
		<div class="ig w g"><input id="fl" bind:value={f.login} required pattern={FTP_LOGIN_PATTERN + '|.{33,}'} use:maxLen={32} data-err="errors.invalid_ftp_login" autocapitalize="off" spellcheck="false" use:customValidity={f.login.includes('..') ? ftpLoginProblem(f.login) : null} /><span class="at">@</span></div>
		<label for="fd"><b>{$t('domains.domain')}</b></label>
		<select id="fd" class="w" bind:value={f.domain}>{#each domains as d}<option>{d}</option>{/each}</select>
		<PasswordPair bind:value={f.password} id="fp" />
		<label for="fdir"><b>{$t('ftp.directory')}</b></label>
		<div class="ig w g"><span>{data?.home ?? ''}/</span><input id="fdir" bind:value={f.dir} oninput={() => (f.touched = true)} use:customValidity={dirProblem} aria-invalid={dirProblem ? 'true' : undefined} autocapitalize="off" spellcheck="false" /></div>
		{#if dirProblem}<p class="field-err">{$t(dirProblem)}</p>{/if}
		<div><b>{$t('ftp.quota')}</b></div>
		{@render quota(f, 'fq')}
		<button class="btn primary sh go" disabled={busy || !f.domain} aria-busy={busy && !open.id}>{$t('ftp.create')}</button>
	</form>

	<h2>{$t('ftp.accounts')}</h2>
	<div class="bar"><form role="search" onsubmit={(e) => { e.preventDefault(); search = typed.trim().toLowerCase(); tbl.reset(); }}><input type="search" bind:value={typed} placeholder={$t('common.search')} aria-label={$t('common.search')} /><button class="btn primary sh">{$t('common.go')}</button></form>
		<label>{$t('common.page_size')} <select value={tbl.size} onchange={(e) => tbl.setSize(Number(e.currentTarget.value))}>{#each [10, 25, 50, 100] as n}<option value={n}>{n}</option>{/each}</select></label></div>
	<div class="tw"><table class="ct ft">
		<thead><tr><SortTh {tbl} key="login" label={$t('ftp.log_in')} style="width:20%" /><SortTh {tbl} key="dir" label={$t('ftp.path')} style="width:20%" /><th style="width:13%"><button type="button" class="lk" onclick={() => tbl.toggle('usage')}>{$t('ftp.usage')}</button> / <button type="button" class="lk" onclick={() => tbl.toggle('quota')}>{$t('ftp.quota')}</button></th><th>{$t('common.actions')}</th></tr></thead>
		<tbody>{#each tbl.page as a (a.id)}
			<tr><td>{a.login}</td><td>{data.home}/{a.dir}</td><td>{@render usage(used(a), a.quota_mb)}</td>
				<td class="ac"><button class="linkbtn" onclick={() => show(a.id, 'pw')}><KeyRound size={13} /> {$t('ftp.change_pw')}</button><button class="linkbtn" onclick={() => show(a.id, 'quota', a)}><Pencil size={13} /> {$t('ftp.change_quota')}</button><button class="linkbtn" onclick={() => show(a.id, 'del')} aria-label={$t('ftp.delete_named', { login: a.login })}><Trash2 size={13} /> {$t('common.delete')}</button><button class="linkbtn" onclick={() => show(a.id, 'client')}><Settings size={13} /> {$t('ftp.client')}</button></td></tr>
			{#if open.id === a.id}<tr class="sub"><td colspan="4">
				{#if open.what === 'pw'}<form onsubmit={(e) => setPw(e, a)}><PasswordPair bind:value={e1.pw} id="fp2" /><button class="btn primary sh" disabled={busy}>{$t('ftp.change_pw')}</button> <button type="button" class="linkbtn" onclick={() => (open = { id: 0, what: '' })}>{$t('common.cancel')}</button></form>
				{:else if open.what === 'quota'}<form onsubmit={(e) => setQuota(e, a)}><b>{$t('ftp.new_quota')}</b>{@render quota(e1, 'fq2')}<button class="btn primary sh" disabled={busy}>{$t('ftp.change_quota')}</button> <button type="button" class="linkbtn" onclick={() => (open = { id: 0, what: '' })}>{$t('common.cancel')}</button></form>
				{:else if open.what === 'del'}<form onsubmit={(e) => del(e, a)}><p>{$t('ftp.confirm_delete', { login: a.login })}</p>
					<label class="q"><input type="checkbox" bind:checked={e1.files} /> {$t('ftp.del_files', { dir: data.home + '/' + a.dir })}</label>
					{#if e1.files}<p class="note">{$t('ftp.del_files_warn')}</p>{/if}
					<button class="btn primary sh" disabled={busy}>{$t('common.delete')}</button> <button type="button" class="linkbtn" onclick={() => (open = { id: 0, what: '' })}>{$t('common.cancel')}</button></form>
				{:else}{@render client(a.login, false)}{/if}
			</td></tr>{/if}
		{:else}<tr><td colspan="4" class="none">{data ? $t('ftp.none') : $t('common.loading')}</td></tr>{/each}</tbody>
	</table></div>
	{#if tbl.pages > 1}<p class="pg"><button class="btn" disabled={tbl.pageNo <= 1} onclick={() => tbl.go(tbl.pageNo - 1)}>&lt;</button> {tbl.pageNo} / {tbl.pages} <button class="btn" disabled={tbl.pageNo >= tbl.pages} onclick={() => tbl.go(tbl.pageNo + 1)}>&gt;</button></p>{/if}

	<h2>{$t('ftp.special')}</h2>
	<p class="sp">{$t('ftp.special_text')}</p>
	<div class="tw"><table class="ct ft"><thead><tr><th style="width:4%">{$t('ftp.type')}</th><th style="width:16%">{$t('ftp.log_in')}</th><th style="width:20%">{$t('ftp.path')}</th><th style="width:13%">{$t('ftp.usage')} / {$t('ftp.quota')}</th><th>{$t('common.actions')}</th></tr></thead>
		<tbody>{#if data?.sftp_user}<tr><td><UserRound size={15} fill="currentColor" /></td><td>{data.sftp_user}</td><td>{data.home}</td><td>{@render usage((data.used?.[''] ?? 0) / MB, -1)}</td><td><button class="linkbtn" onclick={() => show(-1, 'client')}><Settings size={13} /> {$t('ftp.client')}</button></td></tr>
			{#if open.id === -1}<tr class="sub"><td colspan="5">{@render client(data.sftp_user, true)}</td></tr>{/if}
		{:else}<tr><td colspan="5" class="none">{$t('common.loading')}</td></tr>{/if}</tbody></table></div>
</div>

<style>
	.g { margin-bottom: 20px; }
	.q { display: flex; align-items: center; gap: 5px; margin: 4px 0; } .q input[type='number'] { width: 87px; height: 34px; } .go { margin-top: 16px; }
	.bar { display: flex; justify-content: space-between; align-items: center; gap: 12px; margin: 12px 0 14px; } .bar form { display: flex; gap: 30px; } .bar input { width: 488px; max-width: 60vw; height: 34px; } .bar select { width: 65px; height: 34px; }
	.ft :global(th) { padding-bottom: 12px; } .ft :global(.dim) { display: none; }
	.lk { background: none; border: 0; padding: 0; font: inherit; color: var(--link); cursor: pointer; } .ft :global(.sortbtn) { color: var(--link); }
	.ac .linkbtn { margin-right: 16px; }
	.ub { width: 80px; height: 8px; border: 1px solid #ccc; background: var(--card); margin-top: 3px; } .ub i { display: block; height: 100%; background: var(--green); } .ub.hot i { background: var(--red); }
	.sub td { background: var(--card) !important; padding: 16px 8px 22px; }
	.well { background: #f5f5f5; border: 1px solid #ddd; border-radius: 3px; padding: 19px; margin: 6px 0 20px; line-height: 20px; }
	:global(:root[data-theme='dark']) .well { background: var(--card-2); border-color: var(--border); }
	.two { display: flex; gap: 120px; padding: 19px 90px; } .two > div { display: flex; flex-direction: column; align-items: center; gap: 14px; } .two p { margin: 0; }
	.pg { text-align: right; margin-top: 16px; } .sp { margin-bottom: 10px !important; }
	@media (max-width: 760px) { .two { padding: 16px; gap: 24px; flex-wrap: wrap; } .bar { flex-wrap: wrap; } }
</style>
