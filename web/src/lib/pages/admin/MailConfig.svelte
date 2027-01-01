<script>
	// The mail server's configuration: typed settings, own parameters, copies, defaults.
	import { Mail, Lock, Pencil, CircleCheck, Trash2 } from '@lucide/svelte';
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
	let rows = $state([]), more = $state([]), stages = $state([]);
	function takeAdv(r) {
		adv = r;
		rows = r.params.map((p) => ({ ...p, was: p.value, own: r.extra.some((x) => x.name === p.name) }));
		more = [];
		stages = r.stages.map((x) => ({ ...x, begin: x.begin.join('\n'), end: x.end.join('\n') }));
	}
	const lines = (x) => x.split('\n').map((l) => l.trim().replace(/\s+/g, ' ')).filter(Boolean);
	const saveAdv = (e) => { e.preventDefault(); run('adv', async () => {
		const extra = [...rows.filter((x) => x.may && !x.gone && (x.own || x.value !== x.was)), ...more.filter((x) => x.name.trim())].map((x) => ({ name: x.name.trim(), value: x.value.trim() }));
		takeAdv(await api.put('/admin/mail-config/advanced', { extra, rules: Object.fromEntries(stages.map((x) => [x.stage, { begin: lines(x.begin), end: lines(x.end) }])) }));
	}, 'tw.saved'); };
	const defOf = (n) => (adv.known ?? []).find((x) => x.name === n)?.default;
	const shown = $derived(rows.filter((p) => !q.trim() || (p.name + ' ' + p.value).toLowerCase().includes(q.trim().toLowerCase())));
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
		<div class="bx"><h4>{$t('mcf.instr')}</h4><div class="tx"><p>{$t('mcf.instr_1')}</p><p>{$t('mcf.instr_2')} <a href="https://www.postfix.org/postconf.5.html" target="_blank" rel="noreferrer">{$t('mcf.docs')}</a></p><p><b><i>{$t('mcf.instr_3')}</i></b></p></div></div>
		<form onsubmit={saveAdv}>
			<div class="bx"><h4>{$t('mcf.combined')} {#if adv.version}<small>Postfix {adv.version}</small>{/if}<label class="fd">{$t('tw.find')} <input type="search" bind:value={q} /></label></h4>
				<div class="cf"><b>{$t('mcf.section')} CONFIG</b>
				{#each shown as p (p.name)}
					<div class="pr" class:gone={p.gone}><input value={p.name} readonly aria-label={$t('mcf.param')} /><span>=</span><textarea rows={Math.min(6, Math.ceil(p.value.length / 52) || 1)} readonly={!p.may || p.gone} bind:value={p.value} aria-label={p.name} spellcheck="false" maxlength="1000"></textarea>
						<span class="ic">{#if !p.may}<Lock size={15} aria-label={$t('mcf.locked')} />{:else if p.value !== p.was || p.gone}<Pencil size={15} class="ch" aria-label={$t('mcf.changed')} />{:else}<CircleCheck size={16} class="ok" aria-label={$t('mcf.valid')} />{/if}</span>
						<span class="ic">{#if p.own}<button type="button" class="linkbtn" aria-pressed={!!p.gone} aria-label={$t('mcf.back_to', { name: p.name })} title={$t('mcf.back_to', { name: p.name })} onclick={() => (p.gone = !p.gone)}><Trash2 size={16} /></button>{/if}</span></div>
					<p class="df">{$t('mcf.def', { v: p.default || $t('mcf.empty') })}{#if p.own} &nbsp; <b>{$t('mcf.yours')}</b>{/if}{#if !p.may} &nbsp; {$t('mcf.locked')}{/if}</p>
				{:else}<p>{$t('tw.nothing')}</p>{/each}
				{#each more as x, i}
					<div class="pr"><input list="mc-known" bind:value={x.name} required pattern="[a-z][a-z0-9_]+" aria-label={$t('mcf.param')} placeholder="smtp_connect_timeout" /><span>=</span><textarea rows="1" required bind:value={x.value} aria-label={$t('mcf.value')} maxlength="1000"></textarea><span class="ic"></span>
						<span class="ic"><button type="button" class="linkbtn" aria-label={$t('common.delete')} onclick={() => more.splice(i, 1)}><Trash2 size={16} /></button></span></div>
					{#if defOf(x.name) !== undefined}<p class="df">{$t('mcf.def', { v: defOf(x.name) || $t('mcf.empty') })}</p>{/if}
				{/each}
				<datalist id="mc-known">{#each adv.known as k (k.name)}<option value={k.name}></option>{/each}</datalist>
				<p><button type="button" class="btn sm" onclick={() => more.push({ name: '', value: '' })}>{$t('mcf.add_param')}</button></p>
				<b>{$t('mcf.section')} ACL</b><p>{$t('mcf.acl_text')} <code>{adv.rule_words.join(', ')}</code></p>
				{#each stages as x (x.stage)}
					<div class="st"><div class="nm">{x.param}: <small>{$t('mcf.st_' + x.stage)}</small></div>
						<fieldset><legend>custom_begin_{x.stage}</legend><textarea rows={Math.max(1, x.begin.split('\n').length)} bind:value={x.begin} spellcheck="false" aria-label="custom_begin_{x.stage}"></textarea></fieldset>
						{#each x.fixed as f}<div class="fx">{f}</div>{/each}
						<fieldset><legend>custom_end_{x.stage}</legend><textarea rows={Math.max(1, x.end.split('\n').length)} bind:value={x.end} spellcheck="false" aria-label="custom_end_{x.stage}"></textarea></fieldset></div>
				{/each}</div></div>
			<button class="btn primary" disabled={!!busy} aria-busy={busy === 'adv'}>{$t('common.save')}</button>
		</form>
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
	@media (max-width: 700px) { .row, .nb { grid-template-columns: minmax(0, 1fr); } .row > div:last-child { border-left: 0; padding-top: 0; } }
	.bx { border: 1px solid #ccc; margin-bottom: 26px; font-size: 13px; } h4 { margin: 0; padding: 6px; background: #e4e4e4; color: #333; font-size: 13px; border-bottom: 1px solid #ccc; display: flex; gap: 10px; align-items: center; } h4 .fd { margin: 0 0 0 auto; font-weight: 400; } h4 .fd input { height: 24px; }
	.tx { padding: 8px 36px; } .cf { padding: 10px 14px; }
	.pr { display: grid; grid-template-columns: 300px 24px minmax(0, 480px) 26px 26px; gap: 8px; align-items: start; margin-top: 10px; } .pr > span { padding-top: 5px; text-align: center; } .pr input, .pr textarea, .st textarea { width: 100%; font-family: var(--mono, monospace); font-size: 12px; padding: 5px 7px; min-height: 28px; } .pr input { height: 28px; } .pr textarea, .st textarea { border: 1px dotted #555; resize: vertical; } .pr textarea[readonly] { background: var(--card-2, #f3f3f3); } .gone textarea { text-decoration: line-through; }
	.pr :global(.ok) { color: #3c9a3c; } .pr :global(.ch) { color: #b06a00; } .df { margin: 4px 0 0; padding: 2px 12px; border: 1px dashed #ddd; max-width: 815px; color: var(--muted); font-size: 12px; overflow-wrap: anywhere; }
	.st { margin: 14px 0; max-width: 870px; } .nm { font-family: var(--mono, monospace); font-size: 13px; margin-bottom: 4px; } fieldset { border: 1px solid #aaa; margin: 6px 0 6px 12px; padding: 2px 10px 8px; } legend { font-weight: 700; padding: 0 5px; } .fx { font-family: var(--mono, monospace); font-size: 12px; margin-left: 36px; padding: 2px 0; overflow-wrap: anywhere; }
	:global([data-theme='dark']) h4 { background: #2a2f3a; color: inherit; border-color: #3a4150; }
	@media (max-width: 800px) { .pr { grid-template-columns: minmax(0, 1fr); } }
</style>
