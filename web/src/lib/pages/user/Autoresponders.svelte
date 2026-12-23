<script>
	// Autoresponders: the list and "Add Autoresponder".
	import { Reply, Trash2, Pencil, CircleArrowLeft } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import { TableState } from '$lib/table.svelte.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import PageKeys from '$lib/components/PageKeys.svelte';

	let list = $state(null), boxes = $state([]), domains = $state([]);
	let managing = $state(''), typed = $state(''), search = $state('');
	let f = $state(null);
	let busy = $state(false);
	async function load() {
		try { const [r, a] = await Promise.all([api.get('/user/email/autoresponders'), api.get('/user/email/accounts')]); list = r.autoresponders; boxes = r.mailboxes; domains = a.domains; }
		catch (e) { list ??= []; showErr(e); }
	}
	load();
	const tbl = new TableState(() => (list ?? []).filter((a) => (!managing || a.email.endsWith('@' + managing)) && (a.email + ' ' + a.subject).toLowerCase().includes(search)), { key: 'email', size: 10 });
	// "2026-01-31T10:00Z" <-> the value of a datetime-local field in the browser's time zone
	const local = (s, end) => { if (!s) return ''; const d = new Date(s.length === 10 ? s + (end ? 'T23:59' : 'T00:00') : s); return new Date(d - d.getTimezoneOffset() * 60000).toISOString().slice(0, 16); };
	const utc = (s) => (s ? new Date(s).toISOString().slice(0, 16) + 'Z' : '');
	function edit(a) {
		const [name, domain] = a ? a.email.split('@') : ['', managing || domains[0] || ''];
		f = { old: a, local: name, domain, hours: a ? a.interval_hours : 8, from: a?.from ?? '', subject: a?.subject ?? '', html: !!a?.html, body: a?.body ?? '',
			start: a?.start ? 'custom' : 'now', startAt: local(a?.start), stop: a?.end ? 'custom' : 'never', stopAt: local(a?.end, true), enabled: a ? a.enabled : true };
		scrollTo(0, 0);
	}
	async function save(e) {
		e.preventDefault();
		const email = f.local.trim().toLowerCase() + '@' + f.domain;
		const box = boxes.find((b) => b.email === email);
		if (!box) return showErr({ code: 'autoresponder_needs_mailbox' });
		busy = true;
		try {
			const r = await api.put('/user/email/autoresponders/' + box.id, { interval_hours: Number(f.hours), from: f.from, subject: f.subject, html: f.html, body: f.body,
				start: f.start === 'custom' ? utc(f.startAt) : '', end: f.stop === 'custom' ? utc(f.stopAt) : '', enabled: f.enabled });
			ok(r.status === 'not_installed' ? 'mailx.sieve_not_installed' : 'aut.saved', { email }); f = null; load();
		} catch (err) { showErr(err); }
		busy = false;
	}
	async function del(a) {
		if (!ask('mailx.ar_confirm_delete', { email: a.email })) return;
		try { await api.del('/user/email/autoresponders/' + a.mailbox_id); ok('common.deleted'); load(); } catch (err) { showErr(err); }
	}
</script>

