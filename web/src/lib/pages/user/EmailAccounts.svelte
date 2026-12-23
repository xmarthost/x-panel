<script>
	// Email Accounts: the list, "Create an Email Account" and "Manage an Email Account".
	import { Mail, Plus, Trash2, Wrench, ExternalLink, Check, CircleSlash, ChevronRight, Pencil, HardDrive, Filter, Reply, Smartphone, CalendarDays, Globe, CircleHelp, Loader2, ArrowLeft, MailWarning } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, showWarnings, ok, ask, qs } from '$lib/util.js';
	import { openTool } from '$lib/actions.js';
	import { u } from '$lib/nav.js';
	import { TableState } from '$lib/table.svelte.js';
	import { matches } from '$lib/search.js';
	import { EMAIL_LOCAL_PATTERN, emailLocalProblem } from '$lib/validate.js';
	import { customValidity } from '$lib/a11y.js';
	import { noteValues, isUnlimited, sendWithLimits, UNLIMITED } from '$lib/limits.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import ListBar from '$lib/components/ListBar.svelte';
	import SideHelp from '$lib/components/SideHelp.svelte';
	import PasswordBox from '$lib/components/PasswordBox.svelte';
	import Modal from '$lib/components/Modal.svelte';

	let data = $state(null);
	let mode = $state(qs('new') === '1' ? 'create' : 'list'); // list | create | manage
	let cur = $state(null);
	let f = $state(null); // the form of the open page
	let busy = $state(false);
	let stay = $state(false);
	let help = $state(false);
	let device = $state(null);
	let search = $state('');
	let filter = $state('all');
	let picked = $state([]);
	let open = $state({});

	const MB = 1048576;
	const pct = (a) => (!isUnlimited(a.quota_mb) && a.quota_mb > 0 ? (a.used_bytes / (a.quota_mb * MB)) * 100 : 0);
	const stopped = (a) => a.stop_in || a.stop_login || a.out_mode !== 'allow';
	const boxes = $derived(data?.accounts ?? []);
	// the account's own mailbox: its login is the user name
	const sys = $derived(data?.system ? [{ id: 0, system: true, email: data.system.name, used_bytes: data.system.used_bytes, quota_mb: UNLIMITED, out_mode: 'allow' }] : []);
	const FILTERS = { all: () => true, restricted: stopped, system: (a) => a.system, exceeded: (a) => pct(a) >= 100 };
	const tbl = new TableState(() => [...boxes, ...sys].filter((a) => FILTERS[filter](a) && (!search.trim() || matches(a.email, search))), {
		key: qs('sort') === '-usage' ? 'used' : 'email', dir: qs('sort') === '-usage' ? -1 : 1, size: 20,
		get: { domain: (a) => a.email.split('@')[1] ?? '', used: (a) => a.used_bytes, alloc: (a) => (isUnlimited(a.quota_mb) ? Infinity : a.quota_mb), pct, restr: (a) => (stopped(a) ? 1 : 0) }
	});
	$effect(() => { search; filter; tbl.reset(); });
	let maxed = $derived(!!data && !isUnlimited(data.max_accounts) && boxes.length >= data.max_accounts);
	let cap = $derived(data?.package_quota_mb > 0 ? data.package_quota_mb : 0); // 0 = no limit in the package

	async function load() {
		try { data = await api.get('/user/email/accounts'); noteValues(data.accounts, ['quota_mb']); picked = []; if (mode === 'create' && !f) create(); }
		catch (e) { data ??= { accounts: [], domains: [] }; showErr(e); }
	}
	load();

	const size = (v) => (isUnlimited(v) ? { unl: true, n: cap || 1024, unit: 1 } : v >= 1024 && v % 1024 === 0 && v > 1024 ? { unl: false, n: v / 1024, unit: 1024 } : { unl: false, n: v, unit: 1 });
	const mb = (q) => (q.unl ? UNLIMITED : Math.round(Number(q.n) * q.unit));
	function create() { mode = 'create'; f = { local: '', domain: data.domains[0] ?? '', password: '', how: 'now', invite: '', extra: false, quota: size(cap || 1024), plus: true, welcome: true }; scrollTo(0, 0); }
	function manage(a) { cur = a; mode = 'manage'; f = { password: '', quota: size(a.quota_mb), stop_in: a.stop_in, stop_login: a.stop_login, out_mode: a.out_mode, plus: a.plus_folders }; scrollTo(0, 0); }
	function back() { mode = 'list'; f = cur = null; }

	async function add(e) {
		e.preventDefault(); busy = true;
		try {
			const r = await sendWithLimits((b) => api.post('/user/email/accounts', b), { local: f.local.trim(), domain: f.domain, password: f.how === 'now' ? f.password : '', invite: f.how === 'link' ? f.invite.trim() : undefined, quota_mb: mb(f.quota), plus_folders: f.plus, welcome: f.welcome }, ['quota_mb']);
			ok('email.created', { email: r.email }); showWarnings(r);
			await load();
			if (stay) create(); else back();
		} catch (err) { showErr(err); }
		busy = false;
	}
	async function update(e) {
		e.preventDefault(); busy = true;
		try {
			const r = await sendWithLimits((b) => api.put('/user/email/accounts/' + cur.id, b), { password: f.password || undefined, quota_mb: mb(f.quota) === cur.quota_mb ? undefined : mb(f.quota), stop_in: f.stop_in, stop_login: f.stop_login, out_mode: f.out_mode, plus_folders: f.plus }, ['quota_mb']);
			ok(r.released ? 'eml.updated_released' : 'eml.updated', { email: cur.email, n: r.released });
			const id = cur.id;
			await load();
			const a = data.accounts.find((x) => x.id === id);
			if (stay && a) manage(a); else back();
		} catch (err) { showErr(err); }
		busy = false;
	}
	async function drop(list) {
		if (!ask(list.length === 1 ? 'email.confirm_delete' : 'eml.confirm_many', { email: list[0].email, n: list.length })) return;
		busy = true;
		let n = 0;
		for (const a of list) { try { await api.del('/user/email/accounts/' + a.id); n++; } catch (err) { showErr(err); break; } }
		if (n) ok('eml.deleted_n', { n });
		busy = false; back(); load();
	}
	const all = (on) => (picked = on ? tbl.page.filter((a) => !a.system).map((a) => a.id) : []);
	const rows = (a) => [[$t('eml.receiving'), a.stop_in ? 'suspend' : 'allow'], [$t('eml.sending'), a.out_mode], [$t('eml.login'), a.stop_login ? 'suspend' : 'allow']];
