<script>
	// List Suspended Accounts, with the way back and the way out.
	import { PauseCircle } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { u } from '$lib/nav.js';
	import { allAccounts } from '$lib/accounts.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { session } from '$lib/stores.js';
	import { showErr, ok } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let rows = $state(null), busy = $state(0);
	const load = () => allAccounts().then((a) => (rows = a.filter((x) => x.status === 'suspended'))).catch(showErr);
	load();
	const isAdmin = $derived($session?.user?.role === 'admin');
	async function lift(a) { busy = a.id; try { await api.post(`/admin/accounts/${a.id}/unsuspend`); ok('acc.unsuspended', { user: a.username }); await load(); } catch (e) { showErr(e); } busy = 0; }
</script>

<PageHead title={$t('tools.list_suspended')} icon={PauseCircle} />
{#if rows}
	<div class="tw"><table class="ct">
		<thead><tr><th>{$t('acc.domain')}</th><th>{$t('bka.user_col')}</th><th>{$t('acc.owner')}</th><th>{$t('fn.date_suspended')}</th><th>{$t('acc.reason')}</th><th>{$t('fn.locked')}</th><th></th></tr></thead>
		<tbody>{#each rows as a (a.id)}<tr><td>{a.primary_domain}</td><td>{a.username}</td><td>{a.owner_name || 'root'}</td><td>{a.suspended_at ? $fmt.date(a.suspended_at) : '—'}</td><td>{a.suspend_reason || '—'}</td><td>{$t(a.suspend_locked ? 'fn.yes' : 'fn.no')}</td>
			<td><button class="btn sm" disabled={!!busy || (a.suspend_locked && !isAdmin)} aria-busy={busy === a.id} onclick={() => lift(a)}>{$t('acc.unsuspend')}</button> <a class="btn sm" href={u('/terminate?user=' + a.username)}>{$t('acc.terminate')}</a></td></tr>
		{:else}<tr><td colspan="7">{$t('fn.none_suspended')}</td></tr>{/each}</tbody>
	</table></div>
{:else}<p class="muted">{$t('common.loading')}</p>{/if}
