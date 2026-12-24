<script>
	// System Update (all packages) and Update Server Software (the programs behind the services).
	import { RefreshCw } from '@lucide/svelte';
	import { onDestroy } from 'svelte';
	import { api } from '$lib/api.js';
	import { u } from '$lib/nav.js';
	import { waitJob } from '$lib/jobs.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let { params } = $props();
	const services = $derived(params.what === 'software');
	let kernel = $state(true), busy = $state(false), res = $state(null), failed = $state(''), alive = true;
	onDestroy(() => (alive = false));
	async function go(e) {
		e.preventDefault(); busy = true; res = null; failed = '';
		try {
			const j = await waitJob((await api.post('/admin/updates/run', { services, kernel: !services && kernel })).job, { alive: () => alive });
			if (j?.status === 'succeeded') res = j.result; else if (j) failed = j.error || 'updates_failed';
		} catch (err) { showErr(err); }
		busy = false;
	}
</script>

<PageHead title={$t(services ? 'tools.server_software' : 'tools.system_update')} icon={RefreshCw} />
<form onsubmit={go}>
	<p>{$t(services ? 'syu.soft_text' : 'syu.text')}</p>
	{#if !services}<label><input type="checkbox" bind:checked={kernel} disabled={busy} /> {$t('syu.kernel')}</label>{/if}
	<button class="btn primary" disabled={busy} aria-busy={busy}>{$t(services ? 'bwx.proceed' : 'syu.go')}</button>
</form>
{#if busy}<p role="status">{$t('syu.running')}</p>{/if}
{#if failed}<div class="alert error" role="alert">{$t('errors.updates_failed')}</div><pre>{failed}</pre>{/if}
{#if res}<div class="alert {res.status === 'applied' ? 'ok' : 'warn'}" role="status">{res.status === 'applied' ? $t(res.output ? 'syu.done' : 'syu.nothing') : res.reason}</div>
	{#if res.reboot_required}<div class="callout">{$t('syu.reboot')} <a href={u('/reboot')}>{$t('tools.reboot_graceful')}</a></div>{/if}
	{#if res.output}<pre>{res.output}</pre>{/if}{/if}

<style>p, label { font-size: 13.5px; } p { max-width: 900px; } label { display: block; margin: 0 0 12px; font-weight: 400; } form { margin-bottom: 20px; } pre { background: var(--card); border: 1px solid var(--border); border-radius: 4px; padding: 10px 12px; white-space: pre-wrap; overflow-wrap: anywhere; max-height: 480px; overflow: auto; font-size: 12.5px; }</style>
