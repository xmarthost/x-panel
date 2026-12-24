<script>
	// NGINX Caching of the account.
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import Switch from '$lib/components/Switch.svelte';
	let d = $state(null), busy = $state('');
	api.get('/user/web-cache').then((r) => (d = r)).catch(showErr);
	async function run(k, fn, msg) { busy = k; try { d = await fn(); ok(msg); } catch (e) { showErr(e); } busy = ''; }
</script>

<PageHead title={$t('tools.nginx_caching')} />
<div class="cl">
	<p>{$t('ngx.user_intro')}</p>
	{#if d}<h2>{$t('ngx.active')}</h2>
		<p class="sw"><Switch on={d.enabled} disabled={!!busy} label={$t('ngx.active')} onchange={() => run('set', () => api.put('/user/web-cache', { enabled: !d.enabled }), 'common.saved')} /> {$t(d.enabled ? 'ngx.is_on' : 'ngx.is_off')}</p>
		<p>{$t('ngx.user_minutes', { n: d.minutes })}</p>
		<h2>{$t('ngx.clear')}</h2><p>{$t('ngx.user_clear')}</p>
		<button class="btn primary sh" disabled={!d.enabled || !!busy} aria-busy={busy === 'clear'} onclick={() => run('clear', () => api.post('/user/web-cache/clear'), 'ngx.cleared')}>{$t('ngx.clear')}</button>
	{/if}
</div>

<style>.sw { display: flex; gap: 10px; align-items: center; }</style>
