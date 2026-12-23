<script>
	// Email Filters (one mailbox) and Global Email Filters (all mailboxes): list, order, editor and test.
	import { Filter, Trash2, Pencil, Wrench, CircleArrowLeft, ArrowUp, ArrowDown, Minus, Plus, House } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { bare } from '$lib/nav.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import { TableState } from '$lib/table.svelte.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import PageKeys from '$lib/components/PageKeys.svelte';

	let { realm } = $props();
	const global = bare(location.pathname) === '/email/filters/global';
	const PARTS = ['from', 'subject', 'to', 'reply', 'body', 'any_header', 'any_recipient', 'not_delivered', 'error', 'list_id', 'spam_status', 'spam_bar', 'spam_score'];
	const OPS = ['is', 'matches', 'contains', 'not_contains', 'begins', 'ends', 'not_begins', 'not_ends', 'not_matches', 'above', 'not_above', 'below', 'not_below'];
	const SCORE = ['is', 'above', 'not_above', 'below', 'not_below'];
	const ACTS = ['discard', 'redirect', 'fail', 'stop', 'folder', 'pipe'].filter((x) => x !== 'pipe' || realm !== 'webmail');
	const bareRule = (p) => p === 'not_delivered' || p === 'error';

	let data = $state(null);
	let box = $state(global ? { id: 0, email: '' } : null);
	let f = $state(null); // filter being edited
	let typed = $state(''), search = $state('');
	let busy = $state(false);
	let msg = $state(''), result = $state('');

	async function load() { try { data = await api.get('/user/email/filters'); if (realm === 'webmail') box ??= data.mailboxes[0] ?? null; } catch (e) { data ??= { filters: [], mailboxes: [] }; showErr(e); } }
	load();
	const tbl = new TableState(() => (data?.mailboxes ?? []).filter((m) => m.email.includes(search)), { key: 'email', size: 10 });
	let mine = $derived((data?.filters ?? []).filter((x) => x.mailbox_id === box?.id));
	let who = $derived(global ? $t('flt.all_mail') : box?.email);

	function open(m) { box = m; f = null; result = ''; scrollTo(0, 0); }
	function edit(x) {
		f = x ? { id: x.id, name: x.name, rules: x.rules.map((r) => ({ ...r, join: r.or ? 'or' : 'and' })), actions: x.actions.map((a) => ({ ...a })) }
			: { id: 0, name: '', rules: [{ part: 'from', op: 'contains', value: '', join: 'and' }], actions: [{ do: 'discard', target: '' }] };
		scrollTo(0, 0);
	}
	const add = (l, i, v) => l.splice(i + 1, 0, v);
	function move(i, d) { const j = i + d; if (j >= 0 && j < f.rules.length) [f.rules[i], f.rules[j]] = [f.rules[j], f.rules[i]]; }
	function part(r) { if (r.part === 'spam_score' && !SCORE.includes(r.op)) r.op = 'above'; }
	async function save(e) {
		e.preventDefault(); busy = true;
		const same = mine.find((x) => x.name.toLowerCase() === f.name.trim().toLowerCase());
		const id = f.id || same?.id; // a filter with the same name is replaced
		const body = { mailbox_id: box.id, name: f.name, rules: f.rules.map(({ part, op, value, join }) => ({ part, op, value, or: join === 'or' })), actions: f.actions };
		try {
			const r = await (id ? api.put('/user/email/filters/' + id, body) : api.post('/user/email/filters', body));
			ok(r.status === 'not_installed' ? 'mailx.sieve_not_installed' : 'flt.saved', { name: f.name }); f = null; load();
		} catch (err) { showErr(err); }
		busy = false;
	}
	async function del(x) {
		if (!ask('mailx.f_confirm_delete', { name: x.name })) return;
		try { await api.del('/user/email/filters/' + x.id); ok('common.deleted'); load(); } catch (err) { showErr(err); }
	}
	async function order(i, d) {
		const ids = mine.map((x) => x.id);
		[ids[i], ids[i + d]] = [ids[i + d], ids[i]];
		busy = true;
		try { await api.post('/user/email/filters/order', { mailbox_id: box.id, ids }); await load(); } catch (err) { showErr(err); }
		busy = false;
	}
	async function test(e) {
		e.preventDefault(); busy = true; result = '';
		try { result = (await api.post('/user/email/filters/test', { mailbox_id: box.id, message: msg })).output || $t('flt.test_none'); } catch (err) { showErr(err); }
		busy = false;
	}
</script>

