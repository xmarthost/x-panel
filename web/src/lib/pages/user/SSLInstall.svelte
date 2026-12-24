<script>
	// Certificates on the sites: what is installed, and a form to install another one.
	import { Lock, House, CircleArrowLeft } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import { u } from '$lib/nav.js';
	import { TableState } from '$lib/table.svelte.js';
	import SortTh from '$lib/components/SortTh.svelte';
	import Modal from '$lib/components/Modal.svelte';
	import PemInput from '$lib/components/PemInput.svelte';
	let { sites, store, pre = $bindable(null), reload } = $props();
	let site = $state(''), cert = $state(''), key = $state(''), bundle = $state(''), busy = $state(''), det = $state(null), browse = $state(false), open = $state(true), result = $state(null);
	const on = $derived((sites ?? []).filter((s) => s.cert?.present && s.status !== 'none').map((s) => ({ ...s, exp: s.cert.not_after })));
	const tbl = new TableState(() => on, { key: 'domain', size: 200 });
	const form = () => setTimeout(() => document.getElementById('in-form')?.scrollIntoView({ behavior: 'smooth' }), 30);
	async function useCert(x) {
		browse = false; open = true;
		try {
			cert = (await api.get(`/user/ssl/store/certs/${x.id}`)).text; bundle = '';
			key = x.has_key ? (await api.get(`/user/ssl/store/keys/${x.key_id}`)).text : '';
			const m = (sites ?? []).find((s) => fits(x, s)); if (m && !site) site = m.id;
			form();
		} catch (e) { showErr(e); }
	}
	const fits = (x, s) => x.names.some((n) => n === s.domain || (n.startsWith('*.') && s.domain.split('.').slice(1).join('.') === n.slice(2)));
	async function byDomain() {
		const s = sites.find((v) => v.id === Number(site)); if (!s) return;
		const best = (store?.certs ?? []).filter((x) => fits(x, s) && new Date(x.not_after) > new Date()).sort((a, b) => a.self_signed - b.self_signed || b.has_key - a.has_key || b.not_after.localeCompare(a.not_after))[0];
		if (best) return useCert(best);
		await from(s, false);
	}
	async function from(s, other) { try { const r = await api.get('/user/ssl/install/' + s.id); cert = r.text; bundle = r.bundle; key = ''; if (other) site = ''; form(); } catch (e) { showErr(e); } }
	async function show(s) { try { det = { ...(await api.get('/user/ssl/install/' + s.id)), domain: s.domain }; } catch (e) { showErr(e); } }
	async function save(e) {
		e.preventDefault(); busy = 'in'; result = null;
		try { const r = await api.post('/user/ssl/install', { domain_id: Number(site), cert, key, bundle }); const s = sites.find((v) => v.id === Number(site)); result = { domain: s.domain, complete: r.complete, names: r.info?.sans ?? [] }; site = ''; cert = ''; key = ''; bundle = ''; ok('ssl.installed', { domain: s.domain }); reload(); } catch (e2) { showErr(e2); }
		busy = '';
	}
	async function off(s) { if (!ask('ssl.uninstall_q', { domain: s.domain })) return; busy = 'x' + s.id; try { await api.del('/user/ssl/install/' + s.id); ok('ssl.uninstalled'); reload(); } catch (e) { showErr(e); } busy = ''; }
	$effect(() => { if (!pre || !sites || !store) return; const p = pre; pre = null; if (p.cert) { site = ''; useCert(p.cert); } else { const s = sites.find((v) => v.id === p.site); if (s) p.show ? show(s) : (site = s.id); } });
</script>

