<script>
	// File Upload: a page of its own (/files/upload?dir=…, opened by the File Manager in a new tab), or inside
	// the File Manager when an administrator works on behalf of an account (props dir and onback).
	import { CircleArrowLeft } from '@lucide/svelte';
	import { api, upload } from '$lib/api.js';
	import { u, bare } from '$lib/nav.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { session, pageTitle } from '$lib/stores.js';
	import { errText } from '$lib/util.js';
	import { serverLimits } from '$lib/validate.js';
	import Modal from '$lib/components/Modal.svelte';
	import Logo from '$lib/components/Logo.svelte';
	let { dir = null, onback = null } = $props();
	const own = bare(location.pathname) === '/files/upload';
	// svelte-ignore state_referenced_locally
	const to = (dir ?? new URLSearchParams(location.search).get('dir') ?? '').replace(/^\/+|\/+$/g, '');
	let shown = $derived((own ? ($session?.user?.home ?? '') : '') + '/' + to);
	const max = serverLimits.uploadMaxFile || 268435456;
	let overwrite = $state(false);
	let over = $state(false);
	let rows = $state([]); // {id, file, sent, state: wait|exists|sending|done|failed, note}
	let input = $state();
	let running = false;
	let n = 0;
	if (own) $effect(() => { pageTitle.set($t('up.title')); return () => pageTitle.set(''); });
	let active = $derived(rows.some((r) => r.state === 'wait' || r.state === 'sending'));

	function add(list) {
		for (const file of list) rows.push({ id: ++n, file, sent: 0, state: file.size > max ? 'failed' : 'wait', note: file.size > max ? $t('fm.upload_too_big', { name: file.name, max: $fmt.bytes(max) }) : '', force: false, xhr: null });
		work();
	}
	// one file after the other, so that one failure does not stop the rest
	async function work() {
		if (running) return;
		running = true;
		let r;
		while ((r = rows.find((x) => x.state === 'wait'))) {
			r.state = 'sending'; r.sent = 0;
			try {
				if (!overwrite && !r.force) {
					const have = (await api.post('/user/files', { op: 'list', path: to })).entries ?? [];
					if (have.some((e) => e.name === r.file.name)) { r.state = 'exists'; continue; }
				}
				const fd = new FormData();
				fd.append('path', to);
				fd.append('file', r.file);
				await upload('/user/files/upload' + (overwrite || r.force ? '' : '?overwrite=0'), fd, (sent) => (r.sent = sent), (x) => (r.xhr = x));
				r.state = 'done'; r.sent = r.file.size;
			} catch (e) {
				if (e.code === 'file_exists') r.state = 'exists';
				else { r.state = 'failed'; r.note = errText(e); }
			}
			r.xhr = null;
		}
		running = false;
		if (rows.some((x) => x.state === 'exists')) asking = true;
	}
	// files whose name exists already: one question for all of them
	let asking = $state(false);
	let taken = $derived(rows.filter((r) => r.state === 'exists'));
	function answer(yes) {
		if (yes) for (const r of taken) { r.force = true; r.state = 'wait'; }
		else rows = rows.filter((r) => r.state !== 'exists');
		asking = false;
		if (yes) work();
	}
	const pct = (r) => (r.state === 'done' ? 100 : r.file.size ? Math.min(99, Math.floor((r.sent / r.file.size) * 100)) : 0);
	function drop(e) { e.preventDefault(); over = false; add(e.dataTransfer?.files ?? []); }
	function leave(e) { if (active) { e.preventDefault(); e.returnValue = ''; } }
	function back(e) { if (onback) { e.preventDefault(); if (!active || confirm($t('up.leave'))) onback(); } }
</script>

<svelte:window onbeforeunload={leave} ondragover={(e) => e.preventDefault()} ondrop={(e) => e.preventDefault()} />

