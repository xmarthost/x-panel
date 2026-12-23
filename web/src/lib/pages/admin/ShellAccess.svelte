<script>
	// Manage Shell Access: normal, jailed or no shell for every account; a click saves at once.
	import { Terminal } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { allAccounts } from '$lib/accounts.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok, ask, showWarnings } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	const STATES = ['normal', 'jailed', 'none'];
	let rows = $state(null);
	let q = $state('');
	let show = $state({ normal: true, jailed: true, none: true });
	let busy = $state(false);
	const load = () => allAccounts().then((a) => (rows = a.filter((x) => x.system_user))).catch(showErr);
	load();
	let list = $derived((rows ?? []).filter((a) => show[a.shell] && (a.username + ' ' + a.primary_domain).toLowerCase().includes(q.trim().toLowerCase())));
	async function set(accounts, shell) {
		busy = true;
		let n = 0;
		try { for (const a of accounts) if (a.shell !== shell) { showWarnings(await api.put('/admin/accounts/' + a.id + '/modify', { shell })); a.shell = shell; n++; } } catch (e) { showErr(e); }
		if (n) ok('shellx.saved', { n });
		busy = false;
		load();
	}
	const all = (s) => ask('shellx.confirm_all', { n: list.length, state: $t('shellx.' + s) }) && set(list, s);
</script>

<PageHead title={$t('tools.manage_shell')} icon={Terminal} />
{#if rows}
	<div class="top">
		<div><input type="search" bind:value={q} placeholder={$t('shellx.search')} aria-label={$t('shellx.search')} />
			<div class="flt">{#each STATES as s}<label><input type="checkbox" bind:checked={show[s]} /> {$t('shellx.short_' + s)}</label>{/each}</div></div>
		{#each STATES as s}<div class="col"><b>{$t('shellx.' + s)}</b><button class="btn primary" disabled={busy || !list.length} onclick={() => all(s)}>{$t('shellx.apply_all')}</button></div>{/each}
	</div>
	<p class="small"><i>* {$t('shellx.note')}</i></p>
	<div class="tw"><table class="st">
		<thead><tr><th>{$t('shellx.user')}</th><th>{$t('domains.domain')}</th>{#each STATES as s}<th>{$t('shellx.' + s)}{s === 'normal' ? '*' : ''}</th>{/each}</tr></thead>
		<tbody>{#each list as a (a.id)}<tr><td>{a.username}</td><td>{a.primary_domain}</td>
			{#each STATES as s}<td class="c"><input type="radio" name={'sh-' + a.id} checked={a.shell === s} disabled={busy} aria-label={a.username + ': ' + $t('shellx.' + s)} onchange={() => set([a], s)} /></td>{/each}</tr>
		{:else}<tr><td colspan="5" class="empty">{$t('common.none')}</td></tr>{/each}</tbody>
	</table></div>
{/if}

<style>
	.top { display: flex; gap: 10px; align-items: flex-end; flex-wrap: wrap; margin-bottom: 18px; }
	.top input[type='search'] { width: 190px; min-height: 28px; }
	.flt { display: flex; gap: 10px; font-size: 13px; margin-top: 6px; }
	.flt label { display: inline-flex; gap: 5px; align-items: center; }
	.col { display: grid; gap: 12px; text-align: center; font-size: 13px; }
	.col .btn { justify-content: center; min-width: 112px; }
	.st { border-collapse: collapse; background: var(--card); font-size: 13.5px; }
	.st th, .st td { border: 1px solid var(--border-strong); padding: 8px 9px; text-align: left; }
	.st th { background: var(--card-2); text-align: center; font-size: 13px; }
	.st tbody tr:nth-child(even) { background: var(--card-2); }
	.st .c { text-align: center; }
</style>
