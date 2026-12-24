<script>
	// Change Language of the panel for this account.
	import { Info, CircleArrowLeft } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { u } from '$lib/nav.js';
	import { session, loadSession } from '$lib/stores.js';
	import { t, languages, locale } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let lang = $state($locale), busy = $state(false);
	async function save(e) {
		e.preventDefault(); busy = true;
		try { await api.put('/account/preferences', { lang, theme: $session?.user?.theme || 'light' }); localStorage.setItem('xp_lang', lang); await loadSession(); ok('lng.changed'); } catch (err) { showErr(err); }
		busy = false;
	}
</script>

<PageHead title={$t('tools.change_language')} />
<div class="cl">
	<p>{$t('lng.text')}</p>
	<div class="note"><span><Info size={16} /></span><div>{$t('lng.mail_note')}</div></div>
	<form onsubmit={save}><label for="lg"><b>{$t('lng.select')}</b></label>
		<select id="lg" class="w" bind:value={lang}>{#each languages as l}<option value={l.code}>{l.name}</option>{/each}</select>
		<div><button class="btn primary sh" disabled={busy} aria-busy={busy}>{$t('lng.change')}</button></div></form>
	<p class="back"><a class="linkbtn" href={u('/')}><CircleArrowLeft size={15} /> {$t('common.go_back')}</a></p>
</div>