{#if det}
	<h2 class="first">{$t('ssl.details_of', { domain: det.domain })}</h2>
	<dl><dt>{$t('ssl.names')}</dt><dd>{#each det.cert.names as n}<div>{n}</div>{/each}</dd><dt>{$t('ssl.issuer')}</dt><dd>{det.cert.self_signed ? $t('ssl.self') : det.cert.issuer}</dd><dt>{$t('ssl.key_type')}</dt><dd>{$t('ssl.kt.' + det.cert.key_type)}</dd><dt>{$t('ssl.valid_from')}</dt><dd>{$fmt.dateISO(det.cert.not_before)}</dd><dt>{$t('ssl.expires')}</dt><dd>{$fmt.dateISO(det.cert.not_after)}</dd></dl>
	<label for="dc"><b>{$t('ssl.f_cert')}</b></label><textarea id="dc" class="pem" rows="9" readonly>{det.text}</textarea>
	{#if det.bundle}<label for="db"><b>{$t('ssl.f_bundle')}</b></label><textarea id="db" class="pem" rows="9" readonly>{det.bundle}</textarea>{/if}
	<p class="back"><button class="linkbtn" onclick={() => (det = null)}><CircleArrowLeft size={15} /> {$t('common.go_back')}</button></p>
{:else}
	<h2 class="first">{$t('ssl.hosts')}</h2><p>{$t('ssl.hosts_a')}</p><p>{$t('ssl.hosts_b')}</p>
	<div class="alert info">{$t('ssl.hosts_own')} <a href={u('/domains')}>{$t('tools.domains')}</a></div>
	<div class="alert info">{$t('ssl.hosts_c')}</div>
	{#if result}<div class="alert {result.complete ? 'ok' : 'warn'}" role="status"><div><b>{$t('ssl.installed', { domain: result.domain })}</b><div>{result.names.join(', ')}</div>{#if !result.complete}<div>{$t('ssl.incomplete')}</div>{/if}</div></div>{/if}
	<h2>{$t('ssl.installed_sites')}</h2>
	<table class="ct hs"><thead><tr><SortTh {tbl} key="domain" label={$t('ssl.fqdns')} /><SortTh {tbl} key="exp" label={$t('ssl.expiry')} /><SortTh {tbl} key="docroot" label={$t('domains.docroot')} /><th>{$t('common.actions')}</th></tr></thead>
		<tbody>{#each tbl.page as s (s.id)}<tr><td>{#each s.names as n}<div class:no={!(s.cert.sans ?? []).some((c) => c === n || (c.startsWith('*.') && n.split('.').slice(1).join('.') === c.slice(2)))}><Lock size={12} color={s.cert.self_signed ? '#c43d2f' : '#4a9b4f'} /> <b>{n}</b></div>{/each}</td><td>{$fmt.dateISO(s.exp)}</td><td><House size={13} fill="currentColor" />/{s.docroot}</td>
			<td class="ac"><button class="linkbtn" disabled={!!busy} aria-busy={busy === 'x' + s.id} onclick={() => off(s)}>{$t('ssl.uninstall')}</button><button class="linkbtn" onclick={() => { site = s.id; cert = key = bundle = ''; form(); }}>{$t('ssl.update')}</button><button class="linkbtn" onclick={() => show(s)}>{$t('ssl.details')}</button><button class="linkbtn" onclick={() => from(s, true)}>{$t('ssl.use_new')}</button></td></tr>
		{:else}<tr><td colspan="4" class="none">{$t(sites ? 'ssl.none_installed' : 'common.loading')}</td></tr>{/each}</tbody></table>
	<h2 id="in-form">{$t('ssl.install_site')}</h2>
	<p><button type="button" class="btn sh" onclick={() => (browse = true)}>{$t('ssl.browse')}</button></p>
	<form onsubmit={save}>
		<label for="is"><b>{$t('domains.domain')}</b></label><div class="ln"><select id="is" class="w" required bind:value={site}><option value="">{$t('ssl.pick_domain')}</option>{#each sites ?? [] as s}<option value={s.id}>{s.domain}{s.names.length > 1 ? '   (+ ' + s.names.slice(1).join(', ') + ')' : ''}</option>{/each}</select><button type="button" class="btn sh" disabled={!site} onclick={byDomain}>{$t('ssl.autofill')}</button></div>
		<PemInput id="ic" bind:value={cert} required label={$t('ssl.f_cert')} help={$t('ssl.f_cert_help')} accept=".crt,.cer,.pem,.txt" />
		<PemInput id="ik" bind:value={key} label={$t('ssl.f_key')} help={$t('ssl.f_key_help')} accept=".key,.pem,.txt" />
		<PemInput id="ib" bind:value={bundle} label={$t('ssl.f_bundle')} help={$t('ssl.f_bundle_help')} accept=".ca-bundle,.crt,.pem,.txt" />
		<button class="btn primary sh" disabled={!!busy} aria-busy={busy === 'in'}>{$t('ssl.install_btn')}</button> <button type="button" class="btn sh" onclick={() => { site = cert = key = bundle = ''; }}>{$t('ssl.reset')}</button>
	</form>
	<Modal bind:open={browse} title={$t('ssl.browse')} width={760}><table class="ct"><thead><tr><th>{$t('ssl.names')}</th><th>{$t('ssl.issuer')}</th><th>{$t('ssl.expires')}</th><th></th></tr></thead><tbody>{#each store?.certs ?? [] as x (x.id)}<tr><td>{x.names.join(', ')}</td><td>{x.self_signed ? $t('ssl.self') : x.issuer}</td><td>{$fmt.dateISO(x.not_after)}</td><td><button class="btn primary sm" onclick={() => useCert(x)}>{$t('ssl.use')}</button></td></tr>{:else}<tr><td colspan="4" class="none">{$t('ssl.empty_certs')}</td></tr>{/each}</tbody></table></Modal>
{/if}

<style>
	.hs { width: auto; min-width: 594px; max-width: 100%; } .hs td { background: none !important; border-right: 1px solid var(--border); } .hs td:first-child { background: #f1f6fd !important; } .no { opacity: .5; } .ac .linkbtn { display: block; margin-bottom: 7px; }
	.ln { display: flex; gap: 14px; margin-bottom: 18px; } .ln .w { margin: 0; } .alert { display: block; margin-bottom: 6px; }
	.pem { display: block; width: 760px; max-width: 100%; font: 12px/16px monospace; margin-bottom: 16px; } dl { display: grid; grid-template-columns: 160px 1fr; gap: 8px; margin: 22px 0; } dt { font-weight: 600; } dd { margin: 0; overflow-wrap: anywhere; }
</style>
