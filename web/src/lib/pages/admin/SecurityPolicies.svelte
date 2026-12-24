<script>
	import { ListChecks } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { u } from '$lib/nav.js';
	import { loadSession } from '$lib/stores.js';
	import { showErr, ok } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let p = $state(null), busy = $state(false);
	api.get('/admin/security-policy').then((r) => (p = r)).catch(showErr);
	async function save(e) {
		e.preventDefault(); busy = true;
		try { p = await api.put('/admin/security-policy', p); ok('common.saved'); await loadSession(); } catch (err) { showErr(err); }
		busy = false;
	}
</script>

<PageHead title={$t('tools.security_policies')} icon={ListChecks} />
<p>{$t('spol.intro')}</p>
{#if p}<form onsubmit={save}>
	<div class="bx"><h3>{$t('spol.items')}</h3>
		<label><input type="checkbox" bind:checked={p.known_ip} /> {$t('spol.known_ip')}</label>
		{#if p.known_ip}<p>{$t('spol.known_ip_help')}</p>{/if}
		<label><input type="checkbox" bind:checked={p.two_factor} /> {$t('spol.two_factor')}</label>
		{#if p.two_factor}<p>{$t('spol.two_factor_help')}</p>{/if}
		<label><input type="checkbox" bind:checked={p.strength} /> {$t('spol.strength')}</label>
		{#if p.strength}<p>{$t('spol.strength_help')} <a href={u('/password-strength')}>{$t('tools.password_strength')}</a></p>{/if}
		<label><input type="checkbox" bind:checked={p.age} /> {$t('spol.age')}</label>
		{#if p.age}<p><label class="in" for="sp-a">{$t('spol.max_age')}</label> <input id="sp-a" type="number" min="1" max="3650" required bind:value={p.max_age} /></p>{/if}
	</div>
	<div class="bx"><h3>{$t('spol.scope')}</h3><p class="z">{$t('spol.scope_text')}</p></div>
	<p>{$t('spol.after')}</p>
	<button class="btn primary" disabled={busy} aria-busy={busy}>{$t('common.save')}</button>
</form>{:else}<p class="muted">{$t('common.loading')}</p>{/if}

<style>
	.bx { max-width: 503px; border: 6px solid #dcdcdc; background: var(--card); padding: 10px 14px; margin: 24px 0 16px; font-size: 13px; }
	:global(:root[data-theme='dark']) .bx { border-color: var(--border); }
	h3 { margin: 0 0 12px; font-size: 12px; font-weight: 700; } .bx label { display: block; margin: 0 0 1px; font-weight: 400; } .bx p { margin: 2px 0 10px 20px; color: var(--muted); } .bx .z { margin-left: 0; } .bx .in { display: inline; }
	input[type='number'] { width: 80px; height: 26px; min-height: 0; padding: 2px 6px; } form > button { min-width: 90px; }
</style>
