<script>
	// Opens the sites of accounts that used up their monthly traffic.
	import { PauseCircle } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let d = $state(null), done = $state(null), busy = $state(false);
	const load = () => api.get('/admin/bandwidth/exceeded').then((r) => (d = r)).catch(showErr);
	load();
	async function go() { busy = true; try { done = await api.post('/admin/bandwidth/lift', {}); await load(); } catch (e) { showErr(e); } busy = false; }
</script>

<PageHead title={$t('tools.unsuspend_bandwidth')} icon={PauseCircle} />
<div class="cl">
	<p>{$t('bwx.intro')}</p>
	{#if d && !d.enforced}<div class="callout">{$t('bwx.off')}</div>{/if}
	{#if done}<div class="alert {done.failed ? 'warn' : 'ok'}" role="status">{$t('bwx.done', { n: done.unblocked })}{#if done.failed} {$t('bwx.failed', { n: done.failed })}{/if}</div>{/if}
	{#if d?.accounts.length}
		<table class="lt"><thead><tr><th>{$t('bka.user_col')}</th><th>{$t('acc.domain')}</th></tr></thead><tbody>{#each d.accounts as a (a.id)}<tr><td>{a.username}</td><td>{a.domain}</td></tr>{/each}</tbody></table>
	{:else if d}<p>{$t('bwx.none')}</p>{/if}
	<button class="btn primary" disabled={busy || !d?.accounts.length} aria-busy={busy} onclick={go}>{$t('bwx.proceed')}</button>
</div>

<style>table { margin-bottom: 16px; }</style>
