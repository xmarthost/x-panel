<script>
	// The certificates of the panel, the mail servers and the FTP server.
	import { ShieldCheck } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import PemInput from '$lib/components/PemInput.svelte';
	import Modal from '$lib/components/Modal.svelte';
	let d = $state(null), sel = $state([]), cert = $state(''), key = $state(''), bundle = $state(''), busy = $state(''), store = $state(null), browse = $state(false), show = $state('');
	api.get('/admin/service-certs').then((r) => (d = r)).catch(showErr);
	async function send(body, tag) {
		busy = tag;
		try { d = await api.put('/admin/service-certs', body); ok('svx.cert_done'); return true; } catch (e) { showErr(e); return false; } finally { busy = ''; }
	}
	async function install(e) { e.preventDefault(); if (await send({ services: sel, cert, key, bundle }, 'in')) { cert = key = bundle = ''; } }
	const reset = async (x) => { if (await ask('svx.reset_ask', { name: $t('svx.s_' + x) })) send({ services: [x], cert: '', key: '', bundle: '' }, x); };
	async function openStore() { browse = true; try { store = (await api.get('/admin/ssl/store')).certs ?? []; } catch (e) { showErr(e); } }
	async function choose(x) { try { cert = (await api.get('/admin/ssl/store/certs/' + x.id)).text; key = ''; browse = false; } catch (e) { showErr(e); } }
	const day = (x) => (x ? $fmt.date(Date.parse(x) / 1000) : '');
</script>

<PageHead title={$t('tools.service_certs')} icon={ShieldCheck} />
<p>{$t('svx.cert_text')}</p>
{#if d}
	<table class="lt"><thead><tr><th>{$t('svx.service')}</th><th>{$t('svx.cert')}</th><th></th></tr></thead><tbody>
		{#each d.services as x (x.service)}<tr><td><b>{$t('svx.s_' + x.service)}</b></td>
			<td>{#if x.cert}<div>{x.cert.names.join(', ')}</div><div class="muted">{$t('svx.issuer')} {x.self_signed ? $t('svx.self') : x.cert.issuer}</div><div class="muted">{$t('svx.until')} {day(x.cert.not_after)} · {x.cert.key_type}</div>
				{#if x.self_signed}<div class="wr">{$t('svx.self_warn')}</div>{/if}{:else}{$t('svx.no_cert')}{/if}
				{#if show === x.service}<textarea rows="8" readonly value={x.text} aria-label={$t('svx.cert')}></textarea>{/if}</td>
			<td><div class="acts"><button class="linkbtn" onclick={() => (show = show === x.service ? '' : x.service)}>{$t(show === x.service ? 'common.close' : 'svx.show')}</button>
				<button class="linkbtn" onclick={() => { cert = x.text; key = ''; document.getElementById('k')?.scrollIntoView({ block: 'center' }); }}>{$t('svx.apply_other')}</button>
				{#if x.own}<button class="linkbtn" disabled={!!busy} onclick={() => reset(x.service)}>{$t('svx.reset')}</button>{/if}</div></td></tr>{/each}
	</tbody></table>
	<h2>{$t('svx.install')}</h2>
	<p>{$t('svx.install_text')} <button type="button" class="linkbtn" onclick={openStore}>{$t('svx.browse')}</button></p>
	<form onsubmit={install}>
		<fieldset><legend>{$t('svx.for')}</legend>{#each d.services as x (x.service)}<label><input type="checkbox" value={x.service} bind:group={sel} /> {$t('svx.s_' + x.service)}</label>{/each}</fieldset>
		<PemInput id="c" bind:value={cert} label={$t('svx.cert')} required />
		<PemInput id="k" bind:value={key} label={$t('svx.key')} help={$t('svx.key_help')} />
		<PemInput id="b" bind:value={bundle} label={$t('svx.bundle')} help={$t('svx.bundle_help')} />
		<button class="btn primary" disabled={!!busy || !sel.length} aria-busy={busy === 'in'}>{$t('svx.do_install')}</button>
		<button type="button" class="btn" onclick={() => { cert = key = bundle = ''; sel = []; }}>{$t('tw.reset_form')}</button>
	</form>
{:else}<p class="muted">{$t('common.loading')}</p>{/if}

<Modal bind:open={browse} title={$t('svx.browse')} width={760}>
	<table class="lt"><tbody>{#each store ?? [] as x (x.id)}<tr><td>{(x.names ?? []).join(', ') || x.description}</td><td class="muted">{x.issuer} · {day(x.not_after)}</td><td><button class="btn sm" onclick={() => choose(x)}>{$t('svx.use')}</button></td></tr>{:else}<tr><td class="empty">{$t(store ? 'svx.no_store' : 'common.loading')}</td></tr>{/each}</tbody></table>
	{#snippet footer()}<button class="btn" onclick={() => (browse = false)}>{$t('common.close')}</button>{/snippet}
</Modal>

<style>h2 { margin: 30px 0 8px; font-size: 18px; font-weight: 600; } fieldset { border: 0; padding: 0; margin: 0 0 16px; } legend { font-weight: 700; margin-bottom: 6px; } fieldset label { display: block; font-weight: 400; margin: 0 0 5px; } .wr { color: var(--red); } textarea { width: 100%; font: 12px/16px monospace; margin-top: 8px; }</style>
