<script>
	// Directory Privacy: walk to a folder, ask for a password there, and manage who may enter.
	import { Lock, Pencil, CircleArrowLeft, Trash2 } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import FolderTable from '$lib/components/FolderTable.svelte';
	import FolderMenu from '$lib/components/FolderMenu.svelte';
	import { loadSites, showing, ruleOf, replaced, dirAsked } from '$lib/websites.js';
	import PasswordPair from '$lib/components/PasswordPair.svelte';
	let sites = $state(null), path = $state(''), cur = $state(null), hidden = $state(false), busy = $state(false);
	let on = $state(false), realm = $state(''), user = $state(''), pw = $state('');
	const load = () => loadSites().then((r) => { sites = r; const dir = dirAsked(r); if (dir && !cur) edit({ path: dir }); }).catch((e) => { sites = []; showErr(e); });
	load();
	const where = (p) => showing(sites, p), rule = (p) => ruleOf(sites, p, 'privacy');
	const now = $derived(cur ? rule(cur.path) : null);
	function edit(e) { cur = e; const r = rule(e.path); on = !!r; realm = r?.realm ?? ''; user = ''; pw = ''; }
	// users: null = no protection
	async function put(users, name, msg) {
		busy = true;
		try {
			for (const { s, url } of where(cur.path)) {
				const dirs = s.privacy.filter((x) => x.path !== url).map((x) => ({ path: x.path, realm: x.realm, users: x.users.map((n) => ({ name: n })) }));
				if (users) dirs.push({ path: url, realm: name, users });
				const r = await api.put(`/user/web/${s.id}/privacy`, { dirs });
				sites = replaced(sites, r);
			}
			ok(msg); edit(cur); return true;
		} catch (e) { showErr(e); load(); return false; } finally { busy = false; }
	}
	const have = () => (now?.users ?? []).map((n) => ({ name: n }));
	function save(e) {
		e.preventDefault();
		if (!on) return now ? put(null, '', 'prv.off') : ok('common.saved');
		if (!now && !(user && pw)) return document.getElementById('pu')?.focus();
		put(now ? have() : [{ name: user.trim(), password: pw }], realm.trim(), 'common.saved');
	}
	function addUser(e) { e.preventDefault(); put([...have().filter((x) => x.name !== user.trim()), { name: user.trim(), password: pw }], (realm || now?.realm || '').trim(), 'prv.user_saved'); }
	function drop(n) {
		const rest = have().filter((x) => x.name !== n);
		if (!ask(rest.length ? 'prv.drop_q' : 'prv.drop_last', { name: n })) return;
		put(rest.length ? rest : null, now.realm, 'prv.user_deleted');
	}
</script>

<PageHead title={$t('tools.directory_privacy')} icon={Lock} />
<div class="cl">
{#if !cur}
	<p>{$t('prv.lead')}</p><p>{$t('prv.walk')}</p>
	<FolderTable bind:path self {hidden}>
		{#snippet bar()}<FolderMenu bind:hidden />{/snippet}
		{#snippet head()}<th style="width:25%">{$t('prv.private')}</th><th style="width:19%">{$t('common.actions')}</th>{/snippet}
		{#snippet row(e)}{@const w = where(e.path).length}<td>{#if rule(e.path)}<Lock size={13} /> {$t('common.yes')}{:else}{$t('common.no')}{/if}</td><td><button class="ob" disabled={!w} title={w ? undefined : $t('prv.no_site')} onclick={() => edit(e)}><Pencil size={13} /> {$t('common.edit')}</button></td>{/snippet}
	</FolderTable>
{:else}
	<h2 class="first">{$t('prv.for', { dir: cur.path })}</h2>
	<h3>{$t('prv.security')}</h3>
	<p>{$t('prv.security_text')}</p>
	<form onsubmit={save}>
		<label class="ck"><input type="checkbox" bind:checked={on} /> {$t('prv.protect')}</label>
		<label for="pr"><b>{$t('prv.name')}</b></label>
		<input id="pr" class="w" bind:value={realm} disabled={!on} required={on} maxlength="64" />
		{#if on && !now}<p class="gap" style="margin-top:14px">{$t('prv.first_user')}</p>
			<label for="pu"><b>{$t('common.username')}</b></label><input id="pu" class="w" bind:value={user} required maxlength="32" pattern="[A-Za-z0-9._@\-]+" autocapitalize="off" autocomplete="off" spellcheck="false" />
			<div class="pw"><PasswordPair bind:value={pw} id="pp" /></div>{/if}
		<button class="btn primary sh sv" disabled={busy} aria-busy={busy}>{$t('common.save')}</button>
	</form>
	{#if now}
		<h3>{$t('prv.create_user')}</h3>
		<form onsubmit={addUser}>
			<label for="pn"><b>{$t('common.username')}</b></label><input id="pn" class="w" bind:value={user} required maxlength="32" pattern="[A-Za-z0-9._@\-]+" autocapitalize="off" autocomplete="off" spellcheck="false" />
			<div class="pw"><PasswordPair bind:value={pw} id="pq" /></div>
			<button class="btn primary sh" disabled={busy} aria-busy={busy}>{$t(now.users.includes(user.trim()) ? 'prv.change_pw' : 'common.save')}</button>
		</form>
		<h3>{$t('prv.users')}</h3>
		<table class="ct us"><thead><tr><th>{$t('common.username')}</th><th>{$t('common.actions')}</th></tr></thead><tbody>{#each now.users as n}<tr><td>{n}{#if now.disabled?.includes(n)} <span class="badge amber">{$t('prv.blocked')}</span>{/if}</td><td><button class="linkbtn" onclick={() => { user = n; pw = ''; document.getElementById('pq')?.focus(); }}><Pencil size={13} /> {$t('prv.change_pw')}</button> &nbsp; <button class="linkbtn" disabled={busy} onclick={() => drop(n)}><Trash2 size={13} /> {$t('common.delete')}</button></td></tr>{/each}</tbody></table>
	{/if}
	<p class="back"><button class="linkbtn" onclick={() => (cur = null)}><CircleArrowLeft size={15} /> {$t('common.go_back')}</button></p>
{/if}
</div>

<style>
	.ob { display: inline-flex; gap: 5px; align-items: center; text-transform: uppercase; font: inherit; font-size: 12px; padding: 4px 9px; border: 1px solid var(--primary); border-radius: 3px; background: var(--card); color: var(--link); cursor: pointer; } .ob:disabled { opacity: .45; cursor: default; }
	.ck { margin: 24px 0 16px !important; } .pw { margin-top: 18px; } .sv { display: block; margin-top: 14px; } .us { max-width: 760px; }
</style>
