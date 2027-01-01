<script>
	// Basic Server Setup: contacts, addresses, homes, DNS defaults and name servers.
	import { Settings } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { norm } from '$lib/search.js';
	import { showErr, ok, showWarnings } from '$lib/util.js';
	import { domainProblem } from '$lib/validate.js';
	import { customValidity } from '$lib/a11y.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import Modal from '$lib/components/Modal.svelte';
	// g: section, k: field, x: example, s: only "is set" comes back from the server
	const ROWS = [
		{ g: 'contact', k: 'contact_email', x: 'admin@example.com, second@example.com' },
		{ g: 'contact', k: 'contact_name', x: 'Example Hosting' },
		{ g: 'contact', k: 'contact_reply', x: 'support@example.com' },
		{ g: 'contact', k: 'contact_pager', x: '5550100@sms.example.com' },
		{ g: 'contact', k: 'push_token', s: 'push_set' },
		{ g: 'contact', k: 'post_urls', s: 'post_set', x: 'https://example.com/notice?key=...' },
		{ g: 'contact', k: 'slack_urls', s: 'slack_set', x: 'https://hooks.slack.com/services/...' },
		{ g: 'contact', k: 'acme_email', x: 'ssl@example.com' },
		{ g: 'basic', k: 'server_ip', x: '192.0.2.10', req: true },
		{ g: 'basic', k: 'shared_ip6', x: '2001:db8::10' },
		{ g: 'basic', k: 'net_dev', x: 'eth0', sel: 'devices' },
		{ g: 'basic', k: 'home_base', x: '/home', sel: 'homes' },
		{ g: 'basic', k: 'home_extra', yn: true },
		{ g: 'basic', k: 'default_lang', langs: true },
		{ g: 'basic', k: 'zone_ttl', num: true, def: '14400', req: true },
		{ g: 'basic', k: 'ns_ttl', num: true, def: '86400', req: true }
	];
	import { languages } from '$lib/i18n/index.js';
	let s = $state(null), was = {}, ns = $state(['', '', '', '']), tab = $state('all'), q = $state(''), busy = $state(false), gone = $state({}), dlg = $state(null), adding = $state(false);
	async function load() {
		try {
			const r = await api.get('/admin/settings');
			was = { ...r };
			const l = (r.nameservers || r.nameservers_suggested || '').split(/\s+/).filter(Boolean);
			ns = [0, 1, 2, 3].map((i) => l[i] ?? '');
			gone = {};
			s = { ...r, push_token: '', post_urls: '', slack_urls: '' };
			requestAnimationFrame(() => location.hash.length > 1 && document.getElementById(location.hash.slice(1))?.scrollIntoView());
		} catch (e) { showErr(e); }
	}
	load();
	const shown = (g) => (tab === 'all' || tab === g ? ROWS.filter((r) => r.g === g && (!q.trim() || norm($t('bs.' + r.k)).includes(norm(q)))) : []);
	const nsBad = (n) => (n.trim() && domainProblem(n.trim().toLowerCase()) ? 'errors.invalid_domain' : null);
	async function save(e) {
		e.preventDefault();
		if (busy) return;
		const body = {}, l = ns.map((x) => x.trim().toLowerCase().replace(/\.$/, '')).filter(Boolean);
		for (const r of ROWS) {
			if (r.s) { if (s[r.k].trim()) body[r.k] = s[r.k].trim(); else if (gone[r.k]) body[r.k] = ''; }
			else if (String(s[r.k] ?? '').trim() !== String(was[r.k] ?? '')) body[r.k] = String(s[r.k]).trim();
		}
		if (l.join(' ') !== (was.nameservers ?? '')) body.nameservers = l.join(' ');
		if (!Object.keys(body).length) return ok('tw.same');
		busy = true;
		try { const r = await api.put('/admin/settings', body); if (r?.warnings?.length) showWarnings(r); else ok('common.saved'); await load(); }
		catch (err) { showErr(err); if (err.field) { tab = 'all'; q = ''; requestAnimationFrame(() => document.getElementById('bs-' + err.field)?.focus()); } }
		busy = false;
	}
	async function openHost(host) {
		dlg = { host, ip: s.server_ip, ip6: '', now: null };
		try { const r = await api.get('/admin/host-address?host=' + encodeURIComponent(host)); if (dlg) dlg.now = r.resolves; } catch (e) { showErr(e); }
	}
	async function addHost(e) {
		e.preventDefault(); adding = true;
		try { await api.post('/admin/host-address', { host: dlg.host, ip: dlg.ip, ip6: dlg.ip6 }); ok('bs.host_done', { host: dlg.host }); dlg = null; } catch (err) { showErr(err); }
		adding = false;
	}
</script>

