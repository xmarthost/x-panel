<script>
	// Optimize Website: which content the sites send compressed.
	import { Info } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { u } from '$lib/nav.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let mode = $state(null), types = $state(''), busy = $state(false);
	const fill = (r) => { mode = r.compress?.mode ?? ''; types = r.compress?.types?.length ? r.compress.types.join(' ') : 'text/html text/plain text/xml'; };
	api.get('/user/web/account').then(fill).catch(showErr);
	async function save(e) { e.preventDefault(); busy = true; try { fill(await api.put('/user/web/account/compress', { mode, types: mode === 'types' ? types.split(/[\s,]+/).filter(Boolean) : [] })); ok('opt.saved'); } catch (e2) { showErr(e2); } busy = false; }
</script>

<PageHead title={$t('tools.optimize')} />
<div class="cl">
	<p>{$t('opt.intro')}</p>
	<div class="alert info"><Info size={18} /><div>{$t('opt.php')} <a href={u('/php-ini')}>{$t('tools.php_ini')}</a></div></div>
	<h2>{$t('opt.title')}</h2><p>{$t('opt.text')}</p>
	{#if mode !== null}<form onsubmit={save}>
		{#each ['', 'off', 'all', 'types'] as m}<label class="rd"><input type="radio" name="c" checked={mode === m} onchange={() => (mode = m)} /> {$t('opt.m_' + (m || 'default'))}</label>{/each}
		<input class="w ty" bind:value={types} disabled={mode !== 'types'} required={mode === 'types'} aria-label={$t('opt.m_types')} spellcheck="false" />
		<button class="btn primary sh" disabled={busy} aria-busy={busy}>{$t('opt.save')}</button>
	</form>{/if}
</div>

<style>.rd { margin: 0 0 10px !important; } .ty { display: block; margin: 0 0 20px 20px; }</style>
