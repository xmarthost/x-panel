<script>
	// The mail server's configuration: typed settings, own parameters, copies, defaults.
	import { Mail } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import SettingsForm from '$lib/components/SettingsForm.svelte';
	import Modal from '$lib/components/Modal.svelte';
	import { u } from '$lib/nav.js';
	const TABS = ['basic', 'advanced', 'backup', 'restore', 'reset'];
	let tab = $state('basic'), d = $state(null), adv = $state(null), busy = $state(''), manage = $state(false), q = $state('');
	let nb = $state({ name: '', zone: '', url: '' }), pick = $state(''), file = $state(null);
	api.get('/admin/mail-config').then((r) => (d = r)).catch(showErr);
	const save = async (values) => { d = await api.put('/admin/mail-config', { values }); return d.settings; };
	async function run(what, fn, done) {
		if (busy) return;
		busy = what;
		try { await fn(); if (done) ok(done); } catch (e) { showErr(e); }
		busy = '';
	}
	function show(x) {
		tab = x;
		if (x === 'advanced' && !adv) api.get('/admin/mail-config/advanced').then(takeAdv).catch(showErr);
	}
	const takeAdv = (r) => { adv = { ...r, extra: r.extra.map((x) => ({ ...x })) }; };
	const saveAdv = (e) => { e.preventDefault(); run('adv', async () => takeAdv(await api.put('/admin/mail-config/advanced', { extra: adv.extra.filter((x) => x.name.trim()) })), 'tw.saved'); };
	const params = $derived((adv?.params ?? []).filter((p) => !q.trim() || (p.name + ' ' + p.value).toLowerCase().includes(q.trim().toLowerCase())));
	const rblSwitch = (b, on) => run('rbl', async () => { d = await api.post('/admin/mail-config/rbls', { name: b.name, zone: '', url: '', on }); }, 'tw.saved');
	const rblAdd = (e) => { e.preventDefault(); run('rbl', async () => { d = await api.post('/admin/mail-config/rbls', nb); nb = { name: '', zone: '', url: '' }; }, 'mcf.rbl_added'); };
	const rblDrop = async (b) => { if (await ask($t('mcf.rbl_drop', { name: b.name }))) run('rbl', async () => { d = await api.del('/admin/mail-config/rbls/' + b.name); }, 'mcf.rbl_dropped'); };
	const download = () => run('file', async () => {
		const r = await api.get('/admin/mail-config/export');
		const a = document.createElement('a');
		a.href = URL.createObjectURL(new Blob([JSON.stringify(r, null, 2)], { type: 'application/json' }));
		a.download = 'mail-config.json';
		a.click();
		setTimeout(() => URL.revokeObjectURL(a.href), 10000);
	});
	const copy = () => run('copy', async () => { d = await api.post('/admin/mail-config/copies', { name: '' }); }, 'mcf.copied');
	const dropCopy = async (c) => { if (await ask($t('mcf.copy_drop', { name: c.name }))) run('copy', async () => { d = await api.del('/admin/mail-config/copies/' + c.name); if (pick === c.name) pick = ''; }, 'mcf.copy_dropped'); };
	const restore = async (body) => { if (await ask($t('mcf.restore_q'))) run('restore', async () => { d = await api.post('/admin/mail-config/restore', body); adv = null; }, 'mcf.restored'); };
	async function restoreFile(e) {
		e.preventDefault();
		let config;
		try { config = JSON.parse(await file[0].text()); } catch { return showErr({ code: 'mail_file' }); }
		restore({ name: '', config });
	}
	const reset = async () => { if (await ask($t('mcf.reset_q'))) run('reset', async () => { d = await api.post('/admin/mail-config/reset'); adv = null; }, 'mcf.was_reset'); };
</script>