{#if own}<div class="top"><a href={u('/')} aria-label={$t('nav.home')}><Logo light /></a> <span>{$t('up.title')}</span></div>{/if}
<div class="page">
	<h1>{$t('up.heading', { path: shown })}</h1>
	<div class="note">{$t('up.max', { size: $fmt.bytes(max) })}</div>
	<label class="ow"><input type="checkbox" bind:checked={overwrite} /> {$t('up.overwrite')}</label>
	<div class="drop" class:over role="group" aria-label={$t('up.drop')} ondragover={(e) => { e.preventDefault(); over = true; }} ondragleave={() => (over = false)} ondrop={drop}>
		<p>{$t('up.drop')}</p><p>{$t('up.or')}</p>
		<button type="button" class="btn primary" onclick={() => input.click()}>{$t('up.select')}</button>
		<input bind:this={input} type="file" multiple hidden onchange={(e) => { add(e.currentTarget.files); e.currentTarget.value = ''; }} />
	</div>
	<div class="rows" aria-live="polite">{#each rows.filter((x) => x.state !== 'exists') as r (r.id)}
		<div class="row1">
			<div class="nm">{r.file.name}</div>
			<div class="prog" class:ok={r.state === 'done'} class:bad={r.state === 'failed'}><div style="width:{r.state === 'failed' ? 100 : pct(r)}%"></div><span class:dark={r.state !== 'failed' && pct(r) < 50}>{r.state === 'failed' ? $t('up.failed') : pct(r) + '%'}</span></div>
			<div class="small st">
				{#if r.state === 'done'}{$t('up.done', { size: $fmt.bytes(r.file.size) })}
				{:else if r.state === 'failed'}{r.note}
				{:else}{$t('up.sent', { sent: $fmt.bytes(Math.min(r.sent, r.file.size)), size: $fmt.bytes(r.file.size) })} {#if r.xhr}<button class="linkbtn" onclick={() => r.xhr.abort()}>{$t('common.cancel')}</button>{/if}{/if}
			</div>
		</div>
	{/each}</div>
	<p class="back"><a href={u('/files?path=' + encodeURIComponent(to))} onclick={back}><CircleArrowLeft size={14} /> {$t('up.back', { path: shown })}</a></p>
</div>

<Modal bind:open={asking} title={$t('up.ask_title')} width={450} canClose={() => { answer(false); return true; }}>
	<p class="small">{$t('up.ask_list', { path: shown })}</p>
	{#each taken as r (r.id)}<div class="small">{r.file.name}</div>{/each}
	<p class="small">{$t('up.ask')}</p>
	{#snippet footer()}<button class="btn primary" onclick={() => answer(true)}>{$t('up.yes')}</button><button class="btn" onclick={() => answer(false)}>{$t('up.no')}</button>{/snippet}
</Modal>

<style>
	.top { display: flex; align-items: center; gap: 10px; background: #202654; color: #fff; padding: 9px 16px; font-size: 18px; }
	.top a { display: inline-flex; }
	.page { max-width: 1170px; margin: 0 auto; padding: 18px 15px; }
	h1 { font-size: 24px; font-weight: 400; margin: 0 0 16px; overflow-wrap: anywhere; }
	.note { background: var(--blue-soft); border-left: 3px solid var(--primary); padding: 18px 20px; margin-bottom: 20px; font-size: 13px; }
	.ow { display: flex; align-items: center; gap: 8px; font-size: 13px; margin-bottom: 12px; }
	.drop { border: 2px dashed var(--border-strong); border-radius: 4px; text-align: center; padding: 14px; font-size: 17px; }
	.drop p { margin: 8px 0 18px; }
	.drop.over { border-color: var(--primary); background: var(--blue-soft); }
	.rows { margin-top: 18px; min-height: 90px; }
	.row1 { margin-bottom: 14px; }
	.nm { font-weight: 600; font-size: 13px; overflow-wrap: anywhere; }
	.prog { position: relative; width: 450px; max-width: 100%; height: 20px; background: #f0f0f0; border-radius: 4px; box-shadow: inset 0 1px 2px rgba(0, 0, 0, 0.1); overflow: hidden; margin: 4px 0; }
	.prog div { height: 100%; background: var(--primary); transition: width 0.15s; }
	.prog.ok div { background: #4f9f4f; }
	.prog.bad div { background: #cc4b47; }
	.prog span { position: absolute; inset: 0; text-align: center; font-size: 12px; line-height: 20px; color: #fff; }
	.prog .dark { color: #333; }
	.back { text-align: center; }
	.back :global(svg) { vertical-align: -2px; }
</style>
