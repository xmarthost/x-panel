<script>
	// Errors: the latest messages of the web servers for the account's domains.
	import { Info } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let d = $state(null);
	api.get('/user/stats/errors').then((x) => (d = x)).catch((e) => { d = { web: [], app: [] }; showErr(e); });
</script>

<PageHead title={$t('tools.errors')} />
<div class="cl">
	<p>{$t('met.err_intro')}</p>
	{#each [['web', 'met.err_web', 'met.err_web_none'], ['app', 'met.err_app', 'met.err_app_none']] as [k, title, none]}
		<h2 id="e-{k}">{$t(title)}</h2>
		{#if !d}<p aria-busy="true">{$t('common.loading')}</p>
		{:else if d[k].length}<textarea readonly rows="14" aria-labelledby="e-{k}" value={d[k].join('\n')}></textarea>
		{:else}<div class="note"><span><Info size={18} /></span><div>{$t(none)}</div></div>{/if}
	{/each}
</div>

<style>textarea { width: 100%; background: var(--card-2); font-family: var(--mono); font-size: 12.5px; line-height: 1.5; resize: vertical; padding: 10px; } h2 { margin-bottom: 14px !important; }</style>