<PageHead title={$t('tools.mail_config')} icon={Mail} />
<p class="lead">{$t('mcf.lead')}</p>
<div class="top" role="tablist" aria-label={$t('tools.mail_config')}>
	{#each TABS as x}<button type="button" role="tab" aria-selected={tab === x} onclick={() => show(x)}>{$t('mcf.t_' + x)}</button>{/each}
</div>
<div class="in">
{#if !d}<p class="muted">{$t('common.loading')}</p>
{:else if tab === 'basic'}
	<h3>{$t('mcf.std')}</h3><p>{$t('mcf.std_text')}</p>
	<SettingsForm settings={d.settings} {save} label={$t('mcf.t_basic')}>
		{#snippet extra(g)}
			{#if g === 'ips'}<div class="row"><div>{$t('mcf.rdns')}<p>{$t('mcf.rdns_text')}</p></div><div><button type="button" class="btn sm" disabled={!!busy} aria-busy={busy === 'rdns'} onclick={() => run('rdns', () => api.post('/admin/mail-config/refresh'), 'mcf.refreshed')}>{$t('mcf.rebuild')}</button></div></div>
			{:else if g === 'rbl'}<div class="row"><div>{$t('mcf.rbls')}<p>{$t('mcf.rbls_text')}</p></div><div>{$t('mcf.rbl_n', { n: d.rbls.length })} <button type="button" class="btn sm" onclick={() => (manage = true)}>{$t('mcf.manage')}</button></div></div>
			{:else if g === 'acl'}<div class="row"><div>{$t('tools.greylisting')}<p>{$t('mcf.grey_text')}</p></div><div><a class="btn sm" href={u('/greylisting')}>{$t('mcf.manage')}</a></div></div>{/if}
		{/snippet}
	</SettingsForm>
{:else if tab === 'advanced'}
	{#if !adv}<p class="muted">{$t('common.loading')}</p>
	{:else}
		<h3>{$t('mcf.own')}</h3><p>{$t('mcf.own_text')}</p>
		<form onsubmit={saveAdv}>
			<table class="lt"><thead><tr><th>{$t('mcf.param')}</th><th>{$t('mcf.value')}</th><th class="n"></th></tr></thead><tbody>
				{#each adv.extra as x, i}<tr><td><input bind:value={x.name} required pattern="[a-z][a-z0-9_]+" aria-label={$t('mcf.param')} placeholder="smtp_connect_timeout" /></td><td><input bind:value={x.value} required maxlength="1000" aria-label={$t('mcf.value')} placeholder="30s" /></td>
					<td class="n"><button type="button" class="linkbtn" onclick={() => adv.extra.splice(i, 1)}>{$t('common.delete')}</button></td></tr>
				{:else}<tr><td colspan="3" class="empty">{$t('mcf.own_none')}</td></tr>{/each}
			</tbody></table>
			<p class="acts"><button type="button" class="btn" onclick={() => adv.extra.push({ name: '', value: '' })}>{$t('mcf.add')}</button> <button class="btn primary" disabled={!!busy} aria-busy={busy === 'adv'}>{$t('common.save')}</button></p>
		</form>
		<h3>{$t('mcf.in_use')} {#if adv.version}<small>Postfix {adv.version}</small>{/if}</h3><p>{$t('mcf.in_use_text')}</p>
		<label class="fd">{$t('tw.find')} <input type="search" bind:value={q} /></label>
		<table class="lt mono"><thead><tr><th>{$t('mcf.param')}</th><th>{$t('mcf.value')}</th></tr></thead><tbody>
			{#each params as p (p.name)}<tr><td>{p.name}</td><td class="wrap">{p.value}</td></tr>{:else}<tr><td colspan="2" class="empty">{$t('tw.nothing')}</td></tr>{/each}
		</tbody></table>
	{/if}
{:else if tab === 'backup'}
	<h3>{$t('mcf.t_backup')}</h3><p>{$t('mcf.backup_text')}</p>
	<p class="acts"><button type="button" class="btn primary" disabled={!!busy} aria-busy={busy === 'file'} onclick={download}>{$t('mcf.to_file')}</button> <button type="button" class="btn" disabled={!!busy} aria-busy={busy === 'copy'} onclick={copy}>{$t('mcf.to_server')}</button></p>
{:else if tab === 'restore'}
	<h3>{$t('mcf.from_file')}</h3>
	<form onsubmit={restoreFile}><input type="file" accept=".json,application/json" required bind:files={file} aria-label={$t('mcf.from_file')} /> <button class="btn primary" disabled={!!busy} aria-busy={busy === 'restore'}>{$t('mcf.upload')}</button></form>
	<h3>{$t('mcf.from_server')}</h3>
	<table class="lt"><thead><tr><th class="n"></th><th>{$t('mcf.copy')}</th><th>{$t('mcf.made')}</th><th class="n"></th></tr></thead><tbody>
		{#each d.copies as c (c.name)}<tr><td class="n"><input type="radio" name="copy" value={c.name} bind:group={pick} aria-label={c.name} /></td><td>{c.name}</td><td>{$fmt.date(c.at)}</td><td class="n"><button type="button" class="linkbtn" onclick={() => dropCopy(c)}>{$t('common.delete')}</button></td></tr>
		{:else}<tr><td colspan="4" class="empty">{$t('mcf.no_copies')}</td></tr>{/each}
	</tbody></table>
	<p class="acts"><button type="button" class="btn primary" disabled={!!busy || !pick} aria-busy={busy === 'restore'} onclick={() => restore({ name: pick })}>{$t('mcf.t_restore')}</button></p>
{:else}
	<h3>{$t('mcf.t_reset')}</h3><p>{$t('mcf.reset_text')}</p>
	<p class="acts"><button type="button" class="btn danger" disabled={!!busy} aria-busy={busy === 'reset'} onclick={reset}>{$t('mcf.do_reset')}</button></p>
{/if}
</div>

<Modal bind:open={manage} title={$t('mcf.rbls')} width={760}>
	<table class="lt"><thead><tr><th>{$t('mcf.on')}</th><th>{$t('common.name')}</th><th>{$t('mcf.zone')}</th><th>{$t('mcf.info')}</th><th></th></tr></thead><tbody>
		{#each d?.rbls ?? [] as b (b.name)}<tr><td><input type="checkbox" checked={b.on} disabled={!!busy} aria-label={b.name} onchange={(e) => rblSwitch(b, e.currentTarget.checked)} /></td><td>{b.name}</td><td>{b.zone}</td><td class="wrap">{#if b.url}<a href={b.url} target="_blank" rel="noopener noreferrer">{b.url}</a>{/if}</td><td><button type="button" class="linkbtn" disabled={!!busy} onclick={() => rblDrop(b)}>{$t('common.delete')}</button></td></tr>
		{:else}<tr><td colspan="5" class="empty">{$t('mcf.rbl_none')}</td></tr>{/each}
	</tbody></table>
	<form class="nb" onsubmit={rblAdd}>
		<label>{$t('common.name')}<input bind:value={nb.name} required maxlength="32" pattern="[A-Za-z0-9][A-Za-z0-9_\-]*" /></label>
		<label>{$t('mcf.zone')}<input bind:value={nb.zone} required placeholder="dnsbl.example.com" /></label>
		<label>{$t('mcf.info')}<input type="url" bind:value={nb.url} placeholder="https://" /></label>
		<button class="btn primary" disabled={!!busy} aria-busy={busy === 'rbl'}>{$t('mcf.add')}</button>
	</form>
</Modal>

<style>
	.lead { max-width: 90ch; }
	.top { display: flex; flex-wrap: wrap; gap: 2px; margin-top: 18px; }
	.top button { font: inherit; font-size: 13px; font-weight: 600; padding: 6px 14px; border: 0; background: #888; color: #fff; cursor: pointer; }
	.top button:hover { background: #666; } .top button[aria-selected='true'] { background: #333; }
	.in { border: 1px solid #333; padding: 14px 16px 20px; background: var(--card); }
	h3 { font-size: 15px; margin: 6px 0 4px; } h3:not(:first-child) { margin-top: 26px; } small { font-weight: 400; font-size: 12px; }
	.row { display: grid; grid-template-columns: minmax(0, 1fr) 215px; font-size: 13px; border-top: 1px solid #e4e4e4; }
	.row > div { padding: 12px 16px; } .row > div:last-child { border-left: 1px solid #ddd; padding: 12px; align-content: center; } .row p { margin: 4px 0 0; max-width: 80ch; }
	.n { width: 1%; white-space: nowrap; } td input:not([type='radio']):not([type='checkbox']) { width: 100%; }
	.mono td { font-family: var(--mono, monospace); font-size: 12px; } .wrap { overflow-wrap: anywhere; }
	.acts { display: flex; gap: 8px; margin: 14px 0 0; } .fd { display: flex; gap: 6px; align-items: center; justify-content: flex-end; margin: 0 0 6px; } .fd input { width: 220px; }
	.nb { display: grid; grid-template-columns: 1fr 1.4fr 1.4fr auto; gap: 10px; align-items: end; margin-top: 16px; } .nb input { width: 100%; }
	@media (max-width: 700px) { .row, .nb { grid-template-columns: 1fr; } .row > div:last-child { border-left: 0; padding-top: 0; } }
</style>
