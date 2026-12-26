<script>
	// Restore one account from an archive: on this server, uploaded, or on another server.
	import { ArchiveRestore, History, ArrowRightLeft, Trash2 } from '@lucide/svelte';
	import { api, upload } from '$lib/api.js';
	import { goto } from '$lib/nav.js';
	import { t } from '$lib/i18n/index.js';
	import { norm } from '$lib/search.js';
	import { waitJob } from '$lib/jobs.js';
	import { allAccounts } from '$lib/accounts.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import { fmt } from '$lib/i18n/index.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import SideHelp from '$lib/components/SideHelp.svelte';
	import XferOptions from '$lib/components/XferOptions.svelte';
	import ARecords from '$lib/components/ARecords.svelte';
	const PART = 8 << 20;
	let mode = $state('local'), list = $state({ archives: [], dir: '' }), q = $state(''), archive = $state(''), help = $state(true);
	let file = $state(null), sent = $state(0), busy = $state(''), m = $state(null), conflicts = $state([]);
	let r = $state({ host: '', port: 22, user: 'root', remote_path: '', auth: 'password', secret: '', allow_private: false });
	let o = $state({ package_id: 0, make_package: true, a_records: 'all', overwrite: false }), ip = $state('');
	let accounts = $state([]), exp = $state('');
	let shown = $derived(list.archives.filter((a) => !q || norm(a.name).includes(norm(q))));
	const load = () => api.get('/admin/xfer/archives').then((x) => (list = x)).catch(showErr);
	load();
	allAccounts().then((a) => (accounts = a.filter((x) => x.role === 'user' || !x.role))).catch(() => {});
	async function send() {
		sent = 0;
		for (let at = 0; ;) {
			const part = file.slice(at, at + PART), end = at + part.size >= file.size;
			await upload('/admin/xfer/archives?name=' + encodeURIComponent(file.name) + '&offset=' + at + (end ? '&done=1' : ''), part, (n) => (sent = at + n));
			at += part.size;
			if (end) return file.name;
		}
	}
	async function pull() {
		const x = await api.post('/admin/xfer/fetch', { ...r, host: r.host.trim(), port: Number(r.port) });
		r.secret = '';
		const j = await waitJob(x.job_id);
		if (j.status === 'failed') throw { code: j.error };
		return x.archive;
	}
	async function look(e) {
		e.preventDefault();
		busy = mode === 'local' ? 'read' : mode;
		try {
			if (mode === 'upload') archive = await send();
			if (mode === 'remote') archive = await pull();
			if (mode !== 'local') { mode = 'local'; await load(); }
			busy = 'read';
			const a = await api.post('/admin/xfer/analyse', { archive });
			m = a.model; conflicts = a.conflicts;
		} catch (err) { showErr(err); }
		busy = '';
	}
	let fmtx = $state('whm');
	let own = $derived(conflicts.some((c) => c.kind === 'username'));
	async function restore() {
		if (o.overwrite && own && !(await ask('xfer.overwrite_confirm', { name: m.account.username }))) return;
		busy = 'restore';
		try { await api.post('/admin/xfer/import', { ...o, archive, dedicated_ip: ip === '' ? null : ip === '1' }); goto('/transfer-review'); } catch (err) { showErr(err); }
		busy = '';
	}
	async function del(a) {
		if (!(await ask('xfer.delete_confirm', { name: a.name }))) return;
		try { await api.del('/admin/xfer/archives/' + encodeURIComponent(a.name)); if (archive === a.name) archive = ''; load(); } catch (err) { showErr(err); }
	}
	async function save(e) {
		e.preventDefault(); busy = 'export';
		try { await api.post('/admin/accounts/' + exp + '/export' + (fmtx === 'whm' ? '?format=whm' : '')); ok('xfer.export_started'); goto('/transfer-review'); } catch (err) { showErr(err); }
		busy = '';
	}
	const facts = (x) => [['main_domain', x.account.main_domain], ['domains', x.domains.map((d) => d.name).join(', ')], ['databases', x.databases.map((d) => d.name).join(', ')], ['db_users', x.db_users.map((d) => d.name).join(', ')],
		['mailboxes', x.mailboxes.map((d) => d.address).join(', ')], ['ftp', x.ftp.map((d) => d.login).join(', ')], ['cron', x.cron.length || ''], ['certs', x.certs.map((d) => d.domain).join(', ')], ['zones', x.zones.map((d) => d.domain).join(', ')], ['forwarders', x.forwarders.length || ''],
		['home', $t('xfer.files_bytes', { files: x.home.files, size: $fmt.bytes(x.home.bytes) })], ['passwords', $t(x.has_password ? 'xfer.kept' : 'xfer.new_password')]].filter((f) => f[1]);
