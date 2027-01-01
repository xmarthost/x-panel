<script>
	// Domains: the list, "Create a New Domain" (one form for domains, subdomains and aliases) and "Manage".
	import { Globe, ExternalLink, House, Wrench, TriangleAlert, CircleHelp, Reply, Trash2, ChevronDown, Search, RefreshCw } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, showWarnings, ok, ask, qs } from '$lib/util.js';
	import { u } from '$lib/nav.js';
	import { session } from '$lib/stores.js';
	import { TableState } from '$lib/table.svelte.js';
	import { matches } from '$lib/search.js';
	import { toAsciiDomain, typedDomainProblem, relPathProblem } from '$lib/validate.js';
	import { customValidity } from '$lib/a11y.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import SortTh from '$lib/components/SortTh.svelte';
	import Pager from '$lib/components/Pager.svelte';

	let list = $state(null);
	let rules = $state([]);
	let mode = $state(qs('new') === '1' ? 'create' : 'list'); // list | create | manage
	let cur = $state(null);
	let busy = $state(false);
	let search = $state('');
	let picked = $state([]);
	let menu = $state(false);
	let help = $state({});
	const blank = () => ({ name: '', share: $session?.ui?.share_docroot ?? true, root: '', own: false, exact: false }); // own: the folder was typed; exact: "just use"
	let f = $state(blank());

	async function load() {
		try { [list, rules] = await Promise.all([api.get('/user/domains'), api.get('/user/redirects')]); picked = []; if (cur) cur = list.find((d) => d.id === cur.id) ?? null; } catch (e) { list ??= []; showErr(e); }
	}
	load();

	const main = $derived(list?.find((d) => d.kind === 'main'));
	const home = $derived($session?.user?.role === 'admin' ? '~' : '/home/' + $session?.user?.username);
	const redir = (d) => rules.find((r) => !r.path && (r.domain_id === d.id || r.domain === ''))?.target ?? '';
	const cert = (d) => (d.kind === 'alias' ? list.find((p) => p.id === d.parent_id)?.ssl_status : d.ssl_status) === 'active';
	const forced = (d) => cert(d) && (d.kind === 'alias' ? list.find((p) => p.id === d.parent_id)?.force_https : d.force_https);
	const files = (d) => u('/files?path=' + encodeURIComponent(d.docroot));
	const tbl = new TableState(() => (list ?? []).filter((d) => !search.trim() || matches(d.name + ' ' + d.docroot, search)), { key: 'name', size: 20, get: { redirect: redir, https: (d) => (forced(d) ? 1 : 0) } });
	$effect(() => { search; tbl.reset(); });
	const can = (d) => d.kind !== 'alias' && d.ssl_status === 'active';
	const all = (on) => (picked = on ? tbl.page.filter(can).map((d) => d.id) : []);

	async function force(ids, on) {
		menu = false; busy = true;
		try { await api.post('/user/domains/force-https', { ids, on }); ok('common.saved'); } catch (e) { showErr(e); }
		busy = false; load();
	}
	function show(m, d = null) { mode = m; cur = d; f = m === 'manage' ? { root: rootOf(d) } : blank(); scrollTo(0, 0); }

	// ---- create -----------------------------------------------------------------------------------
	let ascii = $derived(f.name?.trim() ? toAsciiDomain(f.name) : '');
	let problem = $derived(f.name?.trim() ? typedDomainProblem(f.name) : null);
	let owner = $derived((list ?? []).filter((d) => (d.kind === 'main' || d.kind === 'addon') && ascii.endsWith('.' + d.name)).sort((a, b) => b.name.length - a.name.length)[0]);
	let maybe = $derived(ascii && main && !owner && !f.exact && !/^www\./.test(ascii) ? ascii.split('.')[0] + '.' + main.name : '');
	$effect(() => { if (mode === 'create' && !f.own) f.root = ascii; });
	let rootProblem = $derived(mode === 'list' || (mode === 'create' && f.share) ? null : f.root?.trim() ? relPathProblem(f.root) : 'val.docroot_needed');
	const PUB = 'public_html/';
	const clean = (p) => p.trim().replace(/^\/+|\/+$/g, '');
	async function create(e) {
		e.preventDefault();
		if (problem || rootProblem) return;
		const more = e.submitter?.value === 'more';
		busy = true;
		try {
			const r = await api.post('/user/domains', { name: ascii, share_docroot: f.share, docroot: f.share ? '' : PUB + clean(f.root) });
			ok('domains.created_root', { name: r.name, root: '/' + r.docroot });
			showWarnings(r);
			await load();
			show(more ? 'create' : 'list');
		} catch (err) { showErr(err); }
		busy = false;
	}

	// ---- manage -----------------------------------------------------------------------------------
	const under = (d) => d.docroot.startsWith(PUB); // older sites may live outside public_html
	const rootOf = (d) => (under(d) ? d.docroot.slice(PUB.length) : d.docroot);
	async function update(e) {
		e.preventDefault();
		if (rootProblem) return;
		busy = true;
		try { await api.put('/user/domains/' + cur.id, { docroot: (under(cur) ? PUB : '') + clean(f.root) }); ok('common.saved'); await load(); if (cur) f = { root: rootOf(cur) }; } catch (err) { showErr(err); }
		busy = false;
	}
	async function remove() {
		if (!ask('domains.confirm_delete', { name: cur.name })) return;
		busy = true;
		try { const r = await api.del('/user/domains/' + cur.id); ok('domains.deleted', { name: cur.name }); showWarnings(r); show('list'); load(); } catch (err) { showErr(err); }
		busy = false;
	}
