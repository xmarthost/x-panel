<script>
	// Backup: the full backup, the automatic backups, and single parts. /backups/full is the page of the full backup.
	import { Archive, Play, Database, ShieldCheck, CircleArrowLeft } from '@lucide/svelte';
	import { page } from '$app/state';
	import { bare } from '$lib/nav.js';
	import { api } from '$lib/api.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import Modal from '$lib/components/Modal.svelte';
	import FullBackup from '$lib/components/FullBackup.svelte';
	import PartBackup from '$lib/components/PartBackup.svelte';

	let full = $state(bare(page.url.pathname) === '/backups/full');
	let snaps = $state(null), dbs = $state([]), domains = $state([]), ver = $state(undefined);
	let withDB = $state(true), running = $state(false), all = $state(false);
	let open = $state(false), cur = $state(null), rpath = $state(''), inPlace = $state(false);
	async function load() { try { snaps = (await api.get('/user/backups')).snapshots; } catch (e) { showErr(e); snaps = []; } }
	load();
	api.get('/user/databases').then((r) => (dbs = r.databases.map((d) => d.name))).catch(showErr);
	api.get('/user/domains').then((l) => (domains = l.filter((d) => d.kind !== 'sub').map((d) => d.name))).catch(showErr);
	api.get('/user/backups/verification').then((r) => (ver = r.verification)).catch(() => (ver = null));
	const verBadge = { ok: 'teal', failed: 'red', error: 'red', no_snapshot: 'gray', no_manifest: 'amber', running: 'blue' };
	async function run() {
		running = true;
		try { await api.post('/user/backups', { databases: withDB }); ok('backup.done'); load(); } catch (e) { showErr(e); }
		running = false;
	}
	const isDB = (s) => s.tags?.includes('db');
	function restoreDlg(s) { cur = s; rpath = isDB(s) ? 'db:' + s.tags.find((x) => x !== 'db') : ''; inPlace = false; open = true; }
	async function restore(e) {
		e.preventDefault();
		if (inPlace && !ask('backup.confirm_inplace')) return;
		try { const r = await api.post('/user/backups/restore', { snapshot: cur.id, path: rpath, in_place: inPlace }); ok('backup.restored', { to: r.restored_to }); open = false; } catch (err) { showErr(err); }
	}
	const shown = $derived(all ? snaps ?? [] : (snaps ?? []).slice(0, 10));
</script>

<PageHead title={$t('tools.backups')} icon={Archive} />
<div class="cl">
{#if full}
	<p>{$t('bkp.full_page')}</p>
	<FullBackup />
	<p class="back"><button class="linkbtn" onclick={() => (full = false)}><CircleArrowLeft size={15} /> {$t('common.go_back')}</button></p>
{:else}
	<p>{$t('bkp.lead')}</p>
	<h2>{$t('bkp.full')}</h2>
	<p>{$t('bkp.full_text')}</p>
	<button class="btn primary sh" onclick={() => (full = true)}>{$t('bkp.full_button')}</button>

	<h2>{$t('bkp.account')}</h2>
	<p>{$t('bkp.account_text')}</p>
	<div class="ln"><button class="btn primary sh" onclick={run} disabled={running} aria-busy={running}><Play size={14} /> {$t('backup.run_now')}</button><label><input type="checkbox" bind:checked={withDB} /> {$t('backup.include_dbs')}</label></div>
	<div class="tw"><table class="ct">
		<thead><tr><th>{$t('backup.time')}</th><th>{$t('backup.contents')}</th><th>{$t('common.actions')}</th></tr></thead>
		<tbody>{#each shown as s (s.id)}
			<tr><td>{$fmt.date(Date.parse(s.time) / 1000)}</td><td>{#if isDB(s)}<Database size={13} /> {s.tags.find((x) => x !== 'db')}{:else}{$t('backup.files')}{/if}</td>
				<td><button class="linkbtn" onclick={() => restoreDlg(s)} aria-label={$t('backup.restore') + ' ' + s.short_id}>{$t('backup.restore')}</button></td></tr>
		{:else}<tr><td colspan="3" class="none">{$t(snaps ? 'backup.none' : 'common.loading')}</td></tr>{/each}</tbody>
	</table></div>
	{#if !all && snaps?.length > 10}<p class="more"><button class="linkbtn" onclick={() => (all = true)}>{$t('bkp.all', { n: snaps.length })}</button></p>{/if}
	{#if ver !== undefined}<p class="more" data-testid="backup-verification"><ShieldCheck size={15} /> <b>{$t('backup.verify_title')}</b> {#if ver}<span class="badge {verBadge[ver.status] ?? 'gray'}">{$t('backup.verify_' + ver.status)}</span> {$t('backup.verify_last', { date: $fmt.date(ver.finished_at || ver.started_at), files: ver.files_checked, bad: ver.mismatches })}{:else}{$t('backup.verify_none')}{/if}</p>{/if}

	<h2>{$t('bkp.partial')}</h2>
	<div class="grid">{#each [['home', []], ['database', dbs], ['forwarders', domains], ['filters', []]] as [k, names]}<div><PartBackup kind={k} {names} /></div><div><PartBackup kind={k} restore /></div>{/each}</div>
{/if}
</div>

<Modal bind:open title={$t('backup.restore') + ' ' + (cur?.short_id ?? '')}>
	<form id="rst" onsubmit={restore}>
		{#if cur && isDB(cur)}
			<p>{$t('backup.restore_db', { db: rpath.slice(3) })}</p>
		{:else}
			<label class="field"><span>{$t('backup.path')}</span><div class="input-group"><span class="addon">~/</span><input bind:value={rpath} placeholder="public_html/wp-config.php" /></div><small>{$t('backup.path_help')}</small></label>
			<label class="row small"><input type="checkbox" bind:checked={inPlace} /> {$t('backup.in_place')}</label>
		{/if}
	</form>
	{#snippet footer()}<button class="btn" onclick={() => (open = false)}>{$t('common.cancel')}</button><button class="btn primary" form="rst">{$t('backup.restore')}</button>{/snippet}
</Modal>

<style>
	.ln { display: flex; align-items: center; gap: 16px; margin-bottom: 12px; } .more { margin: 12px 0 0 !important; }
	.grid { display: grid; grid-template-columns: 553px minmax(0, 1fr); gap: 0 30px; } .grid > div { min-width: 0; }
	@media (max-width: 1100px) { .grid { grid-template-columns: minmax(0, 1fr); } }
</style>
