<script>
	// Hotlink Protection of all sites of the account.
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let on = $state(null), urls = $state(''), exts = $state(''), direct = $state(true), to = $state(''), busy = $state('');
	const lines = (names) => names.flatMap((n) => ['http://' + n, 'https://' + n]).join('\n');
	function fill(r) {
		on = r.hotlink.enabled;
		const h = r.hotlink.allowed ?? [];
		urls = lines(on || h.length ? [...new Set([...r.names, ...h])] : r.names);
		exts = (r.hotlink.exts?.length ? r.hotlink.exts : ['jpg', 'jpeg', 'gif', 'png', 'bmp']).join(',');
		direct = on ? r.hotlink.allow_empty : true; to = r.hotlink.redirect ?? '';
	}
	api.get('/user/web/account').then(fill).catch(showErr);
	const hosts = () => [...new Set(urls.split(/[\s,]+/).filter(Boolean).map((x) => x.replace(/^[a-z]+:\/\//i, '').replace(/[/:].*$/, '').toLowerCase()))];
	async function put(enabled, what) {
		busy = what;
		try { fill(await api.put('/user/web/account/hotlink', { enabled, allowed: hosts(), exts: exts.split(/[\s,]+/).filter(Boolean).map((x) => x.replace(/^\./, '')), allow_empty: direct, redirect: to.trim() })); ok(enabled ? 'hot.is_on' : 'hot.is_off'); } catch (e) { showErr(e); }
		busy = '';
	}
</script>

<PageHead title={$t('tools.hotlink')} />
<div class="cl">
	<p>{$t('hot.intro')}</p>
	{#if on !== null}
		<div class="alert info">{$t(on ? 'hot.now_on' : 'hot.now_off')}</div>
		<button class="btn primary sh" disabled={!!busy} aria-busy={busy === 'sw'} onclick={() => put(!on, 'sw')}>{$t(on ? 'common.disable' : 'common.enable')}</button>
		<h2>{$t('hot.configure')}</h2>
		<form onsubmit={(e) => { e.preventDefault(); put(true, 'save'); }}>
			<label for="hu"><b>{$t('hot.urls')}</b></label><textarea id="hu" rows="9" bind:value={urls} spellcheck="false"></textarea><small>{$t('hot.urls_help')}</small>
			<label for="hx"><b>{$t('hot.exts')}</b></label><textarea id="hx" rows="2" bind:value={exts} required spellcheck="false"></textarea>
			<label class="ck"><input type="checkbox" bind:checked={direct} /> {$t('hot.direct')}</label>
			<div class="callout"><b>{$t('ipb.note')}</b> {$t('hot.direct_note')}</div>
			<label for="hr"><b>{$t('hot.redirect')}</b></label><input id="hr" class="w" type="url" bind:value={to} placeholder="https://" /><small>{$t('hot.redirect_help')}</small>
			<button class="btn primary sh" disabled={!!busy} aria-busy={busy === 'save'}>{$t('hot.submit')}</button>
		</form>{/if}
</div>

<style>textarea { display: block; width: 553px; max-width: 100%; margin-bottom: 16px; } small { display: block; color: var(--muted); margin: -8px 0 18px; } .w + small { margin-top: 6px; } .ck { margin: 4px 0 10px !important; } .callout { max-width: 760px; }</style>
