<script>
	// Git Version Control: the list of repositories, and /git/create.
	import { page } from '$app/state';
	import { bare, u } from '$lib/nav.js';
	import { GitBranch, Search, Wrench, Trash2, History, Copy } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import { TableState } from '$lib/table.svelte.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import PageKeys from '$lib/components/PageKeys.svelte';
	import SortTh from '$lib/components/SortTh.svelte';
	import Switch from '$lib/components/Switch.svelte';

	let creating = $state(bare(page.url.pathname) === '/git/create');
	let repos = $state(null), home = $state(''), search = $state(''), busy = $state(false);
	const blank = () => ({ clone: true, clone_url: '', path: '', name: '', touched: false, another: false });
	let f = $state(blank());
	const tbl = new TableState(() => (repos ?? []).filter((g) => (g.name + ' ' + g.path).toLowerCase().includes(search.trim().toLowerCase())), { key: 'name', size: 20 });
	async function load() { try { repos = (await api.get('/user/git')).repos ?? []; } catch (e) { repos = []; showErr(e); } }
	load();
	api.get('/user/webdisk').then((r) => (home = r.home)).catch(() => {});
	// the name follows the address or the path until someone types one
	$effect(() => { if (!f.touched) f.name = (f.clone && f.clone_url ? f.clone_url : f.path).replace(/\/+$/, '').split(/[/:]/).pop().replace(/\.git$/, '').replace(/[^A-Za-z0-9._-]/g, '-').replace(/^[^A-Za-z0-9]+/, '').slice(0, 64); });
	function view(c) { creating = c; f = blank(); if (!c) load(); }
	async function create(e) {
		e.preventDefault(); busy = true;
		try {
			await api.post('/user/git', { name: f.name, path: f.path.trim() || undefined, clone_url: f.clone ? f.clone_url.trim() : undefined });
			ok(f.clone ? 'devx.git_cloned' : 'devx.git_created');
			if (f.another) f = { ...blank(), clone: f.clone, another: true }; else view(false);
		} catch (err) { showErr(err); }
		busy = false;
	}
	async function remove(g) {
		if (!ask('devx.git_delete_confirm', { name: g.name })) return;
		const files = ask('devx.git_delete_files', { path: g.path });
		try { await api.del(`/user/git/${g.id}${files ? '?files=1' : ''}`); ok('devx.git_deleted'); load(); } catch (e) { showErr(e); }
	}
	const copy = (g) => navigator.clipboard?.writeText(g.clone_url).then(() => ok('common.copied')).catch(() => {});
</script>

<PageHead title={$t('tools.git')} icon={GitBranch} />
<div class="cl">
{#if creating}
	<nav class="crumb" aria-label={$t('tools.git')}><button class="linkbtn" onclick={() => view(false)}>{$t('gtx.list')}</button> <i>/</i> <span aria-current="page">{$t('gtx.create')}</span></nav>
	<h2 class="first">{$t('gtx.create')}</h2>
	<p>{$t('gtx.create_text')}</p>
	<form onsubmit={create} class="fm">
		<div class="sw"><b>{$t('gtx.clone')}</b><Switch on={f.clone} label={$t('gtx.clone')} onchange={() => (f.clone = !f.clone)} /></div>
		<p>{$t('gtx.clone_text')}</p>
		{#if f.clone}<label for="gu"><b>{$t('gtx.url')}</b></label><p class="h">{$t('gtx.url_text')}</p><input id="gu" bind:value={f.clone_url} required maxlength="1024" placeholder="https://example.com/user/repository.git" autocapitalize="off" spellcheck="false" />{/if}
		<label for="gp"><b>{$t('gtx.path')}</b></label><p class="h">{$t('gtx.path_text')}</p>
		<div class="ig"><span>{home}/</span><input id="gp" bind:value={f.path} required maxlength="255" autocapitalize="off" spellcheck="false" /></div>
		<label for="gn"><b>{$t('gtx.name')}</b></label><p class="h">{$t('gtx.name_text')}</p>
		<input id="gn" bind:value={f.name} oninput={() => (f.touched = true)} required maxlength="64" pattern="[A-Za-z0-9][A-Za-z0-9._\-]*" autocapitalize="off" spellcheck="false" />
		<label class="ck"><input type="checkbox" bind:checked={f.another} /> {$t('gtx.another')}</label>
		<div class="b"><button class="btn primary sh" disabled={busy} aria-busy={busy}>{$t('common.create')}</button> <button type="button" class="linkbtn" onclick={() => view(false)}>{$t('gtx.return')}</button></div>
	</form>
	<h3>{$t('gtx.related')}</h3><p><a href={u('/ssh')}>{$t('tools.ssh_access')}</a></p>
{:else}
	<p>{$t('gtx.lead')}</p>
	<div class="r"><button class="btn primary sh" onclick={() => view(true)}>{$t('common.create')}</button></div>
	<div class="bar"><div class="ig sr"><input type="search" bind:value={search} placeholder={$t('common.search')} aria-label={$t('common.search')} /><span class="at"><Search size={13} /></span></div><PageKeys {tbl} /></div>
	<p class="cnt">{$t('gtx.shown', { from: tbl.from, to: tbl.to, total: tbl.total })}</p>
	<div class="tw"><table class="ct"><thead><tr><SortTh {tbl} key="name" label={$t('gtx.repo')} style="width:30%" /><SortTh {tbl} key="path" label={$t('gtx.path')} /><th style="width:36%"></th></tr></thead>
		<tbody>{#each tbl.page as g (g.id)}<tr><td><a href={u('/git/' + g.id)}>{g.name}</a>{#if g.clone_url}<br /><small>{g.clone_url}</small>{/if}</td><td><a href={u('/files?path=' + encodeURIComponent(g.path))}>{home}/{g.path}</a></td>
			<td class="ac"><a href={u('/git/' + g.id)}><Wrench size={13} /> {$t('common.manage')}</a><a href={u('/git/' + g.id)}><History size={13} /> {$t('gtx.history')}</a>{#if g.clone_url}<button class="linkbtn" onclick={() => copy(g)}><Copy size={13} /> {$t('gtx.copy_url')}</button>{/if}<button class="linkbtn" onclick={() => remove(g)} aria-label={$t('gtx.remove') + ' ' + g.name}><Trash2 size={13} /> {$t('gtx.remove')}</button></td></tr>
		{:else}<tr><td colspan="3" class="none">{$t(repos ? 'gtx.none' : 'common.loading')}</td></tr>{/each}</tbody></table></div>
{/if}
</div>

<style>
	.crumb { background: #eee; border-radius: 4px; padding: 9px 15px; margin: 0 0 22px; } .crumb i { color: #999; margin: 0 5px; } .crumb span { color: var(--muted); } :global(:root[data-theme='dark']) .crumb { background: var(--card-2); }
	.fm { max-width: 660px; } .fm input:not([type]) { width: 100%; height: 34px; } .fm > input, .fm > .ig { margin-bottom: 20px; } .h { margin-bottom: 6px !important; color: var(--muted); } .sw { display: flex; gap: 14px; align-items: center; margin-bottom: 6px; } .ck { margin: 4px 0 18px !important; } .b { display: flex; justify-content: space-between; align-items: center; }
	.r { text-align: right; } .bar { display: flex; justify-content: space-between; align-items: center; margin: 14px 0 6px; } .sr { width: 359px; } .sr .at { padding: 0 13px; } .cnt { text-align: right; margin: 0 0 8px; } .ac > :global(*) { margin-right: 14px; } small { color: var(--muted); }
</style>
