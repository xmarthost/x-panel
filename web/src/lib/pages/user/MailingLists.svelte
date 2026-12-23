<script>
	// Mailing Lists: create, the lists, and the members and settings of one list.
	import { Users, Trash2, Search, Wrench, CircleArrowLeft } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import { TableState } from '$lib/table.svelte.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import SortTh from '$lib/components/SortTh.svelte';

	let lists = $state(null), domains = $state([]);
	let form = $state({ name: '', domain: '', owner: '', access: 'public' });
	let cur = $state(null), set = $state({ owner: '', access: 'public' });
	let subs = $state(null), addr = $state(''), search = $state(''), busy = $state(false);

	async function load() {
		try {
			const [l, d] = await Promise.all([api.get('/user/lists'), api.get('/user/domains')]);
			lists = l.lists; domains = d.filter((x) => x.kind !== 'sub').map((x) => x.name); form.domain ||= domains[0] ?? '';
			if (cur) cur = lists.find((x) => x.id === cur.id) ?? null;
		} catch (e) { lists ??= []; showErr(e); }
	}
	load();
	const access = (l) => $t(l.private ? 'mls.private' : 'mls.public');
	const tbl = new TableState(() => (lists ?? []).filter((l) => (l.address + ' ' + l.owner).toLowerCase().includes(search.trim().toLowerCase())), { key: 'address', size: 10, get: { access } });
	async function run(fn, done) { busy = true; try { await fn(); done && ok(done); } catch (e) { showErr(e); } busy = false; }
	const create = (e) => { e.preventDefault(); run(async () => { await api.post('/user/lists', { name: form.name, domain: form.domain, owner: form.owner, private: form.access === 'private' }); form.name = ''; await load(); }, 'mls.created'); };
	const save = (e) => { e.preventDefault(); run(async () => { await api.put('/user/lists/' + cur.id, { owner: set.owner, private: set.access === 'private' }); await load(); }, 'common.saved'); };
	const del = (l) => ask('dnsx.ml_delete_q', { address: l.address }) && run(async () => { await api.del('/user/lists/' + l.id); await load(); }, 'common.deleted');
	function manage(l) { cur = l; set = { owner: l.owner, access: l.private ? 'private' : 'public' }; subs = null; scrollTo(0, 0); run(async () => { subs = await api.get('/user/lists/' + l.id + '/subscribers'); }); }
	const add = (e) => { e.preventDefault(); run(async () => { subs = await api.post('/user/lists/' + cur.id + '/subscribers', { address: addr }); addr = ''; }, 'common.saved'); };
	const drop = (a) => ask('dnsx.ml_sub_del_q', { address: a }) && run(async () => { subs = await api.del('/user/lists/' + cur.id + '/subscribers?address=' + encodeURIComponent(a)); }, 'common.deleted');
</script>

