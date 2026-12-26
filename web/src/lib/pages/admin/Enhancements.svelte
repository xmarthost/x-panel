<script>
	// Manage Account Enhancements: functions that single accounts get on top of their package.
	import { Sparkles } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { allAccounts } from '$lib/accounts.js';
	import { t } from '$lib/i18n/index.js';
	import { norm } from '$lib/search.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let d = $state(null), f = $state(null), who = $state(null), accounts = $state([]), busy = $state(false), q = $state('');
	const load = async () => { try { d = await api.get('/admin/enhancements'); } catch (e) { showErr(e); } };
	load(); allAccounts().then((a) => (accounts = a.filter((x) => x.system_user))).catch(showErr);
	const feats = $derived((d?.features ?? []).map((id) => [id, $t('tools.' + id)]).sort((a, b) => a[1].localeCompare(b[1])).filter(([, l]) => !q || norm(l).includes(norm(q))));
	const shown = $derived(accounts.filter((a) => !q || (a.username + ' ' + a.primary_domain).toLowerCase().includes(q.trim().toLowerCase())));
	async function run(fn) { busy = true; try { await fn(); f = who = null; q = ''; ok('common.saved'); await load(); } catch (e) { showErr(e); } busy = false; }
	const save = (e) => { e.preventDefault(); const b = { name: f.name, features: f.features }; run(() => (f.id ? api.put('/admin/enhancements/' + f.id, b) : api.post('/admin/enhancements', b))); };
	const assign = (e) => { e.preventDefault(); run(() => api.put(`/admin/enhancements/${who.id}/accounts`, { accounts: who.accounts })); };
	async function del(x) { if (!ask('enh.del_q', { name: x.name })) return; try { await api.del('/admin/enhancements/' + x.id); await load(); } catch (e) { showErr(e); } }
	const names = (x) => x.accounts.map((id) => accounts.find((a) => a.id === id)?.username).filter(Boolean).join(', ');
</script>

<PageHead title={$t('tools.account_enhancements')} icon={Sparkles} />
{#if d}<div class="cl">
{#if f}
	<h2 class="first">{$t(f.id ? 'enh.edit' : 'enh.add')}</h2>
	<form onsubmit={save}><label for="en"><b>{$t('enh.name')}</b></label><input id="en" class="w gap" bind:value={f.name} required maxlength="64" />
		<b>{$t('enh.features')}</b><p>{$t('enh.features_help')}</p><input type="search" bind:value={q} placeholder={$t('common.search')} aria-label={$t('common.search')} onkeydown={(e) => e.key === 'Enter' && e.preventDefault()} />
		<ul>{#each feats as [id, l] (id)}<li><label><input type="checkbox" value={id} bind:group={f.features} /> {l}</label></li>{/each}</ul>
		<button class="btn primary" disabled={busy || !f.features.length}>{$t('common.save')}</button> <button type="button" class="btn" onclick={() => (f = null)}>{$t('common.cancel')}</button></form>
{:else if who}
	<h2 class="first">{$t('enh.accounts_of', { name: who.name })}</h2>
	<form onsubmit={assign}><input type="search" bind:value={q} placeholder={$t('common.search')} aria-label={$t('common.search')} onkeydown={(e) => e.key === 'Enter' && e.preventDefault()} />
		<ul>{#each shown as a (a.id)}<li><label><input type="checkbox" value={a.id} bind:group={who.accounts} /> {a.username} ({a.primary_domain})</label></li>{:else}<li>{$t('common.none')}</li>{/each}</ul>
		<button class="btn primary" disabled={busy}>{$t('common.save')}</button> <button type="button" class="btn" onclick={() => (who = null)}>{$t('common.cancel')}</button></form>
{:else}
	<p>{$t('enh.intro')}</p>
	<p><button class="btn primary" onclick={() => (f = { name: '', features: [] })}>{$t('enh.add')}</button></p>
	<table class="ct"><thead><tr><th>{$t('enh.name')}</th><th>{$t('enh.features')}</th><th>{$t('enh.accounts')}</th><th>{$t('common.actions')}</th></tr></thead><tbody>
		{#each d.enhancements as x (x.id)}<tr><td>{x.name}</td><td>{x.features.map((i) => $t('tools.' + i)).join(', ')}</td><td>{names(x) || '—'}</td>
			<td><button class="linkbtn" onclick={() => (who = { id: x.id, name: x.name, accounts: [...x.accounts] })}>{$t('enh.assign')}</button> <button class="linkbtn" onclick={() => (f = { id: x.id, name: x.name, features: [...x.features] })}>{$t('common.edit')}</button> <button class="linkbtn" onclick={() => del(x)}>{$t('common.delete')}</button></td></tr>
		{:else}<tr><td colspan="4" class="none">{$t('enh.none')}</td></tr>{/each}
	</tbody></table>
{/if}
</div>{/if}

<style>ul { list-style: none; padding: 0; margin: 12px 0; columns: 260px 3; max-height: 420px; overflow: auto; } li label { display: flex; gap: 6px; font-weight: 400; margin: 0 0 6px; } input[type='search'] { max-width: 420px; }</style>
