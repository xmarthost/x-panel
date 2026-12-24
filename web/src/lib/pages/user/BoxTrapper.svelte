<script>
	// BoxTrapper: the mailboxes, and for one of them settings, messages, lists, copies and the held mail.
	import { ShieldQuestion, Search, Wrench, CircleArrowLeft, Trash2, Inbox, TriangleAlert } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import { u } from '$lib/nav.js';
	import { TableState } from '$lib/table.svelte.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import SortTh from '$lib/components/SortTh.svelte';
	import MailxStatus from './MailxStatus.svelte';

	let boxes = $state(null), search = $state(''), id = $state(null), view = $state('main'), busy = $state(''), f = $state({}), q = $state(null), picked = $state([]);
	const cur = $derived((boxes ?? []).find((b) => b.mailbox_id === id));
	const tbl = new TableState(() => (boxes ?? []).filter((b) => b.email.includes(search.trim().toLowerCase())), { key: 'email', size: 1000, get: { enabled: (b) => (b.enabled ? 0 : 1) } });
	const PAGES = ['settings', 'messages', 'lists', 'forward', 'log', 'queue'];
	const LISTS = ['whitelist', 'blacklist', 'ignorelist'];
	const lines = (s) => s.split(/[\s,;]+/).map((x) => x.trim()).filter(Boolean);

	async function load() { try { boxes = (await api.get('/user/email/boxtrapper')).mailboxes ?? []; } catch (e) { boxes = []; showErr(e); } }
	load();
	async function save(body, key = 'save') {
		busy = key;
		try { const r = await api.put('/user/email/boxtrapper/' + id, body); boxes = boxes.map((b) => (b.mailbox_id === id ? r : b)); ok('common.saved'); fill(); } catch (e) { showErr(e); }
		busy = '';
	}
	function fill() {
		const c = boxes.find((b) => b.mailbox_id === id);
		f = { folder: c.folder, keep_days: c.keep_days, confirm: c.confirm, subject: c.subject, body: c.body, black: !!c.black_body, black_body: c.black_body, forwards: c.forwards.join('\n'), ...Object.fromEntries(LISTS.map((l) => [l, c[l].join('\n')])) };
	}
	function open(v, box) { if (box) id = box; view = v; fill(); scrollTo(0, 0); if (v === 'queue') queue(); }
	async function queue() { q = null; picked = []; try { q = await api.get('/user/email/boxtrapper/' + id + '/queue'); } catch (e) { q = { messages: [], total: 0 }; showErr(e); } }
	async function act(del, list = '') {
		if (del && !ask('btr.delete_q', { n: picked.length })) return;
		busy = 'queue';
		try { q = await api.post('/user/email/boxtrapper/' + id + '/queue', { uids: picked, delete: del, list }); picked = []; ok(del ? 'common.deleted' : 'btr.delivered'); if (list) await load(); } catch (e) { showErr(e); }
		busy = '';
	}
	const all = $derived(!!q?.messages.length && picked.length === q.messages.length);
</script>

