<script>
	// News on a start page: plain text, web addresses become links.
	import { t } from '$lib/i18n/index.js';
	import { session } from '$lib/stores.js';
	const parts = (x) => x.split(/(https?:\/\/[^\s<>"']+[^\s<>"'.,;:!?)])/);
</script>

{#if $session?.news?.length}
	<section class="news" aria-label={$t('nws.title')}><h2>{$t('nws.title')}</h2>
		{#each $session.news as n}<p>{#each parts(n) as x, i}{#if i % 2}<a href={x} target="_blank" rel="noopener noreferrer">{x}</a>{:else}{x}{/if}{/each}</p>{/each}</section>
{/if}

<style>.news { background: var(--card); border: 1px solid var(--border); padding: 14px 18px; margin-bottom: 20px; font-size: 13.5px; } h2 { font-size: 16px; margin: 0 0 8px; } p { margin: 0 0 8px; white-space: pre-wrap; overflow-wrap: anywhere; }</style>