</script>

<PageHead title={$t('email.title')} icon={Mail} />
{#if mode === 'list'}<nav class="bc">{$t('eml.list')}</nav>{:else}<nav class="bc" aria-label={$t('shell.breadcrumbs')}><button class="linkbtn" onclick={back}>{$t('eml.list')}</button> / {$t(mode === 'create' ? 'eml.create_title' : 'eml.manage_title')}</nav>{/if}

{#snippet usage()}<div class="use"><span><b>{isUnlimited(data?.max_accounts) ? '∞' : Math.max(0, data.max_accounts - boxes.length)}</b> {$t('eml.available')}</span><span><b>{boxes.length}</b> {$t('eml.used')}</span></div>{/snippet}
{#snippet hint(text)}{#if help}<small class="hint">{text}</small>{/if}{/snippet}
{#snippet storage(label)}
	<div class="lbl">{label}</div>{@render hint($t('eml.storage_help'))}
	<div class="q"><input type="radio" name="q" checked={!f.quota.unl} onchange={() => (f.quota.unl = false)} aria-label={label} />
		<input class="n" type="number" min="1" max={cap ? Math.floor(Math.max(cap, cur?.quota_mb ?? 0) / f.quota.unit) : 100000000} bind:value={f.quota.n} disabled={f.quota.unl} required aria-label={label} /><select bind:value={f.quota.unit} disabled={f.quota.unl} aria-label={$t('eml.unit')}><option value={1}>MB</option><option value={1024}>GB</option></select></div>
	<label class="rd"><input type="radio" name="q" checked={f.quota.unl} disabled={!!cap} onchange={() => (f.quota.unl = true)} /> {$t('common.unlimited')}</label>
	{#if cap}<small class="hint">{$t('eml.package_max', { n: cap })}</small>{/if}
{/snippet}
{#snippet plus(inline)}
	<div class="lbl">{$t('eml.plus')}</div>{@render hint($t('eml.plus_help'))}
	<div class:inline><label class="rd"><input type="radio" name="plus" value={true} bind:group={f.plus} /> {$t('eml.plus_on')}</label><label class="rd"><input type="radio" name="plus" value={false} bind:group={f.plus} /> {$t('eml.plus_off')}</label></div>
{/snippet}
{#snippet choice(name, label, opts, value, set, about)}
	<div class="lbl">{label}</div>{@render hint(about)}
	<div class="inline" role="radiogroup" aria-label={label}>{#each opts as o}<label class="rd"><input type="radio" {name} checked={value === o} onchange={() => set(o)} /> {$t('eml.' + o)}</label>{/each}</div>
{/snippet}
{#snippet head(title)}<h2 class="hh"><span>{title}</span><button type="button" class="hb" aria-pressed={help} onclick={() => (help = !help)}>{$t('eml.show_help')} <CircleHelp size={13} /></button></h2>{/snippet}
{#snippet foot(text, Icon)}
	<div class="ft"><label class="rd"><input type="checkbox" bind:checked={stay} /> {$t('eml.stay', { button: text })}</label><hr />
		<div class="fb"><button class="btn primary" disabled={busy}>{#if busy}<Loader2 size={14} class="spin" />{:else}<Icon size={14} />{/if} {text}</button><button type="button" class="linkbtn" onclick={back}><ArrowLeft size={13} /> {$t('dlv.back')}</button></div></div>
{/snippet}

{#if mode === 'create' && f}
	<p class="lead">{$t('eml.create_lead')}</p>
	<div class="two">
		<form class="pnl" onsubmit={add}>{@render head($t('eml.create_title'))}<div>
			{#if maxed}<div class="callout">{$t('eml.maxed', { n: data.max_accounts })}</div>{/if}
			{#if data.domains.length > 1}<label class="lbl first" for="edom">{$t('domains.domain')}</label><select id="edom" bind:value={f.domain}>{#each data.domains as d}<option>{d}</option>{/each}</select><p class="lk"><a href={u('/domains')}>{$t('eml.missing_domain')}</a></p>{/if}
			<label class="lbl" class:first={data.domains.length < 2} for="mail-local">{$t('login.username')}</label>{@render hint($t('eml.username_help'))}
			<div class="ig"><input id="mail-local" bind:value={f.local} placeholder={$t('eml.username_ph')} required maxlength="63" autocapitalize="off" spellcheck="false" pattern={EMAIL_LOCAL_PATTERN} data-err="errors.invalid_email_local" use:customValidity={f.local.includes('..') ? emailLocalProblem(f.local) : null} /><span class="dom">@{f.domain}</span></div>
			{#if data.domains.length < 2}<p class="lk"><a href={u('/domains')}>{$t('eml.missing_domain')}</a></p>{/if}
			<div class="lbl gap">{$t('common.password')}</div>
			<label class="rd"><input type="radio" name="how" value="now" bind:group={f.how} /> {$t('eml.pw_now')}</label>
			<label class="rd"><input type="radio" name="how" value="link" bind:group={f.how} /> {$t('eml.pw_link')}</label>
			<div class="pw">{#if f.how === 'now'}<PasswordBox id="mpw" bind:value={f.password} />{:else}<input type="email" bind:value={f.invite} required maxlength="254" placeholder={$t('eml.alt_ph')} aria-label={$t('eml.alt_ph')} /><small class="hint">{$t('eml.pw_link_help')}</small>{/if}</div>
		</div>
		<div class="oh"><b>{$t('eml.optional')}</b><button type="button" class="hb" onclick={() => { f.extra = !f.extra; if (!f.extra) { f.quota = size(cap || 1024); f.plus = f.welcome = true; } }}>{#if f.extra}<Trash2 size={13} /> {$t('eml.reset')}{:else}<Pencil size={13} /> {$t('eml.edit')}{/if}</button></div>
		<div class="ob">{#if f.extra}
			{@render storage($t('eml.storage_space'))}
			{@render plus(false)}
			<label class="rd b"><input type="checkbox" bind:checked={f.welcome} /> {$t('eml.welcome')}</label>
		{/if}</div>
		{@render foot($t('common.create'), Plus)}</form>
		<SideHelp help={[[$t('eml.q_quota'), $t('eml.storage_help')], [$t('eml.q_plus'), $t('eml.plus_help')]]}>
			{@render usage()}
			<section><h2>{$t('eml.missing_domain')}</h2><p>{$t('eml.missing_domain_text')}</p><ul><li><a href={u('/domains')}><Wrench size={13} /> {$t('dlv.go_domains')}</a></li></ul></section>
		</SideHelp>
	</div>
{:else if mode === 'manage' && cur?.system}
	<p class="lead">{$t('eml.manage_lead')}</p>
	<div class="two">
		<section class="pnl"><h2>{$t('eml.manage_title')}</h2><div>
			<div class="lbl first">{$t('eml.email_account')}</div><p>{cur.email}</p>
			<div class="lbl">{$t('eml.current_usage')}</div><p>{$fmt.bytes(cur.used_bytes)}</p>
			<div class="lbl">{$t('eml.system_what')}</div><p>{$t('eml.system_text')}</p>
			<p>{$t('eml.system_password')}</p>
		</div><div class="ft"><div class="fb"><span></span><button type="button" class="linkbtn" onclick={back}><ArrowLeft size={13} /> {$t('dlv.back')}</button></div></div></section>
		<SideHelp links={[{ to: '/email/default', text: $t('eml.go_default'), icon: Wrench }, { to: '/security', text: $t('eml.go_password'), icon: Pencil }]} />
	</div>
{:else if mode === 'manage' && f}
	<p class="lead">{$t('eml.manage_lead')}</p>
	<div class="two">
		<div>
			<form class="pnl" onsubmit={update}>{@render head($t('eml.manage_title'))}<div>
				<div class="lbl first">{$t('eml.email_account')}</div><p>{cur.email}</p>
				<button type="button" class="linkbtn" onclick={() => openTool({ action: 'webmail' })}><ExternalLink size={13} /> {$t('email.check_email')}</button>
				<h3>{$t('eml.security')}</h3><PasswordBox id="mpw2" label={$t('eml.new_password')} required={false} bind:value={f.password} />
				<h3>{$t('eml.storage_h')}</h3>
				<div class="lbl first">{$t('eml.current_usage')}</div><div>{$fmt.bytes(cur.used_bytes)} / {isUnlimited(cur.quota_mb) ? '∞' : $fmt.bytes(cur.quota_mb * MB) + ' / ' + Math.round(pct(cur)) + '%'}</div>
				{#if !isUnlimited(cur.quota_mb)}<div class="mt" class:full={pct(cur) >= 90}><i style="width:{Math.min(100, pct(cur))}%"></i></div>{/if}
				{@render storage($t('eml.allocated'))}
				<h3>{$t('eml.restrictions')}</h3>
				{@render choice('rin', $t('eml.receiving'), ['allow', 'suspend'], f.stop_in ? 'suspend' : 'allow', (v) => (f.stop_in = v === 'suspend'), $t('eml.receiving_help'))}
				{@render choice('rout', $t('eml.sending'), ['allow', 'suspend', 'hold'], f.out_mode, (v) => (f.out_mode = v), $t('eml.sending_help'))}
				{@render choice('rlog', $t('eml.login'), ['allow', 'suspend'], f.stop_login ? 'suspend' : 'allow', (v) => (f.stop_login = v === 'suspend'), $t('eml.login_help'))}
				<h3>{$t('eml.plus_title')}</h3>{@render plus(true)}
			</div>{@render foot($t('eml.update'), Pencil)}</form>
			<section class="pnl del"><h2>{$t('eml.delete_title')}</h2><div><p>{$t('eml.delete_text')}</p><button class="btn line" disabled={busy} onclick={() => drop([cur])}><Trash2 size={13} /> {$t('eml.delete_title')}</button></div></section>
		</div>
		<SideHelp links={[{ to: '/email/accounts?sort=-usage', text: $t('eml.free_storage'), icon: HardDrive }, { to: '/email/filters', text: $t('eml.go_filters'), icon: Filter }, { to: '/email/autoresponders', text: $t('eml.go_auto'), icon: Reply }]} help={[[$t('eml.q_hold'), $t('eml.sending_help')], [$t('eml.q_quota'), $t('eml.storage_help')], [$t('eml.q_plus'), $t('eml.plus_help')]]}>
			{#snippet after()}<section><h2>{$t('eml.configure')}</h2><ul><li><button class="linkbtn" onclick={() => (device = cur)}><Smartphone size={13} /> {$t('email.connect_devices')}</button></li><li><a href={u('/calendars')}><CalendarDays size={13} /> {$t('eml.go_cal')}</a></li></ul></section>{/snippet}
		</SideHelp>
	</div>
{:else}
	<div class="top"><p class="lead">{$t('eml.lead')}</p>{#if data}{@render usage()}{/if}</div>
	<ListBar {tbl} bind:search onreload={load}>
		<div class="fl"><b>{$t('eml.filter')}</b>{#each Object.keys(FILTERS) as k}<button aria-pressed={filter === k} onclick={() => (filter = k)}>{$t('eml.f_' + k)}</button>{/each}</div>
		{#snippet left()}<label class="pick"><input type="checkbox" checked={picked.length > 0 && picked.length === tbl.page.length} indeterminate={picked.length > 0 && picked.length < tbl.page.length} onchange={(e) => all(e.currentTarget.checked)} aria-label={$t('common.select_all')} /></label><button class="hb" disabled={!picked.length || busy} onclick={() => drop(boxes.filter((a) => picked.includes(a.id)))}><Trash2 size={13} /> {$t('common.delete')}</button>{/snippet}
		{#snippet right()}<button class="btn primary sm" disabled={!data || !data.domains.length} onclick={create}><Plus size={14} /> {$t('common.create')}</button>{/snippet}
	</ListBar>
	{#snippet sort(k, label)}<button onclick={() => tbl.toggle(k)} aria-label={label}>{label}{tbl.key === k ? (tbl.dir > 0 ? ' ▴' : ' ▾') : ''}</button>{/snippet}
	<div class="tw"><table class="lt z">
		<thead><tr><th class="c1"></th><th>{@render sort('email', $t('eml.account'))} @ {@render sort('domain', $t('domains.domain'))}</th><th>{@render sort('restr', $t('eml.restrictions'))}</th><th>{$t('eml.storage_col')} {@render sort('used', $t('eml.used'))} / {@render sort('alloc', $t('eml.alloc'))} / {@render sort('pct', '%')}</th><th><span class="sr-only">{$t('common.actions')}</span></th></tr></thead>
		<tbody>
			{#each data ? tbl.page : [] as a (a.id)}
				<tr>
					<td class="c1">{#if !a.system}<input type="checkbox" value={a.id} bind:group={picked} aria-label={$t('common.select_named', { name: a.email })} />{:else}<span class="nc"></span>{/if}<button class="ex" aria-expanded={!!open[a.id]} aria-label={$t('eml.details', { email: a.email })} onclick={() => (open[a.id] = !open[a.id])}><ChevronRight size={14} /></button></td>
					<td>{a.email}{#if a.system} <span class="tagb sy">{$t('eml.system')}</span>{/if}</td>
					<td>{#if stopped(a)}<CircleSlash size={14} color="#c9302c" />{:else}<Check size={14} color="#3c8d40" />{/if} {#if a.system}{$t('eml.unrestricted')}{:else}<button class="linkbtn" onclick={() => manage(a)}>{$t(stopped(a) ? 'eml.is_restricted' : 'eml.unrestricted')}</button>{/if}</td>
					<td>{$fmt.bytes(a.used_bytes)} / {isUnlimited(a.quota_mb) ? '∞' : $fmt.bytes(a.quota_mb * MB) + ' / ' + Math.round(pct(a)) + '%'}{#if !isUnlimited(a.quota_mb)}<div class="mt w" class:full={pct(a) >= 90}><i style="width:{Math.min(100, pct(a))}%"></i></div>{/if}</td>
					<td><div class="acts"><button class="btn line" onclick={() => openTool({ action: 'webmail' })} aria-label={$t('email.check_email_named', { email: a.email })}><ExternalLink size={13} /> {$t('email.check_email')}</button><button class="btn line" onclick={() => manage(a)} aria-label={$t('dlv.manage') + ': ' + a.email}><Wrench size={13} /> {$t('dlv.manage')}</button><button class="btn line" onclick={() => (device = a)} aria-label={$t('email.connect_devices') + ': ' + a.email}>{$t('email.connect_devices')}</button></div></td>
				</tr>
				{#if open[a.id]}<tr class="more"><td></td><td colspan="4"><dl>{#if a.system}<div><dt>{$t('eml.system_what')}</dt><dd>{$t('eml.system_text')}</dd></div>{:else}{#each rows(a) as [k, v]}<div><dt>{k}</dt><dd>{$t('eml.' + v)}</dd></div>{/each}<div><dt>{$t('eml.plus')}</dt><dd>{$t(a.plus_folders ? 'eml.plus_on' : 'eml.plus_off')}</dd></div><div><dt>{$t('eml.created_on')}</dt><dd>{$fmt.date(a.created_at)}</dd></div>{/if}</dl></td></tr>{/if}
			{:else}<tr><td colspan="5" class="empty">{#if data}<MailWarning size={15} /> {$t(boxes.length ? 'common.none' : 'email.none')}{:else}<Loader2 size={15} class="spin" />{/if}</td></tr>{/each}
		</tbody>
	</table></div>
{/if}

<Modal open={!!device} title={$t('email.client_settings')} width={600} onclose={() => (device = null)}>
	{#if device}
		{@const host = 'mail.' + (device.email.split('@')[1] ?? data.domains[0])}
		<table class="lt dv"><tbody>
			<tr><th scope="row">{$t('email.username')}</th><td>{device.email}</td></tr>
			<tr><th scope="row">{$t('common.password')}</th><td>{$t('eml.use_password')}</td></tr>
			<tr><th scope="row">{$t('email.incoming')}</th><td>{host}<br />IMAP 993 · POP3 995 (SSL/TLS)</td></tr>
			<tr><th scope="row">{$t('email.outgoing')}</th><td>{host}<br />SMTP 465 (SSL/TLS) · 587 (STARTTLS)</td></tr>
		</tbody></table><p>{$t('email.auth_required')}</p>
	{/if}
</Modal>

<style>
	.lead { font-size: 14px; }
	.top { display: flex; justify-content: space-between; gap: 20px; align-items: flex-start; }
	.use { display: flex; justify-content: space-between; gap: 30px; width: 266px; max-width: 100%; padding: 12px 34px; background: #f3f3f3; border: 1px solid #ddd; border-radius: 4px; font-size: 13.5px; margin-bottom: 20px; }
	.use b { font-size: 22px; font-weight: 400; }
	.lbl { display: block; font-weight: 600; font-size: 14px; margin: 26px 0 6px; }
	.lbl.first { margin-top: 0; }
	.lbl.gap { margin-top: 34px; }
	.pnl p { margin: 0 0 12px; font-size: 14px; }
	.lk { margin: 6px 0 0 !important; font-size: 13.5px !important; }
	.dom { border-left: 0 !important; border-right: 1px solid #ccc !important; border-radius: 0 4px 4px 0 !important; font-weight: 400 !important; max-width: 60%; overflow-wrap: anywhere; }
	.rd { display: flex; align-items: center; gap: 7px; font-size: 14px; line-height: 21px; }
	.rd.b { font-weight: 600; margin-top: 28px; }
	.inline { display: flex; flex-wrap: wrap; gap: 4px 20px; }
	.hint { display: block; font-size: 13px; color: var(--muted); margin: 2px 0 6px; }
	.pw { margin-top: 14px; }
	.q { display: flex; align-items: center; gap: 7px; }
	.q .n { width: 120px; height: 34px; border-radius: 4px 0 0 4px; }
	.q select { width: auto; margin-left: -8px; border-radius: 0 4px 4px 0; background-color: #eee; }
	.hh { display: flex; justify-content: space-between; align-items: center; }
	.hb { display: inline-flex; align-items: center; gap: 5px; height: 26px; padding: 0 8px; border: 1px solid #ccc; border-radius: 2px; background: #eee; box-shadow: 0 1px 3px rgb(0 0 0 / .25); font: inherit; font-size: 12.5px; font-weight: 400; letter-spacing: 0; text-transform: none; color: var(--text); cursor: pointer; }
	.hb:disabled { color: var(--muted); box-shadow: none; cursor: default; }
	.oh { display: flex; justify-content: space-between; align-items: center; padding: 4px 15px !important; border: solid #ddd; border-width: 1px 0; font-size: 14px; }
	.ob { min-height: 40px; padding: 0 29px 24px !important; }
	.ob:empty { padding: 0 !important; }
	.ft { background: #f3f3f3; border-top: 1px solid #ddd; }
	.ft hr { border: 0; border-top: 1px solid #ddd; margin: 10px 0; }
	.fb { display: flex; justify-content: space-between; align-items: center; }
	.fb .linkbtn, .pnl .linkbtn { display: inline-flex; gap: 4px; align-items: center; }
	.del { border-color: #d9734e; }
	.del h2 { border: 0; }
	.mt { height: 8px; border: 1px solid #bbb; border-radius: 4px; background: #eee; overflow: hidden; }
	.mt i { display: block; height: 100%; background: #428bca; }
	.mt.full i { background: #c9302c; }
	.mt.w { width: 200px; max-width: 100%; }
	.fl { display: flex; align-items: center; gap: 18px; font-size: 13px; padding: 8px 0 0 5px; }
	.fl button { background: none; border: 0; padding: 3px 5px; font: inherit; color: var(--link); cursor: pointer; border-radius: 4px; }
	.fl button[aria-pressed='true'] { background: #428bca; color: #fff; }
	.pick { display: inline-grid; place-items: center; width: 35px; height: 30px; border: 1px solid #ccc; background: #eee; margin-right: 18px; }
	.nc { display: inline-block; width: 13px; margin: 3px; }
	.sy { margin-left: 6px; }
	.sm { height: 30px; font-size: 13px; }
	.c1 { width: 62px; white-space: nowrap; padding-left: 12px !important; padding-right: 0 !important; }
	.ex { background: none; border: 0; color: var(--link); cursor: pointer; padding: 4px 8px; vertical-align: middle; }
	.ex[aria-expanded='true'] :global(svg) { transform: rotate(90deg); }
	.z tbody tr:nth-child(odd) td { background: #f1f1f1; }
	dl { margin: 0; display: flex; flex-wrap: wrap; gap: 10px 40px; font-size: 13px; }
	dt { font-weight: 600; }
	dd { margin: 0; }
	.dv th { border: 0; font-weight: 600; width: 32%; }
	:global(:root[data-theme='dark']) :is(.use, .ft, .hb, .pick, .z tbody tr:nth-child(odd) td, .q select) { background-color: var(--card-2); border-color: var(--border-strong); }
	:global(:root[data-theme='dark']) .oh { border-color: var(--border); }
</style>
