<script>
	// Modify an Account: choose it, then one form in boxes (?id=<account>).
	import { onDestroy } from 'svelte';
	import { UserCog, ChevronDown, ChevronUp } from '@lucide/svelte';
	import { page } from '$app/state';
	import { api } from '$lib/api.js';
	import { u, goto } from '$lib/nav.js';
	import { t, fmt, languages } from '$lib/i18n/index.js';
	import { showErr, showWarnings, errText, ask, warnText } from '$lib/util.js';
	import { session } from '$lib/stores.js';
	import { allAccounts } from '$lib/accounts.js';
	import { LIMITS, mayBeUnlimited } from '$lib/packages.js';
	import { fromApi, toApi } from '$lib/limits.js';
	import { toAsciiDomain, typedDomainProblem, usernameProblem } from '$lib/validate.js';
	import { customValidity } from '$lib/a11y.js';
	import { waitJob } from '$lib/jobs.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import AccountPicker from '$lib/components/AccountPicker.svelte';
	import LimitRow from '$lib/components/LimitRow.svelte';
	let id = $derived(page.url.searchParams.get('id') ?? '');
	let isAdmin = $derived($session?.user?.role === 'admin');
	let feat = $derived($session?.features ?? {});
	let accounts = $state([]), sel = $state('');
	let cur = $state(null), row = $state(null), f = $state({}), spam = $state(null), dns = $state(null), was = $state({}), used = $state(null);
	let busy = $state(''), done = $state(null), openPriv = $state(true);
	let alive = true;
	onDestroy(() => (alive = false));
	const key = (k) => (k === 'max_domains' ? 'max_addon_domains' : k); // the package calls it max_domains
	const norm = (v) => (v === null || v === undefined || v < 0 ? -1 : v);
	const toForm = (vals) => Object.fromEntries(LIMITS.map(([k, , , n]) => [k, fromApi(norm(vals[key(k)]), n)]));
	let resellers = $derived(accounts.filter((a) => a.role === 'reseller'));

	const list = async () => { accounts = await allAccounts(); };
	async function load(which) {
		const c = await api.get('/admin/accounts/' + which + '/modify');
		if (!accounts.length) await list();
		row = accounts.find((a) => String(a.id) === which);
		const as = '/admin/as/' + which;
		const [s, d] = await Promise.all([
			feat.mail !== false && c.home ? api.get(as + '/user/email/spam').then((r) => r.policy).catch(() => null) : null,
			feat.dns !== false && c.home ? api.get('/admin/accounts/' + which + '/mail-records').catch(() => null) : null]);
		spam = s; dns = d?.zone ? d : null;
		f = { domain: c.primary_domain, username: c.username, owner: String(c.owner_id ?? ''), email: c.email, lang: c.lang ?? '', spam: !!s?.enabled, lim: toForm(c.effective), mail_quotas: false,
			shell: !!c.overrides.shell_access, reseller: c.role === 'reseller', dkim: !!d?.dkim, spf: !!d?.spf, dmarc: !!d?.dmarc };
		was = { ...f };
		cur = c;
		api.get('/admin/bandwidth').then((r) => { used = (r.accounts.find((x) => x.id === c.id)?.ftp_bytes ?? 0) + r.domains.filter((x) => x.user === c.username).reduce((n, x) => n + x.bytes, 0); }).catch(() => {});
	}
	$effect(() => {
		const which = id;
		cur = null; used = null;
		if (which) load(which).catch(showErr); else list().catch(showErr);
	});
	let domProblem = $derived(f.domain ? typedDomainProblem(f.domain) : null);
	let userProblem = $derived(f.username ? usernameProblem(f.username) : null);
	let ascii = $derived(toAsciiDomain(f.domain ?? ''));
	let newDomain = $derived(!!cur && !!f.domain && !domProblem && ascii !== cur.primary_domain);

	async function save(e) {
		e.preventDefault();
		const name = f.username.trim().toLowerCase(), rename = cur.home && name !== cur.username;
		if (rename && !ask('adminx.confirm_rename', { old: cur.username, name })) return;
		if (cur.role === 'reseller' && !f.reseller && !ask('rsl.remove_confirm', { user: cur.username, n: accounts.filter((a) => a.owner_id === cur.id && a.id !== cur.id).length })) return;
		const which = id, base = '/admin/accounts/' + which, warn = [];
		const body = { email: f.email, version: cur.version, reset_overrides: true, limits: {} };
		for (const [k] of LIMITS) { // only what differs from the package is stored
			const v = toApi(f.lim[k]);
			if (v === norm(cur.package_limits?.[key(k)])) continue;
			if (k === 'max_domains' || k === 'max_subdomains') body[key(k)] = v; else body.limits[k] = v;
		}
		if (f.lang !== was.lang) body.lang = f.lang;
		if (f.shell !== was.shell) body.shell = f.shell ? 'normal' : 'none';
		if (f.mail_quotas) body.mail_quotas = true;
		if (isAdmin && f.owner !== was.owner) body.owner_id = Number(f.owner);
		busy = 'x'; done = null;
		let to = which;
		try {
			if (newDomain) {
				if (!(cur.addon_domains ?? []).includes(ascii)) warn.push(...((await api.post('/admin/as/' + which + '/user/domains', { name: ascii, kind: 'addon', docroot: 'public_html', primary: true }))?.warnings ?? []));
				body.primary_domain = ascii;
			}
			warn.push(...((await api.put(base + '/modify', body))?.warnings ?? []));
			if (spam && f.spam !== was.spam) await api.put('/admin/as/' + which + '/user/email/spam', { ...spam, enabled: f.spam });
			if (dns && !newDomain) {
				const rec = Object.fromEntries(['dkim', 'spf', 'dmarc'].filter((k) => f[k] !== was[k]).map((k) => [k, f[k]]));
				if (Object.keys(rec).length) await api.put(base + '/mail-records', rec);
			}
			if (isAdmin && f.reseller !== was.reseller) await (f.reseller ? api.post(base + '/reseller', { own_self: false }) : api.del(base + '/reseller'));
			if (rename) {
				const r = await api.post(base + '/rename', { username: name });
				busy = 'rename';
				const j = await waitJob(r.job_id, { alive: () => alive });
				if (j?.status === 'failed') throw new Error($t('adminx.rename_failed', { error: errText({ code: String(j.error || 'internal_error').split(':')[0].trim() }) }));
				warn.push(...(j?.result?.warnings ?? []).map((code) => ({ code, detail: name })));
			}
			done = { ok: true, text: $t('mdf.done', { who: rename ? name : cur.username }), warn: warn.map(warnText) };
		} catch (err) { done = { ok: false, text: err.status ? errText(err) : err.message || errText(err), warn: warn.map(warnText) }; }
		busy = '';
		if (!alive) return;
		await list().then(() => load(to)).catch(showErr);
		scrollTo(0, 0); document.querySelector('main')?.scrollTo?.(0, 0);
	}
