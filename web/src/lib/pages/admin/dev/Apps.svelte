<script>
	// Registered plugins, and the switch of the compatibility layer they need.
	import { PlugZap } from '@lucide/svelte';
	import { onDestroy } from 'svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ask } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let x = $state(null), busy = $state(false), timer;
	async function load() {
		clearTimeout(timer);
		try { x = await api.get('/admin/compat'); if (x.running) timer = setTimeout(load, 3000); } catch (e) { showErr(e); }
	}
	load();
	onDestroy(() => clearTimeout(timer));
	async function set(on) {
		if (!ask(on ? 'devt.on_sure' : 'devt.off_sure')) return;
		busy = true;
		try { await api.put('/admin/compat', { on }); await load(); } catch (e) { showErr(e); }
		busy = false;
	}
</script>

<PageHead title={$t('tools.appconfig')} desc={$t('devt.apps_desc')} icon={PlugZap} />
{#if !x}<p class="muted">{$t('common.loading')}</p>
{:else}
	<div class="gbox nar"><h3>{$t('devt.layer')}</h3><div>
		<p>{$t('devt.layer_desc')}</p>
		{#if x.foreign}<div class="callout">{$t('errors.compat_foreign')}</div>
		{:else}
			<p><b>{$t(x.running ? 'devt.switching' : x.installed ? 'devt.is_on' : 'devt.is_off')}</b></p>
			<button class="btn primary" disabled={busy || x.running} aria-busy={busy || x.running} onclick={() => set(!x.installed)}>{$t(x.installed ? 'sys.disable' : 'sys.enable')}</button>
		{/if}
		{#if x.failed}<div class="callout">{$t('devt.failed')}</div><pre>{x.log}</pre>{/if}
	</div></div>
	<h2>{$t('devt.registered')}</h2>
	<div class="scroll"><table class="lt"><thead><tr><th>{$t('devt.name')}</th><th>{$t('devt.title')}</th><th>{$t('devt.where')}</th><th>{$t('devt.acls')}</th><th>{$t('devt.sysuser')}</th><th>{$t('devt.urls')}</th><th>{$t('devt.entry')}</th></tr></thead>
		<tbody>{#each x.apps ?? [] as a}<tr><td>{a.name}</td><td>{a.title}</td><td>{$t(a.service === 'whostmgr' ? 'devt.in_admin' : 'devt.in_user')}</td><td>{(a.acls ?? []).join(', ') || '—'}</td><td>{a.user || (a.service === 'whostmgr' ? 'root' : '—')}</td><td>{#each a.urls ?? [] as l}<div>{l}</div>{/each}</td><td>{a.entry}</td></tr>
		{:else}<tr><td colspan="7">{$t('devt.no_apps')}</td></tr>{/each}</tbody></table></div>
	<p class="muted">{$t('devt.apps_hint')} <code>/usr/local/cpanel/bin/register_appconfig {$t('devt.file')}</code></p>
{/if}

<style>
	pre { white-space: pre-wrap; max-height: 260px; overflow: auto; font-size: 12px; }
	.scroll { overflow-x: auto; }
</style>
