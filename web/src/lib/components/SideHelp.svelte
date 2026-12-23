<script>
	// The narrow column beside a form. links: [{ to, text, icon }], help: [[question, answer], ...]
	import { ChevronRight } from '@lucide/svelte';
	import { u } from '$lib/nav.js';
	import { t } from '$lib/i18n/index.js';
	let { links = [], help = [], children, after } = $props();
</script>

<aside class="aside">
	{@render children?.()}
	{#if links.length}<section><h2>{$t('side.want')}</h2><ul>{#each links as l}<li><a href={u(l.to)}><l.icon size={13} /> {l.text}</a></li>{/each}</ul></section>{/if}
	{@render after?.()}
	{#if help.length}<section><h2>{$t('side.help')}</h2><ul>{#each help as [q, a]}<li><details><summary><ChevronRight size={13} /> {q}</summary><p>{a}</p></details></li>{/each}</ul></section>{/if}
</aside>

<style>
	summary { list-style: none; }
	summary::-webkit-details-marker { display: none; }
	details[open] summary :global(svg) { transform: rotate(90deg); }
</style>
