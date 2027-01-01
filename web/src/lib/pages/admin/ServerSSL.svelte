<script>
	// The other SSL/TLS pages of the server: /ssl/<task>.
	import { Eye, Trash2, Search, ShieldCheck, FilePlus, KeyRound, Archive, Settings, CircleArrowLeft } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { u, goto } from '$lib/nav.js';
	import { t, fmt, locale } from '$lib/i18n/index.js';
	import { countries } from '$lib/countries.js';
	import { allDomains } from '$lib/accounts.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import { page } from '$app/state';
	import { TableState } from '$lib/table.svelte.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import PemInput from '$lib/components/PemInput.svelte';
	import Modal from '$lib/components/Modal.svelte';
	import SortTh from '$lib/components/SortTh.svelte';
	import Pager from '$lib/components/Pager.svelte';
	import NotFound from '$lib/pages/NotFound.svelte';
	let { params } = $props();
	const T = { generate: ['ssl_generate', FilePlus], install: ['ssl_install', KeyRound], hosts: ['ssl_hosts', ShieldCheck], storage: ['ssl_storage', Archive], config: ['ssl_config', Settings] };
	const TYPES = ['rsa-2048', 'ecdsa-p384', 'ecdsa-p256', 'rsa-4096'], KINDS = ['keys', 'certs', 'csrs'];
	const task = $derived(params.task);
	const BLANK = { mail: false, send_to: '', key_type: '', names: '', city: '', state: '', country: '', company: '', division: '', email: '' };
	let d = $state(null), busy = $state(''), q = $state(''), f = $state({ ...BLANK }), made = $state(null), cur = $state(null), type = $state(''), saved = $state(''), help = $state(false);
	let doms = $state(null), name = $state(''), cert = $state(''), key = $state(''), bundle = $state(''), browse = $state(false), done = $state(null);
	const load = () => api.get('/admin/ssl/store').then((r) => (d = r)).catch((e) => { d = { sites: [], keys: [], certs: [], csrs: [] }; showErr(e); });
	const def = () => api.get('/admin/tweak-settings').then((r) => (type = saved = r.settings.find((x) => x.key === 'ssl_key_type')?.value ?? TYPES[0])).catch(showErr);
	$effect(() => {
		task; made = cur = done = null;
		if (['storage', 'hosts', 'install'].includes(task)) load();
		if (['generate', 'config'].includes(task)) def();
		if (task === 'install') { name = page.url.searchParams.get('domain') ?? ''; allDomains().then((l) => (doms = l.filter((x) => x.kind !== 'alias'))).catch(showErr); }
	});
	const tbl = new TableState(() => (d?.sites ?? []).filter((x) => (x.domain + ' ' + x.owner).includes(q.trim().toLowerCase())), { key: 'domain' });
	$effect(() => { q; tbl.reset(); });
	const kt = (k) => $t('ssl.kt.' + k);
	async function act(what, fn) { busy = what; try { await fn(); } catch (e) { showErr(e); } busy = ''; }
	const make = (e) => { e.preventDefault(); act('make', async () => { const { mail, ...b } = f; made = await api.post('/admin/ssl/generate', { ...b, send_to: mail ? f.send_to : '', names: f.names.split(/[\s,]+/).filter(Boolean) }); window.scrollTo(0, 0); if (mail && !made.sent) showErr({ code: 'mail_not_sent' }); }); };
	const show = (k, x) => act('show', async () => { cur = { ...(await api.get(`/admin/ssl/store/${k}/${x.id}`)), kind: k }; window.scrollTo(0, 0); });
	const drop = (k, x) => ask(k === 'keys' ? 'ssl.del_key_q' : 'ssl.del_q', { name: x.description || x.names?.[0] || x.id.slice(0, 12) }) && act('drop', async () => { await api.del(`/admin/ssl/store/${k}/${x.id}`); ok('ssl.deleted'); await load(); });
	const setType = (e) => { e.preventDefault(); act('type', async () => { await api.put('/admin/tweak-settings', { values: { ssl_key_type: type } }); saved = type; ok('common.saved'); }); };
	const dom = $derived((doms ?? []).find((x) => x.name === name.trim().toLowerCase()));
	const fits = (x, n) => x.names.some((c) => c === n || (c.startsWith('*.') && n.split('.').slice(1).join('.') === c.slice(2)));
	async function use(x) { browse = false; await act('fill', async () => { cert = (await api.get('/admin/ssl/store/certs/' + x.id)).text; bundle = ''; key = x.has_key ? (await api.get('/admin/ssl/store/keys/' + x.key_id)).text : ''; if (!name) name = doms?.find((v) => fits(x, v.name))?.name ?? ''; }); }
	const byDomain = () => {
		const best = d.certs.filter((x) => fits(x, name.trim().toLowerCase()) && new Date(x.not_after) > new Date()).sort((a, b) => a.self_signed - b.self_signed || b.not_after.localeCompare(a.not_after))[0];
		if (best) return use(best);
		if (!dom) return showErr({ code: 'not_found' });
		act('fill', async () => { const r = await api.get(`/admin/as/${dom.user_id}/user/ssl/install/${dom.id}`); cert = r.text; bundle = r.bundle; key = ''; });
	};
	const install = (e) => { e.preventDefault(); if (!dom) return showErr({ code: 'domain_not_found', field: 'domain' }); act('in', async () => { const r = await api.post(`/admin/as/${dom.user_id}/user/ssl/install`, { domain_id: dom.id, cert, key, bundle }); done = { domain: dom.name, complete: r.complete }; cert = key = bundle = name = ''; window.scrollTo(0, 0); load(); }); };
	const off = (s) => ask('ssl.uninstall_q', { domain: s.domain }) && act('x' + s.id, async () => { await api.del(`/admin/as/${s.user_id}/user/ssl/install/${s.id}`); ok('ssl.uninstalled'); await load(); });
	const groups = $derived.by(() => { const m = new Map(); for (const k of KINDS) for (const x of d?.[k] ?? []) { if (!m.has(x.key_id)) m.set(x.key_id, { keys: [], certs: [], csrs: [] }); m.get(x.key_id)[k].push(x); } return [...m]; });
