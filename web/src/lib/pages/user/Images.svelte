<script>
	// Images: thumbnails of a folder, a new size for one image, another file type.
	import { Image, CircleArrowLeft, Shrink, Expand, RefreshCw } from '@lucide/svelte';
	import { api, apiPath } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok, qs } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import FolderTable from '$lib/components/FolderTable.svelte';
	const TOOLS = [['thumbnail', Shrink], ['scale', Expand], ['convert', RefreshCw]];
	const isImg = (e) => /\.(jpe?g|png|gif)$/i.test(e.name);
	let tool = $state(qs('path') ? 'scale' : ''), dir = $state((qs('path') ?? '').split('/').slice(0, -1).join('/')), sel = $state(null);
	let pct = $state(25), w = $state(0), h = $state(0), orig = $state(null), ratio = $state(true), keep = $state(true), type = $state('png');
	let busy = $state(false), done = $state(null);
	function open(x) { tool = x; sel = null; done = null; }
	async function choose(e) {
		sel = e; done = null; orig = null;
		if (tool !== 'scale') return;
		try {
			const r = await fetch(apiPath('/user/files/download?path=') + encodeURIComponent(e.path)); if (!r.ok) throw new Error('http');
			const b = await createImageBitmap(await r.blob()); orig = { w: b.width, h: b.height }; w = b.width; h = b.height; b.close();
		} catch { showErr({ code: 'image_unsupported' }); sel = null; }
	}
	if (tool) choose({ name: qs('path').split('/').pop(), path: qs('path'), is_dir: false });
	const setW = (v) => { w = v; if (ratio && orig) h = Math.max(1, Math.round((v * orig.h) / orig.w)); };
	const setH = (v) => { h = v; if (ratio && orig) w = Math.max(1, Math.round((v * orig.w) / orig.h)); };
	async function run(e) {
		e.preventDefault(); busy = true; done = { n: 0, all: 0, failed: [] };
		try {
			let l = [sel.path];
			if (sel.is_dir) l = ((await api.post('/user/files', { op: 'list', path: sel.path })).entries ?? []).filter((x) => !x.is_dir && isImg(x)).map((x) => (sel.path ? sel.path + '/' : '') + x.name);
			if (tool === 'convert') l = l.filter((p) => !new RegExp('\\.(' + (type === 'jpeg' ? 'jpe?g' : type) + ')$', 'i').test(p));
			done.all = l.length;
			for (const path of l) {
				const b = tool === 'thumbnail' ? { op: tool, percent: Number(pct) } : tool === 'scale' ? { op: tool, width: Number(w), height: Number(h), replace: true, keep } : { op: tool, format: type };
				try { await api.post('/user/images', { path, ...b }); done.n++; } catch (err) { done.failed.push(path + ': ' + $t('errors.' + err.code)); }
			}
			if (done.n && !done.failed.length) ok('v11.image_done');
		} catch (err) { showErr(err); }
		busy = false;
	}
</script>

<PageHead title={tool ? `${$t('tools.images')}: ${$t('img.' + tool)}` : $t('tools.images')} icon={Image} />
<div class="cl">
	{#if !tool}
		<p>{$t('img.lead')}</p>
		<dl>{#each TOOLS as [x]}<dt><button class="linkbtn" onclick={() => open(x)}>{$t('img.' + x)}</button></dt><dd>{$t('img.' + x + '_text')}</dd>{/each}</dl>
	{:else if !sel}
		<p class="ld"><b>{$t('img.' + tool + '_pick')}</b><br />{$t('img.walk')}</p>
		<div class="nar"><FolderTable bind:path={dir} files={isImg} size self={tool !== 'scale' && !!dir}>
			{#snippet head()}<th style="width:32%">{$t('common.actions')}</th>{/snippet}
			{#snippet row(e)}{@const I = TOOLS.find((x) => x[0] === tool)[1]}<td>{#if tool === 'scale' ? !e.is_dir : e.is_dir || tool === 'convert'}<button class="ob" onclick={() => choose(e)}><I size={13} /> {$t('img.' + tool + '_do')}</button>{/if}</td>{/snippet}
		</FolderTable></div>
	{:else}
		<form onsubmit={run}>
			<p>{$t(sel.is_dir ? 'img.folder' : 'img.image')} <b>/{sel.path}</b></p>
			{#if tool === 'thumbnail'}
				<p>{$t('img.thumb_help')}</p>
				<label for="ip"><b>{$t('img.scale_to')}</b></label><div class="ig nw"><input id="ip" type="number" min="1" max="100" required bind:value={pct} /><span class="at">%</span></div>
			{:else if tool === 'scale'}
				{#if orig}<p>{$t('img.now', { w: orig.w, h: orig.h })}</p>{/if}
				<div class="dm"><label><b>{$t('v11.width')}</b> <input type="number" min="1" max="8000" required value={w} oninput={(e) => setW(Number(e.currentTarget.value))} /></label> × <label><b>{$t('v11.height')}</b> <input type="number" min="1" max="8000" required value={h} oninput={(e) => setH(Number(e.currentTarget.value))} /></label> px</div>
				<label class="ck"><input type="checkbox" bind:checked={ratio} /> {$t('img.ratio')}</label>
				<label class="ck"><input type="checkbox" bind:checked={keep} /> {$t('img.keep')}</label>
			{:else}
				<label for="it"><b>{$t('img.type')}</b></label><select id="it" class="nw" bind:value={type}><option value="png">.png</option><option value="jpeg">.jpg</option><option value="gif">.gif</option></select>
			{/if}
			<button class="btn primary sh go" disabled={busy || (tool === 'scale' && !orig)} aria-busy={busy}>{$t('img.' + tool + '_run')}</button>
			{#if done}<p role="status">{busy ? $t('img.busy', { n: done.n + done.failed.length, all: done.all }) : done.all ? $t('img.result', { n: done.n, all: done.all }) : $t('img.no_images')}</p>{#if done.failed.length}<ul>{#each done.failed as x}<li class="field-err">{x}</li>{/each}</ul>{/if}{/if}
		</form>
	{/if}
	{#if tool}<p class="back"><button class="linkbtn" disabled={busy} onclick={() => (sel ? (sel = null) : (tool = ''))}><CircleArrowLeft size={15} /> {$t('common.go_back')}</button></p>{/if}
</div>

<style>
	dl { margin: 0; } dt { font-weight: 600; line-height: 16px; } dt .linkbtn { font-weight: 600; } dd { margin: 0 0 2px; } .ld { line-height: 24px; margin-bottom: 0 !important; }
	.nar { max-width: 652px; } .ob { display: inline-flex; gap: 5px; align-items: center; text-transform: uppercase; font: inherit; font-size: 12px; padding: 4px 9px; border: 1px solid var(--primary); border-radius: 3px; background: var(--card); color: var(--link); cursor: pointer; } .ob:hover { background: var(--card-2); }
	.nw { width: 200px; height: 34px; } .dm { display: flex; gap: 10px; align-items: end; margin-bottom: 14px; } .dm label { display: grid; gap: 4px; } .dm input { width: 120px; height: 34px; } .ck { display: block; } .go { display: block; margin: 20px 0; }
</style>
