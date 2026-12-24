<script>
	// Raw Access: current logs, their archives and how long those are kept.
	import { Download, Trash2, Info, TriangleAlert } from '@lucide/svelte';
	import { api, apiPath } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import { TableState } from '$lib/table.svelte.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import SortTh from '$lib/components/SortTh.svelte';
	let d = $state(null), f = $state({ archive: true, drop_previous: true }), custom = $state(false), days = $state(30), busy = $state(false);
	async function load() { try { d = await api.get('/user/rawlogs'); f = { archive: d.settings.archive, drop_previous: d.settings.drop_previous }; custom = d.settings.retention_days > 0; if (custom) days = d.settings.retention_days; } catch (e) { showErr(e); } }
	load();
	const cur = new TableState(() => d?.current ?? [], { key: 'domain', size: 200, get: { linked: (r) => r.linked.join(' ') } });
	const arc = new TableState(() => d?.archived ?? [], { key: 'updated', dir: -1, size: 200 });
	const size = (b) => { const s = ['bytes', 'KB', 'MB', 'GB']; let i = 0; while (b >= 1024 && i < 3) { b /= 1024; i++; } return (i ? b.toFixed(2) : b) + ' ' + s[i]; };
	const when = (s) => (s ? new Date(s * 1000).toLocaleString() : '—');
	async function save(e) {
		e.preventDefault(); busy = true;
		try { await api.put('/user/rawlogs/settings', { ...f, retention_days: custom ? Number(days) : 0 }); ok('common.saved'); await load(); } catch (err) { showErr(err); }
		busy = false;
	}
	async function del(a) { if (!(await ask('met.del_archive', { x: a.name }))) return; try { await api.del('/user/rawlogs/archives/' + encodeURIComponent(a.name)); await load(); } catch (e) { showErr(e); } }
</script>

<PageHead title={$t('tools.raw_access')} />
<div class="cl">
	<p>{$t('met.raw_intro')}</p>
	<h2>{$t('met.configure')}</h2>
	<form onsubmit={save}>
		<label class="ck"><input type="checkbox" bind:checked={f.archive} /> {$t('met.archive')}</label>
		<label class="ck"><input type="checkbox" bind:checked={f.drop_previous} /> {$t('met.drop_previous')}</label>
		<label class="ck"><input type="checkbox" bind:checked={custom} /> {$t('met.custom_days')}</label>
		{#if custom}<div class="dy"><input type="number" min="1" max="3650" bind:value={days} required aria-label={$t('met.custom_days')} /> {$t('met.days')}</div>{:else}<small class="muted dy">{$t('met.cur_retention')}</small>{/if}
		<button class="btn primary" disabled={busy || !d} aria-busy={busy}>{$t('common.save')}</button>
	</form>
	<h2>{$t('met.dl_current')}</h2>
	<div class="alert warn"><TriangleAlert size={16} /> {$t('met.dl_warn')}</div>
	<p>{$t('met.dl_help')}</p>
	<table class="ct"><thead><tr><SortTh tbl={cur} key="domain" label={$t('domains.domain')} /><SortTh tbl={cur} key="updated" label={$t('met.last_update')} /><SortTh tbl={cur} key="size" label={$t('met.disk_usage')} /><SortTh tbl={cur} key="linked" label={$t('met.linked')} /></tr></thead>
		<tbody>{#each cur.page as r (r.domain)}<tr><td><a class="dl" href={apiPath('/user/rawlogs/' + r.domain + '/download')} download><Download size={14} /> {r.domain}</a></td><td>{when(r.updated)}</td><td>{size(r.size)}</td><td>{r.linked.join(', ')}</td></tr>
		{:else}<tr><td colspan="4" class="none">{$t(d ? 'zed.no_domains' : 'common.loading')}</td></tr>{/each}</tbody></table>
	<h2>{$t('met.archived')}</h2>
	<p>{$t('met.archived_help')}</p>
	{#if d?.archived.length}
		<table class="ct"><thead><tr><SortTh tbl={arc} key="name" label={$t('fm.name')} /><SortTh tbl={arc} key="updated" label={$t('met.last_update')} /><SortTh tbl={arc} key="size" label={$t('met.disk_usage')} /><th>{$t('common.actions')}</th></tr></thead>
			<tbody>{#each arc.page as a (a.name)}<tr><td><a class="dl" href={apiPath('/user/files/download?path=' + encodeURIComponent('logs/' + a.name))} download><Download size={14} /> {a.name}</a></td><td>{when(a.updated)}</td><td>{size(a.size)}</td><td><button class="linkbtn" onclick={() => del(a)}><Trash2 size={14} /> {$t('common.delete')}</button></td></tr>{/each}</tbody></table>
	{:else if d}<div class="note"><span><Info size={18} /></span><div>{$t('met.no_archives')}</div></div>{/if}
</div>

<style>.ck { display: flex !important; gap: 8px; align-items: center; margin-bottom: 10px !important; } .dy { display: block; margin: -2px 0 16px 24px; } .dy input { width: 90px; height: 34px; } .dl { display: inline-flex; gap: 6px; align-items: center; } .alert { margin-bottom: 18px; }</style>
