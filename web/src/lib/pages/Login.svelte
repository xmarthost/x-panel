<script>
	import { bare, enter, loginNotice, setSessionBase, toLogin } from '$lib/nav.js';
	import { brandOf, ADMIN_SUFFIX } from '$lib/brand.js';
	import { onMount } from 'svelte';
	import { page } from '$app/state';
	import { ShieldCheck, Loader2, UserRound, Lock, CircleAlert, CircleCheck, Info } from '@lucide/svelte';
	import { api, setCSRF } from '$lib/api.js';
	import { loadSession, meta, loadWebbox, openInbox } from '$lib/stores.js';
	import { t, te, languages, locale, setLocale } from '$lib/i18n/index.js';
	import { errText } from '$lib/util.js';
	import Logo from '$lib/components/Logo.svelte';
	import { digitsOnly } from '$lib/a11y.js';
	import { goto as kitGoto } from '$app/navigation';
	import PasswordBox from '$lib/components/PasswordBox.svelte';

	let { realm } = $props();
	const focusNow = (node) => { setTimeout(() => node.focus(), 0); };
	let username = $state('');
	let password = $state('');
	let totp = $state('');
	let needTotp = $state(false);
	let questions = $state([]), answers = $state([]); // asked at an address that is not known yet
	let busy = $state(false);
	let passed = $state(false); // signed in, the panel is about to open
	let error = $state(null); // ApiError; rendered through $te so it follows the language switch
	// R2-UX-06: link to the other panel (2083 <-> 2087), built from /meta.ports
	let otherPanel = $derived.by(() => {
		const p = $meta?.ports;
		if (!p || typeof location === 'undefined') return '';
		const port = realm === 'admin' ? p.user : p.admin;
		return port && realm !== 'webmail' ? `${location.protocol}//${location.hostname}:${port}/login` : '';
	});

	// Reset Password (/login/reset) and choosing a password with a mailed link (/login/set/<token>)
	let path = $derived(bare(page.url.pathname));
	let token = $derived(path.match(/^\/login\/set\/([a-f0-9]+)$/)?.[1] ?? '');
	let view = $derived(token ? 'set' : path === '/login/reset' && realm !== 'admin' ? 'reset' : 'login');
	let link = $state(null); // { name, mailbox } of the link
	let done = $state(false);
	let once = false; // opened from the user panel: always the webmail page
	$effect(() => {
		if (!token) return;
		link = null; done = false; error = null;
		api.post('/auth/password-link', { token }, { noRedirect: true }).then((r) => (link = r), (e) => (error = e));
	});
	function show(to) { error = null; done = false; password = ''; kitGoto(to); }
	async function reset(e) {
		e.preventDefault(); error = null; busy = true;
		try { await api.post('/auth/reset', { username }, { noRedirect: true }); done = true; } catch (err) { error = err; }
		busy = false;
	}
	async function choose(e) {
		e.preventDefault(); error = null; busy = true;
		try { await api.post('/auth/password-link/set', { token, password }, { noRedirect: true }); done = true; password = ''; } catch (err) { error = err; }
		busy = false;
	}

	// logins through an external provider come back with a ticket, or with an error
	let ext = $state(''), extWho = $state(null);
	async function external(x = {}) {
		busy = true; error = null;
		try {
			const res = await api.post('/auth/ext/finish', { ticket: ext, ...x }, { noRedirect: true });
			if (res.link_required) extWho = res;
			else if (res.totp_required) needTotp = true;
			else if (res.questions) { questions = res.questions; answers = questions.map(() => ''); }
			else return await finish(res);
		} catch (err) { error = err; passed = false; if (err?.code === 'ext_expired') { ext = ''; needTotp = false; questions = []; } }
		busy = false;
	}
	const EXT_ERRORS = ['ext_provider_off', 'ext_provider_failed', 'ext_refused', 'ext_expired', 'rate_limited'];

	async function finish(res) {
		setCSRF(res.csrf);
		setSessionBase(res.session_path);
		error = null; $loginNotice = ''; passed = true;
		await new Promise((r) => setTimeout(r, 600)); // long enough to read the message: loading the session opens the panel
		await loadSession();
		if (realm === 'webmail' && (await loadWebbox().catch(() => null))?.open_inbox && !once) { try { return await openInbox(); } catch { /* the page itself still opens */ } }
		enter(page.url.searchParams.get('next'));
	}

	onMount(async () => {
		const qp = page.url.searchParams, bad = qp.get('ext_error');
		if (bad) { error = { code: EXT_ERRORS.includes(bad) ? bad : 'ext_provider_failed' }; kitGoto('/login', { replaceState: true }); }
		if (qp.get('ext')) { ext = qp.get('ext'); kitGoto('/login', { replaceState: true }); return external(); }
		const m = bare(page.url.pathname).match(/^\/login\/once\/([a-f0-9]+)$/);
		if (m) {
			busy = once = true;
			try { await finish(await api.post('/auth/once', { token: m[1] })); }
			catch (e) { error = e; busy = passed = false; toLogin(); }
		}
	});

	async function submit(e) {
		e.preventDefault();
		if (ext && !extWho) return external({ totp: needTotp ? totp : undefined, answers: questions.length ? answers : undefined });
		error = null; $loginNotice = '';
		busy = true;
		try {
			const res = await api.post('/auth/login', { username, password, totp: needTotp ? totp : undefined, answers: questions.length ? answers : undefined, ext: extWho ? ext : undefined }, { noRedirect: true });
			if (res.totp_required) { needTotp = true; busy = false; return; }
			if (res.questions) { questions = res.questions; answers = questions.map(() => ''); busy = false; return; }
			await finish(res);
		} catch (err) {
			error = err; passed = false;
		}
		busy = false;
	}
