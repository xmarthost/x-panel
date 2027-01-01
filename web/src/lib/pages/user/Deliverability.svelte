<script>
	// Email Deliverability: what the public DNS says about each mail domain, and what it should say.
	// In the server panel the list holds the domains of every account.
	import { onDestroy } from 'svelte';
	import { ShieldCheck, TriangleAlert, CircleCheck, RefreshCw, Wrench, ExternalLink, Copy, Pencil, Mail, Globe, KeyRound, Loader2 } from '@lucide/svelte';
	import { api, actFor } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { meta } from '$lib/stores.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import { TableState } from '$lib/table.svelte.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import ListBar from '$lib/components/ListBar.svelte';
	import SideHelp from '$lib/components/SideHelp.svelte';
	import Modal from '$lib/components/Modal.svelte';

	const admin = $meta?.realm === 'admin';
	const KINDS = ['dkim', 'spf', 'dmarc'];
	let rows = $state(null);
	let q = $state('');
	let cur = $state(null); // the managed domain
	let busy = $state('');
	let split = $state(false);
	let key = $state('');
	let custom = $state(null); // SPF being customized

	// the server pages the admin list: every row costs live DNS queries
	const srv = $state({ pageNo: 1, size: 20, total: 0 });
	const tbl = admin ? {
		get pageNo() { return srv.pageNo; }, get size() { return srv.size; }, get total() { return srv.total; },
		get pages() { return Math.max(1, Math.ceil(srv.total / srv.size)); }, get page() { return rows ?? []; },
		get from() { return srv.total ? (srv.pageNo - 1) * srv.size + 1 : 0; }, get to() { return Math.min(srv.total, srv.pageNo * srv.size); },
		go(n) { srv.pageNo = Math.max(1, Math.min(this.pages, n)); load(); }, setSize(n) { srv.size = n; srv.pageNo = 1; load(); }
	} : new TableState(() => (rows ?? []).filter((r) => r.domain.includes(q.trim().toLowerCase())), { key: 'domain', size: 20 });
	async function load() {
		rows = null;
		try {
			if (admin) { actFor(0); const r = await api.get(`/admin/mail-deliverability?limit=${srv.size}&offset=${(srv.pageNo - 1) * srv.size}&q=${encodeURIComponent(q.trim())}`); srv.total = r.total; rows = r.domains ?? []; }
			else rows = (await api.get('/user/email/deliverability')) ?? [];
		} catch (e) { rows = []; showErr(e); }
	}
	load();
	onDestroy(() => admin && actFor(0));

	const bad = (r) => KINDS.filter((k) => r[k].state !== 'valid');
	const names = (l) => l.map((k) => k.toUpperCase()).join(', ');
	const path = (d, x = '') => '/user/email/deliverability/' + encodeURIComponent(d) + x;
	async function manage(r) { if (admin) actFor(r.user_id); cur = r; key = ''; split = false; scrollTo(0, 0); }
	function back() { cur = null; load(); }
	async function repair(r, records, spf = '') {
		if (!r.local && !ask('dlv.not_local_confirm', { domain: r.domain })) return false;
		busy = r.domain + records.join();
		let done = false;
		try {
			if (admin) actFor(r.user_id);
			await api.post(path(r.domain, '/repair'), { records, spf });
			ok('dlv.repaired', { domain: r.domain });
			done = true;
			const now = await api.get(path(r.domain));
			Object.assign(r, now);
			if (cur) cur = { ...cur, ...now };
			else rows = [...rows];
		} catch (e) { showErr(e); }
		if (admin && !cur) actFor(0);
		busy = '';
		return done;
	}
	async function copy(text) { try { await navigator.clipboard.writeText(text); ok('dlv.copied'); } catch { showErr({ code: 'clipboard' }); } }
	async function showKey() { try { key = (await api.post(path(cur.domain, '/private-key'))).private_key; } catch (e) { showErr(e); } }
	// a TXT value longer than 255 characters goes into a zone file as several quoted parts
	const parts = (v) => (v.match(/.{1,255}/g) ?? []).map((p) => `"${p}"`).join(' ');
	const shown = (k, c) => (k === 'dkim' && split ? parts(c.value) : c.value);

	function customize() {
		const terms = cur.spf.value.split(/\s+/).slice(1);
		const of = (n) => terms.filter((x) => new RegExp('^\\+?' + n + ':', 'i').test(x)).map((x) => x.replace(/^\+?\w+:/, '')).join('\n');
		custom = { a: terms.some((x) => /^\+?a$/i.test(x)), mx: terms.some((x) => /^\+?mx$/i.test(x)), hosts: of('a'), mxs: of('mx'), ip4: of('ip4'), ip6: of('ip6'), inc: of('include'), only: terms.some((x) => /^-all$/i.test(x)) };
	}
	const list = (s) => s.split(/[\s,]+/).filter(Boolean);
	let customValue = $derived(custom && ['v=spf1', custom.a && '+a', custom.mx && '+mx', ...list(custom.hosts).map((x) => '+a:' + x), ...list(custom.mxs).map((x) => '+mx:' + x), ...list(custom.ip4).map((x) => '+ip4:' + x),
		...list(custom.ip6).map((x) => '+ip6:' + x), ...list(custom.inc).map((x) => '+include:' + x), custom.only ? '-all' : '~all'].filter(Boolean).join(' '));
	async function saveSpf(e) { e.preventDefault(); if (await repair(cur, ['spf'], customValue)) custom = null; }
