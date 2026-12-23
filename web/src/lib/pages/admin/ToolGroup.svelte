<script>
	// One group of the menu as a page: every tool with its icon.
	import { page } from '$app/state';
	import { bare } from '$lib/nav.js';
	import { t } from '$lib/i18n/index.js';
	import { session } from '$lib/stores.js';
	import { visibleGroups } from '$lib/tools.js';
	import { openTool } from '$lib/actions.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import ToolIcon from '$lib/components/ToolIcon.svelte';
	let id = $derived(bare(page.url.pathname).split('/')[2]);
	let group = $derived(visibleGroups('admin', $session?.user?.role, $session?.features).find((g) => g.id === id));
</script>

{#if group}
	<PageHead title={$t('groups.' + group.id)} icon={group.icon} crumbs={{ label: $t('shell.breadcrumbs'), items: [{ href: '/', text: $t('nav.home') }] }} />
	<ul class="tg">{#each group.tools as x}<li><button onclick={() => openTool(x)}><ToolIcon icon={x.icon} id={x.id} size={40} /> <span>{$t('tools.' + x.id)}</span></button></li>{/each}</ul>
{:else}
	<PageHead title={$t('errors.not_found')} />
{/if}

<style>
	.tg { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(250px, 1fr)); gap: 12px 20px; }
	button { display: flex; align-items: center; gap: 12px; width: 100%; min-height: 56px; padding: 8px; border: 0; background: none; font: inherit; color: var(--link); text-align: left; cursor: pointer; border-radius: 4px; }
	button:hover { background: var(--card-2); }
	button:hover span { text-decoration: underline; }
</style>
