<script>
	// Change Hostname: system hostname, /etc/hosts, mail server and the panel's own configuration.
	import { Server } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import Panel from '$lib/components/Panel.svelte';
	let host = $state(''), cur = $state(''), res = $state(null), busy = $state(false);
	api.get('/admin/server').then((s) => { cur = s.sys?.hostname ?? ''; host = cur; }).catch(showErr);
	let certBusy = $state(false);
	async function cert() {
		certBusy = true;
		try { const r = await api.post('/admin/hostname/certificate'); ok('host.cert_ok', { date: r.certificate.not_after.slice(0, 10) }); } catch (err) { showErr(err); }
		certBusy = false;
	}
	async function save(e) {
		e.preventDefault();
		if (!ask('v11.hostname_confirm', { host })) return;
		busy = true;
		try { res = await api.put('/admin/hostname', { hostname: host }); cur = res.hostname; ok('v11.hostname_changed'); } catch (err) { showErr(err); }
		busy = false;
	}
</script>

<PageHead title={$t('tools.change_hostname')} icon={Server} />
<div class="hn">
	<div>
		<Panel title={$t('host.instructions')}>{$t('host.rules')}</Panel>
		<Panel title={$t('host.cloud')} kind="info">{$t('host.cloud_text')}</Panel>
		<Panel title={$t('host.current')} kind="info">
			<p>{cur || '—'}</p>
			<button class="btn" onclick={cert} disabled={certBusy} aria-busy={certBusy}>{$t('host.cert')}</button>
		</Panel>
		<Panel title={$t('tools.change_hostname')} kind="main">
			<form onsubmit={save}>
				<label for="hn"><b>{$t('host.new')}</b></label>
				<input id="hn" bind:value={host} required maxlength="60" pattern="[a-z][a-z0-9\-]*(\.[a-z0-9\-]+)+" title={$t('host.rules')} autocapitalize="none" spellcheck="false" />
				<button class="btn primary" disabled={busy || host === cur} aria-busy={busy}>{$t('host.change')}</button>
			</form>
			{#if res}<div class="callout good"><p>{res.previous} → <b>{res.hostname}</b></p><ul>{#each res.steps as s}<li>{s}</li>{/each}</ul><p>{$t(res.restart_required ? 'v11.restart_required' : 'host.restarting')}</p></div>{/if}
		</Panel>
	</div>
	<div><Panel title={$t('host.samples')}><ul><li>server1.example.com</li><li>web.example.net</li><li>eu2.example.org</li></ul></Panel></div>
</div>

<style>
	.hn { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: 24px; padding: 0 12px; font-size: 14px; line-height: 20px; }
	@media (max-width: 800px) { .hn { grid-template-columns: minmax(0, 1fr); } }
	form label { display: block; margin-bottom: 5px; } form input { display: block; width: 100%; max-width: 330px; margin-bottom: 15px; } ul { margin: 0; padding-left: 40px; }
</style>
