<script>
	import { ShieldBan } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let d = $state(null), users = $state(''), busy = $state(false);
	const take = (r) => { d = r; users = r.trusted.join('\n'); };
	api.get('/admin/process-killer').then(take).catch(showErr);
	const flip = (k) => (d.kinds = d.kinds.includes(k) ? d.kinds.filter((x) => x !== k) : [...d.kinds, k]);
	async function save(e) {
		e.preventDefault(); busy = true;
		try { take(await api.put('/admin/process-killer', { kinds: d.kinds, trusted: users.split(/\s+/).filter(Boolean) })); ok('common.saved'); } catch (err) { showErr(err); }
		busy = false;
	}
</script>

<PageHead title={$t('tools.process_killer')} icon={ShieldBan} />
<p>{$t('mad.pk_text')}</p><p>{$t('mad.pk_renamed')}</p>
{#if d}{#if !d.saved}<div class="callout">{$t('mad.pk_unsaved')}</div>{/if}
	<form onsubmit={save}><fieldset><legend><b>{$t('mad.pk_list')}</b></legend>{#each d.all as k}<label><input type="checkbox" checked={d.kinds.includes(k)} onchange={() => flip(k)} /> {k}</label>{/each}</fieldset>
		<label class="tu" for="pk-u"><b>{$t('mad.pk_trusted')}</b></label><textarea id="pk-u" rows="7" bind:value={users} spellcheck="false"></textarea><p class="muted">{$t('mad.pk_trusted_d')}</p>
		<button class="btn primary" disabled={busy} aria-busy={busy}>{$t('common.save')}</button></form>{:else}<p class="muted">{$t('common.loading')}</p>{/if}
<style>
	.tu { display: block; margin-bottom: 6px; } p { font-size: 14px; max-width: 900px; } fieldset { border: 0; padding: 0; margin: 0 0 16px; } legend { margin-bottom: 8px; } fieldset label { display: block; font-weight: 400; margin: 0 0 6px; } textarea { max-width: 360px; font-family: var(--mono, monospace); }
</style>
