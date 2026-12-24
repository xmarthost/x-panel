<script>
	// Account Preferences: contact data, notices, screen messages, language, theme and password on one page.
	import { Eye, EyeOff } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { session, loadSession, applyTheme } from '$lib/stores.js';
	import { t, languages, locale } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	import { TOAST_PLACES } from '$lib/prefs.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import NoticeBoxes from '$lib/components/NoticeBoxes.svelte';
	import PasswordBox from '$lib/components/PasswordBox.svelte';
	let d = $state(null), f = $state({}), on = $state({}), busy = $state(''), seen = $state({});
	let lang = $state($locale), theme = $state($session?.user?.theme || 'light'), cur = $state(''), pw = $state('');
	function take(r) { d = r; f = { email: r.email, email2: r.email2, pw: '', push: '', toast: r.toast }; on = { ...r.notices }; }
	api.get('/user/contact').then(take).catch(showErr);
	const moved = $derived(!!d && (f.email.trim() !== d.email || f.email2.trim() !== d.email2));
	async function run(what, fn, msg) { busy = what; try { await fn(); ok(msg); } catch (e) { showErr(e); } busy = ''; }
	// every card saves only its own part; what is typed in the others stays
	const put = (what, body, msg = 'cinf.saved') => (e) => { e.preventDefault(); run(what, async () => { const keep = { ...f }, boxes = { ...on }; take(await api.put('/user/contact', body())); if (what !== 'mail') f = { ...f, email: keep.email, email2: keep.email2, pw: keep.pw }; if (what !== 'on') on = boxes; await loadSession(); }, msg); };
	const look = (e) => { e.preventDefault(); run('look', async () => { await api.put('/account/preferences', { lang, theme }); localStorage.setItem('xp_lang', lang); applyTheme(theme); await loadSession(); }, 'prefs.saved'); };
	const password = (e) => { e.preventDefault(); run('pw', async () => { await api.post('/account/password', { current: cur, new: pw }); cur = pw = ''; }, 'security.password_changed'); };
</script>

{#snippet eye(id, label, obj, key, attrs = {})}
	<label for={id}>{label}</label>
	<div class="ig"><input {id} type={seen[id] ? 'text' : 'password'} value={obj[key]} oninput={(e) => (obj[key] = e.currentTarget.value)} {...attrs} /><button type="button" aria-label={$t(seen[id] ? 'common.hide_password' : 'common.show_password')} aria-pressed={!!seen[id]} onclick={() => (seen[id] = !seen[id])}>{#if seen[id]}<Eye size={16} />{:else}<EyeOff size={16} />{/if}</button></div>
{/snippet}
{#snippet save(what, text, off = false)}<button class="btn primary sh" disabled={!!busy || off} aria-busy={busy === what}>{text}</button>{/snippet}

<PageHead title={$t('tools.account_prefs')} desc={$t('apr.text')} />
{#if d}<div class="ap">
	<div>
		<form class="pc" onsubmit={put('mail', () => ({ email: f.email.trim(), email2: f.email2.trim(), password: f.pw }))}><h2>{$t('tools.contact_info')}</h2>
			<p>{$t('cinf.email_text')}</p>
			<label for="a1">{$t('apr.first')} <i>*</i></label><input id="a1" type="email" required maxlength="254" bind:value={f.email} />
			<label for="a2">{$t('apr.second')}</label><input id="a2" type="email" maxlength="254" bind:value={f.email2} />
			{@render eye('a3', $t('cinf.password'), f, 'pw', { autocomplete: 'current-password', disabled: !moved, required: moved })}
			<footer>{@render save('mail', $t('apr.save'), !moved)}<button type="button" class="linkbtn" onclick={() => (f = { ...f, email: d.email, email2: d.email2, pw: '' })}>{$t('common.cancel')}</button></footer></form>
		<form class="pc" onsubmit={put('on', () => ({ notices: on }))}><h2>{$t('cinf.prefs')}</h2>
			<p>{$t('cinf.when')}</p><NoticeBoxes bind:value={on} /><footer>{@render save('on', $t('apr.save'))}</footer></form>
	</div>
	<div>
		<form class="pc" onsubmit={put('toast', () => ({ toast: f.toast }))}><h2>{$t('apr.toasts')}</h2>
			<p>{$t('apr.toasts_text')}</p><label for="a4">{$t('apr.place')}</label><select id="a4" bind:value={f.toast}>{#each TOAST_PLACES as p}<option value={p}>{$t('apr.p_' + (p || 'top-right').replace('-', '_'))}</option>{/each}</select>
			<footer>{@render save('toast', $t('common.save'))}</footer></form>
		<form class="pc" onsubmit={look}><h2>{$t('apr.look')}</h2>
			<label for="a5">{$t('lng.select')}</label><select id="a5" bind:value={lang}>{#each languages as l}<option value={l.code}>{l.name}</option>{/each}</select>
			<label for="a6">{$t('prefs.theme')}</label><select id="a6" bind:value={theme}>{#each ['light', 'dark', 'system'] as x}<option value={x}>{$t('prefs.theme_' + x)}</option>{/each}</select>
			<footer>{@render save('look', $t('common.save'))}</footer></form>
		<form class="pc" onsubmit={put('push', () => ({ push: f.push.trim() }))}><h2>{$t('cinf.push')}</h2>
			<p>{$t('cinf.push_text')}</p>{@render eye('a7', $t('cinf.token'), f, 'push', { autocomplete: 'off', maxlength: 200, placeholder: d.push ? $t('cinf.token_set') : '' })}
			<footer>{@render save('push', $t(d.push && !f.push?.trim() ? 'cinf.push_remove' : 'common.save'), !d.push && !f.push?.trim())}</footer></form>
		<form class="pc" onsubmit={password}><h2>{$t('security.change_password')}</h2>
			<label for="a8">{$t('cinf.password')}</label><input id="a8" type="password" autocomplete="current-password" required maxlength="1024" bind:value={cur} />
			<div class="sp"></div><PasswordBox bind:value={pw} id="a9" label={$t('security.new_password')} />
			<footer>{@render save('pw', $t('apr.save_pw'))}<button type="button" class="linkbtn" onclick={() => { cur = pw = ''; }}>{$t('common.cancel')}</button></footer></form>
	</div>
</div>{:else}<p class="muted">{$t('common.loading')}</p>{/if}

<style>
	.ap { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 24px; align-items: start; } .ap > div { display: grid; gap: 24px; }
	.pc { background: var(--card); border: 1px solid var(--border); border-radius: 4px; padding: 20px 24px; font-size: 14px; line-height: 18px; }
	h2 { font-size: 20px; line-height: 26px; font-weight: 400; margin: 0 0 10px; } p { margin: 0 0 14px; } i { color: var(--red); font-style: normal; }
	.pc > label { display: block; font-weight: 600; margin: 14px 0 6px; } .pc > :is(input, select) { width: 100%; height: 34px; } .sp { height: 14px; }
	footer { display: flex; gap: 16px; align-items: center; margin-top: 20px; }
	@media (max-width: 900px) { .ap { grid-template-columns: minmax(0, 1fr); } }
</style>
