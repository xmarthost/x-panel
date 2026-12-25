<script>
	import { isAlt } from '$lib/php.js';
	// v1.1: PHP extensions (EasyApache-like) — install or remove allowlisted extension packages per PHP version.
	import { Puzzle } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import { TableState } from '$lib/table.svelte.js';
	import ListBar from '$lib/components/ListBar.svelte';
	import SortTh from '$lib/components/SortTh.svelte';
	import PageHead from '$lib/components/PageHead.svelte';
	let versions = $state([]);
	let v = $state('');
	let data = $state(null);
	let busy = $state(''), q = $state('');
	const tbl = new TableState(() => (data?.extensions ?? []).filter((x) => (x.name + ' ' + (x.package ?? '')).toLowerCase().includes(q.trim().toLowerCase())), { key: 'name', size: 50 });
	$effect(() => { q; tbl.reset(); });
	api.get('/admin/php').then((r) => {
		versions = (r.versions ?? r).filter((x) => x.installed && !isAlt(x.version)).map((x) => x.version);
		v = versions[0] ?? '';
		if (v) load();
	}).catch(showErr);
	async function load() { data = null; try { data = await api.get('/admin/php/' + v + '/extensions'); } catch (e) { showErr(e); } }
	async function toggle(x) {
		if (!ask(x.installed ? 'v11.ext_remove_confirm' : 'v11.ext_install_confirm', { ext: x.name, v })) return;
		busy = x.name;
		try { await api.put('/admin/php/' + v + '/extensions/' + x.name, { install: !x.installed }); ok('v11.ext_done', { ext: x.name }); load(); } catch (e) { showErr(e); }
		busy = '';
	}
</script>

<PageHead title={$t('tools.php_extensions')} icon={Puzzle} />
<p>{$t('v11.ext_desc')}</p>
{#if !versions.length}<div class="callout">{$t('v11.no_php')}</div>
{:else}
	<p><label><b>{$t('php.version')}</b> <select class="pv" bind:value={v} onchange={load}>{#each versions as x}<option value={x}>PHP {x}</option>{/each}</select></label></p>
	{#if data}
		{#if data.status === 'not_installed'}<div class="callout">{$t('v11.not_installed')} {data.reason}</div>{/if}
		<ListBar {tbl} bind:search={q} onreload={load} label={$t('v11.extension')} />
		<div class="tw"><table class="lt">
			<thead><tr><SortTh {tbl} key="name" label={$t('v11.extension')} /><SortTh {tbl} key="package" label={$t('v11.package')} /><th>{$t('v11.status')}</th><th></th></tr></thead>
			<tbody>{#each tbl.page as x (x.name)}<tr><td>{x.name}</td><td>{x.package || '—'}</td>
				<td><span class="badge" class:green={x.installed}>{x.builtin ? $t('v11.builtin') : x.installed ? $t('v11.installed') : $t('v11.not_installed_short')}</span></td>
				<td class="right">{#if !x.builtin && x.package}<button class="btn sm" class:danger={x.installed} disabled={!!busy} aria-busy={busy === x.name} onclick={() => toggle(x)}>{x.installed ? $t('v11.remove') : $t('v11.install')}</button>{/if}</td></tr>
			{:else}<tr><td colspan="4" class="empty">{$t('sys.none')}</td></tr>{/each}</tbody></table></div>
		<p class="muted small">{$t('v11.ext_help', { manager: data.manager || '—' })}</p>
	{:else}<p class="muted">{$t('common.loading')}</p>{/if}
{/if}

<style>.pv { width: 200px; height: 34px; margin-left: 10px; }</style>
