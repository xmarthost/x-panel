<script>
	// Database Services: the pages with one small form (/database/<task>).
	import { Database, CircleCheck, CircleX, ExternalLink } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { u } from '$lib/nav.js';
	import { allAccounts } from '$lib/accounts.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import PasswordPair from '$lib/components/PasswordPair.svelte';
	import NotFound from '$lib/pages/NotFound.svelte';
	let { params } = $props();
	const T = { 'root-password': 'db_root_password', 'user-password': 'db_user_password', map: 'db_map', hosts: 'db_hosts', phpmyadmin: 'admin_phpmyadmin', repair: 'db_repair', processes: 'admin_db_processes', postgresql: 'pg_config' };
	const task = $derived(params.task);
	let d = $state(null), accounts = $state([]), pick = $state(''), pw = $state(''), busy = $state(false), res = $state(null), hosts = $state(''), acc = $state(''), name = $state('');
	async function load() {
		d = null;
		try {
			if (task === 'hosts') { const r = await api.get('/admin/db-hosts'); hosts = r.hosts.join('\n'); d = r; }
			else if (task === 'processes') d = await api.get('/admin/db-processes');
			else if (task === 'postgresql') d = (await api.get('/admin/dbx/settings')).postgresql;
			else if (task !== 'phpmyadmin') { d = await api.get('/admin/databases'); if (task === 'map') accounts = (await allAccounts()).filter((a) => a.system_user !== false && a.role !== 'admin'); }
		} catch (e) { showErr(e); }
	}
	$effect(() => { task; pick = ''; pw = ''; res = null; load(); });
	const owned = $derived((l) => (l ?? []).filter((x) => x.id));
	const free = $derived(d?.databases ? [...d.databases.filter((x) => !x.id).map((x) => ({ ...x, user: false })), ...d.users.filter((x) => !x.id).map((x) => ({ ...x, user: true }))] : []);
	const chosen = $derived(free.find((x) => (x.user ? 'u:' : 'd:') + x.name === pick));
	const prefix = $derived((accounts.find((a) => String(a.id) === acc)?.username ?? '') + '_');
	$effect(() => { if (chosen) name = chosen.name.toLowerCase().replace(/[^a-z0-9_]/g, '_').slice(0, 40); });
	async function run(fn) { if (busy) return; busy = true; res = null; try { await fn(); } catch (e) { showErr(e); } busy = false; }
	const rootPw = () => run(async () => { await api.put('/admin/db-root-password', { password: pw }); pw = ''; ok('dbs.pw_done', { user: 'root' }); });
	const userPw = () => run(async () => { const x = d.users.find((v) => String(v.id) === pick); await api.put(`/admin/as/${x.account_id}/user/db-users/${x.id}/password`, { password: pw }); pw = ''; ok('dbs.pw_done', { user: x.name }); });
	const repair = () => run(async () => { const x = d.databases.find((v) => String(v.id) === pick); res = await api.post(`/admin/as/${x.account_id}/user/databases/${x.id}/repair`); });
	const adopt = () => run(async () => { const r = await api.post('/admin/databases/adopt', { account_id: Number(acc), user: chosen.user, name: chosen.name, new_name: name }); ok('dbs.adopted', { name: r.name }); pick = ''; await load(); });
	const saveHosts = () => run(async () => { const r = await api.put('/admin/db-hosts', { hosts: hosts.split(/\s+/).filter(Boolean) }); hosts = r.hosts.join('\n'); ok('dbs.hosts_done'); });
	const pg = (op, extra) => run(async () => {
		if (op === 'access' && !ask('dbs.pg_access_q')) return;
		const r = await api.post('/admin/postgresql', { op, ...extra });
		if (op === 'users') ok('dbs.pg_users_done', { n: r.grants }); else { d = r; pw = ''; ok(op === 'password' ? 'dbs.pw_done' : 'dbs.pg_' + op + '_done', { user: 'postgres' }); }
		if (r.failed?.length) showErr({ code: 'pg_failed', message: r.failed.join(', ') });
	});
	const pma = () => run(async () => { const w = window.open('about:blank', '_blank'); try { const r = await api.post('/admin/phpmyadmin'); if (w) w.location.href = r.url; else location.href = r.url; } catch (e) { w?.close(); throw e; } });
