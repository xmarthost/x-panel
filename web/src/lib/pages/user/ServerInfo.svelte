<script>
	import { CheckCircle2, XCircle } from '@lucide/svelte';
	import { u } from '$lib/nav.js';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { pageTitle } from '$lib/stores.js';
	import { showErr } from '$lib/util.js';

	let d = $state(null);
	$effect(() => { pageTitle.set($t('dash.server_info')); return () => pageTitle.set(''); });
	api.get('/user/server-info').then((x) => (d = x)).catch(showErr);
	const rows = ['package', 'hostname', 'panel_version', 'php_version', 'arch', 'os', 'shared_ip', 'home', 'kernel'];
</script>

<div class="cl">
	<h1>{$t('dash.server_info')}</h1>
	<p>{$t('srvinfo.lead')}</p>
	{#if d}
		<table class="ct"><thead><tr><th>{$t('srvinfo.item')}</th><th>{$t('srvinfo.detail')}</th></tr></thead>
			<tbody>{#each rows as k}<tr><td>{$t('srvinfo.' + k)}</td><td>{d[k] || '—'}</td></tr>{/each}</tbody></table>
		<h2>{$t('srvinfo.services')}</h2>
		<table class="ct"><thead><tr><th>{$t('srvinfo.service')}</th><th>{$t('srvinfo.status')}</th></tr></thead>
			<tbody>{#each d.services as s (s.name)}<tr><td>{s.name}</td><td class:up={s.up} class:down={!s.up}>{#if s.up}<CheckCircle2 size={16} /> {$t('srvinfo.up')}{:else}<XCircle size={16} /> {$t('srvinfo.down')}{/if}</td></tr>{/each}</tbody></table>
	{:else}<p class="muted" aria-busy="true">{$t('common.loading')}</p>{/if}
	<p class="back"><a href={u('/')}>{$t('srvinfo.back')}</a></p>
</div>

<style>
	table { max-width: 760px; } td:first-child, th:first-child { width: 45%; }
	.up :global(svg) { color: var(--green); vertical-align: -3px; } .down :global(svg) { color: var(--red); vertical-align: -3px; }
</style>