</script>

<PageHead title={$t(admin ? 'tools.email_deliverability' : 'tools.deliverability')} icon={ShieldCheck} />
{#if cur}<nav class="bc" aria-label={$t('shell.breadcrumbs')}><button class="linkbtn" onclick={back}>{$t('dlv.list')}</button> / <a href={location.pathname + location.search} aria-current="page">{$t('dlv.manage_title')}</a></nav>{:else}<nav class="bc"><a href={location.pathname + location.search} aria-current="page">{$t('dlv.list')}</a></nav>{/if}
<p class="lead">{$t('dlv.lead')}</p>

{#snippet state(r, k, c)}
	<h3><span>{k.toUpperCase()}</span><span class="st">{#if c.state === 'valid'}<CircleCheck size={16} class="good" /> {$t('dlv.valid')}{:else}<TriangleAlert size={16} class="bad" /> {$t('dlv.problems')}{/if}</span></h3>
	<p>{$t('dlv.' + k + '_' + c.state, { name: c.name })}</p>
	{#if c.state !== 'valid'}<p>{$t('dlv.' + k + '_how')}</p>{/if}
	{#if c.current?.length && c.state !== 'valid'}<div class="lbl">{$t('dlv.current')}</div>{#each c.current as v}<pre>{v}</pre>{/each}{/if}
{/snippet}
{#snippet box(label, value, extra = null)}
	<div class="ig rec"><span>{label}</span><input class="mono" readonly {value} aria-label={label} onfocus={(e) => e.currentTarget.select()} /></div>
	<div class="under">{@render extra?.()}<button class="linkbtn" onclick={() => copy(value)}>{$t('common.copy')} <Copy size={12} /></button></div>
{/snippet}

{#if cur}
	<div class="two">
		<section class="pnl"><h2>{$t('dlv.manage_title')}</h2><div>
			<div class="lbl">{$t('domains.domain')}</div><p>{cur.domain}</p>
			<div class="lbl">{$t('dlv.helo')}</div><p>{cur.helo || '—'}</p>
			{#each KINDS as k}
				{@const c = cur[k]}
				{@render state(cur, k, c)}
				{#if c.state !== 'valid' && !cur.local}<div class="callout">{cur.nameservers?.length ? $t('dlv.elsewhere', { domain: cur.domain, ns: cur.nameservers.join(', ') }) : $t('dlv.no_ns', { domain: cur.domain })} <b>{$t('dlv.not_effective')}</b></div>{/if}
				{#if c.value}
					<div class="lbl">{$t(c.state === 'valid' ? 'dlv.record' : 'dlv.suggested', { kind: k.toUpperCase() })} <span class="tagb">TXT</span></div>
					{@render box($t('dlv.name'), c.name + '.')}
					{#snippet more()}
						{#if k === 'dkim'}<span class="view">{$t('dlv.view')} <span class="seg"><button aria-pressed={!split} onclick={() => (split = false)}>{$t('dlv.full')}</button><button aria-pressed={split} onclick={() => (split = true)}>{$t('dlv.split')}</button></span></span><button class="linkbtn" onclick={showKey}>{$t('dlv.private')} <KeyRound size={12} /></button>
						{:else if k === 'spf'}<button class="linkbtn" onclick={customize}>{$t('dlv.customize')} <Pencil size={12} /></button>{/if}
					{/snippet}
					{@render box($t('dlv.value'), shown(k, c), more)}
					{#if c.state !== 'valid' && cur.zone}<button class="btn primary ins" disabled={!!busy} onclick={() => repair(cur, [k])}>{#if busy === cur.domain + k}<Loader2 size={14} class="spin" />{/if} {$t('dlv.install')}</button>{/if}
				{/if}
			{/each}
			{@render state(cur, 'ptr', cur.ptr)}
			{#if cur.ptr.state !== 'valid'}<div class="callout">{$t('dlv.ptr_provider', { ip: cur.ip })}</div>
				<div class="lbl">{$t('dlv.suggested', { kind: 'PTR' })} <span class="tagb">PTR</span></div>{@render box($t('dlv.name'), cur.ptr.name + '.')}{@render box($t('dlv.value'), cur.ptr.value + '.')}{/if}
			<p class="end"><button class="linkbtn" onclick={back}>← {$t('dlv.back')}</button></p>
		</div></section>
		<SideHelp links={admin ? [] : [{ to: '/email/accounts?new=1', text: $t('dlv.go_create'), icon: Mail }, { to: '/domains', text: $t('dlv.go_domains'), icon: Globe }]} help={['dkim', 'spf', 'dmarc', 'ptr'].map((k) => [$t('dlv.what', { kind: k.toUpperCase() }), $t('dlv.what_' + k)])} />
	</div>
{:else}
	<ListBar {tbl} bind:search={q} onsearch={() => (admin ? tbl.go(1) : tbl.reset())} onreload={load} />
	<div class="tw"><table class="lt">
		<thead><tr><th style="width:41%">{#if admin}{$t('domains.domain')}{:else}<button onclick={() => tbl.toggle('domain')}>{$t('domains.domain')} {tbl.dir > 0 ? '▴' : '▾'}</button>{/if}</th>{#if admin}<th>{$t('acc.username')}</th>{/if}<th>{$t('dlv.status')}</th><th><span class="sr-only">{$t('common.actions')}</span></th></tr></thead>
		<tbody>
			{#each rows ? tbl.page : [] as r (r.domain)}
				{@const b = bad(r)}
				<tr class:warn={b.length}>
					<td><a href={'http://' + r.domain} target="_blank" rel="noopener noreferrer">{r.domain} <ExternalLink size={12} /></a> {#if r.main}<span class="tagb m">{$t('dlv.main')}</span>{/if}</td>
					{#if admin}<td>{r.username}</td>{/if}
					<td><span class="st">{#if b.length}<TriangleAlert size={15} class="bad" /> {$t('dlv.problems')} ({names(b)}){:else}<CircleCheck size={15} class="good" /> {$t('dlv.valid')}{/if}</span></td>
					<td><div class="acts">
						{#if b.length}{#if !r.local}<span title={$t('dlv.not_effective')}><TriangleAlert size={14} /><span class="sr-only">{$t('dlv.not_effective')}</span></span>{/if}<button class="btn line" disabled={!r.local || !r.zone || !!busy} onclick={() => repair(r, b)}>{#if busy.startsWith(r.domain)}<Loader2 size={13} class="spin" />{:else}<RefreshCw size={13} />{/if} {$t('dlv.repair')}</button>{/if}
						<button class="btn line" onclick={() => manage(r)}><Wrench size={13} /> {$t('dlv.manage')}</button>
					</div></td>
				</tr>
			{:else}<tr><td colspan="4" class="empty">{#if rows}{$t('common.none')}{:else}<Loader2 size={15} class="spin" /> {$t('dlv.checking')}{/if}</td></tr>{/each}
		</tbody>
	</table></div>
{/if}

<Modal open={!!key} title={$t('dlv.private')} width={640} onclose={() => (key = '')}>
	<div class="callout">{$t('dlv.private_note')}</div><pre class="k">{key}</pre>
	{#snippet footer()}<button class="btn" onclick={() => copy(key)}>{$t('common.copy')}</button><button class="btn primary" onclick={() => (key = '')}>{$t('common.close')}</button>{/snippet}
</Modal>
<Modal open={!!custom} title={$t('dlv.customize_spf')} width={560} onclose={() => (custom = null)}>
	{#if custom}<form id="spf" onsubmit={saveSpf}>
		<label class="ck"><input type="checkbox" bind:checked={custom.a} /> {$t('dlv.spf_a')}</label>
		<label class="ck"><input type="checkbox" bind:checked={custom.mx} /> {$t('dlv.spf_mx')}</label>
		{#each ['hosts', 'mxs', 'ip4', 'ip6', 'inc'] as k}<label class="field"><span>{$t('dlv.spf_' + k)}</span><textarea rows="2" class="mono" bind:value={custom[k]} spellcheck="false"></textarea></label>{/each}
		<label class="ck"><input type="checkbox" bind:checked={custom.only} /> {$t('dlv.spf_only')}</label>
		<div class="lbl">{$t('dlv.preview')}</div><pre>{customValue}</pre>
	</form>{/if}
	{#snippet footer()}<button class="btn" onclick={() => (custom = null)}>{$t('common.cancel')}</button><button class="btn primary" form="spf" disabled={!!busy}>{$t('dlv.install_custom')}</button>{/snippet}
</Modal>

<style>
	.st { display: inline-flex; align-items: center; gap: 6px; }
	.st :global(.bad) { color: #e0a030; }
	.st :global(.good) { color: #3c8d40; }
	.m { margin-left: 10px; }
	.lbl { font-weight: 600; font-size: 14px; margin: 16px 0 6px; }
	.pnl p { margin: 0 0 12px; font-size: 14px; }
	pre { margin: 0 0 12px; padding: 10px; background: var(--card-2); border: 1px solid var(--border); border-radius: 4px; font-size: 12.5px; white-space: pre-wrap; overflow-wrap: anywhere; }
	.rec { margin-top: 14px; }
	.rec input { font-size: 13px; }
	.under { display: flex; justify-content: flex-end; gap: 22px; align-items: center; padding: 5px 9px 0 0; font-size: 13px; }
	.under .linkbtn { display: inline-flex; gap: 4px; align-items: center; }
	.view { font-weight: 600; }
	.seg { display: inline-flex; margin-left: 4px; }
	.seg button { border: 1px solid #ccc; background: var(--card-2); font: inherit; font-size: 12.5px; font-weight: 400; padding: 1px 6px; color: var(--text); cursor: pointer; }
	.seg button[aria-pressed='true'] { background: #ccc; color: #222; }
	.ins { height: 30px; font-size: 12.5px; border-radius: 2px; padding: 0 10px; margin-top: 18px; }
	.end { margin-top: 24px !important; }
	.k { max-height: 320px; overflow: auto; }
	.ck { display: flex; gap: 8px; align-items: center; margin: 6px 0; }
	.lead { font-size: 14px; }
</style>