</script>

{#snippet r(label, body, forId)}<div class="wrow">{#if forId}<label class="l" for={forId}>{label}</label>{:else}<div class="l">{label}</div>{/if}<div>{@render body()}</div></div>{/snippet}

<PageHead title={$t('tools.modify_account')} icon={UserCog} />
{#if !id}
	<form class="cl" onsubmit={(e) => { e.preventDefault(); done = null; goto('/modify-account?id=' + sel); }}><AccountPicker {accounts} bind:value={sel} /><button class="btn primary" style="margin-top:34px" disabled={!sel}>{$t('fn.b_modify')}</button></form>
{:else}
	{#if done}<div class="callout" class:good={done.ok} role="status">{done.text}{#each done.warn as w}<br />{w}{/each}</div>{/if}
	{#if busy === 'rename'}<div class="callout info" role="status">{$t('adminx.renaming')}</div>{/if}
	{#if !cur}<p class="muted">{$t('common.loading')}</p>
	{:else}
		<h2 class="who">{$t('mdf.editing', { user: cur.username, domain: cur.primary_domain })}</h2>
		<form class="wform" onsubmit={save}>
			<section class="wbox"><div><h2>{$t('mdf.basic')}</h2>
				{#snippet dom()}<input id="md-dom" class="t" bind:value={f.domain} required disabled={!cur.home} autocapitalize="off" spellcheck="false" use:customValidity={domProblem} />
					{#if domProblem}<small class="field-err">{$t(domProblem)}</small>{:else if newDomain}<small>{$t('mdf.domain_note', { old: cur.primary_domain })}</small>{/if}{/snippet}
				{@render r($t('adminx.primary_domain'), dom, 'md-dom')}
				{#snippet usr()}<input id="md-usr" class="t" bind:value={f.username} required disabled={!cur.home} maxlength="16" autocapitalize="off" spellcheck="false" autocomplete="off" use:customValidity={userProblem} />
					{#if userProblem}<small class="field-err">{$t(userProblem)}</small>{:else if f.username !== cur.username}<small>{$t('adminx.username_hint')}</small>{/if}{/snippet}
				{@render r($t('acc.username'), usr, 'md-usr')}
				{#snippet own()}{#if isAdmin}<select id="md-own" bind:value={f.owner}>
						{#if !resellers.some((x) => String(x.id) === was.owner)}<option value={was.owner}>{row?.owner_name || 'root'} [{$t('mdf.current_owner')}]</option>{:else}<option value="0">root</option>{/if}
						{#each resellers as x}<option value={String(x.id)}>{x.username} ({x.primary_domain}){String(x.id) === was.owner ? ` [${$t('mdf.current_owner')}]` : ''}</option>{/each}</select>
					{:else}{$session?.user?.username}{/if}{/snippet}
				{@render r($t('mdf.owner'), own, isAdmin ? 'md-own' : undefined)}
				{#snippet em()}<input id="md-em" class="t" type="email" bind:value={f.email} maxlength="254" />{/snippet}
				{@render r($t('adminx.contact_email'), em, 'md-em')}
				{#snippet lo()}<select id="md-lo" class="lo" bind:value={f.lang}><option value="">{$t('newacc.server_default')}</option>{#each languages as l}<option value={l.code}>{l.name}</option>{/each}</select>{/snippet}
				{@render r($t('mdf.locale'), lo, 'md-lo')}
				{#if spam}{#snippet sp()}<input id="md-sp" type="checkbox" bind:checked={f.spam} />{/snippet}{@render r($t('newacc.spam'), sp, 'md-sp')}{/if}
			</div></section>

			<section class="wbox"><div><h2>{$t('mdf.limits')}</h2>
				{#snippet pk()}{cur.package_name || row?.package_name || '—'} (<a href={u('/account-fn/package?id=' + id)}>{$t('mdf.change')}</a>){/snippet}
				{@render r($t('acc.package'), pk)}
				{#each LIMITS as [k, l, min, , , max] (k)}
					<LimitRow id={'md-' + k} label={$t(l)} {min} {max} bind:value={f.lim[k]} allowUnlimited={mayBeUnlimited(isAdmin, k) || norm(cur.package_limits?.[key(k)]) < 0}
						help={k === 'disk_mb' && row?.disk_bytes >= 0 ? $t('mdf.used_disk', { n: $fmt.bytes(row.disk_bytes) }) : k === 'bandwidth_mb' && used !== null ? $t('mdf.used_bw', { n: $fmt.bytes(used) }) : ''} />
					{#if k === 'mail_quota_mb'}<div class="wrow sub"><span></span><label><input type="checkbox" bind:checked={f.mail_quotas} /> {$t('mdf.all_boxes')}</label></div>{/if}
				{/each}
			</div></section>

			<section class="wbox"><div><button type="button" class="fold" aria-expanded={openPriv} onclick={() => (openPriv = !openPriv)}><span>{$t('mdf.privileges')}</span>{#if openPriv}<ChevronUp size={18} />{:else}<ChevronDown size={18} />{/if}</button>
				{#if openPriv}
					{#if isAdmin}{#snippet rs()}<input id="md-rs" type="checkbox" bind:checked={f.reseller} />{/snippet}{@render r($t('mdf.reseller'), rs, 'md-rs')}{/if}
					{#snippet sh()}<input id="md-sh" type="checkbox" bind:checked={f.shell} />{/snippet}{@render r($t('pkgf.shell'), sh, 'md-sh')}
				{/if}
			</div></section>

			{#if dns}
				<section class="wbox"><div><h2>{$t('newacc.dns_settings')}</h2>
					{#if newDomain}<p class="muted small">{$t('mdf.dns_later')}</p>{/if}
					{#each ['dkim', 'spf', 'dmarc'] as k}
						{#snippet rc()}<input id={'md-' + k} type="checkbox" bind:checked={f[k]} disabled={newDomain} />{#if k === 'spf'} <code>({dns.spf_value})</code>{/if}{/snippet}
						{@render r($t('mdf.' + k), rc, 'md-' + k)}
					{/each}
				</div></section>
			{/if}
			<button class="btn primary" disabled={!!busy} aria-busy={!!busy}>{busy ? $t('sys.working') : $t('common.save')}</button>
			<button type="button" class="linkbtn" onclick={() => { done = null; goto('/modify-account'); }}>{$t('fn.back')}</button>
		</form>
	{/if}
{/if}

<style>
	.who { font-size: 18px; font-weight: 700; margin: 26px 0 28px; }
	.lo { width: 252px; }
	code { font-size: 12px; overflow-wrap: anywhere; }
	.sub { padding-top: 0; min-height: 30px; margin-top: -4px; }
	.sub label { display: flex; gap: 8px; align-items: center; font-size: 13px; }
	.linkbtn { margin-left: 10px; }
</style>
