<script>
	// Add or edit a user of the User Manager.
	import { Info, Mail, HardDrive, ArrowLeftRight } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { u, goto } from '$lib/nav.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok, showWarnings } from '$lib/util.js';
	import { isUnlimited } from '$lib/limits.js';
	import { relPathProblem, EMAIL_LOCAL_PATTERN } from '$lib/validate.js';
	import { customValidity } from '$lib/a11y.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import PasswordPair from '$lib/components/PasswordPair.svelte';
	import Switch from '$lib/components/Switch.svelte';
	let { params = {} } = $props();
	const login = $derived(params.login ? decodeURIComponent(params.login) : '');
	const blank = (domain = '') => ({ local: '', domain, full: '', contact: '', how: 'set', pw: '', mail: false, mq: { unl: false, mb: 1024 }, ftp: false, fq: { unl: true, mb: 2000 }, fdir: '', disk: false, ddir: '', ro: false, tf: false, td: false });
	let f = $state(blank()), old = $state(null), domains = $state([]), feat = $state(null), busy = $state('');
	const lim = (q) => (isUnlimited(q) ? { unl: true, mb: 1024 } : { unl: false, mb: q });
	async function load() {
		try {
			const [m, l] = await Promise.all([api.get('/user/user-manager'), api.get('/user/domains')]);
			domains = l.filter((x) => x.kind !== 'alias').map((x) => x.name); f.domain ||= domains[0] ?? '';
			if (login) {
				const x = m.users.find((y) => y.login === login && !y.main);
				if (!x) { showErr({ code: 'not_found' }); goto('/user-manager'); return; }
				old = x; f = { ...blank(), full: x.full_name, contact: x.contact, mail: !!x.mail, ftp: !!x.ftp, disk: !!x.webdisk, tf: !!x.ftp, td: !!x.webdisk, fdir: x.ftp?.dir ?? '', ddir: x.webdisk?.dir ?? '', ro: !!x.webdisk?.readonly };
				if (x.mail) f.mq = lim(x.mail.quota_mb); if (x.ftp) f.fq = lim(x.ftp.quota_mb);
			}
			feat = m; const top = m.mail_quota_mb; // the package may allow less than 1024 MB
			if (!old?.mail) { if (top > 0 && top < 1024) f.mq.mb = top; }
		} catch (e) { showErr(e); }
	}
	load();
	const name = $derived(login || (f.local.trim() ? f.local.trim().toLowerCase() + '@' + f.domain : ''));
	const dir = $derived(login ? 'public_html/' + login.split('@')[0] : f.local.trim() ? f.domain + '/' + f.local.trim().toLowerCase() : '');
	$effect(() => { if (!f.tf) f.fdir = dir; if (!f.td) f.ddir = dir; });
	const bad = (v) => (v ? relPathProblem(v, { allowHome: true }) : null);
	const adds = $derived(!!old && (f.mail && !old.mail || f.ftp && !old.ftp || f.disk && !old.webdisk));
	const clean = (v) => v.trim().replace(/^\/+/, '');
	async function save(e) {
		e.preventDefault(); const more = e.submitter?.value === 'more'; busy = more ? 'more' : 'one';
		const mb = (q) => (q.unl ? -1 : Number(q.mb));
		const body = { full_name: f.full, contact: f.contact.trim(), mail: f.mail ? { quota_mb: mb(f.mq) } : null, ftp: f.ftp ? { quota_mb: mb(f.fq), dir: clean(f.fdir) } : null, webdisk: f.disk ? { dir: clean(f.ddir), readonly: f.ro } : null };
		if (login || f.how === 'set') body.password = f.pw; else body.invite = true;
		try {
			if (login) { await api.put('/user/user-manager/' + encodeURIComponent(login), body); ok('um.saved', { login }); }
			else { const r = await api.post('/user/user-manager', { ...body, local: f.local.trim(), domain: f.domain }); ok('um.created', { login: r.login }); showWarnings(r); }
			if (more) { const mb0 = feat.mail_quota_mb; f = blank(f.domain); if (mb0 > 0 && mb0 < 1024) f.mq.mb = mb0; document.getElementById('uf')?.focus(); } else goto('/user-manager');
		} catch (err) { showErr(err); }
		busy = '';
	}
</script>

