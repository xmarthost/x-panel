<script>
	// Indexes: what a visitor sees in a folder without a start page.
	import { Pencil, CircleArrowLeft } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	import { loadSites, showing, ruleOf, replaced, dirAsked } from '$lib/websites.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import FolderTable from '$lib/components/FolderTable.svelte';
	import FolderMenu from '$lib/components/FolderMenu.svelte';
	let sites = $state(null), path = $state(''), cur = $state(null), hidden = $state(false), busy = $state(false), mode = $state('');
	const MODES = ['', 'off', 'names', 'on'];
	loadSites().then((r) => { sites = r; const dir = dirAsked(r); if (dir && !cur) edit({ path: dir }); }).catch((e) => { sites = []; showErr(e); });
	const now = (p) => ruleOf(sites, p, 'indexes')?.mode ?? '';
	function edit(e) { cur = e; mode = now(e.path); }
	async function save(e) {
		e.preventDefault(); busy = true;
		try {
			for (const { s, url } of showing(sites, cur.path)) { const rest = (s.indexes ?? []).filter((x) => x.path !== url); sites = replaced(sites, await api.put(`/user/web/${s.id}/indexes`, { indexes: mode ? [...rest, { path: url, mode }] : rest })); }
			ok('idx.saved', { dir: '/' + cur.path }); cur = null;
		} catch (e2) { showErr(e2); }
		busy = false;
	}
</script>

<PageHead title={$t('tools.directory_indexes')} />
<div class="cl">
{#if !cur}
	<p>{$t('idx.intro')}</p><p>{$t('idx.walk')}</p>
	<FolderTable bind:path self {hidden}>
		{#snippet bar()}<FolderMenu bind:hidden />{/snippet}
		{#snippet head()}<th style="width:25%">{$t('idx.type')}</th><th style="width:19%">{$t('common.actions')}</th>{/snippet}
		{#snippet row(e)}{@const has = showing(sites, e.path).length}<td>{$t('idx.m_' + (now(e.path) || 'inherit'))}</td><td><button class="btn sm ob" disabled={!has} title={has ? undefined : $t('prv.no_site')} onclick={() => edit(e)}><Pencil size={13} /> {$t('common.edit')}</button></td>{/snippet}
	</FolderTable>
{:else}
	<h2 class="first">{$t('idx.for', { dir: '/' + cur.path })}</h2>
	<form onsubmit={save}>
		{#each MODES as m}<label class="rd"><input type="radio" name="m" checked={mode === m} onchange={() => (mode = m)} /> {$t('idx.m_' + (m || 'inherit'))}<small>{$t('idx.h_' + (m || 'inherit'))}</small></label>{/each}
		<button class="btn primary sh" disabled={busy} aria-busy={busy}>{$t('common.save')}</button>
	</form>
	<p class="back"><button class="linkbtn" onclick={() => (cur = null)}><CircleArrowLeft size={15} /> {$t('common.go_back')}</button></p>
{/if}
</div>

<style>.rd { margin: 0 0 14px !important; } .rd small { display: block; margin: 4px 0 0 20px; color: var(--muted); } form { margin-top: 22px; } .ob { text-transform: uppercase; }</style>
