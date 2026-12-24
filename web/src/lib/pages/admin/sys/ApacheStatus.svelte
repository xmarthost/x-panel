<script>
	import { Activity, RefreshCw } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let d = $state(null);
	const load = () => api.get('/admin/apache-status').then((r) => (d = r)).catch(showErr);
	load();
	const LEGEND = { _: 'wait', S: 'start', R: 'read', W: 'send', K: 'keep', D: 'dns', C: 'close', L: 'log', G: 'finish', I: 'idle', '.': 'open' };
</script>

<PageHead title={$t('tools.apache_status')} icon={Activity} />
<p>{$t('sys.apache_desc')}</p>
{#if d}
	<p><button class="btn" onclick={load}><RefreshCw size={14} /> {$t('sys.refresh')}</button></p>
	{#if d.status !== 'ok'}<div class="callout info">{$t('sys.apache_' + d.status)}</div>
	{:else}
		<div class="stack">
			<div class="tw"><table class="ct"><tbody>{#each Object.entries(d.fields) as [k, v]}<tr><td><b>{k}</b></td><td>{v}</td></tr>{/each}</tbody></table></div>
			<div><h3>{$t('sys.workers')}</h3><div>
				<pre class="mono board">{d.board}</pre>
				<p class="small muted">{#each Object.entries(LEGEND) as [c, k]}<span class="lg"><b class="mono">{c}</b> {$t('sys.w_' + k)}</span>{/each}</p>
			</div></div>
		</div>
	{/if}
{/if}

<style>.board { white-space: pre-wrap; word-break: break-all; } .lg { display: inline-block; margin-right: 14px; }</style>
