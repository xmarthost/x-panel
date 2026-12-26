<script>
	// Web Disk: the home, or one folder, as a network drive.
	import { HardDrive, KeyRound, Trash2, Settings, FolderPen, LockKeyhole, Power, CircleArrowLeft, Download } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	import { TableState } from '$lib/table.svelte.js';
	import { FTP_LOGIN_PATTERN, ftpLoginProblem, relPathProblem } from '$lib/validate.js';
	import { customValidity, maxLen } from '$lib/a11y.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import SortTh from '$lib/components/SortTh.svelte';
	import PageKeys from '$lib/components/PageKeys.svelte';
	import PasswordPair from '$lib/components/PasswordPair.svelte';

	let data = $state(null), domains = $state([]), busy = $state(false), typed = $state(''), search = $state('');
	let f = $state({ login: '', domain: '', password: '', dir: '', touched: false, readonly: false, digest: false });
	let open = $state({ id: 0, what: '' }), e1 = $state({ pw: '', dir: '', files: false }), client = $state('');
	let os = $state(/Mac/.test(navigator.platform) ? 'mac' : /Linux/.test(navigator.platform) ? 'linux' : 'windows');
	const bad = (d) => (d ? relPathProblem(d, { allowHome: true }) : null);
	const dirProblem = $derived(bad(f.dir)), dirProblem2 = $derived(bad(e1.dir));
	async function load() {
		try {
			const [d, l] = await Promise.all([api.get('/user/webdisk'), api.get('/user/domains')]);
			data = d; domains = l.filter((x) => x.kind !== 'alias').map((x) => x.name); f.domain ||= domains[0] ?? '';
		} catch (e) { data ??= { accounts: [] }; showErr(e); }
	}
	load();
	$effect(() => { if (!f.touched) f.dir = f.login ? 'public_html/' + f.login : ''; });
	const tbl = new TableState(() => (data?.accounts ?? []).filter((a) => (a.login + ' ' + a.dir).toLowerCase().includes(search)), { key: 'login', size: 10 });
	const shut = () => (open = { id: 0, what: '' });
	async function run(fn, done, args) { busy = true; try { await fn(); ok(done, args); shut(); await load(); return true; } catch (e) { showErr(e); return false; } finally { busy = false; } }
	async function create(e) {
		e.preventDefault(); if (dirProblem) return;
		if (await run(() => api.post('/user/webdisk', { login: f.login.trim(), domain: f.domain, password: f.password, dir: f.dir.trim().replace(/^\/+/, ''), readonly: f.readonly, digest: f.digest }), 'wdk.created', { login: f.login.trim().toLowerCase() + '@' + f.domain }))
			f = { ...f, login: '', password: '', dir: '', touched: false, readonly: false };
	}
	function show(a, what) { open = open.id === a.id && open.what === what ? { id: 0, what: '' } : { id: a.id, what }; e1 = { pw: '', dir: a.dir, files: false }; }
	const change = (a, body) => run(() => api.put('/user/webdisk/' + a.id, body), 'common.saved');
	// for the port without SSL; the server has to see the password once to switch it on
	const digest = (id, body) => run(() => api.put(`/user/webdisk/${id}/digest`, body), 'common.saved');
	const main = $derived({ id: 'main', digest: data?.main_digest, dir: '' });
	const del = (e, a) => { e.preventDefault(); run(() => api.del('/user/webdisk/' + a.id + (e1.files ? '?files=1' : '')), 'wdk.deleted', { login: a.login }); };
	// a small Windows script that connects the drive; the person types the password there
	function script() {
		const unc = `\\\\${data.server}@SSL@${data.port}\\DavWWWRoot`;
		const text = ['@echo off', `rem Web Disk of ${client}`, 'net start WebClient >nul 2>&1', `net use * "${unc}" /user:"${client}" * /persistent:yes`, 'if errorlevel 1 (echo. & echo The drive could not be connected.) else (explorer "' + unc + '")', 'pause', ''].join('\r\n');
		const a = document.createElement('a'); a.href = URL.createObjectURL(new Blob([text], { type: 'application/octet-stream' })); a.download = 'webdisk-' + client.replace(/[^a-z0-9.@_-]/gi, '_') + '.cmd'; a.click(); setTimeout(() => URL.revokeObjectURL(a.href), 5000);
	}
	const n = $derived(client ? encodeURIComponent(client) + '@' : '');
</script>

