<script>
	// Which accounts the scheduled backups include.
	import { UserCheck, ChevronDown } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { norm } from '$lib/search.js';
	import { showErr } from '$lib/util.js';
	import { TableState } from '$lib/table.svelte.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import ListBar from '$lib/components/ListBar.svelte';
	import SortTh from '$lib/components/SortTh.svelte';
	import Switch from '$lib/components/Switch.svelte';
	let all = $state(null), auto = $state(true), q = $state(''), menu = $state(false), busy = $state(false);
	function take(r) { all = r.accounts; auto = r.auto; }
	api.get('/admin/backups/users').then(take).catch(showErr);
	const tbl = new TableState(() => (all ?? []).filter((a) => !q || norm(a.username + ' ' + a.domain).includes(norm(q))), { key: 'username', dir: 1, size: 10 });
	async function set(accounts, enabled) {
		busy = true; menu = false;
		try { take(await api.put('/admin/backups/users', { accounts, enabled })); } catch (e) { showErr(e); all = [...all]; }
		busy = false;
	}
</script>

<svelte:window onclick={() => (menu = false)} onkeydown={(e) => e.key === 'Escape' && (menu = false)} />
<PageHead title={$t('tools.backup_users')} icon={UserCheck} />
<p>{$t('bka.users_text')}</p>
{#if !auto}<div class="callout">{$t('bka.users_off')}</div>{/if}
<ListBar {tbl} bind:search={q} label={$t('bka.filter')}>
	{#snippet left()}<div class="m"><button class="btn sm" aria-haspopup="true" aria-expanded={menu} disabled={busy || !all} onclick={(e) => { e.stopPropagation(); menu = !menu; }}>{$t('bka.account_actions')} <ChevronDown size={12} /></button>
		{#if menu}<div class="l"><button onclick={() => set([], true)}>{$t('bka.enable_all')}</button><button onclick={() => set([], false)}>{$t('bka.disable_all')}</button></div>{/if}</div>{/snippet}
</ListBar>
<table class="lt"><thead><tr><SortTh {tbl} key="username" label={$t('bka.user_col')} /><SortTh {tbl} key="domain" label={$t('acc.domain')} /><SortTh {tbl} key="off" label={$t('bka.users_col')} /></tr></thead><tbody>
	{#each tbl.page as a (a.id)}<tr><td>{a.username}</td><td>{a.domain}</td><td><span class="sw"><Switch on={!a.off} label={a.username} disabled={busy} onchange={(v) => set([a.id], v)} /> {$t(a.off ? 'common.disabled' : 'common.enabled')}</span></td></tr>
	{:else}<tr><td colspan="3" class="empty">{$t(all ? 'backup.admin_empty' : 'common.loading')}</td></tr>{/each}</tbody></table>

<style>
	p { font-size: 13.5px; } .sw { display: inline-flex; gap: 8px; align-items: center; } .m { position: relative; }
	.l { position: absolute; z-index: 10; top: 32px; left: 0; min-width: 190px; padding: 5px 0; background: var(--card); border: 1px solid var(--border-strong); border-radius: 4px; box-shadow: var(--shadow-lg); }
	.l button { display: block; width: 100%; padding: 6px 16px; border: 0; background: none; text-align: left; font: inherit; font-size: 13.5px; color: var(--text); cursor: pointer; } .l button:hover { background: var(--card-2); }
</style>