{#snippet back(fn)}<p class="back"><button type="button" class="linkbtn" onclick={fn}><CircleArrowLeft size={14} /> {$t('dlv.back')}</button></p>{/snippet}
{#snippet pm(l, i, v)}<span class="pm"><button type="button" class="btn" disabled={l.length < 2} onclick={() => l.splice(i, 1)} aria-label={$t('flt.remove')}><Minus size={11} /></button><button type="button" class="btn" onclick={() => add(l, i, v())} aria-label={$t('flt.add')}><Plus size={11} /></button></span>{/snippet}

<PageHead title={$t(global ? 'tools.global_filters' : 'tools.email_filters')} icon={Filter} />
<div class="cl">
{#if !box}
	<p>{$t('flt.lead')}</p>
	<h2>{$t('flt.by_user')}</h2>
	<form class="find s" role="search" onsubmit={(e) => { e.preventDefault(); search = typed.trim().toLowerCase(); tbl.reset(); }}><input type="search" bind:value={typed} aria-label={$t('common.search')} /><button class="btn primary sh">{$t('common.go')}</button></form>
	<div class="tw"><table class="ct tall">
		<thead><tr><th style="width:52%">{$t('flt.account')}</th><th>{$t('common.actions')}</th></tr></thead>
		<tbody>{#each tbl.page as m (m.id)}<tr><td>{m.email}</td><td><button class="linkbtn" onclick={() => open(m)}><Wrench size={13} /> {$t('flt.manage')}</button></td></tr>
		{:else}<tr><td colspan="2" class="none">{data ? $t('mailx.no_mailboxes') : $t('common.loading')}</td></tr>{/each}</tbody>
	</table></div>
	<PageKeys {tbl} />
{:else if !f}
	<h2 class="first">{$t('flt.edit_for', { who })}</h2>
	<p>{$t('flt.order_text')}</p>
	<h2>{$t('flt.create_title')}</h2>
	<button class="btn primary sh" onclick={() => edit(null)}>{$t('flt.create_new')}</button>
	{#if mine.length}
		<h2>{$t('flt.current')}</h2>
		<div class="tw"><table class="ct tall">
			<thead><tr><th style="width:90px"><span class="sr-only">{$t('flt.order')}</span></th><th style="width:45%">{$t('flt.name')}</th><th>{$t('common.actions')}</th></tr></thead>
			<tbody>{#each mine as x, i (x.id)}<tr>
				<td><button class="linkbtn" disabled={busy || i === 0} onclick={() => order(i, -1)} aria-label={$t('flt.up', { name: x.name })}><ArrowUp size={15} /></button> <button class="linkbtn" disabled={busy || i === mine.length - 1} onclick={() => order(i, 1)} aria-label={$t('flt.down', { name: x.name })}><ArrowDown size={15} /></button></td>
				<td>{x.name}</td>
				<td class="ac"><button class="linkbtn" onclick={() => edit(x)}><Pencil size={13} /> {$t('common.edit')}</button> <button class="linkbtn" onclick={() => del(x)}><Trash2 size={13} /> {$t('common.delete')}</button></td></tr>{/each}</tbody>
		</table></div>
		<form onsubmit={test}>
			<h2>{$t('flt.test_title')}</h2>
			<p>{$t('flt.test_text')}</p>
			<textarea class="mono" rows="9" bind:value={msg} required maxlength="262144" placeholder={'From: someone@example.com\nTo: ' + (box.email || 'you@example.com') + '\nSubject: Hello\n\nText'} aria-label={$t('flt.test_title')}></textarea>
			<button class="btn primary sh" disabled={busy}>{$t('flt.test')}</button>
			{#if result}<pre class="out">{result}</pre>{/if}
		</form>
	{/if}
	{#if !global && realm !== 'webmail'}{@render back(() => (box = null))}{/if}
{:else}
	<h2 class="first">{$t(f.id ? 'flt.edit_title' : 'flt.new_title', { who })}</h2>
	<p>{$t('flt.form_text')}</p>
	<form class="fe" onsubmit={save}>
		<label for="fn"><b>{$t('flt.name')}</b></label>
		<input id="fn" class="w" bind:value={f.name} required maxlength="80" />
		<p class="hint">{$t('flt.name_hint')}</p>
		<b>{$t('flt.rules')}</b>
		{#each f.rules as r, i (r)}
			<div class="row">
				<span class="mv"><button type="button" class="linkbtn" disabled={i === 0} onclick={() => move(i, -1)} aria-label={$t('flt.move_up')}>▴</button><button type="button" class="linkbtn" disabled={i === f.rules.length - 1} onclick={() => move(i, 1)} aria-label={$t('flt.move_down')}>▾</button></span>
				<div class="cond">
					<select bind:value={r.part} onchange={() => part(r)} aria-label={$t('flt.part')}>{#each PARTS as p}<option value={p}>{$t('flt.p_' + p)}</option>{/each}{#if r.part.startsWith('header:')}<option value={r.part}>{r.part.slice(7)}</option>{/if}</select>
					{#if !bareRule(r.part)}
						<select bind:value={r.op} aria-label={$t('flt.op')}>{#each r.part === 'spam_score' ? SCORE : OPS as o}<option value={o}>{$t('flt.o_' + o)}</option>{/each}</select>
						<input bind:value={r.value} required maxlength="200" aria-label={$t('flt.value')} />
					{/if}
					{#if i < f.rules.length - 1}<select class="jn" bind:value={f.rules[i + 1].join} aria-label={$t('flt.join')}><option value="and">{$t('flt.and')}</option><option value="or">{$t('flt.or')}</option></select>{/if}
				</div>
				{@render pm(f.rules, i, () => ({ part: 'from', op: 'contains', value: '', join: 'and' }))}
			</div>
		{/each}
		<b>{$t('flt.actions')}</b>
		{#each f.actions as a, i (a)}
			<div class="row">
				<div class="cond act">
					<select bind:value={a.do} onchange={() => (a.target = '')} aria-label={$t('flt.actions')}>{#each ACTS as x}<option value={x}>{$t('flt.a_' + x)}</option>{/each}</select>
					{#if a.do === 'redirect'}<input type="email" bind:value={a.target} required maxlength="254" aria-label={$t('dst.address')} />
					{:else if a.do === 'fail'}<input bind:value={a.target} required maxlength="200" pattern="[ -~]+" title={$t('dst.fail_ascii')} aria-label={$t('dst.fail_text')} />
					{:else if a.do === 'folder'}<input bind:value={a.target} required maxlength="100" placeholder="Junk" aria-label={$t('flt.folder')} />
					{:else if a.do === 'pipe'}<span class="ho"><House size={14} />/</span><input bind:value={a.target} required maxlength="200" spellcheck="false" aria-label={$t('dst.pipe')} />{/if}
				</div>
				{@render pm(f.actions, i, () => ({ do: 'discard', target: '' }))}
			</div>
		{/each}
		<button class="btn primary sh" disabled={busy}>{$t(f.id ? 'common.save' : 'flt.create')}</button>
	</form>
	<p class="h1"><b>{$t('flt.hint')}</b> {$t('flt.hint_status')}</p>
	<p><b>{$t('flt.hint')}</b> {$t('flt.hint_bar')}</p>
	<p><b>{$t('flt.hint')}</b> {$t('flt.hint_header')}</p>
	{@render back(() => (f = null))}
{/if}
</div>

<style>
	.s { gap: 4px; } .s input { width: 184px; height: 34px; }
	.tall :global(td) { padding: 15px 8px; }
	.ac { display: flex; gap: 14px; }
	textarea { width: 100%; max-width: 845px; display: block; margin-bottom: 12px; font-size: 13px; }
	.out { background: var(--card-2); border: 1px solid var(--border); padding: 12px; margin-top: 14px; white-space: pre-wrap; max-width: 845px; }
	.fe { padding: 6px 8px 0; margin-top: 30px; }
	.hint { color: var(--muted); max-width: 553px; margin: 6px 0 24px; }
	.row { display: flex; align-items: center; gap: 8px; margin: 4px 0 20px; }
	.mv { display: grid; width: 13px; } .mv .linkbtn { padding: 0; font-size: 13px; line-height: 18px; color: var(--muted); text-decoration: none; }
	.cond { display: flex; flex-wrap: wrap; gap: 4px; width: 506px; max-width: 100%; }
	.cond select { width: 249px; height: 26px; padding-top: 0; padding-bottom: 0; } .cond input { width: 502px; height: 34px; }
	.act { width: 760px; align-items: center; } .act select { width: 220px; } .act input { width: 400px; } .cond .jn { width: 80px; }
	.ho { display: inline-flex; align-items: center; }
	.pm { margin-left: auto; display: flex; gap: 2px; } .pm .btn { width: 34px; height: 34px; padding: 0; justify-content: center; box-shadow: 0 1px 4px rgb(0 0 0 / .3); }
	.h1 { margin-top: 32px; }
</style>
