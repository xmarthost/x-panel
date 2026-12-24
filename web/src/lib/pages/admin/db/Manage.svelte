<script>
	// Manage Databases and Manage Database Users: every one on the server, with its owner.
	import { Database } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { u } from '$lib/nav.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import { TableState } from '$lib/table.svelte.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import SortTh from '$lib/components/SortTh.svelte';
	import Pager from '$lib/components/Pager.svelte';
	import PasswordPair from '$lib/components/PasswordPair.svelte';
	let { params } = $props();
	const users = $derived(params.kind === 'users');
	let d = $state(null), q = $state(''), open = $state(''), name = $state(''), pw = $state(''), busy = $state(false);
	const load = () => api.get('/admin/databases').then((r) => (d = r)).catch(showErr);
	load();
	const rows = $derived(d ? (users ? d.users : d.databases) : []);
	const tbl = new TableState(() => rows.filter((x) => (x.name + ' ' + x.account).toLowerCase().includes(q.trim().toLowerCase())), { key: 'name', size: 50 });
	$effect(() => { q; params.kind; tbl.reset(); });
	$effect(() => { params.kind; open = ''; });
	const base = (x) => `/admin/as/${x.account_id}/user/${users ? 'db-users' : 'databases'}/${x.id}`;
	const show = (what, x) => { const k = what + x.name; open = open === k ? '' : k; name = x.name.slice(x.account.length + 1); pw = ''; };
	async function run(fn) { if (busy) return; busy = true; try { await fn(); open = ''; await load(); } catch (e) { showErr(e); } busy = false; }
	const rename = (x) => run(async () => { const r = await api.put(base(x) + '/name', { name }); ok('dbs.renamed', { name: r.name }); });
	const setPw = (x) => run(async () => { await api.put(base(x) + '/password', { password: pw }); ok('dbs.pw_done', { user: x.name }); });
	const drop = (x) => { if (ask('dbs.drop_confirm', { name: x.name })) run(async () => { await api.del(base(x)); ok('dbs.dropped', { name: x.name }); }); };
</script>

<PageHead title={$t(users ? 'tools.manage_db_users' : 'tools.manage_databases')} icon={Database} />
<p>{$t(users ? 'dbs.users_desc' : 'dbs.dbs_desc')}</p>
<div class="tools"><input type="search" bind:value={q} placeholder={$t('common.search')} aria-label={$t('common.search')} /><span class="muted">{$t('fn.total', { n: tbl.total })}</span></div>
<div class="tw"><table class="lt"><thead><tr><SortTh {tbl} key="name" label={$t('dbs.name')} /><SortTh {tbl} key="account" label={$t('acc.owner')} />{#if users}<th>{$t('dbs.p_host')}</th>{:else}<SortTh {tbl} key="size" label={$t('sys.size')} />{/if}<th>{$t('common.actions')}</th></tr></thead>
	<tbody>{#each tbl.page as x (x.name)}
		<tr><td>{x.name}</td><td>{x.account || '—'}</td><td>{users ? x.hosts.join(', ') : $fmt.bytes(x.size)}</td><td>
			{#if x.id}<div class="acts" style="justify-content:flex-start"><button class="linkbtn" aria-expanded={open === 'r' + x.name} onclick={() => show('r', x)}>{$t('dbs.rename')}</button>{#if users}<button class="linkbtn" aria-expanded={open === 'p' + x.name} onclick={() => show('p', x)}>{$t('dbs.change_pw')}</button>{/if}<button class="linkbtn" onclick={() => drop(x)}>{$t('common.delete')}</button></div>
			{:else}<a href={u('/database/map')}>{$t('dbs.assign')}</a>{/if}</td></tr>
		{#if open === 'r' + x.name}<tr><td colspan="4"><form class="in" onsubmit={(e) => { e.preventDefault(); rename(x); }}><label for="rn"><b>{$t('dbs.rename_to')}</b></label><div class="ig"><span>{x.account}_</span><input id="rn" bind:value={name} required pattern="[a-z0-9_]+" maxlength={(users ? 32 : 64) - x.account.length - 1} /></div><p class="muted small">{$t('dbs.rename_note')}</p><button class="btn primary" disabled={busy}>{$t('dbs.submit')}</button> <button type="button" class="linkbtn" onclick={() => (open = '')}>{$t('common.close')}</button></form></td></tr>{/if}
		{#if open === 'p' + x.name}<tr><td colspan="4"><form class="in cl" onsubmit={(e) => { e.preventDefault(); setPw(x); }}><PasswordPair bind:value={pw} id="mpw" /><button class="btn primary" disabled={busy}>{$t('dbs.submit')}</button> <button type="button" class="linkbtn" onclick={() => (open = '')}>{$t('common.close')}</button></form></td></tr>{/if}
	{:else}<tr><td class="empty" colspan="4">{$t(d ? 'sys.none' : 'common.loading')}</td></tr>{/each}</tbody></table></div>
<Pager {tbl} sizes={[20, 50, 100, 200]} />

<style>.tools { display: flex; gap: 16px; align-items: center; margin: 14px 0; } .tools input { width: 360px; max-width: 100%; } .in { max-width: 560px; padding: 6px 0 10px; } .in .ig { margin: 6px 0; }</style>