<PageHead title={$t('tools.basic_setup')} icon={Settings} />
{#if s}
<form onsubmit={save}>
	<div class="bar" role="tablist" aria-label={$t('tools.basic_setup')}>
		{#each ['all', 'contact', 'basic'] as g}<button type="button" role="tab" aria-selected={tab === g} onclick={() => (tab = g)}>{$t('bs.g_' + g)}</button>{/each}
		<label>{$t('tw.find')} <input type="search" bind:value={q} /></label>
	</div>
	<div class="box">
		{#each ['contact', 'basic'] as g}{#if shown(g).length}
			<h2 id={g}>{$t('bs.g_' + g)}</h2>
			{#each shown(g) as r (r.k)}
				<div class="it"><label class="l" for="bs-{r.k}">{$t('bs.' + r.k)}{#if r.x}<br /><i>{$t('bs.example')} {r.x}</i>{/if}</label>
					<div class="r">
						{#if r.yn}{#each ['1', '0'] as o}<label><input type="radio" name={r.k} value={o} bind:group={s[r.k]} /> {$t(o === '1' ? 'common.yes' : 'common.no')} {#if o === '1'}<em>{$t('tw.default')}</em>{/if}</label>{/each}
						{:else if r.langs}<select id="bs-{r.k}" bind:value={s[r.k]}>{#each languages as l}<option value={l.code}>{l.name}</option>{/each}</select>
						{:else if r.sel}<select id="bs-{r.k}" bind:value={s[r.k]}><option value="">{r.k === 'net_dev' ? $t('bs.auto', { now: s.device_now || '—' }) : '/home ' + $t('tw.default')}</option>{#each (s[r.sel] ?? []).filter((x) => r.k !== 'home_base' || x !== '/home') as d}<option>{d}</option>{/each}</select>
						{:else if r.num}<input id="bs-{r.k}" type="number" min="60" max="604800" required bind:value={s[r.k]} /><em>{$t('tw.default')}: {r.def}</em>
						{:else if r.s}<input id="bs-{r.k}" type="password" autocomplete="new-password" bind:value={s[r.k]} placeholder={s[r.s] && !gone[r.k] ? $t('tw.kept') : ''} />{#if s[r.s]}<label><input type="checkbox" bind:checked={gone[r.k]} /> {$t('bs.remove')}</label>{/if}
						{:else}<input id="bs-{r.k}" type="text" required={r.req} bind:value={s[r.k]} spellcheck="false" />{/if}
						{#if r.req}<small>{$t('bs.required')}</small>{/if}
					</div></div>
			{/each}
		{/if}{/each}
	</div>
	<h2 class="ns" id="nameservers">{$t('set.nameservers')}</h2>
	<p>{$t('bs.ns_text')}</p>
	{#each ns as _, i}
		<div class="nr"><label for="ns-{i}">{$t('bs.ns', { n: i + 1 })}</label><input id="ns-{i}" bind:value={ns[i]} spellcheck="false" use:customValidity={nsBad(ns[i])} /><button type="button" class="btn" disabled={!ns[i].trim() || !!nsBad(ns[i])} onclick={() => openHost(ns[i].trim().toLowerCase())}>{$t('bs.records')}</button></div>
	{/each}
	<button class="btn primary sv" disabled={busy} aria-busy={busy}>{$t('common.save_changes')}</button>
</form>
{:else}<p aria-busy="true">{$t('common.loading')}</p>{/if}

<Modal bind:open={() => !!dlg, (x) => { if (!x) dlg = null; }} title={$t('bs.records')} width={520}>
	{#if dlg}<form id="hst" onsubmit={addHost}><p>{$t('bs.records_text', { host: dlg.host })}</p>
		<p class="muted">{$t('bs.now')} {dlg.now ? dlg.now.join(', ') || $t('bs.nothing') : $t('common.loading')}</p>
		<label for="h4">IPv4</label><input id="h4" bind:value={dlg.ip} required /><label for="h6">IPv6</label><input id="h6" bind:value={dlg.ip6} /></form>{/if}
	{#snippet footer()}<button type="button" class="btn" onclick={() => (dlg = null)}>{$t('common.cancel')}</button><button class="btn primary" form="hst" disabled={adding} aria-busy={adding}>{$t('bs.records')}</button>{/snippet}
</Modal>

<style>
	.bar { display: flex; align-items: center; margin-top: 26px; gap: 2px; } .bar button { font: inherit; font-size: 12px; font-weight: 600; padding: 4px 10px; border: 1px solid #888; border-bottom: 0; background: #aaa; color: #222; cursor: pointer; } .bar button[aria-selected='true'] { background: #333; border-color: #333; color: #fff; }
	.bar label { margin-left: auto; display: flex; gap: 6px; align-items: center; font-size: 12px; font-weight: 400; } .bar input { width: 130px; height: 22px; padding: 1px 5px; font-size: 12px; }
	.box { border: 2px solid #ccc; background: var(--card); }
	.box h2 { font-size: 13px; font-weight: 700; margin: 0; padding: 5px 6px; background: #e4e4e4; color: #333; border-bottom: 1px solid #ccc; }
	.it { display: grid; grid-template-columns: minmax(0, 1fr) 215px; font-size: 13px; } .it:nth-of-type(even) { background: var(--card-2, #f3f3f3); }
	.l { padding: 12px 16px 12px 24px; font-weight: 400; margin: 0; line-height: 1.5; font-size: 13px; } .l i { font-size: 12px; }
	.r { padding: 9px 12px; border-left: 1px solid #ddd; display: flex; flex-direction: column; justify-content: center; gap: 4px; min-width: 0; }
	.r input:not([type='radio'], [type='checkbox']), .r select { width: 100%; height: 26px; padding: 2px 5px; font-size: 13px; } .r label { font-weight: 400; font-size: 13px; margin: 0; }
	em, .r small { font-size: 11px; } .r small { color: var(--red, #b00); }
	.ns { font-size: 18px; font-weight: 400; margin: 26px 0 6px; } .nr { display: flex; gap: 10px; align-items: center; margin: 0 0 9px; } .nr label { width: 110px; margin: 0; font-weight: 400; } .nr input { width: 300px; }
	.sv { margin-top: 14px; }
	:global([data-theme='dark']) .box h2 { background: #2a2f3a; color: inherit; border-color: #3a4150; }
	@media (max-width: 700px) { .it { grid-template-columns: minmax(0, 1fr); } .r { border-left: 0; padding-top: 0; } .nr { flex-wrap: wrap; } }
</style>
