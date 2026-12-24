<script>
	// Force Password Change: tick the users who have to choose a new password at their next login.
	import { KeyRound } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { allAccounts } from '$lib/accounts.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let rows = $state(null), on = $state([]), busy = $state(false);
	const reset = () => (on = rows.filter((a) => a.must_change_password).map((a) => a.id));
	const load = () => allAccounts().then((a) => { rows = a.filter((x) => x.role !== 'admin'); reset(); }).catch(showErr);
	load();
	let changed = $derived((rows ?? []).filter((a) => !!a.must_change_password !== on.includes(a.id)));
	async function save() {
		busy = true;
		try { for (const a of changed) await api.put('/admin/accounts/' + a.id + '/flags', { must_change_password: on.includes(a.id) }); ok('common.saved'); } catch (e) { showErr(e); }
		await load();
		busy = false;
	}
</script>

<PageHead title={$t('tools.force_password')} icon={KeyRound} />
<div class="cl">
	<p>{$t('fn.force_desc')}</p>
	{#if rows}
		<div class="b"><button class="btn" onclick={() => (on = rows.map((a) => a.id))}>{$t('fn.select_all')}</button><button class="btn" onclick={() => (on = [])}>{$t('fn.unselect_all')}</button><button class="btn" onclick={reset}>{$t('fn.reset')}</button></div>
		<div class="tw"><table class="gt">
			<thead><tr><th>{$t('shellx.user')}</th><th>{$t('domains.domain')}</th><th>{$t('fn.forced')}</th></tr></thead>
			<tbody>{#each rows as a (a.id)}<tr><td>{a.username}</td><td>{a.primary_domain}</td><td class="c"><input type="checkbox" bind:group={on} value={a.id} aria-label={a.username} /></td></tr>
			{:else}<tr><td colspan="3">{$t('sys.none')}</td></tr>{/each}</tbody>
		</table></div>
		<button class="btn primary" disabled={busy || !changed.length} aria-busy={busy} onclick={save}>{$t('fn.submit')}</button>
	{:else}<p class="muted">{$t('common.loading')}</p>{/if}
</div>

<style>.b { display: flex; gap: 10px; margin-bottom: 14px; } .b .btn { min-width: 88px; justify-content: center; } .tw { margin-bottom: 18px; }</style>
