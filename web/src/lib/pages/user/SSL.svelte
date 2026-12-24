<script>
	// SSL/TLS Certificates: free certificates, own keys and certificates, installation on a site.
	import { Lock, LockOpen, ExternalLink, Eye, Info, Save, CircleHelp } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	import { TableState } from '$lib/table.svelte.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import Tabs from '$lib/components/Tabs.svelte';
	import ListBar from '$lib/components/ListBar.svelte';
	import Pager from '$lib/components/Pager.svelte';
	import SSLStore from './SSLStore.svelte';
	import SSLInstall from './SSLInstall.svelte';
	let tab = $state('wizard'), sites = $state(null), store = $state(null), pre = $state(null), info = $state(true);
	let q = $state(''), pick = $state([]), busy = $state(false), sq = $state(''), running = $state(''), type = $state(''), help = $state(false), step = $state(1);
	const TABS = ['wizard', 'status', 'certs', 'keys', 'csrs', 'install', 'settings'];
	async function load() { try { sites = (await api.get('/user/ssl')) ?? []; } catch (e) { sites = []; showErr(e); } }
	async function loadStore() { try { store = await api.get('/user/ssl/store'); type = store.key_type; } catch (e) { store = { keys: [], certs: [], csrs: [], key_types: [], key_type: '' }; showErr(e); } }
	load(); loadStore();
	const both = () => { load(); loadStore(); };
	const covers = (c, n) => (c?.sans ?? []).some((s) => s === n || (s.startsWith('*.') && n.split('.').slice(1).join('.') === s.slice(2)));
	const kind = (s, n) => (!s.cert?.present || s.status === 'none' ? 'none' : !covers(s.cert, n) ? 'other' : new Date(s.cert.not_after) < new Date() ? 'expired' : s.cert.self_signed ? 'self' : 'valid');
	const rows = $derived((sites ?? []).flatMap((s) => (s.names ?? [s.domain]).map((n) => ({ s, name: n, state: kind(s, n) }))).sort((a, b) => a.name.localeCompare(b.name)));
	const wiz = $derived(rows.filter((r) => r.name.includes(q.trim().toLowerCase())));
	const stat = new TableState(() => rows.filter((r) => r.name.includes(sq.trim().toLowerCase())), { key: 'name' });
	$effect(() => { sq; stat.reset(); });
	const chosen = $derived((sites ?? []).filter((s) => s.names?.some((n) => pick.includes(n))));
	const noMain = $derived(chosen.filter((s) => !pick.includes(s.domain)));
	async function issue() {
		busy = true;
		for (const s of chosen) {
			running = s.domain;
			try { await api.post('/user/ssl/autossl', { domain_id: s.id, names: s.names.filter((n) => pick.includes(n)) }); ok('ssl.issued', { domain: s.domain }); pick = pick.filter((n) => !s.names.includes(n)); } catch (e) { showErr(e); }
		}
		running = ''; busy = false; step = 1; load();
	}
	async function renew(s) { running = s.domain; try { await api.post('/user/ssl/autossl', { domain_id: s.id, names: [] }); ok('ssl.issued', { domain: s.domain }); } catch (e) { showErr(e); } running = ''; load(); }
	async function saveType(e) { e.preventDefault(); busy = true; try { await api.put('/user/ssl/settings', { key_type: type }); store.key_type = type; ok('common.saved'); } catch (e2) { showErr(e2); } busy = false; }
	function toInstall(x) { pre = x; tab = 'install'; }
</script>

