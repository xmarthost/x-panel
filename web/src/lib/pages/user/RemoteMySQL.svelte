<script>
	import { Network, Trash2 } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';

	let res = $state(null);
	let host = $state('');
	let note = $state('');
	let busy = $state(false);
	async function load() {
		try { res = await api.get('/user/databases/remote'); } catch (err) { showErr(err); }
	}
	async function add(e) {
		e.preventDefault(); busy = true;
		try { await api.post('/user/databases/remote', { host: host.trim(), note: note.trim() }); host = ''; note = ''; ok('common.saved'); load(); } catch (err) { showErr(err); }
		busy = false;
	}
	async function del(h) {
		if (!ask('dbx.confirm_remove_host', { host: h.host })) return;
		try { await api.del('/user/databases/remote/' + h.id); ok('common.deleted'); load(); } catch (err) { showErr(err); }
	}
	load();
</script>

<PageHead title={$t('tools.remote_mysql')} icon={Network} />
<p>{$t('dbx.remote_desc')}</p>

<section class="cl">
	{#if res && !res.enabled}<div class="callout" role="status">{$t('dbx.remote_disabled')}</div>{/if}
	<h2>{$t('dbx.add_host')}</h2>
	<form onsubmit={add}>
		<label for="rh"><b>{$t('dbx.host')}</b></label><input id="rh" class="w" bind:value={host} required maxlength="60" placeholder={$t('dbx.host_ph')} disabled={!res?.enabled} />
		<label for="rn"><b>{$t('dbx.note')}</b></label><input id="rn" class="w" bind:value={note} maxlength="100" disabled={!res?.enabled} />
		<p class="muted small">{$t('dbx.host_help')}</p>
		<button class="btn primary" disabled={busy || !res?.enabled} aria-busy={busy}>{$t('dbx.add_host')}</button>
	</form>
	<h2>{$t('dbx.hosts')}</h2>
	<div class="tw"><table class="lt">
		<thead><tr><th>{$t('dbx.host')}</th><th>{$t('dbx.mysql_host')}</th><th>{$t('dbx.note')}</th><th>{$t('common.actions')}</th></tr></thead>
		<tbody>
			{#each res?.hosts ?? [] as h}
				<tr><td>{h.host}</td><td><code>{h.mysql_host}</code></td><td>{h.note}</td>
					<td><button class="linkbtn" onclick={() => del(h)} aria-label={$t('common.delete') + ' ' + h.host}><Trash2 size={13} /> {$t('common.delete')}</button></td></tr>
			{:else}<tr><td colspan="4" class="empty">{$t('common.none')}</td></tr>{/each}
		</tbody>
	</table></div>
	{#if res}<p><small>{$t('dbx.remote_note', { port: res.port, n: res.max_hosts })}</small></p>
	<p><small>{$t('dbx.max_conn_info', { n: res.max_user_connections || $t('dbx.unlimited') })}</small></p>{/if}
</section>

<style>.w { display: block; margin-bottom: 16px; }</style>
