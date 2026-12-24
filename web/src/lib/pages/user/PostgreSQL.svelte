<script>
	import { Database, Trash2, KeyRound } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';

	let res = $state(null);
	let name = $state('');
	let password = $state('');
	let busy = $state(false);
	const installed = $derived(res?.status?.status === 'ok');
	async function load() {
		try { res = await api.get('/user/postgresql'); } catch (err) { showErr(err); }
	}
	async function create(e) {
		e.preventDefault(); busy = true;
		try { await api.post('/user/postgresql', { name: name.trim(), password }); name = ''; password = ''; ok('common.saved'); load(); } catch (err) { showErr(err); }
		busy = false;
	}
	async function del(d) {
		if (!ask('dbx.pg_confirm_delete', { name: d.name })) return;
		try { await api.del('/user/postgresql/' + d.id); ok('common.deleted'); load(); } catch (err) { showErr(err); }
	}
	async function pw(d) {
		const p = prompt($t('dbx.pg_new_password', { name: d.name }));
		if (!p) return;
		try { await api.put('/user/postgresql/' + d.id + '/password', { password: p }); ok('common.saved'); } catch (err) { showErr(err); }
	}
	const size = (b) => (b / 1048576).toFixed(1) + ' MB';
	load();
</script>

<PageHead title={$t('tools.postgresql')} icon={Database} />
<p>{$t('dbx.pg_desc')}</p>

<section class="cl">
	{#if res && !installed}
		<p class="callout" role="status">{res.status.status === 'not_installed' ? $t('dbx.pg_not_installed') : $t('dbx.pg_unreachable')} {res.status.reason ?? ''}</p>
	{:else if res}<p><small>{$t('dbx.pg_version', { v: res.status.version })}</small></p>{/if}
	<h2>{$t('dbx.pg_new')}</h2>
	<form onsubmit={create}>
		<label for="pn"><b>{$t('dbx.pg_name')}</b></label><div class="ig f"><span class="at">{res?.prefix}</span><input id="pn" bind:value={name} required maxlength="50" pattern="[a-z0-9_]+" disabled={!installed} /></div>
		<label for="pp"><b>{$t('common.password')}</b></label><input id="pp" class="f" type="password" bind:value={password} required minlength="10" autocomplete="new-password" disabled={!installed} />
		<button class="btn primary" disabled={busy || !installed} aria-busy={busy}>{$t('common.create')}</button>
	</form>
	<p><small>{$t('dbx.pg_help')}</small></p>
	<h2>{$t('dbx.pg_list')}</h2>
	<div class="tw"><table class="lt">
		<thead><tr><th>{$t('dbx.pg_name')}</th><th>{$t('dbx.pg_role')}</th><th>{$t('dbx.size')}</th><th>{$t('common.actions')}</th></tr></thead>
		<tbody>
			{#each res?.databases ?? [] as d}
				<tr><td>{d.name}</td><td>{d.role}</td><td>{size(d.size_bytes)}</td>
					<td><button class="btn sm" onclick={() => pw(d)} aria-label={$t('dbx.pg_change_password')} disabled={!installed}><KeyRound size={15} /></button>
						<button class="btn sm" onclick={() => del(d)} aria-label={$t('common.delete')} disabled={!installed}><Trash2 size={15} /></button></td></tr>
			{:else}<tr><td colspan="4" class="empty">{$t('common.none')}</td></tr>{/each}
		</tbody>
	</table></div>
</section>

<style>.f { width: 420px; max-width: 100%; margin-bottom: 16px; } input.f { display: block; }</style>
