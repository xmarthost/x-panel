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
	const rows = $derived(d && [['package', d.package], ['hostname', d.hostname], ['panel_version', d.panel_version], ['apache', d.versions?.apache], ['database', d.versions?.database], ['arch', d.arch], ['os', d.os], ['shared_ip', d.shared_ip], ['sendmail', d.versions?.sendmail], ['perl_path', d.versions?.perl_path], ['perl', d.versions?.perl], ['kernel', d.kernel]]);
</script>

<div class="cl">
	<h1>{$t('dash.server_info')}</h1>
	<p>{$t('srvinfo.lead')}</p>
	<h2 class="first">{$t('dash.server_info')}</h2>
	{#if d}
		<table class="ct"><thead><tr><th>{$t('srvinfo.item')}</th><th>{$t('srvinfo.detail')}</th></tr></thead>
			<tbody>{#each rows as [k, v]}<tr><td>{$t('srvinfo.' + k)}</td><td>{v || '—'}</td></tr>{/each}</tbody></table>
		<h2>{$t('srvinfo.services')}</h2>
		<table class="ct"><thead><tr><th>{$t('srvinfo.service')}</th><th>{$t('srvinfo.detail')}</th><th>{$t('srvinfo.status')}</th></tr></thead>
			<tbody>{#each d.services as s (s.name)}<tr><td>{s.name}</td><td>{$t(s.up ? 'srvinfo.up' : 'srvinfo.down')}</td><td class:up={s.up} class:down={!s.up}>{#if s.up}<CheckCircle2 size={17} aria-hidden="true" />{:else}<XCircle size={17} aria-hidden="true" />{/if}</td></tr>{/each}</tbody></table>
	{:else}<p class="muted" aria-busy="true">{$t('common.loading')}</p>{/if}
	<p class="back"><a href={u('/')}>{$t('srvinfo.back')}</a></p>
</div>

<style>
	table { max-width: 760px; } td:first-child, th:first-child { width: 45%; }
	.up :global(svg) { color: var(--green); vertical-align: -3px; } .down :global(svg) { color: var(--red); vertical-align: -3px; }
</style>
