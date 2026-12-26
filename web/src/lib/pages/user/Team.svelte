<script>
	// Manage Team: people who sign in to this account with a login of their own and part of its functions.
	import { Plus } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import PasswordPair from '$lib/components/PasswordPair.svelte';
	const ROLES = ['admin', 'database', 'email', 'web'];
	let d = $state(null), f = $state(null), busy = $state(false), q = $state('');
	const load = async () => { try { d = await api.get('/user/team'); } catch (e) { showErr(e); } };
	load();
	const list = $derived((d?.users ?? []).filter((x) => (x.login + ' ' + x.full_name).toLowerCase().includes(q.trim().toLowerCase())));
	const now = Date.now() / 1000;
	const stateOf = (x) => (x.suspended ? 'suspended' : x.expires_at && x.expires_at < now ? 'expired' : 'active');
	const day = (ts) => (ts ? new Date(ts * 1000 - new Date(ts * 1000).getTimezoneOffset() * 6e4).toISOString().slice(0, 10) : '');
	const edit = (x) => (f = x ? { id: x.id, login: x.login, was: x.expires_at, full_name: x.full_name, contact: x.contact, notes: x.notes, roles: x.roles.split(' ').filter(Boolean), suspended: x.suspended, until: day(x.expires_at), pw: '' }
		: { name: '', was: 0, full_name: '', contact: '', notes: '', roles: [], suspended: false, until: '', pw: '' });
	async function save(e, again = false) {
		e.preventDefault(); busy = true;
		const ends = !f.until ? 0 : f.until === day(f.was) ? f.was : Math.floor(new Date(f.until + 'T23:59:59').getTime() / 1000);
		const b = { password: f.pw, full_name: f.full_name, contact: f.contact, notes: f.notes, roles: f.roles, suspended: f.suspended, expires_at: ends };
		try { await (f.id ? api.put('/user/team/' + f.id, b) : api.post('/user/team', { name: f.name, ...b })); ok('common.saved'); await load(); if (again) edit(); else f = null; } catch (x) { showErr(x); }
		busy = false;
	}
	async function del(x) { if (!ask('team.del_q', { login: x.login })) return; try { await api.del('/user/team/' + x.id); await load(); } catch (e) { showErr(e); } }
	async function toggle(x) { try { await api.put('/user/team/' + x.id, { full_name: x.full_name, contact: x.contact, notes: x.notes, roles: x.roles.split(' ').filter(Boolean), expires_at: x.expires_at, suspended: !x.suspended }); await load(); } catch (e) { showErr(e); } }
</script>

<PageHead title={$t('tools.manage_team')} />
<div class="cl">
{#if f}
	<h2 class="first">{f.id ? f.login : $t('team.add')}</h2>
	<form onsubmit={save}>
		{#if !f.id}<label for="tn"><b>{$t('team.name')}</b></label><div class="ig gap w"><input id="tn" bind:value={f.name} required maxlength="32" pattern="[a-zA-Z0-9][a-zA-Z0-9._\-]*" autocapitalize="off" spellcheck="false" autocomplete="off" /><span class="ad">@{d.domain}</span></div>{/if}
		<label for="tf"><b>{$t('team.full_name')}</b></label><input id="tf" class="w gap" bind:value={f.full_name} maxlength="100" />
		<label for="tc"><b>{$t('team.contact')}</b></label><input id="tc" class="w gap" type="email" bind:value={f.contact} />
		{#if f.id}<p class="note">{$t('team.pw_keep')}</p>{/if}
		{#key f.id}<PasswordPair bind:value={f.pw} id="tp" required={!f.id} />{/key}
		<fieldset><legend><b>{$t('team.roles')}</b></legend>{#each ROLES as r}<label class="ck"><input type="checkbox" value={r} bind:group={f.roles} /> <span><b>{$t('team.r_' + r)}</b> — {$t('team.d_' + r)}</span></label>{/each}</fieldset>
		<label for="te"><b>{$t('team.until')}</b></label><input id="te" class="w gap" type="date" bind:value={f.until} /><p class="note">{$t('team.until_help')}</p>
		<label for="to"><b>{$t('team.notes')}</b></label><textarea id="to" class="w gap" rows="3" maxlength="500" bind:value={f.notes}></textarea>
		{#if f.id}<label class="ck"><input type="checkbox" bind:checked={f.suspended} /> {$t('team.suspend')}</label>{/if}
		<p><button class="btn primary sh" disabled={busy} aria-busy={busy}>{$t(f.id ? 'common.save' : 'team.create')}</button>
			{#if !f.id}<button type="button" class="btn sh" disabled={busy} onclick={(e) => e.currentTarget.form.reportValidity() && save(e, true)}>{$t('team.create_more')}</button>{/if}
			<button type="button" class="linkbtn" onclick={() => (f = null)}>{$t('common.cancel')}</button></p>
	</form>
{:else if d}
	<p>{$t('team.intro')}</p>
	<div class="bar"><input type="search" bind:value={q} placeholder={$t('common.search')} aria-label={$t('common.search')} /><span class="grow">{$t('team.used', { n: d.users.length, max: d.max < 0 ? '∞' : d.max })}</span>
		<button class="btn primary sh" disabled={d.max >= 0 && d.users.length >= d.max} onclick={() => edit()}><Plus size={14} /> {$t('team.add')}</button></div>
	<table class="ct"><thead><tr><th>{$t('team.login')}</th><th>{$t('team.roles')}</th><th>{$t('common.status')}</th><th>{$t('team.last')}</th><th>{$t('common.actions')}</th></tr></thead><tbody>
		{#each list as x (x.id)}<tr><td><b>{x.login}</b>{#if x.full_name}<br />{x.full_name}{/if}</td><td>{x.roles.split(' ').filter(Boolean).map((r) => $t('team.r_' + r)).join(', ') || $t('team.no_roles')}</td>
			<td>{$t('team.s_' + stateOf(x))}{#if x.expires_at}<br /><small>{$t('team.ends', { d: $fmt.date(x.expires_at) })}</small>{/if}</td><td>{x.last_login ? $fmt.date(x.last_login) : '—'}</td>
			<td><button class="linkbtn" onclick={() => edit(x)}>{$t('common.edit')}</button> <button class="linkbtn" onclick={() => toggle(x)}>{$t(x.suspended ? 'team.unsuspend' : 'team.suspend_now')}</button> <button class="linkbtn" onclick={() => del(x)}>{$t('common.delete')}</button></td></tr>
		{:else}<tr><td colspan="5" class="none">{$t('team.none')}</td></tr>{/each}
	</tbody></table>
{/if}
</div>

<style>
	.bar { display: flex; flex-wrap: wrap; gap: 14px; align-items: center; margin-bottom: 14px; } .bar input { width: 280px; } .grow { flex: 1; }
	.ig { display: flex; max-width: 560px; } .ig input { flex: 1; min-width: 0; border-radius: 3px 0 0 3px; } .ad { display: grid; place-items: center; padding: 0 12px; border: 1px solid var(--border-strong); border-left: 0; background: var(--card-2); border-radius: 0 3px 3px 0; }
	fieldset { border: 0; padding: 0; margin: 14px 0; } legend { margin-bottom: 6px; } .ck { display: flex; gap: 8px; font-weight: 400; margin: 0 0 8px; } .note { color: var(--muted); margin: 0 0 12px; }
</style>
