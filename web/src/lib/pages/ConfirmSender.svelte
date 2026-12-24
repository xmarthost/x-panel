<script>
	// Opened by a sender whose message BoxTrapper holds: /login/sender/<token>#<address>
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { errText } from '$lib/util.js';
	import { bare } from '$lib/nav.js';
	import { page } from '$app/state';
	const token = bare(page.url.pathname).split('/')[3] ?? '';
	const addr = () => { try { return decodeURIComponent(page.url.hash.slice(1)); } catch { return ''; } };
	let email = $state(addr()), busy = $state(false), done = $state(false), error = $state('');
	async function send(e) {
		e.preventDefault(); busy = true; error = '';
		try { await api.post('/auth/confirm-sender', { token, email }, { noRedirect: true }); done = true; } catch (x) { error = errText(x); }
		busy = false;
	}
</script>

<main><h1>{$t('btr.c_title')}</h1>
	{#if done}<p role="status">{$t('btr.c_done')}</p>
	{:else}<p>{$t('btr.c_text')}</p>
		<form onsubmit={send}><label for="ce">{$t('btr.c_email')}</label><input id="ce" type="email" required maxlength="254" bind:value={email} /><button class="btn primary" aria-busy={busy} disabled={busy}>{$t('btr.c_send')}</button></form>
		{#if error}<p class="bad" role="alert">{error}</p>{/if}{/if}
</main>

<style>
	main { max-width: 460px; margin: 12vh auto; padding: 30px; background: var(--card); border: 1px solid var(--border); border-radius: 6px; } h1 { font-size: 24px; font-weight: 400; margin: 0 0 14px; }
	form { display: grid; gap: 8px; margin-top: 16px; } .btn { justify-self: start; margin-top: 8px; } .bad { color: var(--red); }
</style>