{#snippet types(o)}<fieldset><legend>{$t('mls.access_type')}</legend>
	<label class="r"><input type="radio" name="acc" checked={o.access === 'public'} onchange={() => (o.access = 'public')} /> {$t('mls.public')} <small>{$t('mls.public_text')}</small></label>
	<label class="r"><input type="radio" name="acc" checked={o.access === 'private'} onchange={() => (o.access = 'private')} /> {$t('mls.private')} <small>{$t('mls.private_text')}</small></label></fieldset>{/snippet}

<PageHead title={$t('tools.mailing_lists')} icon={Users} />
<div class="cl">
{#if !cur}
	<p>{$t('mls.lead')}</p>
	<form onsubmit={create}>
		<h2>{$t('mls.create')}</h2>
		<label for="ln"><b>{$t('mls.name')}</b></label>
		<input id="ln" class="w g" bind:value={form.name} required maxlength="48" pattern="[a-z0-9][a-z0-9._\-]*" autocapitalize="off" spellcheck="false" />
		<label for="ld"><b>{$t('domains.domain')}</b></label>
		<select id="ld" class="w" bind:value={form.domain}>{#each domains as d}<option>{d}</option>{/each}</select>
		<label for="lo"><b>{$t('mls.admin_email')}</b></label>
		<input id="lo" type="email" class="w g" bind:value={form.owner} required maxlength="254" />
		{@render types(form)}
		<button class="btn primary sh" disabled={busy || !form.name || !form.owner || !form.domain}>{$t('common.add')}</button>
	</form>
	<h2>{$t('mls.current')}</h2>
	<div class="bar"><div class="ig sr"><input type="search" bind:value={search} placeholder={$t('common.search')} aria-label={$t('common.search')} /><span class="at"><Search size={13} /></span></div>
		<label>{$t('common.page_size')} <select value={tbl.size} onchange={(e) => tbl.setSize(Number(e.currentTarget.value))}>{#each [10, 20, 50, 100, 500] as n}<option value={n}>{n}</option>{/each}</select></label></div>
	<div class="tw"><table class="ct">
		<thead><tr><SortTh {tbl} key="address" label={$t('mls.name')} /><SortTh {tbl} key="bytes" label={$t('mls.usage')} /><SortTh {tbl} key="access" label={$t('mls.access')} /><SortTh {tbl} key="owner" label={$t('mls.admin')} /><th>{$t('mls.functions')}</th></tr></thead>
		<tbody>{#each tbl.page as l (l.id)}<tr><td>{l.address}</td><td>{$fmt.bytes(l.bytes)}</td><td>{access(l)}</td><td>{l.owner}</td>
			<td class="ac"><button class="linkbtn" onclick={() => manage(l)}><Wrench size={13} /> {$t('mls.manage')}</button> <button class="linkbtn" onclick={() => del(l)}><Trash2 size={13} /> {$t('common.delete')}</button></td></tr>
		{:else}<tr><td colspan="5" class="none">{lists ? $t('mls.none') : $t('common.loading')}</td></tr>{/each}</tbody>
	</table></div>
	{#if tbl.pages > 1}<p class="pg"><button class="btn" disabled={tbl.pageNo <= 1} onclick={() => tbl.go(tbl.pageNo - 1)}>&lt;</button> {tbl.pageNo} / {tbl.pages} <button class="btn" disabled={tbl.pageNo >= tbl.pages} onclick={() => tbl.go(tbl.pageNo + 1)}>&gt;</button></p>{/if}
{:else}
	<h2 class="first">{cur.address}</h2>
	{#if subs?.status === 'not_installed'}<p class="badge amber" role="status">{$t('errors.mlist_not_installed')} {subs.reason}</p>{/if}
	<h3>{$t('mls.members')}</h3>
	<form class="find" onsubmit={add}><input type="email" class="w" bind:value={addr} required maxlength="254" placeholder="name@example.com" aria-label={$t('dnsx.ml_sub_addr')} /><button class="btn primary sh" disabled={busy}>{$t('common.add')}</button></form>
	<div class="tw"><table class="ct"><thead><tr><th style="width:60%">{$t('aut.email')}</th><th>{$t('common.actions')}</th></tr></thead>
		<tbody>{#each subs?.subscribers ?? [] as a}<tr><td>{a}</td><td><button class="linkbtn" onclick={() => drop(a)}><Trash2 size={13} /> {$t('common.delete')}</button></td></tr>
		{:else}<tr><td colspan="2" class="none">{subs ? $t('dnsx.ml_subs_empty') : $t('common.loading')}</td></tr>{/each}</tbody></table></div>
	<form onsubmit={save}>
		<h3 class="sp">{$t('mls.settings')}</h3>
		<label for="so"><b>{$t('mls.admin_email')}</b></label>
		<input id="so" type="email" class="w g" bind:value={set.owner} required maxlength="254" />
		{@render types(set)}
		<button class="btn primary sh" disabled={busy}>{$t('common.save')}</button>
		<p class="back"><button type="button" class="linkbtn" onclick={() => (cur = null)}><CircleArrowLeft size={14} /> {$t('dlv.back')}</button></p>
	</form>
{/if}
</div>

<style>
	.g { display: block; margin-bottom: 16px; }
	fieldset { border: 0; padding: 0; margin: 20px 0 22px; } legend { font-weight: 600; margin-bottom: 9px; padding: 0; }
	.r { display: flex; gap: 6px; align-items: center; margin-bottom: 2px; } small { color: var(--muted); }
	.bar { display: flex; justify-content: space-between; align-items: center; margin: 10px 0 14px; } .sr { width: 359px; } .bar .ig, .bar select { height: 34px; } .bar select { width: 66px; }
	.sr .at { padding: 0 13px; border: 1px solid #ccc; border-left: 0; }
	.ac { display: flex; gap: 14px; } .pg { text-align: right; margin-top: 16px; } .sp { margin-top: 40px; }
</style>
