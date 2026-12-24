<script>
	// Walk through the folders of the home; the page decides what stands in the row of a folder or file.
	import { House, Folder, FolderSearch, Mail, ArrowLeftRight, Globe, FileImage, CornerLeftUp } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr } from '$lib/util.js';
	// files: (entry) => boolean, which files are listed too; self: also offer the open folder itself
	let { path = $bindable(''), hidden = true, files = null, self = false, size = false, head, row, bar } = $props();
	let list = $state(null), seq = 0;
	const ICON = { mail: Mail, public_ftp: ArrowLeftRight, public_html: Globe };
	const full = (n) => (path ? path + '/' + n : n);
	export async function reload() {
		const n = ++seq; list = null;
		try {
			const r = await api.post('/user/files', { op: 'list', path });
			if (n === seq) list = (r.entries ?? []).filter((e) => (hidden || !e.name.startsWith('.')) && (e.is_dir || files?.(e))).sort((a, b) => b.is_dir - a.is_dir || a.name.localeCompare(b.name));
		} catch (e) { if (n === seq) { list = []; showErr(e); } }
	}
	$effect(() => { path; hidden; reload(); });
	const parts = $derived(path ? path.split('/') : []);
</script>

<div class="fb"><button type="button" class="btn sh" onclick={() => (path = '')}><House size={13} fill="currentColor" /> {$t('ftb.home')}</button>
	<span class="cur"><b>{$t('ftb.current')}</b> <button type="button" class="linkbtn" aria-label={$t('ftb.home')} onclick={() => (path = '')}><House size={16} fill="currentColor" /></button> / {#each parts as p, i}<button type="button" class="linkbtn" onclick={() => (path = parts.slice(0, i + 1).join('/'))}>{p}</button> / {/each}</span>
	{@render bar?.()}</div>
<div class="tw"><table class="ct">
	<thead><tr><th>{$t(self ? 'ftb.current_dir' : 'common.name')}</th>{#if size}<th style="width:18%">{$t('disk.size')}</th>{/if}{@render head?.()}</tr></thead>
	<tbody>
		{#if self}<tr><td><button type="button" class="linkbtn" aria-label={path || $t('ftb.home')} onclick={reload}><FolderSearch size={17} /> {path ? parts.at(-1) : ''}</button></td>{#if size}<td></td>{/if}{@render row?.({ name: '', is_dir: true, path })}</tr>{/if}
		{#if path}<tr><td colspan="6"><button type="button" class="linkbtn" onclick={() => (path = parts.slice(0, -1).join('/'))}><CornerLeftUp size={16} /> {$t('ftb.up')}</button></td></tr>{/if}
		{#each list ?? [] as e (e.name)}
			{@const I = e.is_dir ? ICON[!path && e.name] ?? Folder : FileImage}
			<tr><td class:in={self}>{#if e.is_dir}<button type="button" class="linkbtn" onclick={() => (path = full(e.name))}><I size={17} color={I === Folder ? '#e5ab4a' : undefined} fill={I === Folder ? '#e5ab4a' : 'none'} /> {e.name}</button>{:else}<span class="f"><I size={17} /> {e.name}</span>{/if}</td>
				{#if size}<td>{e.is_dir ? '' : $fmt.bytes(e.size)}</td>{/if}{@render row?.({ ...e, path: full(e.name) })}</tr>
		{:else}<tr><td colspan="6" class="none">{$t(list ? 'ftb.empty' : 'common.loading')}</td></tr>{/each}
	</tbody>
</table></div>

<style>
	.fb { display: flex; align-items: center; gap: 30px; margin: 14px 0 6px; } .fb .cur { flex: 1; } .cur .linkbtn { display: inline; vertical-align: -2px; }
	.ct td { padding: 9px 8px; vertical-align: middle; } td .linkbtn, .f { display: inline-flex; gap: 9px; align-items: center; } .in { padding-left: 30px !important; }
</style>
