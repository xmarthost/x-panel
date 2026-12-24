<script>
	// The DNSSEC keys of one zone.
	import { Plus, Upload, ChevronRight, ChevronDown } from '@lucide/svelte';
	import { u } from '$lib/nav.js';
	import { api } from '$lib/api.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import Modal from '$lib/components/Modal.svelte';
	let { params } = $props();
	const base = '/user/dnsx/' + params.domain + '/dnssec';
	const ALGO = { 5: 'RSA/SHA-1', 7: 'RSA/SHA-1 NSEC3', 8: 'RSA/SHA-256', 10: 'RSA/SHA-512', 13: 'ECDSA P-256/SHA-256', 14: 'ECDSA P-384/SHA-384', 15: 'Ed25519', 16: 'Ed448' };
	const DIGEST = { 1: 'SHA-1', 2: 'SHA-256', 4: 'SHA-384' };
	const algo = (n) => `${ALGO[n] ?? '?'} (${$t('dks.algo')} ${n})`;
	let st = $state(null), show = $state(0), dlg = $state(''), open = $state(false), custom = $state(false), pick = $state(13), key = $state(''), zsk = $state(false), busy = $state(false);
	api.get(base).then((r) => (st = r)).catch((e) => { st = { keys: [], status: 'inactive' }; showErr(e); });
	async function run(fn, msg) { busy = true; try { st = await fn(); if (msg) ok(msg); open = false; key = ''; return true; } catch (e) { showErr(e); } finally { busy = false; } }
	function dialog(d) { dlg = d; custom = false; pick = 13; zsk = false; key = ''; open = true; }
	const create = (e) => { e.preventDefault(); run(() => api.post(base + '/keys', dlg === 'import' ? { key, zsk } : { algo: Number(pick) }), 'dks.created').then((x) => { if (x) show = st.keys.at(-1)?.id ?? 0; }); };
	const flip = (k) => { if (!k.active || ask('dks.off_q')) run(() => api.put(base + '/keys/' + k.id, { active: !k.active }), 'common.saved'); };
	const del = (k) => { if (ask('dks.delete_q', { tag: k.tag })) run(() => api.del(base + '/keys/' + k.id), 'dks.deleted'); };
	const ds = (d) => { const [, , , tag, alg, type, ...x] = d.split(';')[0].trim().split(/\s+/); return { tag, alg, type, digest: x.join('') }; };
	const copy = (s) => navigator.clipboard?.writeText(s).then(() => ok('common.copied')).catch(() => {});
</script>

