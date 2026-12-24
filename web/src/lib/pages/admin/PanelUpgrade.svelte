<script>
	// Upgrade to Latest Version. The panel restarts on the way, so the page keeps asking.
	import { onDestroy } from 'svelte';
	import { RefreshCw, CircleCheck, CircleX, TriangleAlert, Info } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let d = $state(null), url = $state(''), force = $state(false), busy = $state(''), started = $state(false), timer, box = $state();
	const fill = (r) => { d = r; url = r.url; };
	async function load(first) {
		try { const r = await api.get('/admin/panel-upgrade'); if (first) fill(r); else d = r; } catch (e) { if (first) showErr(e); else if (e?.status === 401) return; }
		if (first && d?.running) started = true;
		if (started && (d?.running || !d?.result)) { clearTimeout(timer); timer = setTimeout(load, 3000); }
	}
	load(true); onDestroy(() => clearTimeout(timer));
	$effect(() => { d?.log; if (box) box.scrollTop = box.scrollHeight; });
	async function act(name, fn) { busy = name; try { fill(await fn()); ok('common.saved'); } catch (e) { showErr(e); } busy = ''; }
	const prefs = (auto) => act('prefs', () => api.put('/admin/panel-upgrade', { url, auto }));
	async function go() {
		if (!ask('pup.confirm')) return;
		busy = 'go';
		try { await api.post('/admin/panel-upgrade', { force }); started = true; d.running = true; d.log = ''; timer = setTimeout(load, 2500); } catch (e) { showErr(e); }
		busy = '';
	}
</script>

<PageHead title={$t('tools.panel_upgrade')} icon={RefreshCw} />
{#if d}
	{#if !d.auto}<div class="alert info"><Info size={18} /><div>{$t('pup.auto_off')} <button class="btn sh" disabled={!!busy} onclick={() => prefs(true)}>{$t('pup.auto_on_btn')}</button></div></div>
	{:else}<div class="alert ok"><CircleCheck size={18} /><div>{$t('pup.auto_on')} <button class="linkbtn" disabled={!!busy} onclick={() => prefs(false)}>{$t('pup.auto_off_btn')}</button></div></div>{/if}
	{#if !d.ready}<div class="alert warn"><TriangleAlert size={18} /><div>{$t('pup.no_key')}</div></div>{/if}
	<table class="kv"><tbody><tr><th>{$t('pgrp.installed')}</th><td>{d.version}</td></tr><tr><th>{$t('pup.latest')}</th><td>{d.latest || '—'} {#if d.latest}<span class="badge {d.newer ? 'amber' : 'green'}">{$t(d.newer ? 'pup.newer' : 'pup.current')}</span>{/if} {#if d.checked_at}<span class="muted">{$fmt.date(d.checked_at)}</span>{/if}</td></tr></tbody></table>
	<button class="btn" disabled={!!busy || d.running} aria-busy={busy === 'check'} onclick={() => act('check', () => api.post('/admin/panel-upgrade/check'))}>{$t('pup.check')}</button>
	<p>{$t('pup.desc')}</p>
	<label class="ck"><input type="checkbox" bind:checked={force} /> {$t('pup.force')}</label>
	<button class="btn primary" disabled={!!busy || d.running || !d.ready} aria-busy={busy === 'go'} onclick={go}>{$t('pup.go')}</button>
	{#if d.running}<p role="status" aria-busy="true">{$t('pup.running')}</p>
	{:else if d.result}<div class="alert {d.result === 'ok' ? 'ok' : 'error'} res" role="status">{#if d.result === 'ok'}<CircleCheck size={18} />{:else}<CircleX size={18} />{/if}<div>{$t('pup.r_' + d.result)}</div></div>{/if}
	{#if d.log}<pre bind:this={box}>{d.log}</pre>{/if}
	<details><summary>{$t('pup.source')}</summary><form onsubmit={(e) => { e.preventDefault(); prefs(d.auto); }}><label for="pu-url">{$t('pup.source_url')}</label><input id="pu-url" type="url" required bind:value={url} /><p class="muted">{$t('pup.source_h')}</p><button class="btn" disabled={!!busy} aria-busy={busy === 'prefs'}>{$t('common.save')}</button></form></details>
{:else}<p class="muted">{$t('common.loading')}</p>{/if}

<style>.kv { margin: 16px 0; font-size: 14px; } .kv th { text-align: left; padding: 6px 24px 6px 0; font-weight: 600; } .kv td { padding: 6px 0; } p { font-size: 13.5px; margin: 18px 0 10px; } .ck { display: block; margin-bottom: 14px; } .res { margin-top: 18px; } pre { max-height: 440px; overflow: auto; background: #1e1e1e; color: #ddd; padding: 12px; border-radius: 4px; font-size: 12.5px; white-space: pre-wrap; overflow-wrap: anywhere; margin-top: 14px; } details { margin-top: 26px; max-width: 720px; } summary { cursor: pointer; color: var(--link); } form { margin-top: 10px; } form input { width: 100%; margin-top: 4px; } form p { margin: 8px 0; }</style>
