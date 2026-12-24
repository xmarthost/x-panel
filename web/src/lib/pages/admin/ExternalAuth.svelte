<script>
	import { KeyRound, Pencil } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import { norm } from '$lib/search.js';
	import { TableState } from '$lib/table.svelte.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import Tabs from '$lib/components/Tabs.svelte';
	import Switch from '$lib/components/Switch.svelte';
	import SortTh from '$lib/components/SortTh.svelte';
	import Pager from '$lib/components/Pager.svelte';
	let d = $state(null), tab = $state('users'), q = $state(''), ed = $state(null), busy = $state(false);
	const label = (id) => d.providers.find((p) => p.id === id)?.name ?? id;
	const users = new TableState(() => (d?.links ?? []).filter((l) => norm(l.username + ' ' + l.name + ' ' + label(l.provider)).includes(norm(q))), { key: 'username', dir: 1, size: 20 });
	const provs = $derived((d?.providers ?? []).filter((p) => norm(p.name).includes(norm(q))));
	api.get('/admin/external-auth').then((r) => (d = r)).catch(showErr);
	async function run(fn, msg = 'common.saved') { busy = true; try { const r = await fn(); if (r?.providers) d = r; ok(msg); return true; } catch (e) { showErr(e); } finally { busy = false; } }
	const body = (p) => ({ name: p.name, discovery: p.discovery, client_id: p.client_id, user: p.user, admin: p.admin });
	const flip = (p, k) => run(() => api.put('/admin/external-auth/' + p.id, { ...body(p), [k]: !p[k] }));
	const open = (p) => (ed = p ? { ...p, secret: '', old: true } : { id: '', name: '', discovery: '', client_id: '', secret: '', user: false, admin: false, custom: true });
	async function save(e) {
		e.preventDefault();
		const id = ed.id || ed.name.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '').slice(0, 40);
		if (!ed.old && d.providers.some((p) => p.id === id)) return showErr({ code: 'provider_exists' });
		if (await run(() => api.put('/admin/external-auth/' + id, { ...body(ed), secret: ed.secret || undefined }))) ed = null;
	}
	const remove = async () => ask('ext.remove_sure', { name: ed.name }) && (await run(() => api.del('/admin/external-auth/' + ed.id))) && (ed = null);
	const unlink = async (l) => ask('ext.unlink_user_sure', { user: l.username, name: label(l.provider) }) && (await run(() => api.del(`/admin/external-auth/${l.provider}/users/${encodeURIComponent(l.username)}`))) && (d.links = d.links.filter((x) => !(x.provider === l.provider && x.username === l.username)));
</script>

<PageHead title={$t('tools.external_auth')} icon={KeyRound} />
{#if !d}<p class="muted">{$t('common.loading')}</p>{:else if ed}
	<h2>{ed.old ? $t('ext.configure_x', { name: ed.name }) : $t('ext.add')}</h2>
	<form onsubmit={save}>
		<p>{$t('ext.callbacks')}</p>
		<ul><li><code>{d.callbacks.user}</code> ({$t('ext.s_user')})</li><li><code>{d.callbacks.admin}</code> ({$t('ext.s_admin')})</li></ul>
		{#if ed.custom}<label for="x-n"><b>{$t('ext.name')}</b></label><input id="x-n" required maxlength="60" bind:value={ed.name} disabled={ed.old} />
			<label for="x-d"><b>{$t('ext.discovery')}</b></label><input id="x-d" type="url" required maxlength="1000" bind:value={ed.discovery} placeholder="https://login.example.com/.well-known/openid-configuration" />{/if}
		<label for="x-c"><b>{$t('ext.client_id')}</b></label><input id="x-c" required maxlength="300" bind:value={ed.client_id} autocomplete="off" spellcheck="false" />
		<label for="x-s"><b>{$t('ext.secret')}</b></label><input id="x-s" type="password" required={!ed.ready} maxlength="2000" bind:value={ed.secret} autocomplete="new-password" />{#if ed.ready}<p class="muted">{$t('ext.secret_kept')}</p>{/if}
		<p><button class="btn primary" disabled={busy} aria-busy={busy}>{$t('common.save')}</button> <button type="button" class="btn" onclick={() => (ed = null)}>{$t('common.cancel')}</button>
			{#if ed.ready}<button type="button" class="btn danger" disabled={busy} onclick={remove}>{$t('ext.remove')}</button>{/if}</p>
	</form>
{:else}
	<p>{$t('ext.intro')}</p>
	<Tabs items={[['users', $t('ext.tab_users')], ['configure', $t('ext.tab_configure')]]} bind:value={tab} label={$t('tools.external_auth')} />
	{#if tab === 'configure' || d.links.length}<div class="bar"><input type="search" bind:value={q} placeholder={$t('common.search')} aria-label={$t('common.search')} />{#if tab === 'configure'}<button class="btn primary" onclick={() => open()}>{$t('ext.add')}</button>{/if}</div>{/if}
	{#if tab === 'users'}
		{#if !d.links.length}<div class="callout">{$t('ext.no_users')}</div>{:else}
			<table class="lt"><thead><tr><SortTh tbl={users} key="username" label={$t('ext.user')} /><SortTh tbl={users} key="provider" label={$t('ext.provider')} /><SortTh tbl={users} key="name" label={$t('ext.identity')} /><SortTh tbl={users} key="used_at" label={$t('ext.used')} /><th><b>{$t('common.actions')}</b></th></tr></thead><tbody>
				{#each users.page as l}<tr><td>{l.username}</td><td>{label(l.provider)}</td><td>{l.name}</td><td>{$fmt.date(l.used_at)}</td><td><button class="linkbtn" disabled={busy} onclick={() => unlink(l)}>{$t('ext.unlink')}</button></td></tr>{/each}</tbody></table>
			<Pager tbl={users} />{/if}
	{:else}
		<table class="lt"><thead><tr><th><b>{$t('ext.provider')}</b></th><th><b>{$t('ext.st_user')}</b></th><th><b>{$t('ext.st_admin')}</b></th><th></th></tr></thead><tbody>
			{#each provs as p (p.id)}<tr><td>{$t('ext.via', { name: p.name })}{#if !p.ready}<div class="warn">{$t('ext.not_ready')}</div>{/if}</td>
				{#each ['user', 'admin'] as k}<td><span class="sw"><Switch on={p[k]} disabled={busy || !p.ready} label={$t('ext.via', { name: p.name }) + ' ' + $t('ext.s_' + k)} onchange={() => flip(p, k)} /> <span class:muted={!p[k]}>{$t(p[k] ? 'common.enabled' : 'common.disabled')}</span></span></td>{/each}
				<td><button class="linkbtn" onclick={() => open(p)}><Pencil size={13} /> {$t('ext.configure')}</button></td></tr>{/each}</tbody></table>
	{/if}
{/if}

<style>
	h2 { font-size: 17px; font-weight: 400; } form { max-width: 640px; } form label { display: block; margin: 12px 0 5px; } ul { font-size: 13px; }
	.bar { display: flex; justify-content: space-between; margin: 14px 0; } .bar input { width: 270px; } .warn { color: #b3261e; font-style: italic; font-size: 12.5px; } .sw { display: inline-flex; gap: 8px; align-items: center; }
</style>