<PageHead title={$t('tools.ssl_status')} />
<div class="cl">
<Tabs items={TABS.map((x) => [x, $t('ssl.tab_' + x)])} bind:value={tab} label={$t('tools.ssl_status')} />
{#if tab === 'wizard'}
	<p>{$t('ssl.wiz_intro')}</p>
	{#if info}<div class="alert info bx"><Info size={18} /><div><b>{$t('ssl.what_q')}</b><p>{$t('ssl.what_a')}</p><p>{$t('ssl.what_b')}</p></div><button class="linkbtn" aria-label={$t('common.close')} onclick={() => (info = false)}>×</button></div>{/if}
	<h2>{$t('ssl.wiz_title')}</h2>
	<section class="st"><h3>{$t('ssl.wiz_add')}</h3>
		{#if step === 1}<div>
			<input type="search" class="w" bind:value={q} placeholder="my.domain.com" aria-label={$t('common.search')} />
			<table class="ct wz"><tbody>{#each wiz as r (r.name)}<tr><td><label><input type="checkbox" value={r.name} bind:group={pick} /> {#if r.state !== 'none' && r.state !== 'other'}<Lock size={13} />{/if} {r.name}</label></td>
				<td>{#if r.state !== 'none' && r.state !== 'other'}<button class="tag {r.state}" onclick={() => toInstall({ site: r.s.id, show: true })}><Eye size={12} /> {$t('ssl.has_' + r.state)}</button>{/if}</td></tr>
			{:else}<tr><td class="none">{$t(sites ? 'zed.no_domains' : 'common.loading')}</td></tr>{/each}</tbody></table>
			{#if noMain.length}<div class="callout">{$t('ssl.need_main', { names: noMain.map((s) => s.domain).join(', ') })}</div>{/if}
			<button class="btn primary sh" disabled={!pick.length || !!noMain.length} onclick={() => (step = 2)}>{$t('ssl.continue')}</button></div>{:else}<div><p class="flat">{pick.join(', ')} <button class="linkbtn" onclick={() => (step = 1)}>{$t('ssl.change')}</button></p></div>{/if}
	</section>
	<section class="st" class:off={step === 1}><h3>{$t('ssl.wiz_product')}</h3>
		{#if step === 2}<div><p>{$t('ssl.le_text')}</p><div class="le"><div><b>Let’s Encrypt</b><small>{$t('ssl.le_sub')}</small></div><button class="btn primary sh" disabled={busy} aria-busy={busy} onclick={issue}>{running ? $t('ssl.working', { domain: running }) : $t('ssl.le_get')}</button></div></div>{/if}
	</section>
{:else if tab === 'status'}
	<p>{$t('ssl.status_intro')}</p>
	<ListBar bind:search={sq} tbl={stat} />
	<table class="ct sx"><thead><tr><th style="width:64px"><span class="sr-only">{$t('ssl.status')}</span></th><th style="width:30%">{$t('domains.domain')}</th><th>{$t('ssl.cert_status')}</th></tr></thead>
		<tbody>{#each stat.page as r (r.name)}<tr><td><span class="ic {r.state}">{#if r.state === 'none' || r.state === 'other'}<LockOpen size={15} />{:else}<Lock size={15} />{/if}</span></td><td class="mid"><b>{r.name}</b></td>
			<td><div>{$t('ssl.is_' + r.state)}</div>{#if r.state !== 'none' && r.state !== 'other'}<div>{$t('ssl.expires_on', { date: $fmt.dateISO(r.s.cert.not_after) })}</div>{/if}
				{#if r.s.error}<div class="bad">{r.s.error}</div>{/if}
				<div class="ln">{#if r.state !== 'none' && r.state !== 'other'}<button class="linkbtn" onclick={() => toInstall({ site: r.s.id, show: true })}>{$t('ssl.view')} <ExternalLink size={13} /></button>{/if}
				<button class="linkbtn" disabled={!!running} aria-busy={running === r.s.domain} onclick={() => renew(r.s)}>{$t('ssl.run_autossl')}</button></div></td></tr>
		{:else}<tr><td colspan="3" class="none">{$t(sites ? 'common.none' : 'common.loading')}</td></tr>{/each}</tbody></table>
	<Pager tbl={stat} />
{:else if tab === 'certs' || tab === 'keys' || tab === 'csrs'}
	{#key tab}<SSLStore kind={tab} {store} {sites} reload={loadStore} install={toInstall} />{/key}
{:else if tab === 'install'}
	<SSLInstall {sites} {store} bind:pre reload={both} />
{:else}
	<form class="pnl key" onsubmit={saveType}><h2>{$t('ssl.default_type')} <button type="button" class="btn sm" aria-expanded={help} onclick={() => (help = !help)}>{$t(help ? 'ssl.hide_help' : 'ssl.show_help')} <CircleHelp size={13} /></button></h2>
		<div><p>{$t('ssl.default_type_text')}</p>
			<label class="rd"><input type="radio" value="" bind:group={type} /> {$t('ssl.type_server')} <span class="badge green">{$t('ssl.recommended')}</span>{#if store?.key_type === ''} <span class="badge blue">{$t('ssl.current')}</span>{/if}<small>{$t('ssl.type_now', { type: $t('ssl.kt.' + (store?.key_types[0] ?? 'rsa-2048')) })}</small></label>
			{#each store?.key_types ?? [] as k}<label class="rd"><input type="radio" value={k} checked={type === k} onchange={() => (type = k)} /> {$t('ssl.kt.' + k)}{#if store.key_type === k} <span class="badge blue">{$t('ssl.current')}</span>{/if}{#if help}<small>{$t(k.startsWith('rsa') ? 'ssl.help_rsa' : 'ssl.help_ec')}</small>{/if}</label>{/each}</div>
		<footer><button class="btn primary sh" disabled={busy || !store} aria-busy={busy}><Save size={13} /> {$t('common.save')}</button></footer></form>
{/if}
</div>

<style>
	.bx { align-items: flex-start; } .bx > div { flex: 1; } .bx p { margin: 8px 0 0; } .bx .linkbtn { font-size: 20px; }
	.st { border: 1px solid #ddd; border-radius: 4px; background: var(--card); margin-bottom: 6px; } .st h3 { margin: 0; padding: 10px 15px; font-size: 14px; line-height: 18px; background: #f5f5f5; } .st.off h3 { color: var(--muted); } .st > div { padding: 15px; border-top: 1px solid #ddd; } .flat { margin: 0; }
	.wz { margin: 24px 0 30px; } .wz td { vertical-align: middle; } .wz label { display: inline-flex; gap: 7px; align-items: center; } .callout { max-width: 760px; }
	.tag { border: 0; border-radius: 10px; font: 600 11.5px/18px var(--font, inherit); padding: 0 9px; color: #fff; background: #e9b949; cursor: pointer; display: inline-flex; gap: 4px; align-items: center; } .tag.valid { background: #5a9e4b; } .tag.expired { background: #c43d2f; }
	.le { display: flex; justify-content: space-between; align-items: center; gap: 20px; max-width: 620px; border: 1px solid #ddd; border-radius: 4px; padding: 14px; } .le small { display: block; color: var(--muted); }
	.sx td { padding: 14px 8px; } .sx .mid { vertical-align: middle; } .ic { display: inline-flex; width: 42px; height: 42px; align-items: center; justify-content: center; border: 1px solid #ddd; border-radius: 50%; background: var(--card); color: #c43d2f; } .ic.valid { color: #4a9b4f; } .ln { display: flex; gap: 18px; margin-top: 4px; } .bad { color: var(--red-text); font-size: 12.5px; }
	.key { max-width: 494px; } .key h2 { display: flex; justify-content: space-between; align-items: center; } .rd { display: block; margin: 0 0 8px; } .rd small { display: block; margin-left: 20px; color: var(--muted); } .key footer { background: #f5f5f5; border-top: 1px solid #ddd; padding: 12px 15px; }
</style>
