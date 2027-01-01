<script>
	// One group of the menu as a page: every tool with its icon.
	import { page } from '$app/state';
	import { bare } from '$lib/nav.js';
	import { t } from '$lib/i18n/index.js';
	import { session } from '$lib/stores.js';
	import { visibleGroups } from '$lib/tools.js';
	import { toolTag, toolProps } from '$lib/actions.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import ToolIcon from '$lib/components/ToolIcon.svelte';
	let id = $derived(bare(page.url.pathname).split('/')[2]);
	let group = $derived(visibleGroups('admin', $session?.user?.role, $session?.features).find((g) => g.id === id));
</script>

{#if group}
	<PageHead title={$t('groups.' + group.id)} icon={group.icon} crumbs={{ label: $t('shell.breadcrumbs'), items: [{ href: '/', text: $t('nav.home') }] }} />
	<ul class="tg">{#each group.tools as x}<li><svelte:element this={toolTag(x)} {...toolProps(x)} class="ti"><ToolIcon icon={x.icon} id={x.id} size={40} /> <span>{$t('tools.' + x.id)}</span></svelte:element></li>{/each}</ul>
{:else}
	<PageHead title={$t('errors.not_found')} />
{/if}

<style>
	.tg { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(250px, 1fr)); gap: 24px 20px; }
	.ti { display: flex; align-items: center; gap: 12px; width: 100%; min-height: 56px; padding: 4px 0; border: 0; background: none; font: inherit; color: var(--text-2); text-align: left; text-decoration: none; cursor: pointer; border-radius: 4px; }
	.ti:hover { background: var(--card-2); }
	.ti:hover span { text-decoration: underline; }
</style>
