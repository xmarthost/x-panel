<script>
	// Track DNS: every record of a name, and the way from this server to the visitor's computer.
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let host = $state(''), res = $state(null), trace = $state(null), busy = $state('');
	async function lookup(e) { e.preventDefault(); busy = 'l'; res = null; try { res = await api.get('/user/dns-lookup?type=ALL&host=' + encodeURIComponent(host.trim())); } catch (x) { showErr(x); } busy = ''; }
	async function route() { busy = 't'; trace = null; try { trace = await api.post('/user/traceroute', {}); } catch (x) { showErr(x); } busy = ''; }
	const some = $derived((res?.answers ?? []).filter((a) => a.records.length));
</script>

<PageHead title={$t('tools.track_dns')} />
<div class="cl">
	<p>{$t('trk.intro')}</p>
	<h2>{$t('trk.lookup')}</h2><p>{$t('trk.lookup_text')}</p>
	<form onsubmit={lookup}><label for="td"><b>{$t('trk.enter')}</b></label><input id="td" class="w bl" bind:value={host} required maxlength="253" placeholder="example.com" spellcheck="false" autocapitalize="off" /><button class="btn primary sh" disabled={!!busy} aria-busy={busy === 'l'}>{$t('trk.go')}</button></form>
	{#if res}<h3>{res.host}</h3>{#if some.length}<table class="ct"><thead><tr><th style="width:110px">{$t('devx.track_type')}</th><th>{$t('trk.value')}</th></tr></thead><tbody>{#each some as a}{#each a.records as r}<tr><td>{a.type}</td><td class="mono">{r}</td></tr>{/each}{/each}</tbody></table>{:else}<div class="alert warn">{$t(res.answers.every((a) => a.status === 'nxdomain') ? 'trk.unknown' : 'devx.track_none')}</div>{/if}{/if}
	<h2>{$t('trk.trace')}</h2><p>{$t('trk.trace_text')}</p>
	<button class="btn primary sh" disabled={!!busy} aria-busy={busy === 't'} onclick={route}>{$t('trk.trace_go')}</button>
	{#if busy === 't'}<p class="up">{$t('devx.track_running')}</p>{/if}
	{#if trace}{#if trace.status === 'not_installed'}<div class="alert warn up">{$t('devx.track_not_installed')}</div>{:else}<pre>{trace.output}</pre>{/if}{/if}
</div>

<style>.bl { display: block; margin-bottom: 14px; } .mono { font-family: monospace; } .up { margin-top: 16px; } pre { margin-top: 18px; padding: 12px; background: var(--card); border: 1px solid var(--border); overflow: auto; }</style>