</script>

{#if !T[task]}<NotFound />{:else}
<PageHead title={$t('tools.' + T[task])} icon={Database} />
<div class="cl">
{#if task === 'phpmyadmin'}
	<p>{$t('dbs.pma_desc')}</p><button class="btn primary" onclick={pma} disabled={busy}>{$t('dbs.pma_open')} <ExternalLink size={14} /></button>
{:else if !d}<p class="muted">{$t('common.loading')}</p>
{:else if task === 'postgresql'}
	{#if d.status === 'not_installed'}
		<p>{$t('dbs.pg_missing')}</p><button class="btn primary" onclick={() => pg('install')} disabled={busy} aria-busy={busy}>{$t('dbs.pg_install')}</button>
		{#if busy}<p role="status">{$t('dbs.pg_installing')}</p>{/if}
	{:else}
		<p>{d.status === 'ok' ? $t('dbx.pg_version', { v: d.version }) : $t('dbx.pg_unreachable')}</p>
		<h2>{$t('dbs.pg_access')}</h2><p>{$t('dbs.pg_access_desc')}</p><button class="btn primary" onclick={() => pg('access')} disabled={busy}>{$t('dbs.pg_access')}</button>
		<h2>{$t('dbs.pg_users')}</h2><p>{$t('dbs.pg_users_desc')}</p><button class="btn primary" onclick={() => pg('users')} disabled={busy || d.status !== 'ok'}>{$t('dbs.pg_users')}</button>
		<h2>{$t('dbs.pg_password')}</h2><p>{$t('dbs.pg_password_desc')}</p>
		<form onsubmit={(e) => { e.preventDefault(); pg('password', { password: pw }); }}><PasswordPair bind:value={pw} id="pgpw" /><button class="btn primary" disabled={busy || d.status !== 'ok'}>{$t('dbs.change_pw')}</button></form>
	{/if}
{:else if task === 'root-password'}
	{#if d.engine === 'MySQL'}<div class="callout"><p>{$t('dbs.root_mysql')}</p></div>
	{:else}<p>{$t('dbs.root_desc')}</p>
		<form onsubmit={(e) => { e.preventDefault(); rootPw(); }}><PasswordPair bind:value={pw} id="rootpw" /><button class="btn primary" disabled={busy}>{$t('dbs.change_pw')}</button></form>{/if}
{:else if task === 'user-password'}
	<p>{$t('dbs.user_desc')}</p>
	<form onsubmit={(e) => { e.preventDefault(); userPw(); }}><label for="dbu"><b>{$t('dbs.db_user')}</b></label><select id="dbu" class="w gap" bind:value={pick} required><option value="">{$t('dbs.select')}</option>{#each owned(d.users) as x}<option value={String(x.id)}>{x.name}</option>{/each}</select>
		<PasswordPair bind:value={pw} id="upw" /><button class="btn primary" disabled={busy || !pick}>{$t('dbs.change_pw')}</button></form>
{:else if task === 'repair'}
	<p>{$t('dbs.repair_desc')}</p>
	<form onsubmit={(e) => { e.preventDefault(); repair(); }}><label for="dbn"><b>{$t('dbs.pick_db')}</b></label><select id="dbn" class="w gap" size="12" bind:value={pick} required>{#each owned(d.databases) as x}<option value={String(x.id)}>{x.name}</option>{/each}</select><button class="btn primary" disabled={busy || !pick} aria-busy={busy}>{$t('dbs.repair')}</button></form>
	{#if res}<h2>{res.name}</h2><table class="ct" style="max-width:900px"><thead><tr><th>{$t('dbs.table')}</th><th>{$t('sst.status')}</th></tr></thead><tbody>{#each res.tables as x}<tr><td>{x.table}</td><td>{#if x.failed}<CircleX size={15} color="var(--red)" />{:else}<CircleCheck size={15} color="var(--green)" />{/if} {x.no_repair ? $t('dbs.no_repair') : x.text}</td></tr>{:else}<tr><td class="none" colspan="2">{$t('dbs.no_tables')}</td></tr>{/each}</tbody></table>{/if}
{:else if task === 'map'}
	<p>{$t('dbs.map_desc')}</p>
	{#if !free.length}<div class="callout"><p>{$t('dbs.map_none')}</p></div>
	{:else}<form onsubmit={(e) => { e.preventDefault(); adopt(); }}>
		<label for="mp"><b>{$t('dbs.map_what')}</b></label><select id="mp" class="w gap" bind:value={pick} required><option value="">{$t('dbs.select')}</option><optgroup label={$t('tools.manage_databases')}>{#each free.filter((x) => !x.user) as x}<option value={'d:' + x.name}>{x.name}</option>{/each}</optgroup><optgroup label={$t('tools.manage_db_users')}>{#each free.filter((x) => x.user) as x}<option value={'u:' + x.name}>{x.name}</option>{/each}</optgroup></select>
		<label for="ma"><b>{$t('dbs.account')}</b></label><select id="ma" class="w gap" bind:value={acc} required><option value="">{$t('dbs.select')}</option>{#each accounts as a}<option value={String(a.id)}>{a.username} ({a.primary_domain})</option>{/each}</select>
		{#if chosen && acc}<label for="mn"><b>{$t('dbs.new_name')}</b></label><div class="ig w" style="margin-bottom:20px"><span>{prefix}</span><input id="mn" bind:value={name} required pattern="[a-z0-9_]+" maxlength={(chosen.user ? 32 : 64) - prefix.length} /></div><p class="muted">{$t('dbs.map_note')}</p>{/if}
		<button class="btn primary" disabled={busy || !chosen || !acc}>{$t('dbs.assign')}</button></form>{/if}
{:else if task === 'hosts'}
	<p>{$t('dbs.hosts_desc')}</p>
	{#if !d.remote_enabled}<div class="callout warn"><p>{$t('dbs.hosts_off')} <a href={u('/db-settings')}>{$t('tools.db_settings')}</a></p></div>{/if}
	<form onsubmit={(e) => { e.preventDefault(); saveHosts(); }}><textarea class="w gap mono" rows="10" bind:value={hosts} aria-label={$t('tools.db_hosts')} placeholder="192.0.2.10" spellcheck="false"></textarea><button class="btn primary" disabled={busy}>{$t('common.save')}</button></form>
{:else if task === 'processes'}
	<p><button class="btn" onclick={load}>{$t('common.refresh')}</button></p>
	<div class="tw"><table class="ct"><thead><tr><th>{$t('dbs.p_id')}</th><th>{$t('dbs.p_user')}</th><th>{$t('dbs.p_host')}</th><th>{$t('dbs.p_db')}</th><th>{$t('dbs.p_command')}</th><th>{$t('dbs.p_time')}</th><th>{$t('dbs.p_state')}</th><th>{$t('dbs.p_info')}</th></tr></thead><tbody>{#each d.processes as p (p.id)}<tr><td>{p.id}</td><td>{p.user}</td><td>{p.host}</td><td>{p.db || '—'}</td><td>{p.command}</td><td>{p.seconds}</td><td>{p.state || '—'}</td><td class="mono small" style="overflow-wrap:anywhere">{p.query || '—'}</td></tr>{:else}<tr><td class="none" colspan="8">{$t('sys.none')}</td></tr>{/each}</tbody></table></div>
{/if}
</div>
{/if}
