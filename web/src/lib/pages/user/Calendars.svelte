<script>
	// Calendars and Contacts: Configuration, Sharing (/calendars/sharing) and Management (/calendars/manage).
	import { CalendarDays, CalendarCog, Share2, Plus, Pencil, Trash2, Copy } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import { page } from '$app/state';
	import { bare } from '$lib/nav.js';
	import { TableState } from '$lib/table.svelte.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import SortTh from '$lib/components/SortTh.svelte';

	const view = bare(page.url.pathname).endsWith('/sharing') ? 'sharing' : bare(page.url.pathname).endsWith('/manage') ? 'manage' : 'config';
	const TITLE = { config: 'tools.calendars', sharing: 'tools.calendars_sharing', manage: 'tools.calendars_manage' }[view];
	const ICON = { config: CalendarDays, sharing: Share2, manage: CalendarCog }[view];
	let info = $state(null), who = $state(''), colls = $state(null), shares = $state(null), busy = $state(false);
	let f = $state(null), s = $state({ owner: '', collection: '', with: '', write: false });
	const ready = $derived(info && ['active', 'ok', 'inactive'].includes(info.status));

	async function run(fn, done) { busy = true; try { await fn(); done && ok(done); } catch (e) { showErr(e); } busy = false; }
	async function list(a) { colls = null; try { colls = (await api.get('/user/calendars/collections?account=' + encodeURIComponent(a))).collections; } catch (e) { colls = []; showErr(e); } }
	run(async () => {
		info = await api.get('/user/calendars');
		if (info.status === 'not_installed') { colls = []; shares = []; return; }
		who = s.owner = info.accounts[0];
		await list(who);
		if (view === 'sharing') { reset(); shares = (await api.get('/user/calendars/shares')).shares; }
	});
	const type = (c) => $t(c.type === 'calendar' ? 'cal.calendar' : 'cal.contacts');
	const tbl = new TableState(() => colls ?? [], { key: 'name', size: 200, get: { type } });
	const stb = new TableState(() => shares ?? [], { key: 'owner', size: 200 });
	function reset() { s.with = info.accounts.find((a) => a !== s.owner) ?? ''; s.collection = colls?.[0]?.id ?? ''; s.write = false; }
	const owner = async () => { await list(s.owner); reset(); };
	const share = (e) => { e.preventDefault(); run(async () => { shares = (await api.post('/user/calendars/shares', { ...s })).shares; }, 'cal.shared'); };
	const unshare = (x) => ask('cal.unshare_q', { name: x.name, with: x.with }) && run(async () => { shares = (await api.del('/user/calendars/shares/' + x.id)).shares; }, 'common.deleted');
	const save = (e) => { e.preventDefault(); run(async () => {
		const body = { account: who, type: f.type, name: f.name, description: f.description, color: f.color };
		await (f.id ? api.put('/user/calendars/collections/' + f.id, body) : api.post('/user/calendars/collections', body));
		f = null; await list(who);
	}, 'common.saved'); };
	const del = (c) => ask('cal.delete_q', { name: c.name }) && run(async () => { await api.del('/user/calendars/collections/' + c.id + '?account=' + encodeURIComponent(who)); await list(who); }, 'common.deleted');
	const copy = async (x) => { try { await navigator.clipboard.writeText(x); ok('cal.copied'); } catch { showErr({ code: 'clipboard' }); } };
	const base = $derived((info?.url ?? '').replace(/dav\/$/, ''));
</script>