</script>

<div class="wrap" class:admin={realm === 'admin'}>
	<div class="slot">
		{#if passed}<div class="note ok" role="status"><CircleCheck size={27} strokeWidth={1.75} /><div>{$t('login.passed')}</div></div>
		{:else if error}<div class="note bad" role="alert"><CircleAlert size={27} strokeWidth={1.75} /><div>{view === 'login' ? $te(error.code) : errText(error)}
			{#if error.code === 'wrong_panel' && otherPanel}<div><a href={otherPanel}>{$t('login.open_other_panel')}</a></div>{/if}</div></div>
		{:else if $loginNotice && view === 'login'}<div class="note" role="status"><Info size={27} strokeWidth={1.75} /><div>{$t('login.' + $loginNotice)}</div></div>{/if}
	</div>
	<main class:passed inert={passed}>
		<div class="logo">{#if realm === 'webmail'}<b class="wmn">Webmail</b>{:else}<Logo suffix={realm === 'admin' ? ADMIN_SUFFIX : ''} size={44} light={realm === 'admin'} />{/if}</div>
		{#if view === 'reset'}
			<form onsubmit={reset} aria-label={$t('login.reset')}>
				{#if done}<div class="msg" role="status"><CircleAlert size={18} /><div>{$t('login.reset_sent')}</div></div>
				{:else}
					<p class="say">{$t('login.reset_text')}</p>
					<label for="reset-user">{$t('login.username')}</label>
					<div class="inp"><UserRound size={16} fill="currentColor" /><input id="reset-user" bind:value={username} placeholder={$t(realm === 'webmail' ? 'wm.login_ph' : 'login.username_ph')} autocomplete="username" required maxlength="254" autocapitalize="off" spellcheck="false" use:focusNow /></div>
					<button class="go" disabled={busy}>{#if busy}<Loader2 size={16} class="spin" />{/if} {$t('login.reset')}</button>
				{/if}
			</form>
			<button type="button" class="rl" onclick={() => show('/login')}>{$t('login.back')}</button>
		{:else if view === 'set'}
			<form onsubmit={choose} aria-label={$t('login.set_title')}>
				{#if done}<div class="msg" role="status"><ShieldCheck size={18} /><div>{$t(link?.mailbox ? 'login.set_done_mail' : 'login.set_done', { name: link?.name })}</div></div>
				{:else if link}
					<p class="say">{$t('login.set_text', { name: link.name })}</p>
					<div class="np"><PasswordBox id="set-pw" label={$t('login.new_password')} bind:value={password} /></div>
					<button class="go" disabled={busy}>{#if busy}<Loader2 size={16} class="spin" />{/if} {$t('login.set_title')}</button>
				{/if}
			</form>
			{#if !link?.mailbox}<button type="button" class="rl" onclick={() => show('/login')}>{$t('login.back')}</button>{/if}
		{:else}
		<form onsubmit={submit} aria-label={$t('login.submit')}>
			{#if extWho && !needTotp && !questions.length}<div class="msg"><ShieldCheck size={18} /><div>{$t('ext.link_login', { provider: extWho.provider, name: extWho.name })} <button type="button" class="il" onclick={() => { ext = ''; extWho = null; }}>{$t('common.cancel')}</button></div></div>{/if}
			{#if questions.length}
				<div class="msg"><ShieldCheck size={18} /><div>{$t('sq.login')}</div></div>
				{#each questions as q, i}<label for="login-q{i}">{q}</label>
					<div class="inp"><ShieldCheck size={16} /><input id="login-q{i}" bind:value={answers[i]} autocomplete="off" required maxlength="200" /></div>{/each}
			{:else if !needTotp}
				<label for="login-user">{$t(realm === 'webmail' ? 'aut.email' : 'login.username')}</label>
				<div class="inp"><UserRound size={16} fill="currentColor" /><input id="login-user" bind:value={username} placeholder={$t(realm === 'webmail' ? 'wm.login_ph' : 'login.username_ph')} autocomplete={$meta?.login_autocomplete === false ? 'off' : 'username'} required autocapitalize="off" spellcheck="false" aria-invalid={error ? 'true' : undefined} use:focusNow /></div>
				<label for="login-pw">{$t('login.password')}</label>
				<div class="inp"><Lock size={16} /><input id="login-pw" type="password" bind:value={password} placeholder={$t('login.password_ph')} autocomplete={$meta?.login_autocomplete === false ? 'off' : 'current-password'} required /></div>
			{:else}
				<div class="msg"><ShieldCheck size={18} /><div>{$t('login.totp_prompt')}</div></div>
				<label for="login-code">{$t('login.totp_code')}</label>
				<div class="inp"><ShieldCheck size={16} /><input id="login-code" bind:value={totp} inputmode="numeric" autocomplete="one-time-code" use:digitsOnly maxlength="12" pattern={'[0-9]{6}'} data-err="val.totp" required use:focusNow /></div>
			{/if}
			<button class="go" disabled={busy}>{#if busy}<Loader2 size={16} class="spin" />{/if} {$t('login.submit')}</button>
		</form>
		{#if !needTotp && !questions.length && !ext && $meta?.external?.length}<div class="ex"><span>{$t('ext.or')}</span>
			{#each $meta.external as p (p.id)}<a class="go alt" href="/api/v1/auth/ext/{p.id}/start" rel="external" data-sveltekit-reload>{$t('ext.via', { name: p.name })}</a>{/each}</div>{/if}
		{#if realm !== 'admin' && !needTotp && !questions.length && $meta?.reset_password !== false}<button type="button" class="rl" onclick={() => show('/login/reset')}>{$t('login.reset')}</button>{/if}
		{/if}
	</main>
	<ul class="langs" aria-label={$t('prefs.language')}>{#each languages as l}<li><button type="button" lang={l.code} aria-current={$locale === l.code ? 'true' : undefined} onclick={() => setLocale(l.code)}>{l.name}</button></li>{/each}</ul>
	<footer><Logo word={false} size={22} /><div>{brandOf(realm)} {$meta?.version ?? ''} · Apache-2.0</div><div>{$meta?.hostname ?? ''}</div></footer>
</div>

<style>
	.wrap { --fg: #2d3a4a; min-height: 100vh; display: flex; flex-direction: column; align-items: center; padding: 60px 16px 40px; background: #efefef; color: var(--fg); font-size: 13px; }
	.wrap.admin { --fg: #fff; background: #2d3a4a; }
	.slot { width: 100%; max-width: 365px; min-height: 74px; margin-bottom: 24px; }
	.note { display: flex; gap: 12px; align-items: center; min-height: 50px; padding: 8px 12px; border-radius: 4px; background: #009cde; color: #fff; font-size: 13px; line-height: 18px; }
	.note.ok { background: #67ba5b; } .note.bad { background: #d35351; }
	.note :global(svg) { flex: none; } .note a { color: #fff; text-decoration: underline; }
	main { width: 100%; max-width: 286px; transition: opacity 0.2s; }
	main.passed form { opacity: 0.5; }
	.wmn { font-size: 40px; font-style: italic; }
	.logo { display: flex; justify-content: center; margin-bottom: 36px; }
	.wrap:not(.admin) .logo { --text: #2d3a4a; }
	label { display: block; font-weight: 600; margin: 0 0 7px 4px; letter-spacing: 0.02em; }
	.inp { position: relative; margin-bottom: 30px; color: #8d9aa5; }
	.inp :global(svg) { position: absolute; left: 10px; top: 10px; }
	.inp input { width: 100%; height: 36px; padding: 0 10px 0 41px; background: #fff; color: #333; border: 2px solid #bdbdbd; border-radius: 4px; font: inherit; }
	.inp input::placeholder { color: #6b6b6b; }
	.inp input:focus { border-color: #2a78b3; outline: 2px solid color-mix(in srgb, #2a78b3 45%, transparent); }
	.rl { display: block; margin: 18px auto 0; background: none; border: 0; color: #1f5f90; font: inherit; cursor: pointer; }
	.rl:hover { text-decoration: underline; }
	.say { margin: 0 0 20px 4px; line-height: 1.5; }
	.np { color: #333; margin-bottom: 14px; }
	.go { width: 100%; height: 34px; display: flex; gap: 6px; align-items: center; justify-content: center; border: 1px solid #1f5f90; border-radius: 3px; background: #2a78b3; color: #fff; font: inherit; font-weight: 600; cursor: pointer; }
	.go:hover { background: #236899; }
	.ex { display: grid; gap: 8px; margin-top: 18px; text-align: center; } .go.alt { background: #fff; color: #1f5f90; text-decoration: none; } .go.alt:hover { background: #e8f1f8; }
	.il { background: none; border: 0; padding: 0; color: #1f5f90; font: inherit; text-decoration: underline; cursor: pointer; }
	.go:disabled { opacity: 0.7; cursor: default; }
	.msg { display: flex; gap: 10px; align-items: flex-start; background: #fff; color: #333; border-left: 4px solid #2a78b3; padding: 10px 12px; margin-bottom: 22px; border-radius: 2px; }
	.msg :global(svg) { flex: none; color: #2a78b3; }
	.langs { list-style: none; display: flex; flex-wrap: wrap; justify-content: center; gap: 8px 38px; margin: 62px 0 0; padding: 0; }
	.langs button { background: none; border: 0; color: var(--fg); font: inherit; font-size: 12.5px; cursor: pointer; padding: 4px; }
	.langs button:hover, .langs button[aria-current] { text-decoration: underline; }
	footer { margin-top: 70px; display: grid; gap: 4px; justify-items: center; font-size: 11px; text-align: center; }
	@media (max-height: 700px) { .wrap { padding-top: 16px; } .slot { margin-bottom: 12px; } .langs, footer { margin-top: 34px; } }
</style>