</script>

<svelte:window onclick={() => (menu = false)} onkeydown={(e) => e.key === 'Escape' && (menu = false)} />
<PageHead title={$t('domains.title')} icon={Globe} />
{#if mode === 'list'}<nav class="bc"><a href={location.pathname + location.search} aria-current="page">{$t('domains.list')}</a></nav>{:else}<nav class="bc" aria-label={$t('shell.breadcrumbs')}><button class="linkbtn" onclick={() => show('list')}>{$t('domains.list')}</button> / <a href={location.pathname + location.search} aria-current="page">{$t(mode === 'create' ? 'domains.create' : 'domains.manage_title')}</a></nav>{/if}
<p class="lead">{$t('domains.lead')}</p>

{#snippet q(k)}<button type="button" class="qm" aria-expanded={!!help[k]} aria-label={$t('eml.show_help')} onclick={() => (help[k] = !help[k])}><CircleHelp size={13} /></button>{/snippet}
{#snippet docroot(d)}<a class="dr" href={files(d)} target="_blank" rel="noopener"><House size={15} strokeWidth={2.6} /> /{d.docroot}</a>{/snippet}
{#snippet ret()}<button type="button" class="linkbtn rt" onclick={() => show('list')}><Reply size={14} /> {$t('domains.return')}</button>{/snippet}

{#if mode === 'create'}
	<form class="pn" onsubmit={create}>
		<h2>{$t('domains.create')}</h2>
		<div class="bd">
			<label class="lb" for="dn">{$t('domains.domain')} {@render q('name')}</label>
			<p class="h">{$t('domains.name_text')}</p>{#if help.name}<p class="h">{$t('domains.name_help')}</p>{/if}
			<input id="dn" bind:value={f.name} oninput={() => (f.exact = false)} placeholder="my.example.com" required maxlength="254" autocapitalize="off" autocomplete="off" spellcheck="false" use:customValidity={problem} aria-invalid={problem ? 'true' : undefined} />
			{#if problem}<small class="field-err">{$t(problem)}</small>
			{:else if maybe}<div class="mb"><button type="button" onclick={() => (f.name = maybe)}>{$t('domains.did_you_mean', { name: maybe })}</button><button type="button" onclick={() => (f.exact = true)}><i>{$t('domains.just_use', { name: ascii })}</i></button></div>
			{:else if ascii !== f.name.trim().toLowerCase()}<small>{$t('domains.idn_note', { ascii })}</small>{/if}
			<div class="sh"><input id="dshare" type="checkbox" bind:checked={f.share} /><div><label for="dshare"><b>{$t('domains.share', { root: home + '/' + (main?.docroot ?? 'public_html'), name: main?.name ?? '' })}</b></label> {@render q('share')}
				<p class="h">{$t('domains.share_text', { name: main?.name ?? '' })} <b>{$t('domains.share_final')}</b></p>{#if help.share}<p class="h">{$t('domains.share_help')}</p>{/if}</div></div>
			{#if !f.share}
				<label class="lb" for="dr">{$t('domains.docroot_fs')} {@render q('root')}</label>
				<p class="h">{$t('domains.docroot_text')}</p>{#if help.root}<p class="h">{$t('domains.docroot_help')}</p>{/if}
				<div class="ig"><span class="ad"><House size={15} strokeWidth={2.6} /> /public_html/</span><input id="dr" bind:value={f.root} oninput={() => (f.own = true)} required use:customValidity={rootProblem} aria-invalid={rootProblem ? 'true' : undefined} autocapitalize="off" spellcheck="false" /></div>
				{#if rootProblem && f.root}<small class="field-err">{$t(rootProblem)}</small>{/if}
			{/if}
			<div class="ac"><button class="btn primary sh1" value="one" disabled={busy || !ascii || !!problem}>{#if busy}<RefreshCw size={14} class="spin" /> {/if}{$t('domains.submit')}</button><button class="btn sh1" value="more" disabled={busy || !ascii || !!problem}>{$t('domains.submit_more')}</button>{@render ret()}</div>
		</div>
	</form>
{:else if mode === 'manage' && cur}
	<h2 class="mh">{$t('domains.manage_named_h', { name: cur.name })}</h2>
	<div class="mg">
		<div>
			{#if cur.kind === 'main' || cur.kind === 'alias'}
				<section class="pn"><h2 class="up">{$t('domains.update')}</h2><div class="bd"><p>{$t(cur.kind === 'main' ? 'domains.main_fixed' : 'domains.alias_fixed', { name: cur.parent_name })}</p></div><div class="ft"><span></span>{@render ret()}</div></section>
			{:else}
				<form class="pn" onsubmit={update}><h2 class="up">{$t('domains.update')}</h2>
					<div class="bd"><label class="lb" for="mr">{$t('domains.new_docroot')} {@render q('root')}</label><p class="h">{$t('domains.new_docroot_text')}</p>{#if help.root}<p class="h">{$t('domains.docroot_help')}</p>{/if}
						<div class="ig"><span class="ad"><House size={15} strokeWidth={2.6} />{under(cur) ? '/public_html/' : '/'}</span><input id="mr" bind:value={f.root} required use:customValidity={rootProblem} aria-invalid={rootProblem ? 'true' : undefined} autocapitalize="off" spellcheck="false" /></div>
						{#if rootProblem}<small class="field-err">{$t(rootProblem)}</small>{/if}</div>
					<div class="ft"><button class="btn primary" disabled={busy || clean(f.root ?? '') === rootOf(cur)}>{$t('domains.update_btn')}</button>{@render ret()}</div></form>
			{/if}
			{#if cur.kind !== 'main'}
				<section class="pn rm"><h2 class="up">{$t('domains.remove')}</h2><div class="bd"><p><b>{$t('common.warning')}:</b> {$t('domains.remove_text', { name: cur.name, root: home + '/' + cur.docroot })}</p>
					<button class="btn danger sh1" disabled={busy} onclick={remove}><Trash2 size={14} /> {$t('domains.remove_btn')}</button></div></section>
			{/if}
		</div>
		<aside>
			<section class="inf"><h2 class="up">{$t('domains.info')}</h2><dl><div><dt>{$t('domains.domain')}:</dt><dd>{cur.name}</dd></div><div><dt>{$t('domains.redirects_to')}:</dt><dd>{redir(cur) || $t('domains.not_redirected')}</dd></div><div class="w"><dt>{$t('domains.docroot')}:</dt><dd>{@render docroot(cur)}</dd></div></dl></section>
			<section class="pn res"><h2>{$t('domains.resources')}</h2><ul>
				{#if cur.kind !== 'alias'}<li><a href={u('/email/accounts?new=1&domain=' + cur.name)} target="_blank" rel="noopener">{$t('domains.create_mail')} <ExternalLink size={13} /></a></li>{/if}
				{#if cur.kind !== 'sub'}<li><a href={u('/dns/' + cur.name)} target="_blank" rel="noopener">{$t('domains.zone')} <ExternalLink size={13} /></a></li>{/if}
				<li><a href={u('/redirects')} target="_blank" rel="noopener">{$t('domains.modify_redirects')} <ExternalLink size={13} /></a></li></ul></section>
		</aside>
	</div>
{:else}
	<form class="ig s" role="search" onsubmit={(e) => e.preventDefault()}><input type="search" bind:value={search} placeholder={$t('common.search')} aria-label={$t('common.search')} /><button aria-label={$t('common.search')}><Search size={14} /></button></form>
	<div class="rg">{$t('domains.range', { from: tbl.from, to: tbl.to, total: tbl.total })}</div>
	<div class="bar">
		<span class="pk"><input type="checkbox" checked={picked.length > 0 && picked.length === tbl.page.filter(can).length} onchange={(e) => all(e.currentTarget.checked)} aria-label={$t('common.select_all')} /></span>
		<div class="sp"><button class="btn" disabled={busy || !picked.length} onclick={() => force(picked, true)}>{$t('domains.force_on')}</button><button class="btn" aria-label={$t('common.actions')} aria-expanded={menu} disabled={busy || !picked.length} onclick={(e) => { e.stopPropagation(); menu = !menu; }}><ChevronDown size={13} /></button>
			{#if menu}<div class="mn"><button onclick={() => force(picked, false)}>{$t('domains.force_off')}</button></div>{/if}</div>
		<button class="btn primary sh1 cr" onclick={() => show('create')}>{$t('domains.create')}</button>
	</div>
	<div class="tw"><table class="dt">
		<thead><tr><th class="c0"><span class="sr-only">{$t('common.select')}</span></th><SortTh {tbl} key="name" label={$t('domains.domain')} style="width:19.5%" /><SortTh {tbl} key="docroot" label={$t('domains.docroot')} style="width:19.5%" /><SortTh {tbl} key="redirect" label={$t('domains.redirects_to')} style="width:19.5%" /><SortTh {tbl} key="https" label={$t('domains.force')} style="width:19.5%" /><th>{$t('common.actions')}</th></tr></thead>
		<tbody>{#each tbl.page as d (d.id)}<tr>
			<td class="c0"><input type="checkbox" value={d.id} bind:group={picked} disabled={!can(d)} aria-label={d.name} /></td>
			<td><a href={(cert(d) ? 'https://' : 'http://') + d.name} target="_blank" rel="noopener"><ExternalLink size={14} /> {d.name}</a>{#if d.kind === 'main'}<br /><span class="mb1">{$t('domains.main')}</span>{/if}</td>
			<td>{@render docroot(d)}</td>
			<td>{redir(d) || $t('domains.not_redirected')}</td>
			<td><label class="sw" class:off={!can(d)}><input type="checkbox" role="switch" checked={forced(d)} disabled={!can(d) || busy} onchange={(e) => force([d.id], e.currentTarget.checked)} aria-label={$t('domains.force') + ' ' + d.name} /><i></i> <em>{$t(forced(d) ? 'common.on' : 'common.off')}</em></label>
				{#if !cert(d)}<span class="wr" title={$t('domains.no_cert')}><TriangleAlert size={14} fill="currentColor" stroke="var(--card)" /><span class="sr-only">{$t('domains.no_cert')}</span></span>{/if}</td>
			<td class="as"><button class="btn o" onclick={() => show('manage', d)} aria-label={$t('domains.manage_named', { name: d.name })}><Wrench size={13} /> {$t('common.manage')}</button>{#if d.kind !== 'alias'}<a class="btn o" href={u('/email/accounts?new=1&domain=' + d.name)} target="_blank" rel="noopener"><ExternalLink size={13} /> {$t('domains.create_email')}</a>{/if}</td>
		</tr>{:else}<tr><td colspan="6" class="empty">{$t(list ? 'common.none' : 'common.loading')}</td></tr>{/each}</tbody>
	</table></div>
	{#if tbl.pages > 1}<Pager {tbl} />{/if}
{/if}

<style>
	.lead { margin: 0 0 30px; font-size: 14px; }
	.pn { background: var(--card); border: 1px solid #ddd; border-radius: 4px; margin-bottom: 20px; box-shadow: 0 1px 1px rgb(0 0 0 / .05); } form.pn { width: 747px; max-width: 100%; } .mg form.pn { width: auto; }
	.pn > h2 { font-size: 14px; font-weight: 400; margin: 0; padding: 11px 15px; border-bottom: 1px solid #ddd; line-height: 18px; } .up { font-weight: 600 !important; text-transform: uppercase; letter-spacing: 1px; font-size: 14px; }
	.bd { padding: 24px 15px; } .bd p { font-size: 14px; margin: 0 0 12px; } .h { color: var(--muted); font-size: 13.5px !important; margin: 0 0 6px !important; }
	.lb { font-weight: 600; font-size: 14px; display: block; margin: 0 0 3px; } .qm { background: none; border: 0; color: var(--link); padding: 0 2px; cursor: pointer; vertical-align: middle; }
	.bd input:not([type='checkbox']) { width: 100%; height: 34px; } .bd .ig { display: flex; } .ad { display: inline-flex; align-items: center; gap: 4px; padding: 0 12px; background: #eee; border: 1px solid #ccc; border-right: 0; border-radius: 4px 0 0 4px; white-space: nowrap; font-size: 14px; } .ig input { border-radius: 0 4px 4px 0; }
	.mb button { display: block; width: 100%; text-align: left; background: var(--card); border: 1px solid #ddd; border-top: 0; padding: 8px 13px; color: var(--link); font: inherit; font-size: 13.5px; cursor: pointer; } .mb button:hover { background: var(--card-2); }
	.sh { display: flex; gap: 8px; margin: 34px 0 24px; } .sh input { margin-top: 4px; } .sh label { font-size: 14px; }
	.ac { display: flex; gap: 4px; margin-top: 28px; align-items: center; } .rt { margin-left: auto; display: inline-flex; gap: 4px; align-items: center; padding-right: 12px; } .sh1 { box-shadow: 0 1px 3px rgb(0 0 0 / .3); }
	.mh { font-size: 29px; font-weight: 400; margin: 0 0 8px; overflow-wrap: anywhere; } .mg { display: grid; grid-template-columns: minmax(0, 747px) minmax(0, 1fr); gap: 30px; max-width: 1141px; }
	.ft { display: flex; background: #f5f5f5; border-top: 1px solid #ddd; padding: 10px 15px; align-items: center; } .rm { border-color: #d9734e; } .rm > h2 { border: 0; } .rm .bd { padding-top: 14px; }
	.inf { border-top: 2px solid #555; padding: 20px 10px; margin-bottom: 30px; } .inf h2 { margin: 0 0 18px; } dl { margin: 0; font-size: 13.5px; } dl div { display: flex; justify-content: space-between; margin-bottom: 14px; gap: 10px; } dl .w { flex-wrap: wrap; } .w dd { margin-left: auto; } dd { margin: 0; overflow-wrap: anywhere; text-align: right; }
	.res ul { list-style: none; margin: 0; padding: 0; } .res li { padding: 13px 18px; font-size: 14px; } .res li + li { border-top: 1px solid #ddd; }
	.s { width: 379px; max-width: 100%; } .rg { text-align: right; font-size: 12.5px; margin: 4px 0; }
	.bar { display: flex; align-items: center; gap: 18px; margin-bottom: 9px; } .pk { width: 35px; height: 31px; display: grid; place-items: center; background: #eee; border: 1px solid #ccc; } .cr { margin-left: auto; } .sp { position: relative; display: flex; } .sp > .btn:first-child { border-radius: 3px 0 0 3px; } .sp > .btn:nth-child(2) { border-radius: 0 3px 3px 0; margin-left: -1px; padding: 0 7px; }
	.mn { position: absolute; top: 34px; left: 0; background: var(--card); border: 1px solid var(--border); box-shadow: var(--shadow-lg); z-index: 5; } .mn button { background: none; border: 0; padding: 9px 14px; font: inherit; color: var(--text); cursor: pointer; white-space: nowrap; }
	.dt :global(th) { text-align: left; font-weight: 400; padding: 9px 5px; border: solid #555; border-width: 1px 0 2px; font-size: 14px; } .dt :global(th .dim) { display: none; } .dt { width: 100%; border-collapse: collapse; font-size: 14px; } .dt :global(th .sortbtn) { color: var(--link); } .dt td { padding: 14px 5px; vertical-align: middle; border-top: 1px solid var(--border); overflow-wrap: anywhere; } .dt tbody tr:nth-child(odd) td { background: #f1f1f1; } .c0 { width: 30px; } .dt a :global(svg) { vertical-align: -2px; }
	.mb1 { display: inline-block; background: #428bca; color: #fff; font-size: 12px; font-weight: 600; border-radius: 2px; padding: 1px 8px; margin-top: 5px; } .dr :global(svg) { vertical-align: -2px; }
	.sw { display: inline-flex; align-items: center; gap: 8px; cursor: pointer; } .sw input { position: absolute; opacity: 0; width: 1px; height: 1px; } .sw i { width: 36px; height: 12px; border-radius: 6px; background: #ccc; position: relative; } .sw i::after { content: ''; position: absolute; left: 0; top: -3px; width: 18px; height: 18px; border-radius: 50%; background: #999; transition: left .12s; } .sw input:checked + i { background: #9dc3e6; } .sw input:checked + i::after { left: 18px; background: #428bca; } .sw input:focus-visible + i { outline: 2px solid var(--primary); outline-offset: 4px; } .sw.off { opacity: .55; cursor: default; } .wr { vertical-align: -2px; }
	.as { white-space: nowrap; } .o { background: var(--card); border-color: #428bca; color: var(--link); height: 31px; font-size: 13.5px; margin-right: 13px; }
	:global(:root[data-theme='dark']) :is(.ad, .ft, .pk, .dt tbody tr:nth-child(odd) td) { background: var(--card-2); border-color: var(--border-strong); } :global(:root[data-theme='dark']) :is(.pn, .pn > h2) { border-color: var(--border); }
	@media (max-width: 900px) { .mg { grid-template-columns: minmax(0, 1fr); } .bar { flex-wrap: wrap; } }
</style>
