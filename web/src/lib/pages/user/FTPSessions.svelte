<script>
	// FTP Connections: who is connected now, with a button to end a connection.
	import { XCircle } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let list = $state(null);
	let busy = $state(false);
	async function load() { busy = true; try { list = (await api.get('/user/ftp/sessions')).sessions; } catch (e) { list ??= []; showErr(e); } busy = false; }
	load();
	async function end(s) {
		if (!ask('ftp.confirm_end', { login: s.login, ip: s.peer })) return;
		try { await api.del('/user/ftp/sessions/' + s.pid); ok('ftp.ended', { login: s.login }); setTimeout(load, 600); } catch (e) { showErr(e); }
	}
	const doing = (s) => $t({ IDLE: 'ftp.st_idle', DL: 'ftp.st_down', UL: 'ftp.st_up' }[s.state] ?? 'ftp.st_busy');
</script>

<PageHead title={$t('tools.ftp_connections')} />
<div class="cl">
	<p>{$t('ftp.sess_lead')}</p>
	<h2>{$t('ftp.sess_title')}</h2>
	<p>{$t('ftp.sess_reload')}</p>
	<p><button class="btn primary sh" disabled={busy} onclick={load}>{$t('ftp.reload')}</button></p>
	<div class="tw"><table class="ct">
		<thead><tr><th>{$t('ftp.s_user')}</th><th>{$t('ftp.s_from')}</th><th>{$t('ftp.s_time')}</th><th>{$t('common.status')}</th><th>{$t('ftp.s_pid')}</th><th>{$t('common.actions')}</th></tr></thead>
		<tbody>{#each list ?? [] as s (s.pid)}<tr><td>{s.login}</td><td>{s.peer}</td><td>{$fmt.date(s.since)}</td><td>{doing(s)}{#if s.file} <small>{s.file}</small>{/if}</td><td>{s.pid}</td>
			<td><button class="linkbtn" onclick={() => end(s)}><XCircle size={13} /> {$t('ftp.disconnect')}</button></td></tr>
		{:else}<tr><td colspan="6" class="none">{list ? $t('ftp.sess_none') : $t('common.loading')}</td></tr>{/each}</tbody>
	</table></div>
</div>
