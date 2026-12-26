<script>
	// When and which updates the server installs on its own; "Install now" runs the same job at once.
	import { RefreshCw, ChevronDown, ChevronUp } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { meta } from '$lib/stores.js';
	import { waitJob } from '$lib/jobs.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import ClusterCopy from '$lib/components/ClusterCopy.svelte';
	import PageHead from '$lib/components/PageHead.svelte';
	import Panel from '$lib/components/Panel.svelte';
	let p = $state(null), st = $state(null), more = $state(false), busy = $state('');
	api.get('/admin/updates/prefs').then((r) => (p = r.prefs)).catch(showErr);
	const check = () => api.get('/admin/updates/status').then((r) => (st = r)).catch(showErr);
	check();
	const n = (k) => (st?.status === 'ok' ? { security: st.security, all: st.upgradable }[k] ?? '—' : '—');
	async function save(e) {
		e.preventDefault(); busy = 'save';
		try { p = (await api.put('/admin/updates/prefs', p)).prefs; ok('adminx.saved'); } catch (err) { showErr(err); }
		busy = '';
	}
	async function apply() {
		if (!ask('adminx.apply_confirm')) return;
		busy = 'now';
		try { await waitJob((await api.post('/admin/updates/apply')).job_id); ok('upd.done'); st = null; await check(); } catch (e) { showErr(e); }
		busy = '';
	}
</script>

<PageHead title={$t('tools.update_prefs')} icon={RefreshCw} />
<div class="up">
	<p>{$t('upd.intro')}</p>
	{#if p?.policy === 'manual'}<div class="callout">{$t('upd.off')}</div>{/if}
	<Panel title={$t('upd.version')} kind="main">
		<b>{$t('upd.installed')}</b><br />{$meta?.version ?? '—'}
		{#if more}<table class="kv"><tbody>
			<tr><td>{$t('adminx.manager')}</td><td>{st?.manager ?? '—'}</td></tr>
			<tr><td>{$t('adminx.reboot_required')}</td><td>{st?.reboot_known ? $t(st.reboot_required ? 'adminx.yes' : 'adminx.no') : '—'}</td></tr>
			<tr><td>{$t('upd.waiting')}</td><td>{st?.packages?.join(', ') || '—'}</td></tr></tbody></table>{/if}
		<p class="m"><button type="button" class="linkbtn" aria-expanded={more} onclick={() => (more = !more)}>{$t(more ? 'upd.less' : 'upd.more')} {#if more}<ChevronUp size={14} />{:else}<ChevronDown size={14} />{/if}</button></p>
	</Panel>
	{#if p}<form onsubmit={save}>
		<h2>{$t('upd.which')}</h2>
		<p>{$t('upd.which_text')}</p>
		{#if st && st.status !== 'ok'}<div class="callout">{$t('adminx.st_' + st.status)} {st.reason ?? ''}</div>{/if}
		<table class="lt"><thead><tr><th></th><th><b>{$t('upd.updates')}</b></th><th><b>{$t('upd.ready')}</b></th><th><b>{$t('sys.description')}</b></th></tr></thead><tbody>
			{#each ['security', 'all', 'manual'] as k}<tr><td class="r"><input type="radio" id="p-{k}" value={k} bind:group={p.policy} /></td><td><label for="p-{k}"><b>{$t('upd.p_' + k)}</b></label>{#if k === 'security'}<span class="rec">{$t('upd.recommended')}</span>{/if}</td><td><b>{st ? n(k) : '…'}</b></td><td>{$t('upd.d_' + k)}</td></tr>{/each}
		</tbody></table>
		<h2>{$t('upd.when')}</h2>
		<p><label for="u-h">{$t('upd.hour')}</label> <select id="u-h" bind:value={p.hour} disabled={p.policy === 'manual'}>{#each Array(24) as _, h}<option value={h}>{String(h).padStart(2, '0')}:00</option>{/each}</select></p>
		<label class="c"><input type="checkbox" checked={p.auto_reboot === 'when_required'} onchange={(e) => (p.auto_reboot = e.currentTarget.checked ? 'when_required' : 'never')} /> {$t('upd.reboot')}</label>
		<p class="b"><button class="btn primary" disabled={!!busy} aria-busy={busy === 'save'}>{$t('common.save')}</button>
			<button type="button" class="btn" disabled={!!busy} aria-busy={busy === 'now'} onclick={apply}>{$t('upd.now')}</button></p>
	</form><ClusterCopy group="updates" />{:else}<p class="muted">{$t('common.loading')}</p>{/if}
</div>

<style>
	.up { max-width: 752px; } h2 { font-size: 17px; font-weight: 400; margin: 28px 0 8px; }
	.r { width: 1%; } td label { margin: 0; } .rec { display: table; margin-top: 5px; background: #5bc0de; color: #fff; font-size: 11px; font-weight: 700; line-height: 16px; padding: 1px 6px; border-radius: 3px; }
	#u-h { width: 90px; } .kv { margin-top: 10px; } .kv td { padding: 4px 24px 4px 0; vertical-align: top; } .m { margin: 12px 0 0; } .c { font-weight: 400; } .b { margin-top: 20px; }
</style>