</script>

<PageHead title={$t('tools.transfer_restore')} icon={ArchiveRestore} />
<div class="callout">{$t('xfer.space')}</div>
<div class="two">
	<div>
		{#if !m}
		<form onsubmit={look}>
			<button type="button" class="linkbtn r" onclick={() => (help = !help)}>{$t(help ? 'xfer.hide_help' : 'xfer.show_help')}</button>
			{#each ['local', 'upload', 'remote'] as v}<label class="k"><input type="radio" bind:group={mode} value={v} disabled={!!busy} /> <span>{$t('xfer.mode_' + v)}{#if help}<small>{$t('xfer.mode_' + v + '_h', { dir: list.dir })}</small>{/if}</span></label>{/each}
			{#if mode === 'local'}
				<h2>{$t('xfer.select_file')}</h2>
				<input type="search" bind:value={q} placeholder={$t('common.search')} aria-label={$t('common.search')} />
				<div class="files">{#each shown as a (a.dir + a.name)}<div><label><input type="radio" bind:group={archive} value={a.name} /> <span>{a.name}<small>{a.dir} · {$fmt.bytes(a.bytes)} · {$fmt.date(a.mtime)}</small></span></label>{#if a.dir === list.dir}<button type="button" class="iconbtn" aria-label={$t('common.delete')} title={$t('common.delete')} onclick={() => del(a)}><Trash2 size={14} /></button>{/if}</div>{:else}<p>{$t('xfer.no_archives')}</p>{/each}</div>
			{:else if mode === 'upload'}
				<h2>{$t('xfer.select_file')}</h2>
				<input type="file" accept=".gz,.tgz,.tar" required aria-label={$t('xfer.select_file')} onchange={(e) => (file = e.currentTarget.files[0] ?? null)} />
				{#if busy === 'upload' && file}<p aria-live="polite"><progress max={file.size} value={sent}></progress> {$fmt.bytes(sent)} / {$fmt.bytes(file.size)}</p>{/if}
			{:else}
				<label class="f">{$t('xfer.remote_addr')}<input required bind:value={r.host} autocomplete="off" /></label>
				<label class="f">{$t('xfer.remote_port')}<input type="number" min="1" max="65535" required bind:value={r.port} /></label>
				<label class="f">{$t('xfer.user')}<input required bind:value={r.user} autocomplete="off" /></label>
				<label class="f">{$t('xfer.remote_path')}<input required bind:value={r.remote_path} placeholder="/home/cpmove-user.tar.gz" /></label>
				<label class="f">{$t('xfer.auth_method')}<select bind:value={r.auth}><option value="password">{$t('xfer.auth_password')}</option><option value="key">{$t('xfer.auth_key')}</option></select></label>
				{#if r.auth === 'key'}<label class="f">{$t('xfer.secret_key')}<textarea rows="5" required bind:value={r.secret} spellcheck="false" autocomplete="off"></textarea></label>{:else}<label class="f">{$t('xfer.secret_password')}<input type="password" required bind:value={r.secret} autocomplete="new-password" /></label>{/if}
				<label class="k"><input type="checkbox" bind:checked={r.allow_private} /> {$t('xfer.allow_private')}</label>
			{/if}
			<button class="btn primary go" disabled={!!busy || (mode === 'local' && !archive)} aria-busy={!!busy}>{$t('xfer.next')}</button>
		</form>
		{:else}
			<h2>{m.account.username} <small><code>{archive}</code></small></h2>
			<table class="lt"><tbody>{#each facts(m) as [k, v]}<tr><td class="n">{$t('xfer.' + k)}</td><td>{v}</td></tr>{/each}</tbody></table>
			{#if m.unsupported.length}<h3>{$t('xfer.unsupported')}</h3><ul>{#each m.unsupported as x}<li><code>{x.part}</code> {x.reason}</li>{/each}</ul>{/if}
			{#each m.warnings as w}<div class="callout">{w}</div>{/each}
			{#if conflicts.length}<div class="callout"><p>{$t('xfer.conflicts_help')}</p><ul>{#each conflicts as c}<li>{$t('xfer.conflict_' + c.kind)}: <b>{c.value}</b></li>{/each}</ul></div>{/if}
			{#if own}<label class="k"><input type="checkbox" bind:checked={o.overwrite} /> <span>{$t('xfer.overwrite')}<small>{$t('xfer.overwrite_h')}</small></span></label>{/if}
			<h3>{$t('xfer.a_records')}</h3>
			<ARecords bind:value={o.a_records} />
			<h3>{$t('xfer.dedicated')}</h3>
			<select bind:value={ip} aria-label={$t('xfer.dedicated')}><option value="">{$t('xfer.dedicated_pkg')}</option><option value="1">{$t('common.yes')}</option><option value="0">{$t('common.no')}</option></select>
			<h3>{$t('xfer.options')}</h3>
			<XferOptions bind:o />
			<div class="go"><button class="btn primary" disabled={!!busy || (conflicts.length > 0 && !(own && o.overwrite))} aria-busy={busy === 'restore'} onclick={restore}>{$t('xfer.restore')}</button> <button class="btn" onclick={() => { m = null; o.overwrite = false; }}>{$t('xfer.back')}</button></div>
		{/if}
	</div>
	<SideHelp links={[{ to: '/transfer', text: $t('tools.transfer_tool'), icon: ArrowRightLeft }, { to: '/transfer-review', text: $t('tools.transfer_review'), icon: History }]} help={[[$t('xfer.q_files'), $t('xfer.a_files', { dir: list.dir })], [$t('xfer.q_pw'), $t('xfer.a_pw')], [$t('xfer.q_trust'), $t('xfer.a_trust')]]}>
		<section><h2>{$t('xfer.export')}</h2><form onsubmit={save}><select required bind:value={exp} aria-label={$t('xfer.account')}><option value="">{$t('xfer.account')}</option>{#each accounts as a}<option value={String(a.id)}>{a.username}</option>{/each}</select><label class="k"><input type="radio" bind:group={fmtx} value="whm" /> <span>{$t('xfer.f_whm')}<small>{$t('xfer.f_whm_h')}</small></span></label><label class="k"><input type="radio" bind:group={fmtx} value="xpanel" /> <span>{$t('xfer.f_xpanel')}<small>{$t('xfer.export_hint')}</small></span></label><button class="btn go" disabled={!exp || !!busy} aria-busy={busy === 'export'}>{$t('xfer.export')}</button></form></section>
	</SideHelp>
</div>

<style>
	h2 { font-size: 16px; margin: 18px 0 10px; } h2 small { font-weight: 400; font-size: 12.5px; } h3 { font-size: 14px; margin: 20px 0 8px; } p, li { font-size: 13.5px; } .r { float: right; }
	.k { display: flex; gap: 8px; align-items: baseline; margin: 9px 0; font-size: 13.5px; } small { display: block; color: var(--text-2); font-size: 12.5px; }
	.f { display: grid; gap: 5px; margin: 0 0 12px; font-weight: 600; font-size: 13px; } .go { margin-top: 14px; } .n { width: 150px; font-weight: 600; } td { word-break: break-word; }
	.files { max-height: 300px; overflow: auto; border: 1px solid var(--border-strong); border-top: 0; background: var(--card); padding: 4px 10px; } .files > div { display: flex; justify-content: space-between; align-items: center; } .files label { display: flex; gap: 8px; align-items: baseline; padding: 6px 0; font-size: 13.5px; }
	progress { width: 240px; vertical-align: middle; }
</style>
