<script>
	// Spam Filters: overview and its settings pages (score, spam box, white- and blacklist).
	import { ShieldAlert, Pencil, Plus, Trash2, CircleArrowLeft, Info, TriangleAlert } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import { u } from '$lib/nav.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import Switch from '$lib/components/Switch.svelte';
	import MailxStatus from './MailxStatus.svelte';

	let st = $state(null), view = $state('overview'), busy = $state(''), more = $state(false);
	let pick = $state('6'), own = $state(6), del = $state(8), rows = $state([]), box = $state(null);
	const p = $derived(st?.policy);
	const score = $derived(pick === 'custom' ? Number(own) : Number(pick));
	const TITLES = { overview: 'spm.overview', score: 'spm.score_title', box: 'spm.box_title', auto: 'spm.auto_title', allow: 'spm.white_title', deny: 'spm.black_title' };

	async function load() { try { st = await api.get('/user/email/spam'); } catch (e) { showErr(e); } }
	load();
	async function save(change, key = 'x') {
		busy = key;
		try { const r = await api.put('/user/email/spam', { enabled: p.enabled, required_score: p.required_score, allow: p.allow, deny: p.deny, no_box: p.no_box, delete_score: p.delete_score, ...change }); st = { ...st, ...r, configured: true }; ok('common.saved'); return true; }
		catch (e) { showErr(e); return false; } finally { busy = ''; }
	}
	function open(v) {
		view = v; box = null; scrollTo(0, 0);
		const s = p.required_score;
		if (v === 'score') { pick = Number.isInteger(s) && s <= 10 ? String(s) : 'custom'; own = s; }
		if (v === 'auto') del = p.delete_score || Math.ceil(s) + 2;
		if (v === 'allow' || v === 'deny') rows = [...p[v]];
		if (v === 'box') sizes();
	}
	// what the spam folders hold now
	async function sizes() {
		try {
			const l = await api.get('/user/email/accounts');
			const names = [l.system?.name, ...l.accounts.map((a) => a.email)].filter(Boolean);
			const out = { user: l.system?.name, own: 0, all: 0, names: [] };
			for (const n of names) {
				const f = (await api.get('/user/email/folders?email=' + encodeURIComponent(n))).folders.find((x) => x.name === 'Junk');
				if (!f) continue;
				out.names.push(n); out.all += f.bytes; if (n === out.user) out.own = f.bytes;
			}
			box = out;
		} catch (e) { box = { user: '', own: 0, all: 0, names: [] }; showErr(e); }
	}
	async function empty(names) {
		if (!ask('spm.empty_q')) return;
		busy = 'empty';
		try { for (const n of names) await api.post('/user/email/folders/clean', { email: n, folder: 'Junk', what: 'all' }); ok('spm.emptied'); } catch (e) { showErr(e); }
		await sizes(); busy = '';
	}
	const update = async (e) => { e.preventDefault(); if (await save({ [view]: rows.map((x) => x.trim()).filter(Boolean) })) rows = [...st.policy[view]]; };
	const LABEL = { 1: 'spm.l1', 4: 'spm.l4', 6: 'spm.l6', 8: 'spm.l8', 10: 'spm.l10' };
</script>

