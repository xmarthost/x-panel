<script>
	// Grant Support Access: a key that logs in as root and stops working by itself.
	import { KeyRound } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	const HOURS = [2, 6, 12, 24, 72, 168, 720];
	let list = $state(null), busy = $state(false);
	let f = $state({ name: '', key: '', from: '', hours: 24 });
	const load = () => api.get('/admin/support/access').then((r) => (list = r.access ?? [])).catch(showErr);
	load();
	async function grant(e) {
		e.preventDefault();
		busy = true;
		try { await api.post('/admin/support/access', f); f.name = f.key = f.from = ''; ok('common.saved'); await load(); } catch (x) { showErr(x); }
		busy = false;
	}
	async function end(x) {
		if (!ask('support.revoke_sure', { name: x.name })) return;
		busy = true;
		try { await api.del('/admin/support/access/' + x.id); await load(); } catch (e) { showErr(e); }
		busy = false;
	}
</script>

<PageHead title={$t('tools.support_access')} desc={$t('support.access_desc')} icon={KeyRound} />
<div class="callout">{$t('support.access_warn')}</div>
<form class="wform" onsubmit={grant}>
	<div class="wbox">
		<div class="wrow"><label class="l" for="a-n">{$t('support.who')}</label><div><input class="t" id="a-n" maxlength="60" required bind:value={f.name} /></div></div>
		<div class="wrow"><label class="l" for="a-k">{$t('support.key')}</label><div><textarea id="a-k" rows="4" required spellcheck="false" bind:value={f.key} placeholder="ssh-ed25519 AAAA…"></textarea><p class="muted">{$t('support.key_hint')}</p></div></div>
		<div class="wrow"><label class="l" for="a-f">{$t('support.from')}</label><div><input class="t" id="a-f" bind:value={f.from} placeholder="192.0.2.10" /><p class="muted">{$t('support.from_hint')}</p></div></div>
		<div class="wrow"><label class="l" for="a-h">{$t('support.for')}</label><div><select id="a-h" bind:value={f.hours}>{#each HOURS as h}<option value={h}>{h <= 24 ? $t('support.hours', { n: h }) : $t('support.days', { n: h / 24 })}</option>{/each}</select></div></div>
	</div>
	<button class="btn primary" disabled={busy} aria-busy={busy}>{$t('support.grant')}</button>
</form>
<h2>{$t('support.granted')}</h2>
{#if !list}<p class="muted">{$t('common.loading')}</p>
{:else}
	<table class="lt"><thead><tr><th>{$t('support.who')}</th><th>{$t('support.fingerprint')}</th><th>{$t('support.from')}</th><th>{$t('support.until')}</th><th>{$t('common.actions')}</th></tr></thead>
		<tbody>{#each list as x (x.id)}<tr class:warn={x.expired}><td>{x.name}</td><td class="fp">{x.fingerprint}</td><td>{x.from || $t('support.anywhere')}</td><td>{$fmt.date(x.until)}{#if x.expired} <span class="badge">{$t('support.ended')}</span>{/if}</td>
			<td><button class="linkbtn" disabled={busy} onclick={() => end(x)}>{$t('support.revoke')}</button></td></tr>
		{:else}<tr><td colspan="5">{$t('support.none')}</td></tr>{/each}</tbody></table>
{/if}

<style>
	textarea { width: 100%; max-width: 620px; font-family: monospace; font-size: 12px; }
	.fp { word-break: break-all; }
</style>
