<script>
	import { ShieldAlert } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import Switch from '$lib/components/Switch.svelte';
	import Missing from './Missing.svelte';
	let d = $state(null), add = $state(false), url = $state(''), info = $state(null), sel = $state(null), busy = $state(false);
	api.get('/admin/modsec').then((r) => (d = r)).catch(showErr);
	const name = (v) => (v.id === 'OWASP_CRS' ? $t('msec.crs_name') : v.name);
	const desc = (v) => (v.id === 'OWASP_CRS' ? $t('msec.crs_desc') + (d.crs_version ? ' ' + $t('msec.v_dist') + ' ' + d.crs_version : '') : v.desc);
	const fixed = (v, f) => v.id === 'OWASP_CRS' && !/^(REQUEST|RESPONSE)-(?!(900|901|949|959|980|999)-)\d{3}-/.test(f);
	const cur = $derived(d?.state.vendors.find((v) => v.id === sel));
	async function run(fn, msg = 'msec.deployed') { busy = true; try { d = await fn(); ok(msg); return true; } catch (e) { showErr(e); } finally { busy = false; } }
	const put = (v, x) => run(() => api.put('/admin/modsec/vendors/' + v.id, { on: v.on, updates: v.updates, off: v.off, ...x }));
	const flip = (v, f) => put(v, { off: v.off.includes(f) ? v.off.filter((x) => x !== f) : [...v.off, f] });
	async function check() { busy = true; info = null; try { info = await api.post('/admin/modsec/vendors/check', { url }); } catch (e) { showErr(e); } busy = false; }
	async function save(e) { e.preventDefault(); if (!info) return check(); if (await run(() => api.post('/admin/modsec/vendors', { url }), 'msec.vendor_added')) { add = false; info = null; url = ''; } }
	const del = (v) => ask('msec.vendor_sure', { name: v.name }) && run(() => api.del('/admin/modsec/vendors/' + v.id), 'msec.vendor_gone');
</script>

<PageHead title={$t('tools.modsec_vendors')} icon={ShieldAlert} />
{#if !d}<p class="muted">{$t('common.loading')}</p>{:else if !d.available}<Missing {d} />
{:else if add}
	<h2>{$t('msec.add_vendor')}</h2>
	<form onsubmit={save}>
		<label for="mv-u"><b>{$t('msec.vendor_url')}</b></label><p class="muted">{$t('msec.vendor_url_help')}</p>
		<div class="u"><input id="mv-u" type="url" required maxlength="1000" bind:value={url} oninput={() => (info = null)} placeholder="https://rules.example.com/meta_example.yaml" /><button type="button" class="btn" disabled={busy || !url} aria-busy={busy} onclick={check}>{$t('msec.load')}</button></div>
		{#if info}<dl><dt>{$t('msec.v_name')}</dt><dd>{info.name}</dd><dt>{$t('msec.v_desc')}</dt><dd>{info.desc || '—'}</dd><dt>{$t('msec.v_site')}</dt><dd>{info.site || '—'}</dd><dt>{$t('msec.v_dist')}</dt><dd>{info.dist}</dd></dl>{/if}
		<p class="muted">{$t('msec.vendor_trust')}</p>
		<button class="btn primary" disabled={busy || !info || info.installed} aria-busy={busy}>{$t('common.save')}</button> <button type="button" class="btn" onclick={() => { add = false; info = null; }}>{$t('common.cancel')}</button>
		{#if info?.installed}<p>{$t('errors.vendor_exists')}</p>{/if}
	</form>
{:else if cur}
	<h2>{name(cur)}</h2><p>{$t('msec.sets_text')}</p>
	<table class="lt"><thead><tr><th><b>{$t('msec.set')}</b></th><th><b>{$t('msec.v_on')}</b></th></tr></thead><tbody>
		{#each d.files[cur.id] ?? [] as f (f)}<tr><td>{f}</td><td>{#if fixed(cur, f)}<span class="muted">{$t('msec.needed')}</span>{:else}<Switch on={!cur.off.includes(f)} disabled={busy} label={f} onchange={() => flip(cur, f)} />{/if}</td></tr>{/each}</tbody></table>
	<p><button class="linkbtn" onclick={() => (sel = null)}>{$t('common.back')}</button></p>
{:else}
	<p class="tr"><button class="btn primary" onclick={() => (add = true)}>{$t('msec.add_vendor')}</button></p>
	<table class="lt"><thead><tr>{#each ['name', 'on', 'updates', 'sets'] as k}<th><b>{$t('msec.v_' + k)}</b></th>{/each}<th><b>{$t('common.actions')}</b></th></tr></thead><tbody>
		{#each d.state.vendors as v (v.id)}{@const n = (d.files[v.id] ?? []).length}<tr>
			<td><b>{name(v)}</b><div class="muted">{desc(v)}</div>{#if v.site}<a href={v.site} target="_blank" rel="noopener noreferrer">{v.site}</a>{/if}</td>
			<td><Switch on={v.on} disabled={busy} label={$t('msec.v_on') + ' ' + name(v)} onchange={() => put(v, { on: !v.on })} /></td>
			<td>{#if v.meta}<Switch on={v.updates} disabled={busy} label={$t('msec.v_updates') + ' ' + name(v)} onchange={() => put(v, { updates: !v.updates })} />{:else}<span class="muted">{$t('msec.with_system')}</span>{/if}</td>
			<td>{n - v.off.length} / {n}</td>
			<td><div class="acts"><button class="linkbtn" onclick={() => (sel = v.id)}>{$t('common.edit')}</button>{#if v.meta}<button class="linkbtn" disabled={busy} onclick={() => run(() => api.post('/admin/modsec/vendors/' + v.id + '/update'), 'msec.vendor_new')}>{$t('msec.update_now')}</button><button class="linkbtn" disabled={busy} onclick={() => del(v)}>{$t('common.delete')}</button>{/if}</div></td></tr>{/each}</tbody></table>
{/if}

<style>
	h2 { font-size: 17px; font-weight: 400; } .tr { text-align: right; } form { max-width: 720px; } .u { display: flex; gap: 8px; margin: 8px 0 14px; } dl { display: grid; grid-template-columns: 160px 1fr; gap: 6px 16px; font-size: 14px; } dt { font-weight: 700; } dd { margin: 0; }
</style>
