<script>
	// An addon domain becomes an account of its own.
	import { Replace } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { goto } from '$lib/nav.js';
	import { t } from '$lib/i18n/index.js';
	import { norm } from '$lib/search.js';
	import { showErr, ask } from '$lib/util.js';
	import { TableState } from '$lib/table.svelte.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import ListBar from '$lib/components/ListBar.svelte';
	import SortTh from '$lib/components/SortTh.svelte';
	import PasswordPair from '$lib/components/PasswordPair.svelte';
	let all = $state(null), packages = $state([]), q = $state(''), d = $state(null), f = $state({}), busy = $state(false);
	const PARTS = ['files', 'mail', 'dns', 'ftp', 'ssl'];
	api.get('/admin/xfer/addons').then((r) => (all = r.domains)).catch(showErr);
	api.get('/admin/packages').then((p) => (packages = Array.isArray(p) ? p : (p.packages ?? p.items ?? []))).catch(() => {});
	const tbl = new TableState(() => (all ?? []).filter((a) => !q || norm(a.name + ' ' + a.username).includes(norm(q))), { key: 'name', size: 20 });
	function pick(x) {
		d = x;
		const n = x.name.split('.')[0].toLowerCase().replace(/[^a-z0-9]/g, '').replace(/^[0-9]+/, '').slice(0, 8);
		f = { username: n, password: '', email: '', package_id: packages.find((p) => p.name === 'default')?.id ?? packages[0]?.id ?? 0, databases: [] };
	}
	async function go(e) {
		e.preventDefault();
		if (!(await ask('xfer.convert_confirm', { domain: d.name, user: d.username, name: f.username }))) return;
		busy = true;
		try { await api.post('/admin/xfer/convert', { ...f, domain_id: d.id }); goto('/transfer-review'); } catch (err) { showErr(err); }
		busy = false;
	}
</script>

<PageHead title={$t('tools.convert_addon')} icon={Replace} />
<p>{$t('xfer.convert_text')}</p>
{#if !d}
	<ListBar {tbl} bind:search={q} />
	<table class="lt"><thead><tr><SortTh {tbl} key="name" label={$t('xfer.addon')} /><SortTh {tbl} key="username" label={$t('xfer.owner')} /><SortTh {tbl} key="docroot" label={$t('xfer.docroot')} /><th>{$t('xfer.actions')}</th></tr></thead><tbody>
		{#each tbl.page as a (a.id)}<tr><td>{a.name}</td><td>{a.username}</td><td>/{a.docroot}</td><td><button class="linkbtn" onclick={() => pick(a)}>{$t('xfer.convert')}</button></td></tr>
		{:else}<tr><td colspan="4" class="empty">{$t(all ? 'xfer.no_addons' : 'common.loading')}</td></tr>{/each}</tbody></table>
{:else}
	<form onsubmit={go}>
		<h2>{d.name}</h2>
		<p>{$t('xfer.convert_from', { user: d.username })}</p>
		<label class="f">{$t('xfer.new_user')}<input required bind:value={f.username} maxlength="16" autocomplete="off" spellcheck="false" /></label>
		<PasswordPair bind:value={f.password} id="cpw" />
		<label class="f">{$t('xfer.contact')}<input type="email" bind:value={f.email} /></label>
		<label class="f">{$t('xfer.package')}<select bind:value={f.package_id}>{#each packages as p}<option value={p.id}>{p.name}</option>{/each}</select></label>
		<fieldset><legend>{$t('xfer.parts')}</legend>{#each PARTS as p}<label class="k"><input type="checkbox" checked={!f['skip_' + p]} disabled={p === 'mail' && d.mailboxes > 0} onchange={(e) => (f['skip_' + p] = !e.currentTarget.checked)} /> {$t('xfer.cpart_' + p)}{#if p === 'mail'}{' (' + d.mailboxes + ')'}{/if}</label>{/each}</fieldset>
		{#if d.databases.length}<fieldset><legend>{$t('xfer.copy_dbs')}</legend><p>{$t('xfer.copy_dbs_h')}</p>{#each d.databases as n}<label class="k"><input type="checkbox" bind:group={f.databases} value={n} /> {n}</label>{/each}</fieldset>{/if}
		<div class="callout">{$t('xfer.convert_note')}</div>
		<button class="btn primary" disabled={busy} aria-busy={busy}>{$t('xfer.convert')}</button> <button type="button" class="btn" onclick={() => (d = null)}>{$t('xfer.back')}</button>
	</form>
{/if}

<style>
	p { font-size: 13.5px; } form { max-width: 553px; } h2 { font-size: 17px; margin: 14px 0 6px; } .f { display: grid; gap: 5px; margin: 12px 0; font-weight: 600; font-size: 13px; }
	fieldset { border: 0; padding: 0; margin: 14px 0; } legend { font-weight: 600; font-size: 13px; padding: 0; } .k { display: flex; gap: 8px; align-items: center; margin: 6px 0; font-size: 13.5px; }
</style>