{#snippet edit(v, text)}<button class="linkbtn e" onclick={() => open(v)} disabled={!p.enabled && v !== 'allow' && v !== 'deny'}><Pencil size={13} /> {$t(text)}</button>{/snippet}

<PageHead title={$t('tools.spam_filters')} icon={ShieldAlert} />
<div class="cl">
	<p>{$t('spm.lead')}</p>
	<nav class="crumb" aria-label={$t('tools.spam_filters')}>{#if view === 'overview'}{$t('tools.spam_filters')}{:else}<button class="linkbtn" onclick={() => (view = 'overview')}>{$t('tools.spam_filters')}</button>{/if} <i>/</i> <span aria-current="page">{$t(TITLES[view])}</span></nav>
	{#if !st}<p>{$t('common.loading')}</p>
	{:else}
	{#if st.status === 'not_installed'}<p><MailxStatus status={st.status} reason={st.reason} /> {$t('mailx.rspamd_not_installed')}</p>{/if}
	{#if !st.domains.length}<p class="note"><span><Info size={16} /></span><span class="tx">{$t('mailx.no_domains')}</span></p>{/if}

	{#if view === 'overview'}
		<div class="opt"><Switch on={p.enabled} label={$t('spm.mark')} disabled={!!busy || !st.domains.length} onchange={(v) => save({ enabled: v })} />
			<div><h3>{$t('spm.mark')}</h3><p>{$t(p.enabled ? 'spm.mark_on' : 'spm.mark_off')}</p>
				<button class="linkbtn" disabled={!p.enabled} onclick={() => open('score')}>{$t('spm.score_link', { n: p.required_score })}</button></div></div>
		<div class="panel" class:dim={!p.enabled}>
			<div class="opt"><Switch on={p.enabled && !p.no_box} label={$t('spm.box')} disabled={!!busy || !p.enabled} onchange={(v) => save({ no_box: !v })} />
				<div><h3>{$t('spm.box')}</h3><p>{$t('spm.box_text')}</p>{@render edit('box', 'spm.box_edit')}</div></div>
			<div class="opt"><Switch on={p.enabled && p.delete_score > 0} label={$t('spm.auto')} disabled={!!busy || !p.enabled} onchange={(v) => save({ delete_score: v ? Math.min(30, Math.ceil(p.required_score) + 2) : 0 })} />
				<div><h3>{$t('spm.auto')}</h3><p>{p.delete_score > 0 ? $t('spm.auto_on', { n: p.delete_score }) : $t('spm.auto_text')}</p>
					<div class="warn"><TriangleAlert size={16} /> {$t('spm.auto_warn')}</div>{@render edit('auto', 'spm.auto_edit')}</div></div>
			<div class="opt last"><div><h3>{$t('spm.more')}</h3><p>{$t('spm.more_text')}</p>
				<button class="linkbtn" aria-expanded={more} onclick={() => (more = !more)}>{$t(more ? 'spm.more_hide' : 'spm.more_show')}</button>
				{#if more}<ul><li>{@render edit('allow', 'spm.white_edit')}</li><li>{@render edit('deny', 'spm.black_edit')}</li></ul>{/if}</div></div>
		</div>
	{:else if view === 'score'}
		<h2 class="first">{$t('spm.score_title')}</h2><p>{$t('spm.score_text')}</p>
		<form onsubmit={(e) => { e.preventDefault(); save({ required_score: score }, 'score'); }}>
			<label for="sc"><b>{$t('spm.score')}</b></label>
			<select id="sc" class="w" bind:value={pick}>{#each [1, 2, 3, 4, 5, 6, 7, 8, 9, 10] as n}<option value={String(n)}>{n}{LABEL[n] ? ' – ' + $t(LABEL[n]) : ''}{n === p.required_score ? ' (' + $t('spm.current') + ')' : ''}</option>{/each}<option value="custom">{$t('spm.custom')}</option></select>
			{#if pick === 'custom'}<label for="so"><b>{$t('spm.custom')}</b></label><input id="so" class="w gap" type="number" min="1" max="30" step="0.5" required bind:value={own} />{/if}
			<button class="btn primary sh" aria-busy={busy === 'score'} disabled={!!busy || score === p.required_score || !st.domains.length}>{$t('spm.score_save')}</button>
		</form>
	{:else if view === 'box'}
		<h2 class="first">{$t('spm.box_title')}</h2>
		<div class="opt"><Switch on={!p.no_box} label={$t('spm.box')} disabled={!!busy} onchange={(v) => save({ no_box: !v })} /><div><b>{$t('spm.box')}</b><p>{$t('spm.box_text')}</p></div></div>
		<div class="note"><span><Info size={16} /></span><div>{$t('spm.box_note', { n: p.required_score })} <button class="linkbtn" onclick={() => open('score')}>{$t('spm.score_title')}</button></div></div>
		<h3>{$t('spm.clear')}</h3>
		<p>{box ? $t('spm.clear_text', { size: $fmt.bytes(box.all) }) : $t('common.loading')}</p>
		<p class="btns">
			{#if box?.user}<button class="btn primary sh" aria-busy={busy === 'empty'} disabled={!!busy || !box.own} onclick={() => empty([box.user])}>{$t('spm.empty_own', { user: box.user })}</button>{/if}
			<button class="btn sh" disabled={!!busy || !box?.all} onclick={() => empty(box.names)}>{$t('spm.empty_all')}</button>
			<a class="btn sh" href={u('/email/disk')}>{$t('spm.disk')}</a></p>
	{:else if view === 'auto'}
		<h2 class="first">{$t('spm.auto_title')}</h2><p>{$t('spm.auto_text')}</p>
		<div class="warn"><TriangleAlert size={16} /> {$t('spm.auto_warn')}</div>
		<form onsubmit={(e) => { e.preventDefault(); save({ delete_score: Number(del) }, 'auto'); }}>
			<label for="ds"><b>{$t('spm.auto_score')}</b></label>
			<input id="ds" class="w gap" type="number" min="1" max="30" step="1" required bind:value={del} />
			<button class="btn primary sh" aria-busy={busy === 'auto'} disabled={!!busy || Number(del) === p.delete_score}>{$t('spm.auto_save')}</button>
		</form>
	{:else}
		<h2 class="first">{$t(TITLES[view])}</h2><p>{$t(view === 'allow' ? 'spm.white_text' : 'spm.black_text')}</p><p class="muted">{$t('spm.list_hint')}</p>
		<form onsubmit={update}>
			<p><button type="button" class="linkbtn e" onclick={() => (rows = [...rows, ''])}><Plus size={14} /> {$t(view === 'allow' ? 'spm.white_add' : 'spm.black_add')}</button></p>
			{#each rows as _, i}<div class="row"><input class="w" bind:value={rows[i]} maxlength="254" placeholder="name@example.com" aria-label={$t(TITLES[view]) + ' ' + (i + 1)} spellcheck="false" />
				<button type="button" class="btn" aria-label={$t('common.delete')} onclick={() => (rows = rows.filter((_, j) => j !== i))}><Trash2 size={14} /></button></div>
			{:else}<p class="none">{$t('spm.list_none')}</p>{/each}
			<button class="btn primary sh" aria-busy={!!busy} disabled={!!busy || rows.join('\n') === p[view].join('\n')}>{$t(view === 'allow' ? 'spm.white_save' : 'spm.black_save')}</button>
		</form>
	{/if}
	{#if view !== 'overview'}<p class="ret"><button class="linkbtn e" onclick={() => (view = 'overview')}><CircleArrowLeft size={14} /> {$t('spm.back')}</button></p>{/if}
	{/if}
</div>

<style>
	.crumb { background: #eee; border-radius: 4px; padding: 9px 15px; margin: 0 0 22px; } .crumb i { color: #999; margin: 0 5px; } .crumb span { color: var(--muted); }
	:global(:root[data-theme='dark']) .crumb { background: var(--card-2); }
	.opt { display: flex; gap: 16px; align-items: flex-start; margin-bottom: 22px; } .opt h3 { margin: 0 0 8px; font-size: 18px; line-height: 24px; } .opt p { margin-bottom: 8px; }
	.panel { background: var(--card); border: 1px solid #ddd; border-radius: 4px; padding: 20px; margin-top: 26px; } .panel .opt { border-bottom: 1px solid var(--border); padding-bottom: 20px; } .panel .last { border: 0; padding: 0; margin: 0; }
	:global(:root[data-theme='dark']) .panel { border-color: var(--border); }
	.dim h3, .dim p { opacity: .6; }
	.e { display: inline-flex; gap: 5px; align-items: center; } .linkbtn:disabled { color: var(--muted); cursor: default; text-decoration: none; }
	.warn { display: flex; gap: 10px; align-items: center; border: 1px solid #f0ad4e; background: #fdf4e3; padding: 9px 12px; margin: 0 0 12px; color: #333; }
	ul { margin: 12px 0 0; padding-left: 18px; } li { margin-bottom: 6px; }
	.row { display: flex; gap: 8px; margin-bottom: 8px; } .none { background: #dcebf7; padding: 10px 8px; } :global(:root[data-theme='dark']) .none { background: var(--card-2); }
	.btns { display: flex; gap: 8px; flex-wrap: wrap; } .ret { margin: 40px 0 0; } .note .tx { flex: 1; background: none; color: inherit; padding: 10px; display: block; } form { margin-top: 6px; }
</style>