{#snippet dgb(a)}<button class="linkbtn" disabled={busy} onclick={() => (a.digest ? digest(a.id, { enabled: false }) : show(a, 'digest'))}><KeyRound size={13} /> {$t(a.digest ? 'wdk.digest_off' : 'wdk.digest_on')}</button>{/snippet}
{#snippet dgf(a)}<form onsubmit={(e) => { e.preventDefault(); digest(a.id, { enabled: true, password: e1.pw }); }}><p>{$t('wdk.digest_text', { port: data.http_port })}</p><label for="dgp"><b>{$t('wdk.digest_pw')}</b></label><input id="dgp" class="w gap" type="password" autocomplete="current-password" required maxlength="1024" bind:value={e1.pw} /><button class="btn primary sh" disabled={busy}>{$t('wdk.digest_on')}</button> <button type="button" class="linkbtn" onclick={shut}>{$t('common.cancel')}</button></form>{/snippet}
<PageHead title={$t('tools.web_disk')} icon={HardDrive} />
<div class="cl">
{#if client}
	<h2 class="first">{$t('wdk.client_for', { login: client })}</h2>
	<p>{$t('wdk.client_text')}</p>
	<label for="os"><b>{$t('wdk.os')}</b></label>
	<select id="os" class="w" bind:value={os}><option value="windows">Windows 10 / 11</option><option value="mac">macOS</option><option value="linux">Linux (GNOME, KDE)</option><option value="mobile">{$t('wdk.mobile')}</option></select>
	<div class="well"><div>{$t('ftp.c_user')} <b>{client}</b></div><div>{$t('ftp.c_server')} <b>{data.server}</b></div><div>{$t('ftp.c_port')} <b>{data.port}</b> (SSL)</div><div>{$t('wdk.address')} <b>{data.url}</b></div></div>
	{#if os === 'windows'}
		<p>{$t('wdk.win_script')}</p><button class="btn primary sh" onclick={script}><Download size={14} /> {$t('wdk.download_script')}</button>
		<h3>{$t('wdk.by_hand')}</h3><ol><li>{$t('wdk.win1')}</li><li>{$t('wdk.win2')} <code>{data.url}</code></li><li>{$t('wdk.win3')}</li></ol><p>{$t('wdk.win_limit')}</p>
	{:else if os === 'mac'}<ol><li>{$t('wdk.mac1')}</li><li>{$t('wdk.mac2')} <code>{data.url}</code></li><li>{$t('wdk.mac3')}</li></ol>
	{:else if os === 'linux'}<ol><li>{$t('wdk.lin1')} <code>davs://{n}{data.server}:{data.port}/</code></li><li>{$t('wdk.lin2')} <code>webdavs://{n}{data.server}:{data.port}/</code></li><li>{$t('wdk.mac3')}</li></ol>
	{:else}<p>{$t('wdk.mobile_text')}</p>{/if}
	<p>{$t('wdk.cert')}</p>
	<p class="back"><button class="linkbtn" onclick={() => (client = '')}><CircleArrowLeft size={15} /> {$t('common.go_back')}</button></p>
{:else}
	<p>{$t('wdk.lead')}</p>
	<h2>{$t('wdk.main')}</h2>
	<p>{$t('wdk.main_text')}</p>
	<div class="tw"><table class="ct"><thead><tr><th style="width:30%">{$t('common.username')}</th><th style="width:30%">{$t('ftp.directory')}</th><th>{$t('common.actions')}</th></tr></thead>
		<tbody>{#if data?.main}<tr><td>{data.main}</td><td>{data.home}</td><td><button class="linkbtn" onclick={() => (client = data.main)}><Settings size={13} /> {$t('wdk.client')}</button> {@render dgb(main)}</td></tr>{#if open.id === 'main'}<tr class="sub"><td colspan="3">{@render dgf(main)}</td></tr>{/if}{:else}<tr><td colspan="3" class="none">{$t('common.loading')}</td></tr>{/if}</tbody></table></div>

	<h2>{$t('wdk.add')}</h2>
	<form onsubmit={create}>
		<label for="wl"><b>{$t('common.username')}</b></label>
		<div class="ig w g"><input id="wl" bind:value={f.login} required pattern={FTP_LOGIN_PATTERN + '|.{33,}'} use:maxLen={32} data-err="errors.invalid_ftp_login" autocapitalize="off" spellcheck="false" use:customValidity={f.login.includes('..') ? ftpLoginProblem(f.login) : null} /><span class="at">@</span></div>
		<label for="wd"><b>{$t('domains.domain')}</b></label>
		<select id="wd" class="w" bind:value={f.domain}>{#each domains as d}<option>{d}</option>{/each}</select>
		<PasswordPair bind:value={f.password} id="wp" />
		<label for="wr"><b>{$t('ftp.directory')}</b></label>
		<div class="ig w g"><span>{data?.home ?? ''}/</span><input id="wr" bind:value={f.dir} oninput={() => (f.touched = true)} use:customValidity={dirProblem} aria-invalid={dirProblem ? 'true' : undefined} autocapitalize="off" spellcheck="false" /></div>
		{#if dirProblem}<p class="field-err">{$t(dirProblem)}</p>{/if}
		<div><b>{$t('wdk.perm')}</b></div>
		<label class="q"><input type="radio" name="wm" checked={!f.readonly} onchange={() => (f.readonly = false)} /> {$t('wdk.rw')}</label>
		<label class="q"><input type="radio" name="wm" checked={f.readonly} onchange={() => (f.readonly = true)} /> {$t('wdk.ro')}</label>
		<label class="q"><input type="checkbox" bind:checked={f.digest} /> {$t('wdk.digest_on')}</label><p class="hint">{$t('wdk.digest_text', { port: data?.http_port ?? 2077 })}</p>
		<button class="btn primary sh go" disabled={busy || !f.domain} aria-busy={busy && !open.id}>{$t('common.create')}</button>
	</form>

	<h2>{$t('wdk.manage')}</h2>
	<div class="bar"><form role="search" onsubmit={(e) => { e.preventDefault(); search = typed.trim().toLowerCase(); tbl.reset(); }}><input type="search" bind:value={typed} placeholder={$t('common.search')} aria-label={$t('common.search')} /><button class="btn primary sh">{$t('common.go')}</button></form><PageKeys {tbl} /></div>
	<div class="tw"><table class="ct"><thead><tr><SortTh {tbl} key="login" label={$t('common.username')} style="width:20%" /><SortTh {tbl} key="dir" label={$t('ftp.directory')} style="width:22%" /><th style="width:11%">{$t('wdk.perm')}</th><th>{$t('common.actions')}</th></tr></thead>
		<tbody>{#each tbl.page as a (a.id)}
			<tr><td>{a.login}{#if !a.enabled} <span class="badge amber">{$t('wdk.disabled')}</span>{/if}</td><td>{data.home}/{a.dir}</td><td>{$t(a.readonly ? 'wdk.ro' : 'wdk.rw')}</td>
				<td class="ac">{@render dgb(a)}<button class="linkbtn" onclick={() => show(a, 'pw')}><KeyRound size={13} /> {$t('ftp.change_pw')}</button><button class="linkbtn" disabled={busy} onclick={() => change(a, { readonly: !a.readonly })}><LockKeyhole size={13} /> {$t(a.readonly ? 'wdk.set_rw' : 'wdk.set_ro')}</button><button class="linkbtn" onclick={() => show(a, 'dir')}><FolderPen size={13} /> {$t('wdk.change_dir')}</button><button class="linkbtn" disabled={busy} onclick={() => change(a, { enabled: !a.enabled })}><Power size={13} /> {$t(a.enabled ? 'wdk.disable' : 'wdk.enable')}</button><button class="linkbtn" onclick={() => show(a, 'del')} aria-label={$t('common.delete') + ' ' + a.login}><Trash2 size={13} /> {$t('common.delete')}</button><button class="linkbtn" onclick={() => (client = a.login)}><Settings size={13} /> {$t('wdk.client')}</button></td></tr>
			{#if open.id === a.id}<tr class="sub"><td colspan="4">
				{#if open.what === 'pw'}<form onsubmit={(e) => { e.preventDefault(); change(a, { password: e1.pw }); }}><PasswordPair bind:value={e1.pw} id="wp2" /><button class="btn primary sh" disabled={busy}>{$t('ftp.change_pw')}</button> <button type="button" class="linkbtn" onclick={shut}>{$t('common.cancel')}</button></form>
				{:else if open.what === 'dir'}<form onsubmit={(e) => { e.preventDefault(); if (!dirProblem2) change(a, { dir: e1.dir.trim().replace(/^\/+/, '') }); }}><label for="wr2"><b>{$t('ftp.directory')}</b></label><div class="ig w g"><span>{data.home}/</span><input id="wr2" bind:value={e1.dir} use:customValidity={dirProblem2} autocapitalize="off" spellcheck="false" /></div><button class="btn primary sh" disabled={busy}>{$t('common.save')}</button> <button type="button" class="linkbtn" onclick={shut}>{$t('common.cancel')}</button></form>
				{:else if open.what === 'digest'}{@render dgf(a)}
				{:else}<form onsubmit={(e) => del(e, a)}><p>{$t('wdk.delete_q', { login: a.login })}</p><label class="q"><input type="checkbox" bind:checked={e1.files} /> {$t('ftp.del_files', { dir: data.home + '/' + a.dir })}</label><button class="btn primary sh" disabled={busy}>{$t('common.delete')}</button> <button type="button" class="linkbtn" onclick={shut}>{$t('common.cancel')}</button></form>{/if}
			</td></tr>{/if}
		{:else}<tr><td colspan="4" class="none">{$t(data ? 'wdk.none' : 'common.loading')}</td></tr>{/each}</tbody></table></div>
{/if}
</div>

<style>
	.g { margin-bottom: 20px; } .q { display: flex; align-items: center; gap: 6px; margin: 4px 0; } .go { margin-top: 16px; }
	.bar { display: flex; justify-content: space-between; align-items: center; gap: 12px; margin: 12px 0 14px; flex-wrap: wrap; } .bar form { display: flex; gap: 30px; } .bar input { width: 488px; max-width: 60vw; height: 34px; }
	.ac .linkbtn { margin-right: 14px; } .sub td { background: var(--card) !important; padding: 16px 8px 22px; }
	.well { background: #f5f5f5; border: 1px solid #ddd; border-radius: 3px; padding: 19px; margin: 6px 0 20px; line-height: 22px; } :global(:root[data-theme='dark']) .well { background: var(--card-2); border-color: var(--border); }
	ol { padding-left: 22px; line-height: 24px; }
</style>
