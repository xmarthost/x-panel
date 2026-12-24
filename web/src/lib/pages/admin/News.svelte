<script>
	// Short messages on the start pages of the panels.
	import { Megaphone } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let d = $state(null), busy = $state(false);
	api.get('/admin/news').then((r) => (d = r)).catch(showErr);
	async function save(e) { e.preventDefault(); busy = true; try { d = await api.put('/admin/news', d); ok('common.saved'); } catch (err) { showErr(err); } busy = false; }
</script>

<PageHead title={$t('tools.news')} icon={Megaphone} />
<p>{$t('nws.intro')}</p>
{#if d}<form onsubmit={save}>
	{#each ['all', 'whm', 'resold', 'accounts'].filter((k) => k in d) as k}
		<label for="n-{k}"><b>{$t('nws.' + k)}</b></label><p id="h-{k}">{$t('nws.' + k + '_h')}</p>
		<textarea id="n-{k}" aria-describedby="h-{k}" rows="6" maxlength="10000" bind:value={d[k]}></textarea>
	{/each}
	<button class="btn primary" disabled={busy} aria-busy={busy}>{$t('nws.save')}</button>
</form>{/if}

<style>p { font-size: 13.5px; margin: 4px 0 8px; } form { max-width: 820px; margin-top: 16px; } textarea { width: 100%; margin-bottom: 18px; }</style>