{#snippet back(to)}<p class="ret"><button type="button" class="linkbtn e" onclick={() => (view = to)}><CircleArrowLeft size={14} /> {$t('dlv.back')}</button></p>{/snippet}
{#snippet go()}<button class="btn primary sh" aria-busy={busy === 'save'} disabled={!!busy}>{$t('common.save')}</button>{/snippet}

<PageHead title={$t('tools.boxtrapper')} icon={ShieldQuestion} />
<div class="cl">
{#if view === 'main' || !cur}
	<p>{$t('btr.lead')}</p>
	<div class="warn"><TriangleAlert size={16} /> {$t('btr.warn')}</div>
	<div class="ig sr"><input type="search" bind:value={search} placeholder={$t('common.search')} aria-label={$t('common.search')} /><span class="at"><Search size={13} /></span></div>
	<div class="tw"><table class="ct"><thead><tr><SortTh {tbl} key="email" label={$t('btr.account')} /><SortTh {tbl} key="enabled" label={$t('common.status')} /><th>{$t('common.actions')}</th></tr></thead>
		<tbody>{#each tbl.page as b (b.mailbox_id)}<tr><td>{b.email}</td><td>{$t(b.enabled ? 'btr.on' : 'btr.off')}</td><td><button class="linkbtn" onclick={() => open('box', b.mailbox_id)}><Wrench size={13} /> {$t('mls.manage')}</button></td></tr>
		{:else}<tr><td colspan="3" class="none">{$t(boxes ? 'btr.none' : 'common.loading')}</td></tr>{/each}</tbody></table></div>
{:else if view === 'box'}
	<h2 class="first">{$t('btr.conf_for', { box: cur.email })}</h2>
	{#if cur.status === 'not_installed'}<p><MailxStatus status={cur.status} reason={cur.reason} /> {cur.reason}</p>{/if}
	<p class="st"><b>{$t('btr.current')}</b> <span class:ok={cur.enabled}>{$t(cur.enabled ? 'btr.on' : 'btr.off')}</span>
		<button class="btn primary sh" aria-busy={busy === 'on'} disabled={!!busy} onclick={() => save({ enabled: !cur.enabled }, 'on')}>{$t(cur.enabled ? 'btr.disable' : 'btr.enable')}</button></p>
	<dl>{#each PAGES as p}<dt>{#if p === 'log'}<a href={u('/email/track?recipient=' + encodeURIComponent(cur.email))}>{$t('btr.p_log')}</a>{:else}<button class="linkbtn" onclick={() => open(p)}>{$t('btr.p_' + p)}</button>{/if}</dt><dd>{$t('btr.d_' + p)}</dd>{/each}</dl>
	{@render back('main')}
{:else}
	<h2 class="first">{$t('btr.p_' + view)}</h2><p><b>{cur.email}</b></p>
	{#if view === 'settings'}
		<form onsubmit={(e) => { e.preventDefault(); save({ folder: f.folder, keep_days: Number(f.keep_days), confirm: f.confirm }); }}>
			<label for="bd"><b>{$t('btr.keep')}</b></label><input id="bd" class="w gap" type="number" min="1" max="365" required bind:value={f.keep_days} />
			<label for="bf"><b>{$t('btr.folder')}</b></label><input id="bf" class="w gap" required maxlength="100" bind:value={f.folder} />
			<label class="r"><input type="checkbox" bind:checked={f.confirm} /> <span>{$t('btr.confirm')}<br /><small>{$t('btr.confirm_text')}</small></span></label>
			{@render go()}</form>
	{:else if view === 'messages'}
		<p>{$t('btr.tags')} {#each ['%mailbox%', '%from%', '%email%', '%subject%', '%link%'] as x}<code>{x}</code> {/each}</p>
		<form onsubmit={(e) => { e.preventDefault(); save({ subject: f.subject, body: f.body, black_body: f.black ? f.black_body : '' }); }}>
			<label for="ms"><b>{$t('btr.subject')}</b></label><input id="ms" class="w gap" required maxlength="200" bind:value={f.subject} />
			<label for="mb"><b>{$t('btr.body')}</b></label><textarea id="mb" class="tx" rows="10" required bind:value={f.body}></textarea>
			<label class="r"><input type="checkbox" bind:checked={f.black} /> <span>{$t('btr.black')}</span></label>
			{#if f.black}<label for="mk"><b>{$t('btr.black_body')}</b></label><textarea id="mk" class="tx" rows="6" required bind:value={f.black_body}></textarea>{/if}
			{#if !cur.confirm}<p class="muted">{$t('btr.confirm_off')}</p>{/if}
			{@render go()}</form>
	{:else if view === 'lists'}
		<p>{$t('btr.list_hint')}</p>
		<form onsubmit={(e) => { e.preventDefault(); save(Object.fromEntries(LISTS.map((l) => [l, lines(f[l])]))); }}>
			{#each LISTS as l}<label for={l}><b>{$t('btr.' + l)}</b> – {$t('btr.' + l + '_text')}</label><textarea id={l} class="tx" rows="6" spellcheck="false" bind:value={f[l]} placeholder="name@example.com&#10;@example.org"></textarea>{/each}
			{@render go()}</form>
	{:else if view === 'forward'}
		<p>{$t('btr.forward_text')}</p>
		<form onsubmit={(e) => { e.preventDefault(); save({ forwards: lines(f.forwards) }); }}>
			<label for="fw"><b>{$t('btr.p_forward')}</b></label><textarea id="fw" class="tx" rows="6" spellcheck="false" bind:value={f.forwards} placeholder="name@example.com"></textarea>
			{@render go()}</form>
	{:else}
		<p>{$t('btr.queue_text', { n: cur.keep_days })}</p>
		<p class="btns"><button class="btn primary sh" disabled={!!busy || !picked.length} onclick={() => act(false)}><Inbox size={13} /> {$t('btr.deliver')}</button>
			<button class="btn sh" disabled={!!busy || !picked.length} onclick={() => act(false, 'whitelist')}>{$t('btr.deliver_white')}</button>
			<button class="btn sh" disabled={!!busy || !picked.length} onclick={() => act(true)}><Trash2 size={13} /> {$t('common.delete')}</button>
			<button class="btn sh" disabled={!!busy || !picked.length} onclick={() => act(true, 'blacklist')}>{$t('btr.delete_black')}</button></p>
		<div class="tw"><table class="ct"><thead><tr><th class="c"><input type="checkbox" checked={all} disabled={!q?.messages.length} onchange={() => (picked = all ? [] : q.messages.map((m) => m.uid))} aria-label={$t('btr.pick_all')} /></th><th>{$t('btr.from')}</th><th>{$t('btr.subject')}</th><th>{$t('btr.date')}</th><th>{$t('btr.size')}</th></tr></thead>
			<tbody>{#each q?.messages ?? [] as m (m.uid)}<tr><td><input type="checkbox" value={m.uid} bind:group={picked} aria-label={m.subject || m.from} /></td><td>{m.from}</td><td>{m.subject}</td><td>{m.date}</td><td>{$fmt.bytes(m.bytes)}</td></tr>
			{:else}<tr><td colspan="5" class="none">{$t(q ? 'btr.queue_none' : 'common.loading')}</td></tr>{/each}</tbody></table></div>
		{#if q && q.total > q.messages.length}<p class="muted">{$t('btr.queue_more', { n: q.messages.length, total: q.total })}</p>{/if}
	{/if}
	{@render back('box')}
{/if}
</div>

<style>
	.warn { display: flex; gap: 10px; align-items: center; border: 1px solid #f0ad4e; background: #fdf4e3; padding: 9px 12px; margin: 0 0 18px; color: #333; }
	.sr { width: 359px; max-width: 100%; margin: 14px 0; } .sr .at { padding: 0 13px; } .st { display: flex; gap: 12px; align-items: center; } .st .ok { color: var(--green); }
	dt { margin-bottom: 3px; } dd { margin: 0 0 14px; color: var(--muted); } .r { display: flex; gap: 8px; align-items: flex-start; margin: 0 0 18px; } .r small { color: var(--muted); }
	.tx { display: block; width: 553px; max-width: 100%; margin-bottom: 18px; } .btns { display: flex; gap: 8px; flex-wrap: wrap; } .c { width: 34px; } .e { display: inline-flex; gap: 5px; align-items: center; } .ret { margin: 40px 0 0; }
</style>
