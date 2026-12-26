<script>
	// Configure ClamAV Scanner: which parts of an account its owner may scan.
	import { ShieldCheck } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { allAccounts } from '$lib/accounts.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import AccountPicker from '$lib/components/AccountPicker.svelte';
	const ALL = ['home', 'mail', 'ftp', 'web'];
	let d = $state(null), all = $state([]), own = $state([]), same = $state(true), accounts = $state([]), sel = $state(''), busy = $state(false);
	const user = $derived(accounts.find((a) => String(a.id) === String(sel))?.username);
	const take = (r) => { d = r; all = r.scopes; };
	api.get('/admin/virus-scan/config').then(take).catch(showErr);
	allAccounts().then((a) => (accounts = a.filter((x) => x.system_user))).catch(showErr);
	$effect(() => { if (user && d) { same = !d.users[user]; own = d.users[user] ?? d.scopes; } });
	async function save(e, body) { e.preventDefault(); busy = true; try { take(await api.put('/admin/virus-scan/config', body)); ok('common.saved'); } catch (x) { showErr(x); } busy = false; }
</script>

<PageHead title={$t('tools.clamav_config')} icon={ShieldCheck} />
{#if d}<div class="cl">
	<h2 class="first">{$t('vsc.c_all')}</h2><p>{$t('vsc.c_all_desc')}</p>
	<form onsubmit={(e) => save(e, { scopes: all })}>
		{#each ALL as x}<label class="ck"><input type="checkbox" value={x} bind:group={all} /> {$t('vsc.s_' + x)}</label>{/each}
		<button class="btn primary" disabled={busy}>{$t('common.save')}</button>
	</form>
	<h2>{$t('vsc.c_user')}</h2><p>{$t('vsc.c_user_desc')}</p>
	<AccountPicker {accounts} bind:value={sel} />
	{#if user}<form class="u" onsubmit={(e) => save(e, { user, scopes: own, global: same })}>
		<h3>{user}</h3>
		<label class="ck"><input type="checkbox" bind:checked={same} /> {$t('vsc.c_same')}</label>
		{#each ALL as x}<label class="ck in"><input type="checkbox" value={x} bind:group={own} disabled={same} /> {$t('vsc.s_' + x)}</label>{/each}
		<button class="btn primary" disabled={busy}>{$t('common.save')}</button>
	</form>{/if}
</div>{/if}

<style>.ck { display: flex; gap: 6px; align-items: center; margin: 0 0 8px; font-weight: 400; } .in { margin-left: 20px; } .u { margin-top: 18px; } .btn { margin-top: 8px; }</style>
