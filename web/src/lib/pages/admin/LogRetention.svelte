<script>
	// How long the archived access logs of each account are kept.
	import { Clock } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { norm } from '$lib/search.js';
	import { showErr, ok } from '$lib/util.js';
	import { TableState } from '$lib/table.svelte.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import ListBar from '$lib/components/ListBar.svelte';
	import SortTh from '$lib/components/SortTh.svelte';
	import Modal from '$lib/components/Modal.svelte';
	let d = $state(null), q = $state(''), open = $state(false), who = $state([]), mode = $state('default'), days = $state(30), busy = $state(false);
	api.get('/admin/log-retention').then((r) => (d = r)).catch(showErr);
	const name = (n) => (n ? $t('lrt.days', { n }) : $t('lrt.forever'));
	const setting = (a) => (a.days === null ? $t('lrt.default', { x: name(d.default) }) : name(a.days));
	const tbl = new TableState(() => (d?.accounts ?? []).filter((a) => !q || norm(a.username + ' ' + a.domain).includes(norm(q))), { key: 'username', dir: 1, size: 25, get: { days: (a) => a.days ?? -1 } });
	function edit(list) {
		who = list; const one = list.length === 1 ? list[0].days : null;
		mode = one === null ? 'default' : one ? 'days' : 'forever'; days = one || 30; open = true;
	}
	async function save(e) {
		e.preventDefault(); busy = true;
		try { d = await api.put('/admin/log-retention', { accounts: who.map((a) => a.id), days: mode === 'default' ? null : mode === 'forever' ? 0 : Number(days) }); open = false; ok('common.saved'); } catch (err) { showErr(err); }
		busy = false;
	}
</script>

<PageHead title={$t('tools.log_retention')} icon={Clock} />
<p>{$t('lrt.intro')}</p>
<ListBar {tbl} bind:search={q} label={$t('bka.filter')}>
	{#snippet left()}<button class="btn sm" disabled={!d?.accounts.length} onclick={() => edit(d.accounts)}>{$t('lrt.all')}</button>{/snippet}
</ListBar>
<table class="lt"><thead><tr><SortTh {tbl} key="username" label={$t('bka.user_col')} /><SortTh {tbl} key="domain" label={$t('acc.domain')} /><SortTh {tbl} key="days" label={$t('lrt.setting')} /><th>{$t('common.actions')}</th></tr></thead><tbody>
	{#each tbl.page as a (a.id)}<tr><td>{a.username}</td><td>{a.domain}</td><td>{setting(a)}</td><td><button class="linkbtn" onclick={() => edit([a])}>{$t('lrt.manage')}</button></td></tr>
	{:else}<tr><td colspan="4" class="empty">{$t(d ? 'backup.admin_empty' : 'common.loading')}</td></tr>{/each}</tbody></table>

<Modal bind:open title={who.length === 1 ? $t('lrt.title', { x: who[0].username }) : $t('lrt.all')} width={460}>
	<form id="lrt" onsubmit={save}>
		<label class="ck"><input type="radio" bind:group={mode} value="default" /> {$t('lrt.default', { x: name(d?.default) })}</label>
		<label class="ck"><input type="radio" bind:group={mode} value="forever" /> {$t('lrt.forever')}</label>
		<label class="ck"><input type="radio" bind:group={mode} value="days" /> {$t('lrt.custom')}</label>
		{#if mode === 'days'}<div class="n"><input type="number" min="1" max="3650" required bind:value={days} aria-label={$t('lrt.custom')} /> {$t('met.days')}</div>{/if}
	</form>
	{#snippet footer()}<button class="btn" onclick={() => (open = false)}>{$t('common.cancel')}</button><button class="btn primary" form="lrt" disabled={busy} aria-busy={busy}>{$t('common.save')}</button>{/snippet}
</Modal>

<style>p { font-size: 13.5px; } .ck { display: flex; gap: 8px; align-items: center; margin-bottom: 10px; } .n { margin-left: 24px; } .n input { width: 100px; }</style>