{#snippet quota(o, id)}<div class="q"><b>{$t('ftp.quota')}</b><label><input type="radio" name={id} checked={!o.unl} onchange={() => (o.unl = false)} aria-label="MB" /> <input type="number" min="1" max="1000000000" bind:value={o.mb} onfocus={() => (o.unl = false)} required={!o.unl} aria-label={$t('ftp.quota')} /> MB</label><label><input type="radio" name={id} checked={o.unl} onchange={() => (o.unl = true)} /> {$t('common.unlimited')}</label></div>{/snippet}
{#snippet card(id, Icon, key, enabled, body)}<section class="sc" class:on={f[key]}><h3><Icon size={28} strokeWidth={1.6} /> {$t('um.s_' + id)}</h3><p>{$t('um.d_' + id)}</p><div class="sw"><Switch on={f[key]} disabled={!enabled} label={$t('um.s_' + id)} onchange={(v) => (f[key] = v)} /> {$t(!enabled ? 'um.not_here' : f[key] ? 'common.enabled' : 'common.disabled')}</div>{#if f[key]}{@render body()}{/if}</section>{/snippet}
{#snippet mail()}{@render quota(f.mq, 'mq')}{/snippet}
{#snippet folder(id, key, flag)}<label class="hd" for={id}><b>{$t('um.home_dir')}</b></label><div class="ig"><span>~/</span><input {id} bind:value={f[key]} oninput={() => (f[flag] = true)} use:customValidity={bad(f[key])} autocapitalize="off" spellcheck="false" /></div>{#if bad(f[key])}<small class="field-err">{$t(bad(f[key]))}</small>{/if}{/snippet}
{#snippet ftp()}{@render quota(f.fq, 'fq')}{@render folder('fd', 'fdir', 'tf')}{/snippet}
{#snippet disk()}{@render folder('dd', 'ddir', 'td')}<div class="q"><b>{$t('um.perms')}</b><label><input type="radio" name="ro" checked={!f.ro} onchange={() => (f.ro = false)} /> {$t('um.rw')}</label><label><input type="radio" name="ro" checked={f.ro} onchange={() => (f.ro = true)} /> {$t('um.ro')}</label></div>{/snippet}

<PageHead title={login ? $t('um.edit') : $t('um.add')} crumbs={{ label: $t('shell.breadcrumbs'), items: [{ href: '/user-manager', text: $t('tools.user_manager') }] }} crumbsBelow={false} />
<div class="cl">
	<p>{$t(login ? 'um.edit_text' : 'um.add_text')}</p>
	{#if feat}<form onsubmit={save}>
		{#if !login}<div class="note"><span><Info size={16} /></span><div>{$t('um.note')}</div></div>{/if}
		<h2>{$t('um.basic')}</h2>
		<label for="uf"><b>{$t('um.full')}</b></label><input id="uf" class="w gap" maxlength="100" bind:value={f.full} autocomplete="off" />
		{#if login}<div><b>{$t('common.username')}</b></div><p>{login}</p>
		{:else}<label for="ul"><b>{$t('common.username')} <i>*</i></b></label><div class="ig w" style="margin-bottom:22px"><input id="ul" bind:value={f.local} required maxlength="32" pattern={EMAIL_LOCAL_PATTERN} data-err="errors.invalid_email_local" autocapitalize="off" autocomplete="off" spellcheck="false" /><span class="at">@{f.domain}</span></div>
			<label for="ud"><b>{$t('domains.domain')}</b></label><select id="ud" class="w" bind:value={f.domain}>{#each domains as x}<option>{x}</option>{/each}</select>{/if}
		<label for="uc"><b>{$t('um.contact')}{#if !login && f.how === 'mail'} <i>*</i>{/if}</b></label><input id="uc" class="w" type="email" maxlength="254" bind:value={f.contact} required={!login && f.how === 'mail'} /><small>{$t('um.contact_help')}</small>
		<h2>{$t('um.security')}</h2>
		{#if login}{#if adds}<div class="callout">{$t('um.needs_pw')}</div>{:else}<p>{$t('um.keep_pw')}</p>{/if}<PasswordPair bind:value={f.pw} id="ep" optional={!adds} />
		{:else}<label class="ck"><input type="radio" name="how" checked={f.how === 'mail'} onchange={() => (f.how = 'mail')} /> {$t('um.how_mail')}</label><label class="ck"><input type="radio" name="how" checked={f.how === 'set'} onchange={() => (f.how = 'set')} /> {$t('um.how_set')}</label>
			{#if f.how === 'set'}<div class="pw"><PasswordPair bind:value={f.pw} id="np" /></div>{/if}{/if}
		<h2>{$t('um.services')}</h2>
		<div class="cards">{@render card('mail', Mail, 'mail', feat.mail, mail)}{@render card('ftp', ArrowLeftRight, 'ftp', feat.ftp, ftp)}{@render card('webdisk', HardDrive, 'disk', feat.webdisk, disk)}</div>
		<div class="go">{#if login}<button class="btn primary sh" disabled={!!busy} aria-busy={busy === 'one'}>{$t('common.save')}</button>{:else}<button class="btn primary sh" disabled={!!busy} aria-busy={busy === 'one'}>{$t('common.create')}</button><button class="btn sh" value="more" disabled={!!busy} aria-busy={busy === 'more'}>{$t('um.create_more')}</button>{/if}<a href={u('/user-manager')}>{$t('common.cancel')}</a></div>
	</form>{:else}<p>{$t('common.loading')}</p>{/if}
</div>

<style>
	small { display: block; color: var(--muted); margin: 6px 0 0; } i { color: var(--red); font-style: normal; } .ck { margin: 0 0 9px !important; } .pw { margin-top: 18px; }
	.cards { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 20px; margin-top: 14px; align-items: start; }
	.sc { border: 1px solid #ddd; border-radius: 4px; padding: 16px; background: var(--card); } .sc.on { border-color: #0d76bd; } h3 { display: flex; gap: 10px; align-items: center; margin: 0 0 10px !important; font-size: 20px !important; color: #777; } .on h3 { color: #0d76bd; }
	.sw { display: flex; gap: 10px; align-items: center; } .q { margin-top: 16px; } .q label { display: flex; gap: 6px; align-items: center; margin: 8px 0; } .q input[type='number'] { width: 110px; height: 32px; } .hd { display: block; margin: 16px 0 5px; }
	.go { display: flex; gap: 14px; align-items: center; margin-top: 28px; } @media (max-width: 900px) { .cards { grid-template-columns: minmax(0, 1fr); } }
</style>