<PageHead title={$t('tools.zone_editor')} />
<div class="cl">
	<nav class="cr" aria-label={$t('tools.zone_editor')}><a href={u('/dns')}>{$t('zed.domains')}</a> <i>/</i> <span aria-current="page">DNSSEC</span></nav>
	<p>{$t('zed.lead')}</p>
	<h2>{$t('dks.title', { zone: params.domain })}</h2>
	<p>{$t('dks.text')}</p>
	{#if st?.status === 'not_installed'}<p class="badge amber" role="status">{$t('dnsx.dnssec_na')}</p>
	{:else}<div class="r"><button class="btn sh" onclick={() => dialog('import')}><Upload size={13} /> {$t('dks.import')}</button><button class="btn primary sh" onclick={() => dialog('create')}><Plus size={13} /> {$t('dks.create')}</button></div>{/if}
	<div class="tw"><table class="ct"><thead><tr><th style="width:4%"></th><th style="width:22%">{$t('dks.tag')}</th><th style="width:18%">{$t('dks.type')}</th><th>{$t('dks.algo')}</th><th style="width:15%">{$t('dks.created_at')}</th><th style="width:22%">{$t('common.actions')}</th></tr></thead>
		<tbody>{#each st?.keys ?? [] as k (k.id)}
			<tr><td><button class="linkbtn" aria-expanded={show === k.id} aria-label={$t('dks.details', { tag: k.tag })} onclick={() => (show = show === k.id ? 0 : k.id)}>{#if show === k.id}<ChevronDown size={15} />{:else}<ChevronRight size={15} />{/if}</button></td><td>{k.tag} <span class="badge" class:green={k.active}>{$t(k.active ? 'dks.active' : 'dks.inactive')}</span></td><td>{$t('dks.t_' + k.type.toLowerCase())}</td><td>{algo(k.algo)}, {$t('dks.bits', { n: k.bits })}</td><td>{k.created ? $fmt.date(k.created) : '—'}</td>
				<td><button class="linkbtn" disabled={busy} onclick={() => flip(k)}>{$t(k.active ? 'dks.deactivate' : 'dks.activate')}</button> &nbsp; <button class="linkbtn" disabled={busy} onclick={() => del(k)} aria-label={$t('common.delete') + ' ' + k.tag}>{$t('common.delete')}</button></td></tr>
			{#if show === k.id}<tr class="sub"><td></td><td colspan="5"><b>{$t('dks.ds')}</b><p>{$t('dks.ds_text')}</p>
				{#each k.ds ?? [] as d}{@const x = ds(d)}<dl><dt>{$t('dks.tag')}</dt><dd>{x.tag}</dd><dt>{$t('dks.algo')}</dt><dd>{algo(x.alg)}</dd><dt>{$t('dks.digest_type')}</dt><dd>{DIGEST[x.type] ?? ''} ({x.type})</dd><dt>{$t('dks.digest')}</dt><dd><code>{x.digest}</code> <button class="linkbtn" onclick={() => copy(x.digest)}>{$t('common.copy')}</button></dd></dl>{/each}
				<b>{$t('dks.public')}</b><p><code>{k.dnskey}</code></p></td></tr>{/if}
		{:else}<tr><td colspan="6" class="none">{$t(st ? 'dks.none' : 'common.loading')}</td></tr>{/each}</tbody></table></div>
</div>

<Modal bind:open title={$t(dlg === 'import' ? 'dks.import' : 'dks.confirm')} width={498}>
	<form id="dk" onsubmit={create}>
		{#if dlg === 'import'}<label class="field"><span>{$t('dks.type')}</span><select value={zsk ? 'z' : 'k'} onchange={(e) => (zsk = e.currentTarget.value === 'z')}><option value="k">{$t('dks.t_ksk')}</option><option value="z">{$t('dks.t_zsk')}</option></select></label>
			<label class="field"><span>{$t('dks.private')}</span><textarea class="mono" rows="9" bind:value={key} required maxlength="16384" placeholder="Private-key-format: v1.2" spellcheck="false" autocomplete="off"></textarea><small>{$t('dks.private_help')}</small></label>
		{:else if custom}<label class="field"><span>{$t('dks.algo')}</span><select bind:value={pick}>{#each [13, 14, 15, 8, 10] as n}<option value={n}>{algo(n)}</option>{/each}</select><small>{$t('dks.algo_help')}</small></label>
		{:else}<p>{$t('dks.will')}</p><pre>{algo(13)}, {$t('dks.bits', { n: 256 })}</pre><p>{$t('dks.accepted')}</p><p>{$t('dks.custom_text')}</p>{/if}
	</form>
	{#snippet footer()}{#if dlg === 'create' && !custom}<button class="btn" style="margin-right:auto" onclick={() => (custom = true)}>{$t('dks.customize')}</button>{/if}<button class="btn primary" form="dk" disabled={busy} aria-busy={busy}>{$t(dlg === 'import' ? 'dks.do_import' : 'common.create')}</button><button class="linkbtn" onclick={() => (open = false)}>{$t('common.cancel')}</button>{/snippet}
</Modal>

<style>
	.cr { margin: -14px 0 22px; } .cr i { color: #999; margin: 0 4px; } .cl h2 { margin: 0 0 6px; } .r { display: flex; justify-content: flex-end; gap: 4px; margin-bottom: 8px; } .ct th { font-weight: 400; border-top: 1px solid #555; }
	.sub td { background: var(--card) !important; } .sub p { margin: 4px 0 10px; } dl { display: grid; grid-template-columns: max-content 1fr; gap: 4px 18px; margin: 0 0 14px; } dt { color: var(--muted); } dd { margin: 0; overflow-wrap: anywhere; } pre { background: var(--card-2); border: 1px solid var(--border); border-radius: 4px; padding: 9px; margin: 0 0 12px; white-space: pre-wrap; }
</style>
