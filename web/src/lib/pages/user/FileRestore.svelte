<script>
	// File and Directory Restoration: older versions of one file or folder from the automatic backups.
	import { History, CircleQuestionMark, House, Folder, File } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, ok, ask, qs } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let home = $state(''), mode = $state('type'), path = $state(qs('path') ?? ''), dir = $state(''), list = $state(null), none = $state(false);
	let res = $state(null), busy = $state(false), help = $state(false);
	api.get('/user/webdisk').then((r) => (home = r.home)).catch(() => {});
	api.get('/user/backups').then((r) => (none = !r.snapshots.length)).catch(showErr);
	async function browse(p) { dir = p; list = null; try { list = ((await api.post('/user/files', { op: 'list', path: p })).entries ?? []).sort((a, b) => b.is_dir - a.is_dir || a.name.localeCompare(b.name)); } catch (e) { list = []; showErr(e); } }
	function setMode(m) { mode = m; if (m === 'browse' && !list) browse(''); }
	const full = (n) => (dir ? dir + '/' + n : n);
	async function show(e) {
		e?.preventDefault(); if (!path.trim()) return;
		busy = true; res = null;
		try { res = await api.get('/user/backups/find?path=' + encodeURIComponent(path.trim())); } catch (err) { showErr(err); }
		busy = false;
	}
	async function restore(v) {
		if (!ask('frs.sure', { path: res.path, time: $fmt.date(Date.parse(v.time) / 1000) })) return;
		busy = true;
		try { await api.post('/user/backups/restore', { snapshot: v.snapshot, path: res.path, in_place: true }); ok('frs.done', { path: res.path }); } catch (e) { showErr(e); }
		busy = false;
	}
</script>

<PageHead title={$t('tools.file_restore')} icon={History} />
<div class="cl">
	<p>{$t('frs.lead')}</p>
	{#if none}<p class="warn" role="status">{$t('frs.no_backups')}</p>{/if}
	<div class="two">
		<section><h2>{$t('frs.files')}</h2><div class="bd">
			<p>{$t('frs.files_text')}</p>
			<div class="md"><label><input type="radio" checked={mode === 'type'} onchange={() => setMode('type')} /> <b>{$t('frs.enter')}</b></label> <button type="button" class="linkbtn" aria-label={$t('side.help')} aria-expanded={help} onclick={() => (help = !help)}><CircleQuestionMark size={14} /></button> <label><input type="radio" checked={mode === 'browse'} onchange={() => setMode('browse')} /> <b>{$t('frs.browse')}</b></label></div>
			{#if help}<p>{$t('frs.enter_help')}</p>{/if}
			{#if mode === 'browse'}<div class="tr"><button class="linkbtn" onclick={() => browse('')}><House size={14} fill="currentColor" /> /</button>{#each dir ? dir.split('/') : [] as p, i}<button class="linkbtn" onclick={() => browse(dir.split('/').slice(0, i + 1).join('/'))}>{p} /</button>{/each}
				<ul>{#each list ?? [] as e (e.name)}<li class:sel={path === full(e.name)}><button class="linkbtn" onclick={() => (path = full(e.name))} ondblclick={() => e.is_dir && browse(full(e.name))}>{#if e.is_dir}<Folder size={15} color="#e5ab4a" fill="#e5ab4a" />{:else}<File size={15} />{/if} {e.name}</button>{#if e.is_dir}<button class="linkbtn o" onclick={() => browse(full(e.name))}>{$t('frs.open')}</button>{/if}</li>{:else}<li>{$t(list ? 'ftb.empty' : 'common.loading')}</li>{/each}</ul></div>{/if}
			<form onsubmit={show}><div class="ig"><span>{home}/</span><input bind:value={path} placeholder={$t('frs.placeholder')} aria-label={$t('backup.path')} required maxlength="1024" autocapitalize="off" spellcheck="false" /></div>
				<div class="b"><button class="btn primary" disabled={busy || !path.trim()} aria-busy={busy}>{$t('frs.show')}</button> <button type="button" class="linkbtn" disabled={!res && !path} onclick={() => { res = null; path = ''; }}>{$t('frs.clear')}</button></div></form>
		</div></section>
		<section><h2>{$t('frs.backups')}</h2><div class="bd">
			<p>{$t('frs.backups_text')}</p>
			<p class="nm"><b>{$t('frs.name')}</b> {res?.path ?? ''}</p>
			{#if !res}<p class="info">{$t(busy ? 'common.loading' : 'frs.hint')}</p>
			{:else if !res.versions.length}<p class="info">{$t('frs.none')}</p>
			{:else}<table class="ct"><thead><tr><th>{$t('frs.backup_date')}</th><th>{$t('frs.modified')}</th><th>{$t('disk.size')}</th><th></th></tr></thead><tbody>{#each res.versions as v (v.snapshot)}<tr><td>{$fmt.date(Date.parse(v.time) / 1000)}</td><td>{$fmt.date(Date.parse(v.mtime) / 1000)}</td><td>{v.dir ? $t('frs.folder') : $fmt.bytes(v.size)}</td><td><button class="linkbtn" disabled={busy} onclick={() => restore(v)}>{$t('backup.restore')}</button></td></tr>{/each}</tbody></table>{/if}
		</div></section>
	</div>
</div>

<style>
	.warn { background: #f2dede; border-left: 3px solid #cf4b3f; padding: 17px 16px; } :global(:root[data-theme='dark']) .warn { background: var(--card-2); }
	.two { display: grid; grid-template-columns: 1fr 1fr; gap: 26px; padding: 0 13px; } section { border: 1px solid var(--border); background: var(--card); min-height: 228px; min-width: 0; }
	section h2 { margin: 0; font-size: 14px; line-height: 20px; padding: 6px 13px; background: #f5f5f5; border-bottom: 1px solid var(--border); color: var(--muted); } :global(:root[data-theme='dark']) section h2 { background: var(--card-2); }
	.bd { padding: 12px 13px; } .bd p { margin-bottom: 10px; } .md { padding-bottom: 14px; border-bottom: 1px solid var(--border); margin-bottom: 20px; } .md label:last-child { margin-left: 18px; } .b { margin: 12px 0; } .b .linkbtn { margin-left: 10px; }
	.nm { font-size: 15px; border-bottom: 1px solid var(--border); padding-bottom: 8px; } .info { background: #d9e9f6; border-left: 3px solid #4aa3da; padding: 14px 16px; } :global(:root[data-theme='dark']) .info { background: var(--card-2); }
	.tr { border: 1px solid var(--border); padding: 8px; margin-bottom: 12px; } .tr ul { list-style: none; margin: 6px 0 0; padding: 0; max-height: 260px; overflow: auto; } .tr li { display: flex; justify-content: space-between; padding: 3px 6px; } .tr .sel { background: #dcebf7; } :global(:root[data-theme='dark']) .tr .sel { background: var(--card-2); } .tr .linkbtn { display: inline-flex; gap: 6px; align-items: center; }
	@media (max-width: 900px) { .two { grid-template-columns: minmax(0, 1fr); padding: 0; } }
</style>