{#snippet account(fn)}<label for="ac"><b>{$t('cal.account')}</b></label><select id="ac" class="w" bind:value={who} onchange={fn}>{#each info.accounts as a}<option>{a}</option>{/each}</select>{/snippet}

<PageHead title={$t(TITLE)} icon={ICON} />
<div class="cl">
<p>{$t('cal.lead_' + view)}</p>
{#if !info}<p>{$t('common.loading')}</p>
{:else if !ready}<p class="badge amber" role="status">{$t('v11.not_installed')} {info.reason}</p>
{:else if view === 'config'}
	{@render account(() => list(who))}
	<h2>{$t('cal.manual')}</h2>
	<section class="bx"><h4>{$t('cal.ssl')}</h4><dl>
		<dt>{$t('cal.username')}</dt><dd><input class="w" readonly value={who} aria-label={$t('cal.username')} /></dd>
		<dt>{$t('common.password')}</dt><dd>{$t(who.includes('@') ? 'cal.pw_box' : 'cal.pw_account')}</dd>
		<dt>{$t('cal.server')}</dt><dd><input class="w" readonly value={base} aria-label={$t('cal.server')} /></dd>
		<dt>{$t('cal.server_alt')}</dt><dd><input class="w" readonly value={info.url + who + '/'} aria-label={$t('cal.server_alt')} /></dd></dl></section>
	<h2>{$t('cal.direct')}</h2><p>{$t('cal.direct_text')}</p><h3>{$t('cal.secure')}</h3>
	<div class="tw"><table class="ct"><thead><tr><SortTh {tbl} key="name" label={$t('cal.name')} /><th>{$t('cal.description')}</th><SortTh {tbl} key="type" label={$t('cal.type')} /><th>URL</th></tr></thead>
		<tbody>{#each tbl.page as c (c.id)}<tr><td>{c.name}</td><td>{c.description}</td><td>{type(c)}</td><td>{c.url} <button class="linkbtn" aria-label={$t('common.copy')} onclick={() => copy(c.url)}><Copy size={13} /></button></td></tr>
		{:else}<tr><td colspan="4" class="none">{$t(colls ? 'cal.none' : 'common.loading')}</td></tr>{/each}</tbody></table></div>
{:else if view === 'sharing'}
	<section class="bx"><h4>{$t('cal.share')}</h4><form onsubmit={share} class="in">
		<label for="so"><b>{$t('cal.select_user')}</b></label><select id="so" class="w" bind:value={s.owner} onchange={owner}>{#each info.accounts as a}<option>{a}</option>{/each}</select>
		<label for="sc"><b>{$t('cal.select_coll')}</b></label><select id="sc" class="w" required bind:value={s.collection}>{#each colls ?? [] as c}<option value={c.id}>{c.name} ({type(c)})</option>{/each}</select>
		<label for="sw"><b>{$t('cal.share_with')}</b></label><select id="sw" class="w" required bind:value={s.with}>{#each info.accounts.filter((a) => a !== s.owner) as a}<option>{a}</option>{/each}</select>
		{#if info.accounts.length < 2}<p class="muted">{$t('cal.need_two')}</p>{/if}
		<label class="r"><input type="checkbox" bind:checked={s.write} /> {$t('cal.allow_edit')}</label>
		<button class="btn primary sh" aria-busy={busy} disabled={busy || !s.collection || !s.with}><Plus size={13} /> {$t('common.create')}</button> <button type="button" class="linkbtn" onclick={reset}>{$t('cal.reset')}</button></form></section>
	<h2>{$t('cal.shared_colls')}</h2><p>{$t('cal.shared_text')}</p>
	<div class="tw"><table class="ct"><thead><tr><SortTh tbl={stb} key="owner" label={$t('cal.owner')} /><SortTh tbl={stb} key="name" label={$t('cal.name')} /><SortTh tbl={stb} key="path" label={$t('cal.path')} /><SortTh tbl={stb} key="with" label={$t('cal.with')} /><th>{$t('cal.perms')}</th><th>{$t('common.actions')}</th></tr></thead>
		<tbody>{#each stb.page as x (x.id)}<tr><td>{x.owner}</td><td>{x.name}</td><td>{x.url}</td><td>{x.with}</td><td>{$t(x.write ? 'cal.rw' : 'cal.ro')}</td><td><button class="linkbtn" disabled={busy} onclick={() => unshare(x)}><Trash2 size={13} /> {$t('common.delete')}</button></td></tr>
		{:else}<tr><td colspan="6" class="none">{$t(shares ? 'cal.shares_none' : 'common.loading')}</td></tr>{/each}</tbody></table></div>
{:else if f}
	<h2 class="first">{$t(f.id ? 'cal.edit' : 'cal.create')}</h2>
	<form onsubmit={save}>
		{#if !f.id}<label for="ct"><b>{$t('cal.type')}</b></label><select id="ct" class="w" bind:value={f.type}><option value="calendar">{$t('cal.calendar')}</option><option value="contacts">{$t('cal.contacts')}</option></select>{/if}
		<label for="cn"><b>{$t('cal.name')}</b></label><input id="cn" class="w gap" required maxlength="100" bind:value={f.name} />
		<label for="cd"><b>{$t('cal.description')}</b></label><input id="cd" class="w gap" maxlength="500" bind:value={f.description} />
		<label for="cc"><b>{$t('cal.color')}</b></label><input id="cc" class="co" type="color" bind:value={f.color} />
		<button class="btn primary sh" aria-busy={busy} disabled={busy}>{$t('common.save')}</button> <button type="button" class="btn sh" onclick={() => (f = null)}>{$t('common.cancel')}</button></form>
{:else}
	{@render account(() => list(who))}
	<p class="cr"><button class="btn primary sh" onclick={() => (f = { type: 'calendar', name: '', description: '', color: '#3a87ad' })}><Plus size={13} /> {$t('common.create')}</button></p>
	<div class="tw"><table class="ct"><thead><tr><SortTh {tbl} key="name" label={$t('cal.name')} /><SortTh {tbl} key="type" label={$t('cal.type')} /><SortTh {tbl} key="description" label={$t('cal.description')} /><th>{$t('common.actions')}</th></tr></thead>
		<tbody>{#each tbl.page as c (c.id)}<tr><td><i class="sq" style:background={c.color || '#999'}></i> {c.name}</td><td>{type(c)}</td><td>{c.description}</td>
			<td><button class="linkbtn" aria-label={$t('common.edit') + ' ' + c.name} onclick={() => (f = { ...c, color: c.color || '#3a87ad' })}><Pencil size={14} /></button> &nbsp; <button class="linkbtn" aria-label={$t('common.delete') + ' ' + c.name} disabled={busy} onclick={() => del(c)}><Trash2 size={14} /></button></td></tr>
		{:else}<tr><td colspan="4" class="none">{$t(colls ? 'cal.none' : 'common.loading')}</td></tr>{/each}</tbody></table></div>
{/if}
</div>

<style>
	.bx { border: 1px solid #428bca; border-radius: 4px; background: var(--card); max-width: 860px; } .bx h4 { margin: 0; background: #428bca; color: #fff; padding: 10px 15px; font-size: 16px; font-weight: 400; }
	dl { display: grid; grid-template-columns: 200px 1fr; gap: 12px 16px; padding: 18px 15px; margin: 0; align-items: center; } dt { font-weight: 600; text-align: right; } dd { margin: 0; }
	.in { padding: 16px 15px; } .r { display: flex !important; gap: 7px; align-items: center; margin-bottom: 16px !important; } .cr { text-align: right; } .co { display: block; width: 80px; height: 34px; margin-bottom: 20px; }
	.sq { display: inline-block; width: 13px; height: 13px; border-radius: 2px; vertical-align: -1px; margin-right: 4px; }
	@media (max-width: 700px) { dl { grid-template-columns: minmax(0, 1fr); } dt { text-align: left; } }
</style>
