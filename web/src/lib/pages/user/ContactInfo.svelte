<script>
	// Contact Information: the addresses for notices, the push token and what to tell.
	import { TriangleAlert } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import NoticeBoxes from '$lib/components/NoticeBoxes.svelte';
	let d = $state(null), f = $state({ email: '', email2: '', pw: '', push: '' }), on = $state({}), busy = $state(false);
	function take(r) { d = r; f = { email: r.email, email2: r.email2, pw: '', push: '' }; on = { ...r.notices }; }
	api.get('/user/contact').then(take).catch(showErr);
	const moved = $derived(!!d && (f.email.trim() !== d.email || f.email2.trim() !== d.email2));
	async function save(e) {
		e?.preventDefault(); busy = true;
		const body = { email: f.email.trim(), email2: f.email2.trim(), notices: on };
		if (moved) body.password = f.pw;
		if (f.push.trim()) body.push = f.push.trim();
		try { take(await api.put('/user/contact', body)); ok('cinf.saved'); } catch (err) { showErr(err); }
		busy = false;
	}
	async function unpush() { try { take(await api.put('/user/contact', { push: '' })); ok('cinf.push_removed'); } catch (err) { showErr(err); } }
</script>

<PageHead title={$t('tools.contact_info')} />
<div class="cl">
	<div class="alert warn"><TriangleAlert size={18} /><div>{$t('cinf.other_domain')}</div></div>
	{#if d}<form onsubmit={save}>
		<h2 class="first">{$t('cinf.email')}</h2>
		<p>{$t('cinf.email_text')}</p>
		<label for="c1"><b>{$t('cinf.first')}</b></label><input id="c1" class="w gap" type="email" maxlength="254" bind:value={f.email} />
		<label for="c2"><b>{$t('cinf.second')}</b></label><input id="c2" class="w gap" type="email" maxlength="254" bind:value={f.email2} />
		<label for="c3"><b>{$t('cinf.password')}</b></label><input id="c3" class="w" type="password" autocomplete="current-password" disabled={!moved} required={moved} bind:value={f.pw} /><small>{$t('cinf.password_help')}</small>
		<h2>{$t('cinf.push')}</h2>
		<p>{$t('cinf.push_text')}</p>
		<label for="c4"><b>{$t('cinf.token')}</b></label><input id="c4" class="w" type="password" autocomplete="off" maxlength="200" placeholder={d.push ? $t('cinf.token_set') : ''} bind:value={f.push} />
		{#if d.push}<small><button type="button" class="linkbtn" onclick={unpush}>{$t('cinf.push_remove')}</button></small>{:else}<small>{$t('cinf.token_help')}</small>{/if}
		<h2>{$t('cinf.prefs')}</h2>
		<p><b>{$t('cinf.when')}</b></p>
		<NoticeBoxes bind:value={on} />
		<button class="btn primary sh" disabled={busy} aria-busy={busy}>{$t('common.save')}</button>
	</form>{:else}<p>{$t('common.loading')}</p>{/if}
</div>

<style>small { display: block; color: var(--muted); margin: 6px 0 16px; } .alert { max-width: none; }</style>
