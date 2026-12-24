<script>
	// Manage Hooks: commands of plugins that run when something happens.
	import { Webhook } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ask } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let x = $state(null), busy = $state(false);
	const load = () => api.get('/admin/compat').then((r) => (x = r)).catch(showErr);
	load();
	let groups = $derived([...new Set((x?.hooks ?? []).map((h) => h.category))].sort().map((c) => [c, x.hooks.filter((h) => h.category === c)]));
	async function del(h) {
		if (!ask('devt.unhook_sure', { cmd: h.command })) return;
		busy = true;
		try { await api.post('/admin/compat/unhook', h); await load(); } catch (e) { showErr(e); }
		busy = false;
	}
</script>

<PageHead title={$t('tools.manage_hooks')} desc={$t('devt.hooks_desc')} icon={Webhook} />
{#if !x}<p class="muted">{$t('common.loading')}</p>
{:else}
	{#if !x.installed}<div class="callout info">{$t('devt.hooks_off')}</div>{/if}
	{#each groups as [c, l]}
		<h2>{c}</h2>
		<table class="lt"><thead><tr><th>{$t('devt.event')}</th><th>{$t('devt.stage')}</th><th>{$t('devt.command')}</th><th>{$t('devt.sent')}</th><th>{$t('common.actions')}</th></tr></thead>
			<tbody>{#each l as h}<tr><td>{h.event}</td><td>{h.stage}</td><td class="cmd">{h.command}</td><td>{$t(x.events.includes(`${h.category} ${h.event} ${h.stage}`) ? 'common.yes' : 'common.no')}</td><td><button class="linkbtn" disabled={busy} onclick={() => del(h)}>{$t('common.delete')}</button></td></tr>{/each}</tbody></table>
	{:else}<p>{$t('devt.no_hooks')}</p>{/each}
	<h2>{$t('devt.events')}</h2>
	<ul>{#each x.events as e}<li><code>{e}</code></li>{/each}</ul>
	<p class="muted">{$t('devt.hooks_hint')}</p>
	<pre>/usr/local/cpanel/bin/manage_hooks add script "/root/my-command" --manual --category Whostmgr --event Accounts::Create --stage post</pre>
{/if}

<style>
	.cmd { word-break: break-all; font-family: monospace; font-size: 12px; }
	pre { white-space: pre-wrap; }
</style>
