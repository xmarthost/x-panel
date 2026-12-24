<script>
	// Modify Account (and Change Contact Email with ?focus=email): username, password, owner,
	// plan and every limit of one account.
	import { onDestroy } from 'svelte';
	import { UserCog, Contact } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, showWarnings, errText, ok, ask, qs, asList } from '$lib/util.js';
	import { session, toast } from '$lib/stores.js';
	import { fromApi, toApi, showLimit } from '$lib/limits.js';
	import { waitJob } from '$lib/jobs.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import LimitInput from '$lib/components/LimitInput.svelte';
	import PasswordField from '$lib/components/PasswordField.svelte';
	const emailOnly = qs('focus') === 'email';
	// [API key, package field, label, unit, smallest value]
	const LIMITS = [['disk_mb', 'disk_mb', 'pkg.disk', 'MB', 1], ['bandwidth_mb', 'bandwidth_mb', 'pkg.bandwidth', 'MB', 1], ['max_ftp', 'max_ftp', 'pkg.ftp', '', 0], ['max_email', 'max_email', 'pkg.email', '', 0],
		['mail_quota_mb', 'mail_quota_mb', 'pkg.mail_quota', 'MB', 1], ['hourly_mail', 'hourly_mail', 'pkgf.hourly', '', 1], ['max_db', 'max_db', 'pkg.db', '', 0], ['max_subdomains', 'max_subdomains', 'pkg.subdomains', '', 0],
		['max_aliases', 'max_aliases', 'pkg.aliases', '', 0], ['max_addon_domains', 'max_domains', 'pkg.domains', '', 0]];
	let accounts = $state([]);
	let packages = $state([]);
	let resellers = $state([]);
	let sel = $state(qs('id') || '');
	let cur = $state(null);
	let f = $state({});
	let busy = $state(false);
	let renaming = $state(false);
	let pwOpen = $state(false);
	let alive = true;
	onDestroy(() => (alive = false));
	let isAdmin = $derived($session?.user?.role === 'admin');
	async function init() {
		try {
			let all = [], r;
			do { r = await api.page('/admin/accounts?limit=1000&offset=' + all.length); all = all.concat(r.data ?? []); } while (r.data?.length && all.length < (r.total ?? 0));
			accounts = all;
			resellers = all.filter((a) => a.role === 'reseller');
			packages = asList(await api.get('/admin/packages'));
			if (sel) await load();
		} catch (e) { showErr(e); }
	}
	init();
	// the values of the chosen plan; custom limits are the ones that differ
	let plan = $derived.by(() => {
		const p = packages.find((x) => x.id === Number(f.package_id));
		return Object.fromEntries(LIMITS.map(([k, pk]) => [k, p ? p[pk] : (cur?.package_limits?.[k] ?? -1)]));
	});
	let custom = $derived(f.lim ? LIMITS.filter(([k]) => toApi(f.lim[k]) !== norm(plan[k])).map(([k]) => k) : []);
	const norm = (v) => (v === null || v === undefined || v < 0 ? -1 : v);
	const toForm = (vals) => Object.fromEntries(LIMITS.map(([k, , , , min]) => [k, fromApi(norm(vals[k]), Math.max(min, 1))]));
	function usePlan() { f.lim = toForm(plan); }
	async function load() {
		cur = null; pwOpen = false;
		if (!sel) return;
		try {
			const c = await api.get('/admin/accounts/' + sel + '/modify');
			f = { package_id: c.package_id ?? '', owner_id: c.owner_id ?? '', shell: !c.overrides.shell_access ? 'none' : c.overrides.shell_jailed ? 'jailed' : 'normal', email: c.email, primary_domain: c.primary_domain,
				username: c.username, password: '', lim: toForm(c.effective) };
			cur = c;
		} catch (e) { showErr(e); }
	}
	async function save(e) {
		e.preventDefault();
		const body = { email: f.email, version: cur.version };
		const newName = (f.username ?? '').trim().toLowerCase();
		const rename = !emailOnly && cur.home && newName && newName !== cur.username;
		if (rename && !ask('adminx.confirm_rename', { old: cur.username, name: newName })) return;
		if (!emailOnly) {
			if (f.package_id !== '') body.package_id = Number(f.package_id);
			body.shell = f.shell;
			body.reset_overrides = true; // then only what differs from the plan is stored
			body.limits = {};
			for (const k of custom) {
				if (k === 'max_addon_domains' || k === 'max_subdomains') body[k] = toApi(f.lim[k]);
				else body.limits[k] = toApi(f.lim[k]);
			}
			if (f.primary_domain && f.primary_domain !== cur.primary_domain) body.primary_domain = f.primary_domain;
			if (isAdmin && f.owner_id !== '' && Number(f.owner_id) !== cur.owner_id) body.owner_id = Number(f.owner_id);
		}
		busy = true;
		try {
			const id = sel;
			showWarnings(await api.put('/admin/accounts/' + id + '/modify', body));
			if (!emailOnly && f.password) await api.post('/admin/accounts/' + id + '/password', { password: f.password });
			if (rename) {
				const r = await api.post('/admin/accounts/' + id + '/rename', { username: newName });
				renaming = true;
				const j = await waitJob(r.job_id, { alive: () => alive });
				renaming = false;
				if (j?.status === 'failed') toast($t('adminx.rename_failed', { error: errText({ code: String(j.error || 'internal_error').split(':')[0].trim() }) }), 'error', 12000);
				else if (j) { showWarnings({ warnings: (j.result?.warnings ?? []).map((code) => ({ code, detail: newName })) }); ok('adminx.renamed', { name: newName }); }
				accounts = accounts.map((a) => (j?.status === 'succeeded' && String(a.id) === id ? { ...a, username: newName } : a));
			} else ok('adminx.saved');
			await load();
		} catch (err) { renaming = false; showErr(err); }
		busy = false;
	}
