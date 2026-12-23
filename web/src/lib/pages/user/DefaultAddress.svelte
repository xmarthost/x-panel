<script>
	// Default Address: what happens to mail for addresses that do not exist in a domain.
	import { AtSign } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import Destination from '$lib/components/Destination.svelte';
	let rows = $state(null);
	let domains = $state([]);
	let domain = $state('');
	let to = $state('');
	let busy = $state(false);
	async function load() {
		try { const [l, a] = await Promise.all([api.get('/user/email/forwarders'), api.get('/user/email/accounts')]); domains = a.domains; domain ||= domains[0] ?? ''; rows = l; }
		catch (e) { rows ??= []; showErr(e); }
	}
	load();
	let cur = $derived(rows?.find((x) => x.source === '@' + domain && !x.destination.startsWith('@'))?.destination ?? '');
	let over = $derived(rows?.find((x) => x.source === '@' + domain && x.destination.startsWith('@'))?.destination ?? '');
	const text = (d) => (!d ? $t('dfa.unknown') : d.startsWith(':fail:') ? $t('dst.to_fail', { text: d.slice(6).trim() }) : d === ':system:' ? $t('dst.to_system') : d === ':blackhole:' ? $t('dst.to_blackhole') : d.startsWith('|') ? $t('dst.to_pipe', { program: d.slice(1) }) : d);
	async function save(e) {
		e.preventDefault(); busy = true;
		try { await api.post('/user/email/forwarders', { source: '*', domain, destination: to }); ok('dfa.saved', { domain }); await load(); } catch (err) { showErr(err); }
		busy = false;
	}
</script>

<PageHead title={$t('tools.default_address')} icon={AtSign} />
<div class="cl">
	<p>{$t('dfa.lead')}</p>
	<h2>{$t('dfa.title')}</h2>
	{#if rows}
		{#if domains.length}
			<form onsubmit={save}>
				<label for="dd"><b>{$t('dfa.for')}</b></label>
				<select id="dd" class="w tight" bind:value={domain}>{#each domains as d}<option>{d}</option>{/each}</select>
				<p class="cur"><b>{$t('dfa.current')}</b>: {text(cur)}</p>
				{#if over}<div class="callout">{$t('dfa.overridden', { to: over.slice(1) })}</div>{/if}
				{#key domain + cur}<Destination bind:value={() => to || cur || ':fail:', (v) => (to = v)} order={['fail', 'address']} />{/key}
				<button class="btn primary sh top" disabled={busy}>{$t('common.change')}</button>
			</form>
		{:else}<p>{$t('v11.no_mail_domains')}</p>{/if}
	{/if}
</div>

<style>
	.tight { margin-bottom: 0; }
	.cur { margin: 0 0 14px; }
	.top { margin-top: 20px; }
</style>
