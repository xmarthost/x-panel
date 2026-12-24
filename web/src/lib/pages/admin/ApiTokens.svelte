<script>
	// Manage API Tokens of the administration panel: list, generate, edit, revoke.
	import { Webhook, Plus, Copy, Search } from '@lucide/svelte';
	import { page } from '$app/state';
	import { api } from '$lib/api.js';
	import { goto, u } from '$lib/nav.js';
	import { session } from '$lib/stores.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import { TableState } from '$lib/table.svelte.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import SortTh from '$lib/components/SortTh.svelte';
	import Pager from '$lib/components/Pager.svelte';
	import PrivBox from '$lib/components/PrivBox.svelte';
	const edit = page.url.searchParams.get('edit'); // null | 'new' | id
	let list = $state(null), all = $state([]), q = $state(''), busy = $state(false), made = $state(null);
	let f = $state({ name: '', ends: false, date: '', ips: '', privs: [] });
	const pad = (n) => String(n).padStart(2, '0');
	const day = (d) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
	const plus = (months, days = 0) => { const d = new Date(); d.setMonth(d.getMonth() + months); d.setDate(d.getDate() + days); return day(d); };
	async function load() {
		try {
			list = ((await api.get('/account/tokens')).tokens ?? []).filter((x) => x.status !== 'revoked');
			if (!edit) return;
			const c = await api.get('/admin/privileges'), mine = $session?.privs;
			all = c.privileges.filter((p) => p.code !== 'manage-api-tokens' && (!mine || mine.includes(p.code)));
			const x = list.find((y) => String(y.id) === edit);
			f = x ? { name: x.name, ends: !!x.expires_at, date: x.expires_at ? day(new Date(x.expires_at * 1000)) : '', ips: x.ip_allow.join('\n'), privs: x.privs ?? [] } : { ...f, privs: all.filter((p) => p.group === 'initial').map((p) => p.code) };
		} catch (e) { list ??= []; showErr(e); }
	}
	load();
	const tbl = new TableState(() => (list ?? []).filter((x) => x.name.toLowerCase().includes(q.trim().toLowerCase())), { key: 'created_at', dir: -1, size: 10 });
	$effect(() => { q; tbl.reset(); });
	async function save(e) {
		e.preventDefault(); busy = true;
		const body = { name: f.name.trim(), privs: f.privs, ip_allow: f.ips.split(/[\s,]+/).filter(Boolean) };
		if (f.ends) body.expires_at = Math.floor(new Date(f.date + 'T23:59:59').getTime() / 1000);
		try {
			if (edit === 'new') made = { name: body.name, token: (await api.post('/account/tokens', body)).token };
			else { await api.put('/account/tokens/' + edit, body); ok('common.saved'); goto('/api-tokens'); }
		} catch (err) { showErr(err); }
		busy = false;
	}
	async function revoke(x) { if (!ask('tok.revoke_q', { name: x.name })) return; try { await api.del('/account/tokens/' + x.id); ok('tok.revoked', { name: x.name }); load(); } catch (e) { showErr(e); } }
	const copy = () => navigator.clipboard?.writeText(made.token).then(() => ok('common.copied'));
</script>

