<script>
	// Give the other DNS servers the zones of this one.
	import { RefreshCw } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { u } from '$lib/nav.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, errText } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let mode = $state('all'), zone = $state(''), busy = $state(false), res = $state(null), servers = $state(null);
	api.get('/admin/dns-cluster').then((r) => (servers = r.secondaries.length + r.remotes.length)).catch(showErr);
	async function go(e) {
		e.preventDefault(); busy = true; res = null;
		try { res = await api.post('/admin/dns-cluster/sync', { zone: mode === 'one' ? zone : '' }); } catch (err) { showErr(err); }
		busy = false;
	}
</script>

<PageHead title={$t('tools.dns_sync')} icon={RefreshCw} />
<p>{$t('dsy.intro')}</p>
{#if servers === 0}<div class="callout">{$t('dsy.none')} <a href={u('/dns-cluster')}>{$t('tools.dns_cluster')}</a></div>{/if}
<form onsubmit={go}>
	<label><input type="radio" bind:group={mode} value="one" /> {$t('dsy.one')}</label>
	{#if mode === 'one'}<input class="z" required bind:value={zone} placeholder="example.com" autocapitalize="off" spellcheck="false" aria-label={$t('dsy.zone')} />{/if}
	<label><input type="radio" bind:group={mode} value="all" /> {$t('dsy.all')}</label>
	<button class="btn primary" disabled={busy || !servers} aria-busy={busy}>{$t('dsy.go')}</button>
</form>
{#if res}<table class="lt" role="status"><thead><tr><th>{$t('dsy.server')}</th><th>{$t('dsy.zones')}</th><th>{$t('xfer.status')}</th></tr></thead><tbody>{#each res.servers as s}<tr><td>{s.server}</td><td>{s.zones} / {res.zones}</td><td><span class="badge {s.error ? 'red' : 'green'}">{s.error ? errText({ code: s.error }) : $t('xfer.st_done')}</span></td></tr>{/each}</tbody></table>{/if}

<style>p, label { font-size: 13.5px; } label { display: flex; gap: 8px; align-items: baseline; margin: 9px 0; } .z { max-width: 420px; margin: 0 0 6px 22px; } .btn { margin: 14px 0 22px; }</style>
