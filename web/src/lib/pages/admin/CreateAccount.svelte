<script>
	// Create a New Account: one form in boxes, then the list of what was done on the server.
	import { UserPlus, Loader2, CircleCheck, ChevronDown, ChevronUp, TriangleAlert, Search } from '@lucide/svelte';
	import { tick } from 'svelte';
	import { u } from '$lib/nav.js';
	import { api } from '$lib/api.js';
	import { t, languages } from '$lib/i18n/index.js';
	import { session } from '$lib/stores.js';
	import { showErr, errText, qs, warnText } from '$lib/util.js';
	import { translit } from '$lib/search.js';
	import { toAsciiDomain, typedDomainProblem, usernameProblem, passwordProblem, domainWasCleaned } from '$lib/validate.js';
	import { customValidity } from '$lib/a11y.js';
	import { toApi, showLimit, sendWithLimits, noteValues } from '$lib/limits.js';
	import { LIMITS, KEYS, mayBeUnlimited, startLimits, nameProblem } from '$lib/packages.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import LimitRow from '$lib/components/LimitRow.svelte';
	import PasswordGen from '$lib/components/PasswordGen.svelte';

	let me = $derived($session?.user);
	let isAdmin = $derived(me?.role === 'admin');
	let feat = $derived($session?.features ?? {});
	const wantReseller = qs('role') === 'reseller' && $session?.user?.role === 'admin'; // only the administrator creates resellers (R2-UX-02)
	const blank = () => ({ domain: '', username: '', password: '', again: '', email: '', package_id: 0, lang: '', web_mode: '', manual: false, save_pkg: false, pkg_name: '', dedicated_ip: false, digest: false, shell: 'none', spam: true, spam_box: true, routing: 'local', dmarc: $session?.ui?.new_dmarc ?? true, registrar_ns: false, replace_zone: false, reseller: wantReseller });
	let form = $state(blank());
	let resLim = $state({ max_accounts: { unl: false, n: 10 }, reseller_disk_mb: { unl: false, n: 10240 } });
	let show = $state({ mail: false, reseller: wantReseller, dns: false, pkg: false });
	let lim = $state(startLimits($session?.user?.role === 'admin', $session?.ui?.package));
	let pkgProblem = $derived(form.manual && form.save_pkg ? nameProblem(form.pkg_name) : null);
	let dns = $state(null); // name servers and address for the DNS box
	api.get('/admin/accounts/defaults').then((r) => (dns = r)).catch(() => {});

	let all = $state([]);
	let pkgs = $derived(isAdmin ? all : all.filter((p) => p.owner_id === me?.id)); // R2-UX-03
	let pkg = $derived(pkgs.find((p) => p.id == form.package_id));
	async function loadPkgs() { try { all = await api.get('/admin/packages'); noteValues(all, ['disk_mb', 'max_domains']); if (!pkg) form.package_id = pkgs[0]?.id ?? 0; if (!pkgs.length) form.manual = form.save_pkg = true; } catch (e) { showErr(e); } }
	loadPkgs();
	// the package decides what the manual options start with
	$effect(() => {
		if (!pkg) return;
		form.shell = pkg.shell ?? 'none'; form.dedicated_ip = !!pkg.dedicated_ip; form.lang = pkg.lang ?? '';
		const start = startLimits(true);
		for (const [k] of LIMITS) lim[k] = pkg[k] == null || pkg[k] < 0 ? { unl: true, n: start[k].n } : { unl: false, n: pkg[k] };
	});

	let ascii = $derived(toAsciiDomain(form.domain));
	let domProblem = $derived(form.domain ? typedDomainProblem(form.domain) : null);
	let userProblem = $derived(form.username ? usernameProblem(form.username) : null);
	let pwProblem = $derived(form.password ? passwordProblem(form.password) : null);
	let againProblem = $derived(form.again && form.again !== form.password ? 'newacc.no_match' : null);
	let userTouched = $state(false);
	// the first label could not be transliterated (Arabic, emoji): say why Username stays empty
	let userFailed = $derived(!userTouched && !!form.domain.trim() && !domProblem && !form.username);
	$effect(() => {
		if (!userTouched && form.domain) form.username = translit(form.domain.trim().toLowerCase().replace(/^[a-z]+:\/\//, '').replace(/^www\./, '').split('.')[0]).replace(/^[0-9]+/, '').slice(0, 8);
	});
	// 0-100: length and kinds of characters; a password the server refuses never gets above 30
	let score = $derived.by(() => {
		const p = form.password;
		if (!p) return 0;
		const kinds = [/[a-z]/, /[A-Z]/, /\d/, /[^A-Za-z0-9]/].filter((r) => r.test(p)).length;
		const s = Math.min(100, Math.round(Math.min(p.length, 16) * 3.75 + kinds * 10) - (new Set(p).size < p.length / 2 ? 30 : 0));
		return Math.max(1, pwProblem ? Math.min(30, s) : s);
	});
	let word = $derived(['very_weak', 'weak', 'ok', 'strong', 'very_strong'][Math.min(4, Math.floor(score / 20))]);
	let gen = $state(false);
	let why = $state(false);
	let more = $state('');

	let busy = $state(false);
	let done = $state(null); // {account, warnings, steps, ip, nameservers, after}
	let headEl = $state();
	async function submit(e) {
		e.preventDefault();
		busy = true;
		let made = null;
		try {
			const role = isAdmin && form.reseller ? 'reseller' : 'user';
			const body = { domain: ascii, username: form.username, password: form.password, email: form.email, package_id: Number(form.package_id), role, lang: form.lang, web_mode: form.web_mode, digest: form.digest };
			if (form.manual) {
				body.shell = form.shell;
				body.dedicated_ip = form.dedicated_ip;
				if (form.save_pkg) {
					const p = { name: form.pkg_name.trim(), php_version: '', shell: form.shell, dedicated_ip: form.dedicated_ip, lang: form.lang };
					for (const k of KEYS) p[k] = toApi(LIMITS.some((l) => l[0] === k) || !pkg ? lim[k] : { unl: pkg[k] < 0, n: pkg[k] });
					made = await sendWithLimits((b) => api.post('/admin/packages', b), p, KEYS);
					body.package_id = made.id;
				} else body.limits = Object.fromEntries(LIMITS.map(([k]) => [k === 'max_domains' ? 'max_addon_domains' : k, toApi(lim[k])]));
			}
			body.no_dmarc = !form.dmarc;
			body.registrar_ns = form.registrar_ns;
			if (isAdmin) body.replace_zone = form.replace_zone;
			let r;
			if (role === 'reseller') {
				body.max_accounts = toApi(resLim.max_accounts);
				body.reseller_disk_mb = toApi(resLim.reseller_disk_mb);
				r = await sendWithLimits((b) => api.post('/admin/accounts', b), body, ['max_accounts', 'reseller_disk_mb']);
			} else r = await api.post('/admin/accounts', body);
			const made0 = made?.name;
			made = null;
			const as = '/admin/as/' + r.account.id, after = [];
			const extra = async (key, fn) => { try { await fn(); after.push({ key }); } catch (err) { after.push({ key, err: errText(err) }); } };
			if (role === 'reseller' && form.own_self) await extra('own_self', () => api.put('/admin/accounts/' + r.account.id + '/modify', { owner_id: r.account.id }));
			if (feat.mail !== false) {
				if (!form.spam || !form.spam_box) await extra(form.spam ? 'box_off' : 'spam_off', async () => { const s = (await api.get(as + '/user/email/spam')).policy; await api.put(as + '/user/email/spam', { ...s, enabled: form.spam, no_box: !form.spam_box }); });
				if (form.routing !== 'auto') await extra('routing', () => api.put(as + '/user/email/routing/' + encodeURIComponent(ascii), { mode: form.routing }));
			}
			done = { ...r, after, password: form.password, package: made0 ?? pkg?.name, quota: showLimit(form.manual ? toApi(lim.disk_mb) : pkg?.disk_mb, 'MB') };
			form.password = form.again = '';
			await tick();
			headEl?.focus(); // R2-UX-08
		} catch (err) {
			showErr(err);
			if (made?.id) await api.del('/admin/packages/' + made.id).catch(() => {}); // the package was only for this account
		}
		busy = false;
	}
	function again() { const keep = { lang: form.lang, web_mode: form.web_mode, package_id: form.package_id, reseller: form.reseller }; form = { ...blank(), ...keep }; done = null; userTouched = false; loadPkgs(); }
	async function enter() {
		const w = window.open('about:blank', '_blank'); // before the request: browsers block windows opened later
		try { const r = await api.post(`/admin/accounts/${done.account.id}/login`); if (w) { w.opener = null; w.location.replace(r.url); } else location.assign(r.url); } catch (e) { w?.close(); showErr(e); }
	}
	let title = $derived($t(form.reseller && wantReseller ? 'tools.create_reseller' : 'tools.create_account'));
</script>

{#snippet row(label, body, id = undefined, first = false)}<div class="wrow" class:first>{#if id}<label class="l" for={id}>{label}</label>{:else}<div class="l">{label}</div>{/if}<div>{@render body()}</div></div>{/snippet}
{#snippet fold(key, label, body)}
	<section class="wbox"><div><button type="button" class="fold" aria-expanded={show[key]} onclick={() => (show[key] = !show[key])}><span>{label} <small>({$t('newacc.optional')})</small></span>{#if show[key]}<ChevronUp size={18} />{:else}<ChevronDown size={18} />{/if}</button>{#if show[key]}{@render body()}{/if}</div></section>
{/snippet}
{#snippet step(text, err = '')}<li class:bad={err}><pre>{text}{'\n...' + (err || $t('newacc.log_done'))}</pre>{#if err}<TriangleAlert size={16} />{:else}<CircleCheck size={16} />{/if}</li>{/snippet}

<PageHead {title} icon={UserPlus} />

{#if done}
	{@const a = done.account}
	{@const info = [[$t('acc.domain'), a.primary_domain], [$t('newacc.ip'), done.ip], [$t('acc.username'), a.username], [$t('common.password'), done.password], [$t('newacc.home'), a.home], [$t('pkgf.disk'), done.quota],
		...(done.nameservers ?? []).map((n, i) => [$t('newacc.ns', { n: i + 1 }), n]), [$t('newacc.email'), a.email || ''], [$t('acc.package'), done.package], [$t('newacc.locale'), languages.find((l) => l.code === a.lang)?.name ?? $t('newacc.server_default')]]}
	<div class="res" role="status">
		<div class="st"><h2 tabindex="-1" bind:this={headEl}>{$t('newacc.status_ok')}</h2><button class="btn primary" onclick={enter}>{$t('newacc.go_panel')}</button></div>
		<ul class="log">
			{@render step($t('newacc.log_check'))}
			<li class="plain"><pre>{'+' + '='.repeat(35) + '+\n| ' + $t('newacc.info').padEnd(34) + '|\n+' + '='.repeat(35) + '+\n' + info.map(([k, v]) => '| ' + k + ': ' + v).join('\n') + '\n+' + '='.repeat(35) + '+'}</pre></li>
			{#each done.steps ?? [] as s}{@render step($t('newacc.log_' + s, { domain: a.primary_domain }))}{/each}
			{#each done.after as s}{@render step($t('newacc.log_' + s.key, { domain: a.primary_domain }), s.err)}{/each}
			{#each done.warnings ?? [] as w}{@render step(warnText(w), $t('newacc.log_warning'))}{/each}
			{@render step($t('newacc.log_end'))}
		</ul>
		<p><button class="btn" onclick={again}>{$t('newacc.another')}</button> <a class="btn" href={u('/accounts')}>{$t('tools.list_accounts')}</a></p>
	</div>
{:else}
<form class="wform acc" onsubmit={submit}>
	<section class="wbox"><div><h2>{$t('newacc.domain_info')}</h2>
		{#snippet dom()}<input id="na-dom" class="t" bind:value={form.domain} required autocapitalize="off" spellcheck="false" use:customValidity={domProblem} aria-invalid={domProblem ? 'true' : undefined} />
			{#if domProblem}<small class="field-err">{$t(domProblem)}</small>{:else if form.domain && (ascii !== form.domain.trim().toLowerCase() || domainWasCleaned(form.domain))}<small>{$t('domains.idn_note', { ascii })}</small>{/if}{/snippet}
		{@render row($t('acc.domain'), dom, 'na-dom', true)}
		{#snippet usr()}<input id="na-user" class="t" bind:value={form.username} oninput={() => (userTouched = true)} required maxlength="16" autocapitalize="off" spellcheck="false" autocomplete="off" use:customValidity={userProblem} aria-invalid={userProblem ? 'true' : undefined} />
			{#if userProblem}<small class="field-err">{$t(userProblem)}</small>{:else if userFailed}<small>{$t('newacc.username_manual')}</small>{/if}{/snippet}
		{@render row($t('acc.username'), usr, 'na-user', true)}
		{#snippet pw()}<input id="na-pw" class="t" type="password" bind:value={form.password} required autocomplete="new-password" use:customValidity={pwProblem} />{#if pwProblem}<small class="field-err">{$t(pwProblem)}</small>{/if}{/snippet}
		{@render row($t('common.password'), pw, 'na-pw', true)}
		{#snippet pw2()}<input id="na-pw2" class="t" type="password" bind:value={form.again} required autocomplete="new-password" use:customValidity={againProblem} />{#if againProblem}<small class="field-err">{$t(againProblem)}</small>{/if}{/snippet}
		{@render row($t('newacc.retype'), pw2, 'na-pw2', true)}
		{#snippet st()}<div class="str"><div class="meter"><div style="width:{score}%" class={word}></div><span>{$t('newacc.str_' + word)} ({score}/100)</span></div><button type="button" class="btn gen" onclick={() => (gen = true)}>{$t('pwgen.title')}</button></div>{#if why}<small>{$t('newacc.why_text')}</small>{/if}{/snippet}
		<div class="wrow first"><div class="l">{$t('common.strength')} (<button type="button" class="linkbtn why" aria-expanded={why} onclick={() => (why = !why)}>{$t('newacc.why')}</button>)</div><div>{@render st()}</div></div>
		{#snippet em()}<input id="na-mail" class="t" type="email" bind:value={form.email} />{/snippet}
		{@render row($t('newacc.email'), em, 'na-mail', true)}
	</div></section>

	<section class="wbox"><div><h2>{$t('acc.package')}</h2>
		{#snippet pk()}<span class="pk"><select id="na-pkg" bind:value={form.package_id} required={!!pkgs.length}>{#each pkgs as p}<option value={p.id}>{p.name}</option>{/each}</select><button type="button" class="linkbtn" onclick={() => (show.pkg = !show.pkg)} aria-expanded={show.pkg} aria-label={$t('newacc.details')} title={$t('newacc.details')}><Search size={15} /></button></span>
			{#if show.pkg && pkg}<dl class="pd">{#each LIMITS as [k, l]}<dt>{$t(l)}</dt><dd>{showLimit(pkg[k])}</dd>{/each}</dl>{/if}{/snippet}
		{@render row($t('newacc.choose_pkg'), pk, 'na-pkg')}
		{#snippet man()}<input id="na-man" type="checkbox" bind:checked={form.manual} disabled={!pkgs.length} />{/snippet}
		{@render row($t('newacc.manual'), man, 'na-man')}
		{#if form.manual}
			{#snippet sv()}<input id="na-sv" type="checkbox" bind:checked={form.save_pkg} disabled={!pkgs.length} />{/snippet}
			{@render row($t('newacc.save_pkg'), sv, 'na-sv')}
			{#if form.save_pkg}
				{#snippet pn()}<input id="na-pn" class="t" bind:value={form.pkg_name} required maxlength="64" use:customValidity={pkgProblem} autocapitalize="off" spellcheck="false" />{#if pkgProblem}<small class="field-err">{$t(pkgProblem)}</small>{/if}{/snippet}
				{@render row($t('pkgf.name'), pn, 'na-pn')}
			{/if}
		{/if}
	</div></section>

	{#if form.manual}
		<section class="wbox"><div><h2>{$t('newacc.manual_box')} <small>({$t('newacc.optional')})</small></h2>
			{#each LIMITS as [k, l, min, , , max]}<LimitRow id={'na-' + k} label={$t(l)} {min} {max} bind:value={lim[k]} allowUnlimited={mayBeUnlimited(isAdmin, k)} />{/each}
		</div></section>
	{/if}

	<section class="wbox"><div>
		{#snippet dg()}<input id="na-dg" type="checkbox" bind:checked={form.digest} />{/snippet}
		{@render row($t('newacc.digest'), dg, 'na-dg')}
		{#if form.manual}
			{#snippet ip()}<input id="na-ip" type="checkbox" bind:checked={form.dedicated_ip} />{/snippet}
			{@render row($t('pkgf.dedicated_ip'), ip, 'na-ip')}
			{#snippet sh()}<input id="na-sh" type="checkbox" checked={form.shell !== 'none'} onchange={(e) => (form.shell = e.currentTarget.checked ? 'normal' : 'none')} />{/snippet}
			{@render row($t('pkgf.shell'), sh, 'na-sh')}
			{#if feat.apache !== false}
				{#snippet wm()}<select id="na-wm" bind:value={form.web_mode}><option value="">{$t('newacc.server_default')}</option><option value="nginx-apache">{$t('newacc.mode_na')}</option><option value="nginx">{$t('newacc.mode_n')}</option></select>{/snippet}
				{@render row($t('newacc.web_mode'), wm, 'na-wm')}
			{/if}
		{/if}
		{#snippet lo()}<select id="na-lo" class="lo" bind:value={form.lang}><option value="">{$t('newacc.server_default')}</option>{#each languages as l}<option value={l.code}>{l.name}</option>{/each}</select>{/snippet}
		{@render row($t('newacc.locale'), lo, 'na-lo')}
		{#if feat.mail !== false}
			{#snippet sp()}<input id="na-sp" type="checkbox" bind:checked={form.spam} />{/snippet}
			{@render row($t('newacc.spam'), sp, 'na-sp')}
			{#snippet sb()}<input id="na-sb" type="checkbox" bind:checked={form.spam_box} disabled={!form.spam} aria-describedby="na-sb-h" /><small id="na-sb-h">{$t('newacc.spam_box_help')}</small>{/snippet}
			{@render row($t('newacc.spam_box'), sb, 'na-sb')}
		{/if}
	</div></section>

	{#if feat.mail !== false}
		{#snippet mr()}<div role="radiogroup" aria-label={$t('newacc.mail_routing')}>{#each ['auto', 'local', 'backup', 'remote'] as m}<div class="wchk"><input id={'na-mr-' + m} type="radio" name="na-mr" value={m} bind:group={form.routing} /><span><label for={'na-mr-' + m}>{$t('newacc.mr_' + m)}</label> <button type="button" class="linkbtn" aria-expanded={more === m} onclick={() => (more = more === m ? '' : m)}>{$t('newacc.more')}</button>{#if more === m}<br /><small>{$t('newacc.mr_' + m + '_d')}</small>{/if}</span></div>{/each}</div>{/snippet}
		{@render fold('mail', $t('newacc.mail_routing'), mr)}
	{/if}
	{#if isAdmin}
		{#snippet rs()}<label class="wchk"><input type="checkbox" bind:checked={form.reseller} /> {$t('newacc.make_reseller')}</label>
			{#if form.reseller}<label class="wchk"><input type="checkbox" bind:checked={form.own_self} /> {$t('newacc.own_self')}</label><LimitRow id="na-maxacc" label={$t('newacc.max_accounts')} bind:value={resLim.max_accounts} /><LimitRow id="na-rdisk" label={$t('newacc.reseller_disk')} min={1} bind:value={resLim.reseller_disk_mb} />{/if}{/snippet}
		{@render fold('reseller', $t('newacc.reseller_settings'), rs)}
	{/if}
	{#if feat.dns !== false}
		{#snippet dn()}
			{#if feat.mail !== false}<label class="wchk"><input type="checkbox" checked disabled /> <span class="muted">{$t('newacc.dns_dkim')}</span></label>{/if}
			<label class="wchk"><input type="checkbox" checked disabled /> <span class="muted">{$t('newacc.dns_spf')} {#if dns?.spf}<code>({dns.spf})</code>{/if}</span></label>
			<label class="wchk"><input type="checkbox" bind:checked={form.dmarc} /> <span>{$t('newacc.dns_dmarc')}</span></label>
			<label class="wchk"><input type="checkbox" bind:checked={form.registrar_ns} /> <span>{$t('newacc.dns_registrar')}</span></label>
			{#if isAdmin}<label class="wchk"><input type="checkbox" bind:checked={form.replace_zone} /> <span>{$t('newacc.dns_replace')}</span></label>{/if}
			<div class="wchk"><b>{$t('newacc.nameservers')}</b> <span>{#each dns?.nameservers ?? [] as n}<div>{n}</div>{/each}</span></div>
		{/snippet}
		{@render fold('dns', $t('newacc.dns_settings'), dn)}
	{/if}
	<button class="btn primary go" disabled={busy}>{#if busy}<Loader2 size={16} class="spin" /> {$t('newacc.creating')}{:else}{$t('common.create')}{/if}</button>
</form>
<PasswordGen bind:open={gen} onuse={(p) => { form.password = form.again = p; }} />
{/if}

<style>
	.acc { max-width: 600px; }
	.go { height: 34px; font-weight: 400; }
	.why { font-weight: 700; }
	.str { display: flex; gap: 10px; align-items: center; }
	.gen { height: 34px; font-weight: 400; }
	.meter { position: relative; width: 150px; height: 21px; border: 2px solid #333; font-size: 13px; background: var(--card); }
	.meter div { height: 100%; background: #e27a75; }
	.meter .ok { background: #f0c869; }
	.meter .strong, .meter .very_strong { background: #8fcf8a; }
	.meter span { position: absolute; inset: 0; text-align: center; line-height: 17px; }
	:global(:root[data-theme='dark']) .meter { border-color: var(--border-strong); }
	:global(:root[data-theme='dark']) .meter span { text-shadow: 0 0 3px #000; }
	.pk { display: inline-flex; gap: 8px; align-items: center; }
	#na-pkg { width: 150px; }
	.lo { width: 308px; }
	.pd { display: grid; grid-template-columns: max-content 1fr; gap: 3px 16px; margin: 8px 0 0; font-size: 12.5px; }
	.pd dd { margin: 0; }
	code { font-size: 12px; overflow-wrap: anywhere; }
	.st { display: flex; justify-content: space-between; align-items: center; gap: 12px; border-bottom: 1px solid var(--border-strong); padding-bottom: 12px; }
	.st h2 { font-size: 14px; font-weight: 400; margin: 0; }
	.st h2:focus { outline: none; }
	.st .btn { font-weight: 700; }
	.log { list-style: none; margin: 18px 40px 24px; padding: 0; }
	.log li { display: flex; justify-content: space-between; align-items: flex-end; border-bottom: 1px solid var(--border); padding: 6px 0; }
	.log li.plain { border: 0; padding: 12px 0; }
	.log pre { margin: 0; font: 12px/14px 'Courier New', monospace; white-space: pre-wrap; overflow-wrap: anywhere; color: var(--text); }
	.log :global(svg) { flex: none; color: #2f8f2f; }
	.log .bad :global(svg) { color: var(--amber); }
	@media (max-width: 600px) { .log { margin: 12px 0; } .str { flex-wrap: wrap; } }
</style>