</script>

{#snippet text(id, label, value, file)}<label for={id}><b>{label}</b></label><textarea {id} class="pem" rows="10" readonly onfocus={(e) => e.currentTarget.select()}>{value}</textarea><p><a class="btn sm" href={'data:application/x-pem-file,' + encodeURIComponent(value)} download={file}>{$t('common.download')}</a></p>{/snippet}
{#snippet sites(act)}
	<div class="row bar"><div class="find"><input type="search" placeholder={$t('common.search')} aria-label={$t('common.search')} bind:value={q} /><span class="btn" aria-hidden="true"><Search size={14} /></span></div><Pager {tbl} /></div>
	<div class="tw"><table class="ct mid"><thead><tr><SortTh {tbl} key="domain" label={$t('ss.website')} /><SortTh {tbl} key="owner" label={$t('ss.owner')} /><SortTh {tbl} key="not_after" label={$t('ssl.expires_utc')} /><th>{$t('ss.from')}</th>{#if act}<th>{$t('common.actions')}</th>{/if}</tr></thead>
		<tbody>{#each tbl.page as s (s.id)}<tr><td><a href={u('/for/ssl?account=' + s.user_id)}>{s.domain}</a></td><td>{s.owner}</td><td>{$fmt.dateISO(s.not_after)}</td><td>{$t(s.own ? 'ss.own' : 'ss.auto')}</td>
			{#if act}<td class="ac"><button class="linkbtn" disabled={!!busy} aria-busy={busy === 'x' + s.id} onclick={() => off(s)}>{$t('ssl.uninstall')}</button><button class="linkbtn" onclick={() => goto('/ssl/install?domain=' + s.domain)}>{$t('ssl.update')}</button></td>{/if}</tr>
		{:else}<tr><td colspan="5" class="none">{$t(d ? 'ssl.none_installed' : 'common.loading')}</td></tr>{/each}</tbody></table></div>
{/snippet}

{#if !T[task]}<NotFound />{:else}
	<PageHead title={$t('tools.' + T[task][0])} icon={T[task][1]} />
	{#if cur}
		{#if cur.kind === 'keys'}<div class="callout">{$t('ssl.key_secret')}</div>{/if}
		{#if cur.cert}<p>{cur.cert.names.join(', ')} — {cur.cert.self_signed ? $t('ssl.self') : cur.cert.issuer} — {$fmt.dateISO(cur.cert.not_after)}</p>{:else if cur.names}<p>{cur.names.join(', ')}</p>{/if}
		{@render text('one', $t('ssl.one_' + cur.kind), cur.text, cur.id.slice(0, 12) + { keys: '.key', certs: '.crt', csrs: '.csr' }[cur.kind])}
		<p class="back"><button class="linkbtn" onclick={() => (cur = null)}><CircleArrowLeft size={15} /> {$t('common.go_back')}</button></p>
	{:else if task === 'generate'}
		{#if made}
			<div class="alert ok" role="status">{$t('ss.made', { names: made.names.join(', ') })}</div>{#if made.sent}<div class="alert info">{$t('ss.sent', { to: f.send_to })}</div>{/if}
			{@render text('m1', $t('ssl.one_csrs'), made.csr, made.names[0] + '.csr')}<p>{$t('ss.csr_use')}</p>{@render text('m2', $t('ssl.one_certs'), made.cert, made.names[0] + '.crt')}<p>{$t('ssl.gen_text_certs')}</p>{@render text('m3', $t('ssl.one_keys'), made.key, made.names[0] + '.key')}<p>{$t('ssl.key_secret')}</p>
			<p class="back"><button class="linkbtn" onclick={() => (made = null)}><CircleArrowLeft size={15} /> {$t('common.go_back')}</button></p>
		{:else}
			<p>{$t('ss.gen_intro')}</p>
			<form onsubmit={make} class="gn">
				<h2>{$t('ss.h_contact')}</h2><label class="ck"><input type="checkbox" bind:checked={f.mail} /> {$t('ss.mail_me')}</label>
				<label for="g0">{$t('common.email')}</label><input id="g0" class="w" type="email" disabled={!f.mail} required={f.mail} bind:value={f.send_to} /><small>{$t('ss.mail_text')}</small>
				<h2>{$t('ss.h_key')}</h2><label for="g1">{$t('ssl.key_type')}</label><select id="g1" class="w" bind:value={f.key_type}><option value="">{$t('ss.key_default', { type: saved ? kt(saved) : '…' })}</option>{#each TYPES as k}<option value={k}>{kt(k)}</option>{/each}</select>
				<h2>{$t('ss.h_cert')}</h2>
				<label for="g2">{$t('ssl.names')}</label><textarea id="g2" class="nt" rows="4" required spellcheck="false" autocapitalize="off" bind:value={f.names}></textarea><small>{$t('ssl.names_help')}</small>
				<label for="g3">{$t('ssl.city')}</label><input id="g3" class="w" required maxlength="64" bind:value={f.city} /><small>{$t('ssl.no_abbr')}</small>
				<label for="g4">{$t('ssl.state')}</label><input id="g4" class="w" required maxlength="64" bind:value={f.state} /><small>{$t('ssl.no_abbr')}</small>
				<label for="g5">{$t('ssl.country')}</label><select id="g5" class="w" required bind:value={f.country}><option value="">{$t('ssl.pick_country')}</option>{#each countries($locale) as [c, n]}<option value={c}>{c} ({n})</option>{/each}</select>
				<label for="g6">{$t('ssl.company')}</label><input id="g6" class="w" required maxlength="64" bind:value={f.company} /><small>{$t('ssl.company_help')}</small>
				<label for="g7">{$t('ssl.division')}</label><input id="g7" class="w" maxlength="64" bind:value={f.division} /><small>{$t('ssl.division_help')}</small>
				<label for="g8">{$t('common.email')}</label><input id="g8" class="w" type="email" bind:value={f.email} /><small>{$t('ssl.email_help')}</small>
				<button class="btn primary sh" disabled={!!busy} aria-busy={busy === 'make'}>{$t('common.create')}</button>
			</form>
		{/if}
	{:else if task === 'install'}
		{#if done}<div class="alert {done.complete ? 'ok' : 'warn'}" role="status"><div><b>{$t('ssl.installed', { domain: done.domain })}</b>{#if !done.complete}<div>{$t('ssl.incomplete')}</div>{/if}</div></div>{/if}
		<p>{$t('ss.in_intro')}</p><div class="alert info">{$t('ss.in_sni')}</div><div class="alert info">{$t('ss.in_auto')} <a href={u('/autossl')}>{$t('tools.manage_autossl')}</a></div>
		<p><button type="button" class="btn sh" onclick={() => (browse = true)}>{$t('ssl.browse')}</button></p>
		<form onsubmit={install}>
			<label for="i0"><b>{$t('domains.domain')}</b></label><div class="ln"><input id="i0" class="w" list="i-doms" required spellcheck="false" autocapitalize="off" bind:value={name} /><button type="button" class="btn" disabled={!name || !d || !!busy} aria-busy={busy === 'fill'} onclick={byDomain}>{$t('ssl.autofill')}</button></div>
			<datalist id="i-doms">{#each doms ?? [] as x}<option value={x.name}></option>{/each}</datalist>
			<PemInput id="i1" bind:value={cert} required label={$t('ssl.f_cert')} help={$t('ssl.f_cert_help')} accept=".crt,.cer,.pem,.txt" />
			<PemInput id="i2" bind:value={key} label={$t('ssl.f_key')} help={$t('ss.key_help')} accept=".key,.pem,.txt" />
			<PemInput id="i3" bind:value={bundle} label={$t('ssl.f_bundle')} help={$t('ssl.f_bundle_help')} accept=".ca-bundle,.crt,.pem,.txt" />
			<button class="btn primary sh" disabled={!!busy} aria-busy={busy === 'in'}>{$t('ssl.install')}</button> <button type="button" class="btn sh" onclick={() => { name = cert = key = bundle = ''; }}>{$t('ssl.reset')}</button>
		</form>
		<Modal bind:open={browse} title={$t('ssl.browse')} width={760}><table class="ct"><thead><tr><th>{$t('ssl.names')}</th><th>{$t('ssl.issuer')}</th><th>{$t('ssl.expires')}</th><th></th></tr></thead><tbody>{#each d?.certs ?? [] as x (x.id)}<tr><td>{x.names.join(', ')}</td><td>{x.self_signed ? $t('ssl.self') : x.issuer}</td><td>{$fmt.dateISO(x.not_after)}</td><td><button class="btn sm" onclick={() => use(x)}>{$t('ssl.use')}</button></td></tr>{:else}<tr><td colspan="4" class="none">{$t('ssl.empty_certs')}</td></tr>{/each}</tbody></table></Modal>
	{:else if task === 'hosts'}
		<p>{$t('ss.hosts_intro')}</p><p><a class="btn primary sh" href={u('/ssl/install')}>{$t('tools.ssl_install')}</a></p>{@render sites(true)}
	{:else if task === 'storage'}
		<p>{$t('ss.st_intro')}</p><h2>{$t('ss.st_sites')}</h2>{@render sites(false)}
		<h2>{$t('ss.st_res')}</h2><p>{$t('ss.st_res_text')}</p>
		<div class="tw"><table class="ct st"><thead><tr>{#each KINDS as k}<th>{$t('ssl.h_' + k)}</th>{/each}</tr></thead><tbody>{#each groups as [id, g] (id)}<tr>{#each KINDS as k}<td>{#each g[k] as x (x.id)}<div class="itm"><div><b>{k === 'keys' ? kt(x.key_type) : x.names.join(', ')}</b><div class="muted small">{k === 'certs' ? $t('ssl.expires') + ': ' + $fmt.dateISO(x.not_after) : x.id.slice(0, 16)}</div></div><span><button class="ib" title={$t('ss.view')} aria-label={$t('ss.view')} onclick={() => show(k, x)}><Eye size={15} /></button><button class="ib" title={$t('common.delete')} aria-label={$t('common.delete')} onclick={() => drop(k, x)}><Trash2 size={15} /></button></span></div>{/each}</td>{/each}</tr>
			{:else}<tr><td colspan="3" class="none">{$t(d ? 'ss.st_none' : 'common.loading')}</td></tr>{/each}</tbody></table></div>
	{:else}
		<div class="cols"><form class="pnl" onsubmit={setType}><h2 class="first">{$t('ssl.default_type')}</h2><p>{$t('ss.cf_text')}</p>
			{#each TYPES as k}<label class="ck"><input type="radio" name="kt" value={k} bind:group={type} /> {kt(k)} {#if saved === k}<span class="cur">{$t('ssl.current')}</span>{/if}</label>{#if help}<p class="muted small in">{$t(k.startsWith('rsa') ? 'ssl.help_rsa' : 'ssl.help_ec')}</p>{/if}{/each}
			<p class="ft"><button class="btn primary sh" disabled={!!busy || type === saved} aria-busy={busy === 'type'}>{$t('common.save')}</button> <button type="button" class="linkbtn" onclick={() => (help = !help)}>{$t(help ? 'ssl.hide_help' : 'ssl.show_help')}</button></p></form>
			<aside><b>{$t('ss.want')}</b>{#each [['/autossl', 'manage_autossl'], ['/ssl/hosts', 'ssl_hosts'], ['/ssl/storage', 'ssl_storage'], ['/ssl/generate', 'ssl_generate']] as [to, k]}<a href={u(to)}>{$t('tools.' + k)}</a>{/each}</aside></div>
	{/if}
{/if}

<style>
	h2 { font-size: 18px; font-weight: 600; margin: 26px 0 12px; } h2.first { margin-top: 0; } .bar { margin: 12px 0; justify-content: space-between; } .find { display: flex; } .find input { width: 260px; } .mid td { vertical-align: middle; } .ac .linkbtn { margin-right: 16px; } .alert { margin-bottom: 8px; }
	.gn label { display: block; font-weight: 600; } .gn .ck { font-weight: 400; } .gn input.w, .gn select { display: block; } .gn small { display: block; max-width: 553px; margin: 5px 0 16px; color: var(--muted); } .gn select { margin-bottom: 16px; } .nt { display: block; width: 553px; max-width: 100%; }
	.ck { display: block; font-weight: 400; margin: 8px 0; } .ck input { margin-right: 6px; } .in { margin: 0 0 10px 22px; } .ln { display: flex; gap: 14px; margin-bottom: 18px; } .ln .w { margin: 0; }
	.pem { display: block; width: 760px; max-width: 100%; font: 12px/16px monospace; margin-bottom: 8px; } .st td { width: 33%; vertical-align: top; } .itm { display: flex; justify-content: space-between; gap: 10px; padding: 4px 0; overflow-wrap: anywhere; } .itm span { white-space: nowrap; }
	.ib { border: 0; background: none; color: var(--link); padding: 4px; cursor: pointer; } .cols { display: grid; grid-template-columns: minmax(0, 1fr) 260px; gap: 28px; } .cols .pnl { padding: 18px 20px; } .cols aside a { display: block; margin-top: 10px; } .cur { font-size: 11px; background: #e6eef9; color: #1b4f8f; border-radius: 3px; padding: 2px 7px; margin-left: 6px; } .ft { margin: 18px 0 0; } .ft .linkbtn { margin-left: 14px; }
	@media (max-width: 800px) { .cols { grid-template-columns: minmax(0, 1fr); } }
</style>