<PageHead title={$t('tools.autoresponders')} icon={Reply} />
<div class="cl">
{#if !f}
	<p>{$t('aut.lead')}</p>
	<label for="mng" class="mt"><b>{$t('fwd.managing')}</b></label>
	<select id="mng" class="w2" bind:value={managing}><option value="">{$t('fwd.all_domains')}</option>{#each domains as d}<option>{d}</option>{/each}</select>
	<h2>{$t('aut.add')}</h2>
	<button class="btn primary sh" disabled={!boxes.length} onclick={() => edit(null)}>{$t('aut.add')}</button>
	<h2>{$t('aut.current')}</h2>
	<p class="nm">{$t(list && !boxes.length ? 'mailx.no_mailboxes' : 'aut.current_text')}</p>
	<form class="find s" role="search" onsubmit={(e) => { e.preventDefault(); search = typed.trim().toLowerCase(); tbl.reset(); }}><input type="search" bind:value={typed} placeholder={$t('common.search')} aria-label={$t('common.search')} /><button class="btn primary sh">{$t('common.go')}</button></form>
	<div class="tw"><table class="ct">
		<thead><tr><th style="width:28.7%">{$t('aut.email')}</th><th style="width:35.5%">{$t('mailx.subject')}</th><th>{$t('common.actions')}</th></tr></thead>
		<tbody>{#each tbl.page as a (a.mailbox_id)}<tr><td>{a.email}{#if !a.enabled} <span class="badge">{$t('mailx.disabled')}</span>{/if}</td><td>{a.subject}</td>
			<td class="ac"><button class="linkbtn" onclick={() => edit(a)}><Pencil size={13} /> {$t('common.edit')}</button> <button class="linkbtn" onclick={() => del(a)}><Trash2 size={13} /> {$t('common.delete')}</button></td></tr>
		{:else}<tr><td colspan="3" class="none">{list ? $t('aut.none') : $t('common.loading')}</td></tr>{/each}</tbody>
	</table></div>
	<PageKeys {tbl} />
{:else}
	<h2 class="first">{$t(f.old ? 'aut.edit' : 'aut.add')}</h2>
	<p class="nm">{$t('aut.hint')}</p>
	<p class="nm">{$t('aut.tags')}</p>
	<dl><dt>%subject%</dt><dd>{$t('aut.tag_subject')}</dd><dt>%from%</dt><dd>{$t('aut.tag_from')}</dd><dt>%email%</dt><dd>{$t('aut.tag_email')}</dd></dl>
	<form onsubmit={save}>
		<label for="cs"><b>{$t('aut.charset')}</b></label>
		<select id="cs" class="w"><option>utf-8</option></select>
		<label for="iv"><b>{$t('aut.interval')}</b></label>
		<div class="ig w nb"><input id="iv" type="number" min="0" max="720" bind:value={f.hours} required /><span class="at">{$t('aut.hours')}</span></div>
		<p class="hint">{$t('aut.interval_help')}</p>
		<label for="em"><b>{$t('aut.email_l')}</b></label>
		<div class="ig w"><input id="em" list="abox" bind:value={f.local} required maxlength="63" readonly={!!f.old} autocapitalize="off" spellcheck="false" /><span class="at">@</span></div>
		<datalist id="abox">{#each boxes.filter((b) => b.email.endsWith('@' + f.domain)) as b}<option value={b.email.split('@')[0]}></option>{/each}</datalist>
		<label for="dm"><b>{$t('domains.domain')}</b></label>
		<select id="dm" class="w" bind:value={f.domain} disabled={!!f.old}>{#each domains as d}<option>{d}</option>{/each}</select>
		<label for="fr"><b>{$t('aut.from')}</b></label>
		<input id="fr" class="w g" bind:value={f.from} maxlength="254" />
		<label for="su"><b>{$t('aut.subject')}</b></label>
		<input id="su" class="w g" bind:value={f.subject} required maxlength="200" />
		<label class="r"><input type="checkbox" bind:checked={f.html} /> <b>{$t('aut.html')}</b></label>
		<label for="bo"><b>{$t('aut.body')}</b></label>
		<textarea id="bo" rows="8" bind:value={f.body} required maxlength="8000"></textarea>
		<fieldset><legend>{$t('aut.start')}</legend>
			<label class="r"><input type="radio" value="now" bind:group={f.start} /> {$t('aut.now')}</label>
			<label class="r"><input type="radio" value="custom" bind:group={f.start} /> {$t('aut.custom')}</label>
			{#if f.start === 'custom'}<input type="datetime-local" bind:value={f.startAt} required aria-label={$t('aut.start')} />{/if}</fieldset>
		<fieldset><legend>{$t('aut.stop')}</legend>
			<label class="r"><input type="radio" value="never" bind:group={f.stop} /> {$t('aut.never')}</label>
			<label class="r"><input type="radio" value="custom" bind:group={f.stop} /> {$t('aut.custom')}</label>
			{#if f.stop === 'custom'}<input type="datetime-local" bind:value={f.stopAt} required aria-label={$t('aut.stop')} />{/if}</fieldset>
		<button class="btn primary sh" disabled={busy}>{$t(f.old ? 'common.save' : 'flt.create')}</button>
		<p class="back"><button type="button" class="linkbtn" onclick={() => (f = null)}><CircleArrowLeft size={14} /> {$t('dlv.back')}</button></p>
	</form>
{/if}
</div>

<style>
	.mt { margin-top: 34px; } .nm { margin-bottom: 9px; }
	.s { gap: 4px; margin: 0 0 5px; } .s input { width: 147px; height: 34px; }
	.ac { display: flex; gap: 14px; }
	dl { margin: 18px 0 22px; line-height: 20px; } dt { font-weight: 600; } dd { margin: 0; }
	.g { display: block; margin-bottom: 16px; }
	.hint { color: var(--muted); max-width: 553px; margin: 6px 0 24px; } .nb { margin-bottom: 0; }
	.r { display: flex; gap: 6px; align-items: center; } form > .r { margin: 20px 0 18px; }
	textarea { width: 845px; max-width: 100%; display: block; min-height: 174px; }
	fieldset { border: 0; padding: 0; margin: 14px 0 18px; } legend { font-weight: 600; margin-bottom: 9px; padding: 0; } fieldset .r { margin-bottom: 2px; } fieldset > input { margin: 6px 0 0 20px; width: 230px; }
</style>