<PageHead title={$t('tools.admin_tokens')} icon={Webhook} />
<p>{$t('tok.admin_intro')} <a href={u("/openapi.json")} target="_blank" rel="noreferrer">{$t('tools.api_docs')}</a></p>
{#if !list}<p aria-busy="true">{$t('common.loading')}</p>
{:else if made}
	<div class="alert ok" role="status"><div><b>{$t('tok.made', { name: made.name })}</b><p>{$t('tok.once')}</p><p><code>{made.token}</code> <button class="btn sm" onclick={copy}><Copy size={13} /> {$t('ddn.copy')}</button></p><p>{$t('tok.use')} <code>Authorization: Bearer …</code></p></div></div>
	<a class="btn primary" href={u('/api-tokens')}>{$t('tok.back')}</a>
{:else if edit}
	<h2>{$t(edit === 'new' ? 'tok.generate' : 'tok.edit')}</h2>
	<form onsubmit={save}>
		<label class="lb" for="at-n">{$t('common.name')}</label><input id="at-n" class="w" bind:value={f.name} required maxlength="64" autocomplete="off" />
		<fieldset><legend class="lb">{$t('tok.expire_q')}</legend>
			<label><input type="radio" name="e" checked={!f.ends} onchange={() => (f.ends = false)} /> {$t('tok.no_expire')}</label>
			<label><input type="radio" name="e" checked={f.ends} onchange={() => { f.ends = true; f.date ||= plus(1); }} /> {$t('tok.do_expire')}</label>
			{#if f.ends}<div class="dt"><input type="date" aria-label={$t('tok.expires')} bind:value={f.date} min={plus(0, 1)} required />{#each [1, 3, 6, 12] as m}<button type="button" class="linkbtn" onclick={() => (f.date = plus(m))}>{$t('tok.m_' + m)}</button>{/each}</div>{/if}
		</fieldset>
		<label class="lb" for="at-i">{$t('tok.white')}</label><textarea id="at-i" class="w" rows="4" bind:value={f.ips} spellcheck="false" aria-describedby="at-ih"></textarea><p class="hint" id="at-ih">{$t('tok.white_help')}</p>
		<h3 class="lb">{$t('tok.privs')}</h3><PrivBox {all} bind:value={f.privs} />
		<button class="btn primary" disabled={busy || !f.privs.length} aria-busy={busy}>{$t('common.save')}</button> <a class="btn" href={u('/api-tokens')}>{$t('common.cancel')}</a>
	</form>
{:else}
	<h2>{$t('tok.list')}</h2>
	<div class="bar"><div class="ig"><input type="search" bind:value={q} placeholder={$t('tok.search')} aria-label={$t('tok.search')} /><button type="button" aria-label={$t('common.search')}><Search size={15} /></button></div><a class="btn primary" href={u('/api-tokens?edit=new')}><Plus size={14} /> {$t('tok.gen_btn')}</a><span class="grow"></span><Pager {tbl} sizes={[10, 20, 50, 100]} /></div>
	<div class="tw"><table class="lt"><thead><tr><SortTh {tbl} key="name" label={$t('common.name')} /><SortTh {tbl} key="created_at" label={$t('tok.created')} /><SortTh {tbl} key="expires_at" label={$t('tok.expires')} /><th>{$t('tok.white')}</th><th>{$t('common.actions')}</th></tr></thead>
		<tbody>{#each tbl.page as x (x.id)}<tr class:warn={x.status === 'expired'}><td><b>{x.name}</b></td><td>{$fmt.date(x.created_at)}</td><td>{x.expires_at ? $fmt.date(x.expires_at) : $t('tok.never')}{#if x.status === 'expired'} ({$t('tok.ended')}){/if}</td><td>{x.ip_allow.join(', ') || $t('tok.any')}</td><td><a href={u('/api-tokens?edit=' + x.id)}>{$t('common.edit')}</a> &nbsp; <button class="linkbtn" onclick={() => revoke(x)}>{$t('tok.revoke')}</button></td></tr>
		{:else}<tr><td colspan="5" class="nil">{$t('tok.nothing')}</td></tr>{/each}</tbody></table></div>
{/if}

<style>
	h2 { font-size: 20px; font-weight: 400; margin: 18px 0 14px; }
	.lb { display: block; font-size: 14px; font-weight: 600; margin: 0 0 7px; padding: 0; }
	.w { width: 560px; max-width: 100%; margin-bottom: 18px; }
	fieldset { border: 0; padding: 0; margin: 0 0 18px; font-size: 14px; display: grid; gap: 7px; }
	.dt { display: flex; gap: 12px; align-items: center; margin-left: 22px; flex-wrap: wrap; } .dt input { width: 170px; }
	.hint { margin: -12px 0 18px; font-size: 13px; color: var(--muted); }
	.bar { display: flex; gap: 30px; align-items: center; flex-wrap: wrap; margin-bottom: 14px; } .bar .ig { width: 260px; }
	.nil { background: var(--blue-soft); }
	code { overflow-wrap: anywhere; }
</style>
