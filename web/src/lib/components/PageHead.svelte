<script>
	import { u } from '$lib/nav.js';
	import { ChevronLeft } from '@lucide/svelte';
	import ToolIcon from './ToolIcon.svelte';
	import { pageTitle, meta } from '$lib/stores.js';
	import { page } from '$app/state';
	import { t } from '$lib/i18n/index.js';
	import { adminToolAt, userToolAt } from '$lib/tools.js';
	import { bare } from '$lib/nav.js';
	// crumbs (G10): { label, items: [{ href?, text }] } — WHM-style "Home › Group › Tool"
	let { title, desc = '', icon = null, back = null, backLabel = '', actions, crumbs: given = null, crumbsBelow = true } = $props();
	// admin pages without their own trail get it from the menu
	let crumbs = $derived.by(() => {
		if (given || $meta?.realm !== 'admin') return given;
		const at = adminToolAt(bare(page.url.pathname), page.url.search.replace(/^\?/, ''));
		return at && { label: $t('shell.breadcrumbs'), items: [{ href: '/', text: $t('nav.home') }, { href: '/group/' + at.group, text: $t('groups.' + at.group) }] };
	});
	let toolId = $derived(($meta?.realm === 'admin' ? adminToolAt : userToolAt)(bare(page.url.pathname), page.url.search.replace(/^\?/, ''))?.tool ?? '');
	// publish the heading for document.title (R2-UX-24); cleared when the page goes away
	$effect(() => {
		const v = title;
		pageTitle.set(v);
		return () => pageTitle.update((cur) => (cur === v ? '' : cur));
	});
</script>

{#snippet trail()}
		<nav class="crumbs small" aria-label={crumbs.label}>
			<ol>{#each crumbs.items as c}<li>{#if c.href}<a href={u(c.href)}>{c.text}</a>{:else}<span>{c.text}</span>{/if}</li>{/each}<li><a href={page.url.pathname + page.url.search} aria-current="page">{title}</a></li></ol>
		</nav>
{/snippet}

<header class="ph">
	{#if crumbs?.items?.length && !crumbsBelow}{@render trail()}
	{:else if back}<a class="back" href={u(back)}><ChevronLeft size={14} /> {backLabel}</a>{/if}
	<div class="row head">
		{#if icon && $meta?.realm === 'admin'}<span class="ic"><ToolIcon {icon} id={toolId} size={40} /></span>{/if}
		<div class="grow">
			<h1>{title}</h1>
			{#if desc}<p class="muted">{desc}</p>{/if}
		</div>
		{#if actions}<div class="row acts">{@render actions()}</div>{/if}
	</div>
	{#if crumbs?.items?.length && crumbsBelow}{@render trail()}{/if}
</header>

<style>
	.ph { margin-bottom: 20px; }
	.crumbs { font-size: 14px; margin-top: 8px; }
	.crumbs ol { list-style: none; display: flex; flex-wrap: wrap; gap: 4px; margin: 0 0 6px; padding: 0; color: var(--muted); }
	.crumbs li + li::before { content: '/'; margin-right: 4px; }
	.crumbs a[aria-current] { color: inherit; }
	.back { display: inline-flex; align-items: center; gap: 2px; font-size: 12.5px; margin-bottom: 6px; }
	h1 { margin-bottom: 2px; }
	p { margin: 0; max-width: 72ch; }
	.head { flex-wrap: wrap; align-items: flex-start; }
	.head > .grow { min-width: 200px; }
	.acts { flex-wrap: wrap; gap: 8px; }
	h1 { overflow-wrap: anywhere; }
	@media (max-width: 600px) {
		.ph { margin-bottom: 14px; }
		.ic { display: none; }
		.head > .grow { min-width: 0; flex-basis: 100%; }
		.acts { width: 100%; }
		.acts :global(.btn) { flex: 1 1 auto; }
	}
</style>
