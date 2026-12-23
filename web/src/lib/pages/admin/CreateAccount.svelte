<script>
	// Create a New Account: one form in boxes, then the list of what was done on the server.
	import { UserPlus, Loader2, Check, ChevronDown, ChevronUp, TriangleAlert } from '@lucide/svelte';
	import { tick } from 'svelte';
	import { u } from '$lib/nav.js';
	import { api } from '$lib/api.js';
	import { t, languages } from '$lib/i18n/index.js';
	import { session } from '$lib/stores.js';
	import { showErr, errText, qs, warnText } from '$lib/util.js';
	import { translit } from '$lib/search.js';
	import { toAsciiDomain, typedDomainProblem, usernameProblem, passwordProblem, domainWasCleaned } from '$lib/validate.js';
	import { customValidity, maxLen } from '$lib/a11y.js';
	import { toApi, fromApi, showLimit, sendWithLimits, noteValues } from '$lib/limits.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import LimitInput from '$lib/components/LimitInput.svelte';
	import PasswordGen from '$lib/components/PasswordGen.svelte';

	let me = $derived($session?.user);
	let isAdmin = $derived(me?.role === 'admin');
	let feat = $derived($session?.features ?? {});
	const wantReseller = qs('role') === 'reseller' && $session?.user?.role === 'admin'; // only the administrator creates resellers (R2-UX-02)
	const blank = () => ({ domain: '', username: '', password: '', again: '', email: '', package_id: 0, lang: '', web_mode: '', manual: false, pkg_name: '', spam: true, routing: 'auto', reseller: wantReseller });
	let form = $state(blank());
	let resLim = $state({ max_accounts: { unl: false, n: 10 }, reseller_disk_mb: { unl: false, n: 10240 } });
	let show = $state({ mail: false, reseller: wantReseller, dns: false, pkg: false });
	const MANUAL = [['disk_mb', 'pkg.disk', 'MB', 1, 10240], ['bandwidth_mb', 'pkg.bandwidth', 'MB', 1, 102400], ['max_ftp', 'pkg.ftp', '', 0, 10], ['max_email', 'pkg.email', '', 0, 50],
		['mail_quota_mb', 'pkg.mail_quota', 'MB', 1, 1024], ['max_db', 'pkg.db', '', 0, 10], ['max_subdomains', 'pkg.subdomains', '', 0, 20], ['max_aliases', 'pkg.aliases', '', 0, 10], ['max_domains', 'pkg.domains', '', 0, 5],
		['cpu_percent', 'pkg.cpu', '%', 1, 100], ['memory_mb', 'pkg.memory', 'MB', 1, 1024], ['max_tasks', 'pkg.tasks', '', 1, 200]];
	let lim = $state(Object.fromEntries(MANUAL.map(([k, , , , d]) => [k, fromApi(d, 1)])));

	let all = $state([]);
	let pkgs = $derived(isAdmin ? all : all.filter((p) => p.owner_id === me?.id)); // R2-UX-03
	let pkg = $derived(pkgs.find((p) => p.id == form.package_id));
	async function loadPkgs() { try { all = await api.get('/admin/packages'); noteValues(all, ['disk_mb', 'max_domains']); if (!pkg) form.package_id = pkgs[0]?.id ?? 0; if (!pkgs.length) form.manual = true; } catch (e) { showErr(e); } }
	loadPkgs();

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

	let busy = $state(false);
	let done = $state(null); // {account, warnings, steps, ip, nameservers, after}
	let headEl = $state();
	async function submit(e) {
		e.preventDefault();
		busy = true;
		let made = null;
		try {
			const role = isAdmin && form.reseller ? 'reseller' : 'user';
			const body = { domain: ascii, username: form.username, password: form.password, email: form.email, package_id: Number(form.package_id), role, lang: form.lang, web_mode: form.web_mode };
			if (form.manual) {
				const p = { name: form.pkg_name.trim(), php_version: '' };
				for (const [k] of MANUAL) p[k] = toApi(lim[k]);
				made = await sendWithLimits((b) => api.post('/admin/packages', b), p, MANUAL.map((m) => m[0]));
				body.package_id = made.id;
			}
			let r;
			if (role === 'reseller') {
				body.max_accounts = toApi(resLim.max_accounts);
				body.reseller_disk_mb = toApi(resLim.reseller_disk_mb);
				r = await sendWithLimits((b) => api.post('/admin/accounts', b), body, ['max_accounts', 'reseller_disk_mb']);
			} else r = await api.post('/admin/accounts', body);
			made = null;
			const as = '/admin/as/' + r.account.id, after = [];
			const extra = async (key, fn) => { try { await fn(); after.push({ key }); } catch (err) { after.push({ key, err: errText(err) }); } };
			if (feat.mail !== false && !form.spam) await extra('spam_off', async () => { const s = await api.get(as + '/user/email/spam'); await api.put(as + '/user/email/spam', { enabled: false, required_score: s.required_score ?? s.policy?.required_score ?? 5, allow: [], deny: [] }); });
			if (feat.mail !== false && form.routing !== 'auto') await extra('routing', () => api.put(as + '/user/email/routing/' + encodeURIComponent(ascii), { mode: form.routing }));
			done = { ...r, after, package: form.manual ? form.pkg_name.trim() : pkg?.name };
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

{#snippet line(label, body, id = undefined)}<div class="ln">{#if id}<label class="lb" for={id}>{label}</label>{:else}<div class="lb">{label}</div>{/if}<div class="in">{@render body()}</div></div>{/snippet}
{#snippet fold(key, label, body)}
	<section class="box"><div class="bi"><button type="button" class="fh" aria-expanded={show[key]} onclick={() => (show[key] = !show[key])}><span>{label} <small>({$t('newacc.optional')})</small></span>{#if show[key]}<ChevronUp size={16} />{:else}<ChevronDown size={16} />{/if}</button>{#if show[key]}{@render body()}{/if}</div></section>
{/snippet}

<PageHead {title} icon={UserPlus} />

{#if done}
	{@const a = done.account}
	<div class="res" role="status">
		<h2 tabindex="-1" bind:this={headEl}><Check size={20} /> {$t('newacc.success', { user: a.username, domain: a.primary_domain })}</h2>
		<p><button class="btn primary" onclick={enter}>{$t('newacc.go_panel')}</button> <button class="btn" onclick={again}>{$t('newacc.another')}</button> <a class="btn" href={u('/accounts')}>{$t('tools.list_accounts')}</a></p>
		<ul class="steps">{#each done.steps ?? [] as s}<li><Check size={14} /> {$t('newacc.step_' + s)}</li>{/each}
			{#each done.after as s}<li class:bad={s.err}>{#if s.err}<TriangleAlert size={14} />{:else}<Check size={14} />{/if} {$t('newacc.step_' + s.key)}{s.err ? ': ' + s.err : ''}</li>{/each}
			{#each done.warnings ?? [] as w}<li class="bad"><TriangleAlert size={14} /> {warnText(w)}</li>{/each}</ul>
		<h3>{$t('newacc.info')}</h3>
		<dl>
			<dt>{$t('acc.domain')}</dt><dd>{a.primary_domain}</dd><dt>{$t('newacc.ip')}</dt><dd>{done.ip}</dd><dt>{$t('acc.username')}</dt><dd>{a.username}</dd>
			<dt>{$t('newacc.home')}</dt><dd>{a.home}</dd><dt>{$t('acc.package')}</dt><dd>{done.package}</dd><dt>{$t('newacc.email')}</dt><dd>{a.email || '—'}</dd><dt>{$t('prefs.language')}</dt><dd>{languages.find((l) => l.code === a.lang)?.name ?? $t('newacc.server_default')}</dd>
			{#each done.nameservers ?? [] as n, i}<dt>{$t('newacc.ns', { n: i + 1 })}</dt><dd>{n}</dd>{/each}
		</dl>
	</div>
{:else}
<form class="acct" onsubmit={submit}>
	<section class="box"><div class="bi"><h2>{$t('newacc.domain_info')}</h2>
		{#snippet dom()}<input id="na-dom" bind:value={form.domain} required autocapitalize="off" spellcheck="false" use:customValidity={domProblem} aria-invalid={domProblem ? 'true' : undefined} />
			{#if domProblem}<small class="field-err">{$t(domProblem)}</small>{:else if form.domain && (ascii !== form.domain.trim().toLowerCase() || domainWasCleaned(form.domain))}<small>{$t('domains.idn_note', { ascii })}</small>{/if}{/snippet}
		{@render line($t('acc.domain'), dom, 'na-dom')}
		{#snippet usr()}<input id="na-user" class="mono" bind:value={form.username} oninput={() => (userTouched = true)} required use:maxLen={16} autocapitalize="off" spellcheck="false" autocomplete="off" use:customValidity={userProblem} aria-invalid={userProblem ? 'true' : undefined} />
			{#if userProblem}<small class="field-err">{$t(userProblem)}</small>{:else if userFailed}<small>{$t('newacc.username_manual')}</small>{/if}{/snippet}
		{@render line($t('acc.username'), usr, 'na-user')}
		{#snippet pw()}<input id="na-pw" type="password" bind:value={form.password} required autocomplete="new-password" use:customValidity={pwProblem} />{#if pwProblem}<small class="field-err">{$t(pwProblem)}</small>{/if}{/snippet}
		{@render line($t('common.password'), pw, 'na-pw')}
		{#snippet pw2()}<input id="na-pw2" type="password" bind:value={form.again} required autocomplete="new-password" use:customValidity={againProblem} />{#if againProblem}<small class="field-err">{$t(againProblem)}</small>{/if}{/snippet}
		{@render line($t('newacc.retype'), pw2, 'na-pw2')}
		{#snippet st()}<div class="str"><div class="meter"><div style="width:{score}%" class={word}></div><span>{$t('newacc.str_' + word)} ({score}/100)</span></div><button type="button" class="btn" onclick={() => (gen = true)}>{$t('pwgen.title')}</button></div>{/snippet}
		{@render line($t('common.strength'), st)}
		{#snippet em()}<input id="na-mail" type="email" bind:value={form.email} />{/snippet}
		{@render line($t('newacc.email'), em, 'na-mail')}
	</div></section>

	<section class="box"><div class="bi"><h2>{$t('acc.package')}</h2>
		{#if !form.manual}
			{#snippet pk()}<select id="na-pkg" bind:value={form.package_id} required>{#each pkgs as p}<option value={p.id}>{p.name}</option>{/each}</select> <button type="button" class="linkbtn" onclick={() => (show.pkg = !show.pkg)} aria-expanded={show.pkg}>{$t('newacc.details')}</button>
				{#if show.pkg && pkg}<dl class="pd">{#each MANUAL as [k, l, unit]}<dt>{$t(l)}</dt><dd>{showLimit(pkg[k], unit)}</dd>{/each}</dl>{/if}{/snippet}
			{@render line($t('newacc.choose_pkg'), pk, 'na-pkg')}
		{/if}
		{#snippet man()}<input id="na-man" type="checkbox" bind:checked={form.manual} disabled={!pkgs.length} />{/snippet}
		{@render line($t('newacc.manual'), man, 'na-man')}
		{#if form.manual}
			{#snippet pn()}<input id="na-pn" bind:value={form.pkg_name} required use:maxLen={64} autocapitalize="off" spellcheck="false" />{/snippet}
			{@render line($t('newacc.save_pkg'), pn, 'na-pn')}
			<div class="man">{#each MANUAL as [k, l, unit, min]}<LimitInput id={'na-' + k} label={$t(l)} {unit} {min} bind:value={lim[k]} allowUnlimited={isAdmin || k === 'bandwidth_mb' || k === 'mail_quota_mb'} />{/each}</div>
		{/if}
	</div></section>

	<section class="box"><div class="bi">
		{#if feat.apache !== false}
			{#snippet wm()}<select id="na-wm" bind:value={form.web_mode}><option value="">{$t('newacc.server_default')}</option><option value="nginx-apache">{$t('newacc.mode_na')}</option><option value="nginx">{$t('newacc.mode_n')}</option></select>{/snippet}
			{@render line($t('newacc.web_mode'), wm, 'na-wm')}
		{/if}
		{#snippet lo()}<select id="na-lo" bind:value={form.lang}><option value="">{$t('newacc.server_default')}</option>{#each languages as l}<option value={l.code}>{l.name}</option>{/each}</select>{/snippet}
		{@render line($t('newacc.locale'), lo, 'na-lo')}
		{#if feat.mail !== false}
			{#snippet sp()}<input id="na-sp" type="checkbox" bind:checked={form.spam} />{/snippet}
			{@render line($t('newacc.spam'), sp, 'na-sp')}
		{/if}
	</div></section>

	{#if feat.mail !== false}
		{#snippet mr()}<div class="opts" role="radiogroup" aria-label={$t('newacc.mail_routing')}>{#each ['auto', 'local', 'backup', 'remote'] as m}<label><input type="radio" name="na-mr" value={m} bind:group={form.routing} /> <span><b>{$t('newacc.mr_' + m)}</b><small>{$t('newacc.mr_' + m + '_d')}</small></span></label>{/each}</div>{/snippet}
		{@render fold('mail', $t('newacc.mail_routing'), mr)}
	{/if}
	{#if isAdmin}
		{#snippet rs()}{#snippet mk()}<input id="na-rs" type="checkbox" bind:checked={form.reseller} />{/snippet}{@render line($t('newacc.make_reseller'), mk, 'na-rs')}
			{#if form.reseller}<div class="man"><LimitInput id="na-maxacc" label={$t('newacc.max_accounts')} bind:value={resLim.max_accounts} help={$t('limits.zero_none_help')} /><LimitInput id="na-rdisk" label={$t('newacc.reseller_disk')} unit="MB" min={1} bind:value={resLim.reseller_disk_mb} /></div>{/if}{/snippet}
		{@render fold('reseller', $t('newacc.reseller_settings'), rs)}
	{/if}
	{#if feat.dns !== false}
		{#snippet dn()}<p class="small">{$t('newacc.dns_note')} {#if isAdmin}<a href={u('/dns-tasks/template')}>{$t('tools.zone_templates')}</a>{/if}</p>{/snippet}
		{@render fold('dns', $t('newacc.dns_settings'), dn)}
	{/if}
	<button class="btn primary" disabled={busy}>{#if busy}<Loader2 size={16} class="spin" /> {$t('newacc.creating')}{:else}{$t('common.create')}{/if}</button>
</form>
<PasswordGen bind:open={gen} onuse={(p) => { form.password = form.again = p; }} />
{/if}

<style>
	.acct { max-width: 602px; }
	.box { border: 8px solid var(--border); margin-bottom: 16px; }
	.bi { border: 1px solid var(--border-strong); background: var(--bg); padding: 16px; }
	h2 { font-size: 18px; font-weight: 400; margin: 0 0 10px; }
	.ln { display: grid; grid-template-columns: 200px minmax(0, 1fr); gap: 14px; align-items: center; padding: 10px 8px; border-bottom: 2px solid var(--border); font-size: 13.5px; }
	.ln:last-child { border-bottom: 0; }
	.lb { font-weight: 700; }
	.in small { display: block; font-size: 12px; color: var(--muted); margin-top: 3px; }
	.in input:not([type='checkbox']), .in select { min-height: 28px; padding: 2px 6px; max-width: 250px; border-radius: 1px; width: 100%; }
	.in small.field-err { color: var(--red-text); }
	.str { display: flex; gap: 10px; align-items: center; }
	.meter { position: relative; width: 160px; height: 24px; border: 1px solid var(--text); font-size: 12.5px; }
	.meter div { height: 100%; background: #e27a75; }
	.meter .ok { background: #f0c869; }
	.meter .strong, .meter .very_strong { background: #8fcf8a; }
	.meter span { position: absolute; inset: 0; text-align: center; line-height: 22px; }
	.man { display: grid; grid-template-columns: 1fr 1fr; gap: 4px 18px; padding: 12px 8px 0; }
	.pd, .res dl { display: grid; grid-template-columns: max-content 1fr; gap: 3px 16px; margin: 8px 0 0; font-size: 12.5px; }
	.pd dd, .res dd { margin: 0; overflow-wrap: anywhere; }
	.fh { display: flex; justify-content: space-between; align-items: center; width: 100%; border: 0; background: none; font: inherit; font-size: 18px; color: var(--text); cursor: pointer; padding: 0; text-align: left; }
	.fh small { font-size: 12px; color: var(--muted); }
	.opts { display: grid; gap: 10px; margin-top: 14px; font-size: 13.5px; }
	.opts label { display: flex; gap: 8px; align-items: flex-start; }
	.opts small { display: block; color: var(--muted); font-size: 12px; }
	.res { max-width: 760px; }
	.res h2 { display: flex; gap: 8px; align-items: center; color: var(--green-text, var(--green)); }
	.res h2:focus { outline: none; }
	.res h3 { font-size: 15px; margin: 18px 0 6px; }
	.res dl { border: 1px solid var(--border-strong); background: var(--card); padding: 14px; font-size: 13.5px; }
	.res dt { font-weight: 700; }
	.steps { list-style: none; padding: 0; margin: 14px 0; font-size: 13.5px; display: grid; gap: 6px; }
	.steps li { display: flex; gap: 8px; align-items: center; }
	.steps li :global(svg) { color: var(--green); flex: none; }
	.steps li.bad :global(svg) { color: var(--amber); }
	@media (max-width: 600px) { .ln, .man { grid-template-columns: 1fr; gap: 6px; } }
</style>
