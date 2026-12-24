<script>
	import { ShieldAlert } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	const F = [['per_child', 1, 1000000], ['children', 1, 64], ['timeout', 5, 600], ['child_timeout', 5, 600]];
	let d = $state(null), busy = $state(false);
	const take = (r) => (d = Object.fromEntries(F.map(([k]) => [k, r[k] || null])));
	api.get('/admin/spamd').then(take).catch(showErr);
	async function save(e) {
		e.preventDefault(); busy = true;
		try { take(await api.put('/admin/spamd', Object.fromEntries(F.map(([k]) => [k, d[k] || 0])))); ok('mad.spamd_saved'); } catch (err) { showErr(err); }
		busy = false;
	}
</script>

<PageHead title={$t('tools.spamd_config')} icon={ShieldAlert} />
<p>{$t('mad.spamd_text')}</p>
{#if d}<form onsubmit={save}><table class="lt"><tbody>
	{#each F as [k, lo, hi]}<tr><td><label for="sp-{k}"><b>{$t('mad.sp_' + k)}</b></label><div class="muted">{$t('mad.sp_' + k + '_d')}</div></td>
		<td><input id="sp-{k}" type="number" min={lo} max={hi} bind:value={d[k]} placeholder={$t('mad.default')} /></td></tr>{/each}</tbody></table>
	<p class="muted">{$t('mad.sp_local')}</p>
	<button class="btn primary" disabled={busy} aria-busy={busy}>{$t('common.save')}</button></form>{:else}<p class="muted">{$t('common.loading')}</p>{/if}
<style>p { font-size: 14px; } .lt { max-width: 760px; } input { width: 150px; } label { font-weight: 400; margin: 0; }</style>
