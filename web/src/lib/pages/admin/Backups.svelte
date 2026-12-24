<script>
	// Backup configuration: schedule and retention, further destinations, results of the restore tests.
	import { Archive } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { u } from '$lib/nav.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import Tabs from '$lib/components/Tabs.svelte';
	import Modal from '$lib/components/Modal.svelte';
	let tab = $state('settings'), p = $state(null), saved = '', rows = $state(null), busy = $state('');
	let dests = $state(null), open = $state(false), d = $state({}), left = $state(false);
	const lang = document.documentElement.lang || 'en';
	const DAYS = Array.from({ length: 7 }, (_, i) => new Date(2023, 0, 1 + i).toLocaleDateString(lang, { weekday: 'long' }));
	function show(v) { saved = JSON.stringify(v); p = v; }
	const load = () => api.get('/admin/backups/overview').then((r) => { rows = r.accounts; if (!p) show(r.policy); }).catch(showErr);
	load();
	api.get('/admin/backups/targets').then((r) => (dests = r.targets)).catch(showErr);
	async function save(e) {
		e.preventDefault(); busy = 'save';
		try { show(await api.put('/admin/backups/policy', p)); ok('adminx.saved'); } catch (err) { showErr(err); }
		busy = '';
	}
	async function verify(a) {
		busy = a.username;
		try { await api.post('/admin/accounts/' + a.account_id + '/backups/verify'); } catch (e) { showErr(e); }
		busy = ''; load();
	}
	function edit(x) { d = x ? { ...x, access_key: '', secret_key: '' } : { kind: 's3', name: '', path: '', host: '', user: '', port: 22, endpoint: '', bucket: '', region: '', access_key: '', secret_key: '', enabled: true }; open = true; }
	async function saveDest(e) {
		e.preventDefault(); busy = 'dest';
		const { id, name, kind, path, host, user, port, endpoint, bucket, region, access_key, secret_key, enabled } = d;
		const body = { name, kind, path, host, user, port: Number(port) || 0, endpoint, bucket, region, access_key, secret_key, enabled };
		try { dests = (await (id ? api.put('/admin/backups/targets/' + id, body) : api.post('/admin/backups/targets', body))).targets; open = false; ok('adminx.saved'); } catch (err) { showErr(err); }
		busy = '';
	}
	async function check(x) {
		busy = 'c' + x.id;
		try { dests = (await api.post('/admin/backups/targets/' + x.id + '/check')).targets; if (!dests.find((y) => y.id === x.id)?.check_error) ok('bka.check_ok'); } catch (e) { showErr(e); }
		busy = '';
	}
	async function del(x) {
		if (!ask('bka.dest_delete', { name: x.name })) return;
		try { dests = (await api.del('/admin/backups/targets/' + x.id)).targets; } catch (e) { showErr(e); }
	}
	async function keys() {
		try {
			const r = await api.post('/admin/backups/keys');
			const a = document.createElement('a');
			a.href = URL.createObjectURL(new Blob([r.csv], { type: 'text/csv' })); a.download = 'backup-passwords.csv'; a.click();
			setTimeout(() => URL.revokeObjectURL(a.href), 1000); left = true;
		} catch (e) { showErr(e); }
	}
	const where = (x) => (x.kind === 's3' ? x.endpoint.replace(/^https?:\/\//, '') + '/' + x.bucket + (x.path ? '/' + x.path : '') : x.kind === 'sftp' ? (x.user ? x.user + '@' : '') + x.host + ':' + x.path : x.path);
	const color = (s) => (s === 'ok' ? 'green' : s === 'failed' || s === 'error' ? 'red' : 'amber');
</script>

{#snippet tick(key, sub)}<label class="k"><input type="checkbox" bind:checked={p[key]} /> <b>{$t('bka.' + key)}</b></label>{#if sub}<p class="s">{$t('bka.' + key + '_sub')}</p>{/if}{/snippet}
{#snippet keep(key)}<div class="in"><b>{$t('bka.retention')}</b><p class="s0">{$t('bka.' + key + '_sub')}</p><div class="ig n"><input type="number" min="1" max="1000" required aria-label={$t('bka.' + key + '_sub')} bind:value={p[key]} /><span>{$t('bka.backups')}</span></div></div>{/snippet}

<PageHead title={$t('tools.backup_config')} icon={Archive} />
<Tabs items={[['settings', $t('bka.tab_settings')], ['dest', $t('bka.tab_dest')], ['results', $t('bka.tab_results')]]} bind:value={tab} label={$t('tools.backup_config')} />

{#if tab === 'settings'}
	{#if p}<form class="f" onsubmit={save}>
		<h2>{$t('bka.status')}</h2>
		{@render tick('auto', true)}
		<fieldset disabled={!p.auto}>
			<h2>{$t('bka.global')}</h2>
			<b>{$t('bka.type')}</b><p class="s0">{$t('bka.type_text')}</p>
			{@render tick('check_space', true)}
			{#if p.check_space}<div class="in n2"><input type="number" min="1" required bind:value={p.min_free} aria-label={$t('bka.check_space')} /><label><input type="radio" value="pct" bind:group={p.min_free_unit} /> %</label><label><input type="radio" value="mb" bind:group={p.min_free_unit} /> MB</label></div>{/if}
			{#each ['run_timeout', 'restore_timeout'] as k}<label class="b" for="bk-{k}">{$t('bka.' + k)}</label><p class="s0">{$t('bka.' + k + '_sub')}</p><div class="ig n"><input id="bk-{k}" type="number" min="600" max="43200" required bind:value={p[k]} /><span>{$t('bka.seconds')}</span></div>{/each}

			<h2>{$t('bka.schedule')}</h2>
			<label class="b" for="bk-h">{$t('bka.hour')}</label><p class="s0">{$t('bka.hour_sub')}</p>
			<select id="bk-h" class="n" bind:value={p.hour}>{#each Array(24) as _, h}<option value={h}>{String(h).padStart(2, '0')}:00</option>{/each}</select>
			<div class="gap2"></div>
			{@render tick('daily')}
			{#if p.daily}<div class="in days">{#each DAYS as n, i}<label><input type="checkbox" value={i} bind:group={p.daily_days} /> {n}</label>{/each}</div>{@render keep('keep_daily')}{/if}
			{@render tick('weekly')}
			{#if p.weekly}<div class="in days">{#each DAYS as n, i}<label><input type="radio" value={i} bind:group={p.weekly_day} /> {n}</label>{/each}</div>{@render keep('keep_weekly')}{/if}
			{@render tick('monthly')}
			{#if p.monthly}<div class="in days">{#each [1, 15] as n}<label><input type="checkbox" value={n} bind:group={p.monthly_days} /> {$t('bka.day_' + n)}</label>{/each}</div>{@render keep('keep_monthly')}{/if}
			{@render tick('strict', true)}

			<h2>{$t('bka.what')}</h2>
			<p class="k"><b>{$t('bka.accounts')}</b> <a class="btn sm" href={u('/backup-users')}>{$t('bka.choose')}</a></p>
			{@render tick('suspended', true)}
			{@render tick('databases', true)}
			<h2>{$t('bka.dir')}</h2><p class="s0"><code>/var/backups/xpanel</code> — {$t('bka.dir_sub')}</p>
		</fieldset>
		<p class="end"><button class="btn primary" disabled={!!busy} aria-busy={busy === 'save'}>{$t('bka.save')}</button> <button type="button" class="btn" onclick={() => show(JSON.parse(saved))}>{$t('bka.reset')}</button></p>
	</form>{:else}<p class="muted">{$t('common.loading')}</p>{/if}
{:else if tab === 'dest'}
	<p>{$t('bka.dest_text')}</p>
	<div class="callout">{$t('bka.keys_text')} <button class="linkbtn" onclick={keys}>{$t('bka.keys')}</button>{#if left} — {$t('bka.keys_safe')}{/if}</div>
	<p><button class="btn primary" onclick={() => edit()}>{$t('bka.dest_add')}</button></p>
	<table class="lt"><thead><tr>{#each ['dest_name', 'dest_kind', 'dest_where', 'dest_copied', 'dest_state'] as k}<th><b>{$t('bka.' + k)}</b></th>{/each}<th><b>{$t('common.actions')}</b></th></tr></thead><tbody>
		{#each dests ?? [] as x (x.id)}<tr class:warn={x.check_error || x.copy_error}><td>{x.name}</td><td>{$t('bka.kind_' + x.kind)}</td><td class="w">{where(x)}</td><td>{x.copied_at ? $fmt.date(x.copied_at) : '—'}</td>
			<td class="w">{x.check_error || x.copy_error || (!x.enabled ? $t('common.disabled') : x.checked_at ? $t('bka.checked') : $t('bka.unchecked'))}</td>
			<td class="acts"><button class="linkbtn" disabled={!!busy} aria-busy={busy === 'c' + x.id} onclick={() => check(x)}>{$t('bka.check')}</button> <button class="linkbtn" onclick={() => edit(x)}>{$t('common.edit')}</button> <button class="linkbtn" onclick={() => del(x)}>{$t('common.delete')}</button></td></tr>
		{:else}<tr><td colspan="6" class="empty">{$t(dests ? 'bka.dest_none' : 'common.loading')}</td></tr>{/each}</tbody></table>
{:else}
	<p>{$t('bka.results_text')}</p>
	<table class="lt"><thead><tr>{#each ['backup.col_account', 'backup.verify_title', 'backup.col_checked', 'backup.col_files', 'backup.col_mismatches', 'backup.col_last_run', 'backup.col_retention', 'common.actions'] as k}<th><b>{$t(k)}</b></th>{/each}</tr></thead><tbody>
		{#each rows ?? [] as a (a.account_id)}<tr>
			<td>{a.username}</td><td>{#if a.verification}<span class="badge {color(a.verification.status)}" title={a.verification.error}>{$t('backup.verify_' + a.verification.status)}</span>{:else}—{/if}</td>
			<td>{a.verification ? $fmt.date(a.verification.finished_at || a.verification.started_at) : '—'}</td><td>{a.verification?.files_checked ?? '—'}</td><td>{a.verification?.mismatches ?? '—'}</td>
			<td>{#if a.last_run}<span class="badge {color(a.last_run.status)}" title={a.last_run.error}>{$t('backup.run_' + a.last_run.status)}</span> {$fmt.date(a.last_run.started_at)}{:else}—{/if}</td>
			<td>{#if a.last_run?.retention_status}<span title={a.last_run.retention_error}>{$t('backup.ret_' + a.last_run.retention_status)}</span>{:else}—{/if}</td>
			<td><button class="linkbtn" disabled={!!busy} aria-busy={busy === a.username} onclick={() => verify(a)}>{$t(busy === a.username ? 'backup.verify_running' : 'backup.verify_now')}</button></td></tr>
		{:else}<tr><td colspan="8" class="empty">{$t(rows ? 'backup.admin_empty' : 'common.loading')}</td></tr>{/each}</tbody></table>
{/if}

<Modal bind:open title={$t(d.id ? 'bka.dest_edit' : 'bka.dest_add')}>
	<form id="bkd" onsubmit={saveDest}>
		<label class="field"><span>{$t('bka.dest_kind')}</span><select bind:value={d.kind}>{#each ['s3', 'sftp', 'local'] as k}<option value={k}>{$t('bka.kind_' + k)}</option>{/each}</select></label>
		<label class="field"><span>{$t('bka.dest_name')}</span><input required maxlength="60" bind:value={d.name} /></label>
		{#if d.kind === 's3'}
			<label class="field"><span>{$t('bka.endpoint')}</span><input required placeholder="https://s3.example.com" bind:value={d.endpoint} /></label>
			<label class="field"><span>{$t('bka.bucket')}</span><input required bind:value={d.bucket} /></label>
			<label class="field"><span>{$t('bka.folder')}</span><input bind:value={d.path} /></label>
			<label class="field"><span>{$t('bka.region')}</span><input bind:value={d.region} /></label>
			<label class="field"><span>{$t('bka.access_key')}</span><input autocomplete="off" required={!d.id} bind:value={d.access_key} /></label>
			<label class="field"><span>{$t('bka.secret_key')}</span><input type="password" autocomplete="new-password" required={!d.id} bind:value={d.secret_key} />{#if d.id}<small>{$t('bka.key_keep')}</small>{/if}</label>
		{:else if d.kind === 'sftp'}
			<label class="field"><span>{$t('bka.host')}</span><input required bind:value={d.host} /></label>
			<label class="field"><span>{$t('bka.port')}</span><input type="number" min="1" max="65535" bind:value={d.port} /></label>
			<label class="field"><span>{$t('bka.user')}</span><input required bind:value={d.user} /></label>
			<label class="field"><span>{$t('bka.abs')}</span><input required placeholder="/backup" bind:value={d.path} /><small>{$t('bka.sftp_key')}</small></label>
		{:else}
			<label class="field"><span>{$t('bka.abs')}</span><input required placeholder="/mnt/backup" bind:value={d.path} /><small>{$t('bka.local_sub')}</small></label>
		{/if}
		<label class="row small"><input type="checkbox" bind:checked={d.enabled} /> {$t('bka.dest_on')}</label>
	</form>
	{#snippet footer()}<button class="btn" onclick={() => (open = false)}>{$t('common.cancel')}</button><button class="btn primary" form="bkd" disabled={busy === 'dest'}>{$t('common.save')}</button>{/snippet}
</Modal>

<style>
	.f { max-width: 640px; font-size: 13.5px; } h2 { font-size: 18px; font-weight: 400; margin: 28px 0 14px; } h2:first-child { margin-top: 0; }
	fieldset { border: 0; padding: 0; margin: 0; } fieldset:disabled { opacity: .55; }
	.k { display: flex; align-items: center; gap: 7px; margin: 14px 0 4px; } .s { margin: 0 0 12px 22px; color: var(--muted); } .s0 { margin: 4px 0 8px; color: var(--muted); } .b { display: block; font-weight: 600; margin: 18px 0 0; }
	.in { margin: 6px 0 14px 22px; } .n { width: 200px; } .n2 { display: flex; gap: 16px; align-items: center; } .n2 input[type='number'] { width: 110px; } .n2 label { margin: 0; font-weight: 400; }
	.days { display: flex; flex-wrap: wrap; gap: 6px 18px; } .days label { margin: 0; font-weight: 400; } .gap2 { height: 10px; } .end { margin-top: 28px; } p { font-size: 13.5px; } .w { overflow-wrap: anywhere; } .acts { white-space: nowrap; }
</style>