</script>

<PageHead title={$t(emailOnly ? 'tools.change_contact_email' : 'tools.modify_account')} desc={$t(emailOnly ? 'adminx.contact_desc' : 'adminx.modify_desc')} icon={emailOnly ? Contact : UserCog}
	crumbs={{ label: $t('shell.breadcrumbs'), items: [{ href: '/', text: $t('nav.home') }, { href: '/accounts', text: $t('acc.title') }] }} />
<div class="card pad">
	<label class="field"><span>{$t('adminx.pick_account')}</span>
		<select bind:value={sel} onchange={load} disabled={busy}>
			<option value="">{$t('adminx.choose')}</option>
			{#each accounts as a}<option value={String(a.id)}>{a.username} ({a.primary_domain || a.role})</option>{/each}
		</select>
	</label>
</div>
{#if renaming}<div class="alert info" role="status">{$t('adminx.renaming')}</div>{/if}
{#if cur}
	<form onsubmit={save}>
		<section class="card pad">
			<h2>{$t(emailOnly ? 'adminx.contact_email' : 'adminx.sec_account')}</h2>
			<div class="g">
				{#if !emailOnly}
					<label class="field"><span>{$t('adminx.primary_domain')}</span>
						<select bind:value={f.primary_domain}>
							<option value={cur.primary_domain}>{cur.primary_domain}</option>
							{#each cur.addon_domains ?? [] as d}<option value={d}>{d}</option>{/each}
						</select>
						<small>{(cur.addon_domains ?? []).length ? $t('adminx.primary_hint', { old: cur.primary_domain }) : $t('adminx.primary_no_addon')}</small></label>
					<label class="field"><span>{$t('acc.username')}</span>
						<input bind:value={f.username} disabled={!cur.home} maxlength="16" autocomplete="off" autocapitalize="off" spellcheck="false" required />
						<small>{$t('adminx.username_hint')}</small></label>
				{/if}
				<label class="field"><span>{$t('adminx.contact_email')}</span><input type="email" bind:value={f.email} maxlength="254" /></label>
				{#if !emailOnly}
					<label class="field"><span>{$t('adminx.owner')}</span>
						{#if isAdmin}<select bind:value={f.owner_id}>
							<option value={$session?.user?.id}>{$session?.user?.username}</option>
							{#each resellers.filter((r) => String(r.id) !== sel) as r}<option value={r.id}>{r.username}</option>{/each}
						</select>{:else}<input value={$session?.user?.username} disabled /><small>{$t('adminx.owner_admin_only')}</small>{/if}</label>
				{/if}
			</div>
			{#if !emailOnly}
				<label class="field"><span>{$t('adminx.shell')}</span><select bind:value={f.shell}>{#each ['normal', 'jailed', 'none'] as x}<option value={x}>{$t('shellx.' + x)}</option>{/each}</select></label>
				<p class="muted small">{$t('adminx.shell_hint')}</p>
			{/if}
		</section>
		{#if !emailOnly}
			<section class="card pad">
				<h2>{$t('adminx.sec_limits')}</h2>
				<div class="g"><label class="field"><span>{$t('adminx.package')}</span>
					<select bind:value={f.package_id} onchange={() => queueMicrotask(usePlan)}>
						{#each packages as p}<option value={p.id}>{p.name}</option>{/each}
					</select><small>{$t('adminx.package_hint')}</small></label></div>
				<p class="small">{#if custom.length}<span class="badge amber">{$t('adminx.custom_n', { n: custom.length })}</span> <button type="button" class="linkbtn" onclick={usePlan}>{$t('adminx.reset_overrides')}</button>{:else}<span class="badge green">{$t('adminx.as_package')}</span>{/if}</p>
				<div class="g">
					{#each LIMITS as [k, , label, unit, min] (k)}
						<LimitInput id={'lim-' + k} label={$t(label)} {unit} {min} bind:value={f.lim[k]} allowUnlimited={isAdmin || k === 'max_subdomains' || k === 'max_addon_domains' || norm(plan[k]) < 0}
							help={custom.includes(k) ? $t('adminx.custom_was', { v: showLimit(norm(plan[k]), unit) }) : ''} />
					{/each}
				</div>
			</section>
			<section class="card pad">
				<h2>{$t('adminx.sec_password')}</h2>
				<p class="muted small">{$t('adminx.password_hint')}</p>
				{#if pwOpen}<div class="pw"><PasswordField bind:value={f.password} id="mod-pw" /></div>{/if}
				<button type="button" class="btn sm" onclick={() => { pwOpen = !pwOpen; f.password = ''; }}>{$t(pwOpen ? 'common.cancel' : 'acc.a_password')}</button>
			</section>
		{/if}
		<button class="btn primary" type="submit" disabled={busy}>{$t('adminx.save')}</button>
	</form>
{/if}

<style>
	.pad { padding: 16px 18px; margin-bottom: 16px; }
	h2 { margin: 0 0 12px; font-size: 16px; }
	.g { display: grid; grid-template-columns: repeat(auto-fill, minmax(270px, 1fr)); gap: 4px 24px; align-items: start; }
	.chk { display: inline-flex; gap: 7px; align-items: center; }
	.pw { max-width: 420px; }
</style>
