<script>
	// SSH Access (start page) and the keys of the account; with `root` the keys of root (administration).
	import { KeyRound, Trash2, Eye, Wrench, CircleArrowLeft, CirclePlus, Download, Info } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { bare, u } from '$lib/nav.js';
	import { page } from '$app/state';
	import { t } from '$lib/i18n/index.js';
	import { session } from '$lib/stores.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import PasswordPair from '$lib/components/PasswordPair.svelte';
	let { root = false } = $props();
	const base = root ? '/admin/root-keys' : '/user/ssh-keys';
	const start = $derived(/\/ssh$/.test(bare(page.url.pathname)));
	let keys = $state(null), view = $state('list'), busy = $state(''), one = $state(null), pass = $state(''), ppk = $state(null);
	let g = $state({ name: 'id_rsa', type: 'rsa', bits: 2048, passphrase: '' }), im = $state({ name: '', private_key: '', public_key: '', passphrase: '' });
	async function load() { try { keys = (await api.get(base)).keys ?? []; } catch (e) { keys = []; showErr(e); } }
	load();
	const at = (k, x = '') => base + '/' + encodeURIComponent(k.name) + x;
	const priv = $derived((keys ?? []).filter((k) => k.has_private));
	async function run(what, fn, msg, vars) { busy = what; try { await fn(); if (msg) ok(msg, vars); await load(); return true; } catch (e) { showErr(e); return false; } finally { busy = ''; } }
	const generate = async (e) => { e.preventDefault(); if (await run('gen', () => api.post(base + '/generate', { name: g.name.trim(), type: g.type, bits: g.type === 'rsa' ? Number(g.bits) : 0, passphrase: g.passphrase, authorize: false }), 'ssk.made', { name: g.name })) { view = 'list'; g.passphrase = ''; } };
	const imported = async (e) => { e.preventDefault(); if (await run('imp', () => api.post(base + '/import', { ...im, name: im.name.trim(), authorize: false }), 'ssk.imported', { name: im.name })) { view = 'list'; im = { name: '', private_key: '', public_key: '', passphrase: '' }; } };
	const del = (k) => ask('ssk.delete_q', { name: k.name }) && run('del', () => api.del(at(k)), 'ssk.deleted', { name: k.name });
	async function show(k, isPriv) { try { const r = await api.post(at(k, '/show'), { private: isPriv }); one = { k, isPriv, ...r }; ppk = null; pass = ''; view = 'show'; } catch (e) { showErr(e); } }
	async function auth(on) { const k = one.k; if (await run('auth', () => api.post(at(k, '/authorize'), { authorize: on }), on ? 'ssk.auth_on' : 'ssk.auth_off', { name: k.name })) { view = 'list'; } }
	function manage(k) { one = { k }; view = 'auth'; }
	async function convert(e) { e.preventDefault(); busy = 'ppk'; try { ppk = (await api.post(at(one.k, '/show'), { private: true, ppk: true, passphrase: pass })).text; } catch (e2) { showErr(e2); } busy = ''; }
	const dl = (text, name) => { const a = document.createElement('a'); a.href = URL.createObjectURL(new Blob([text], { type: 'application/octet-stream' })); a.download = name; a.click(); setTimeout(() => URL.revokeObjectURL(a.href), 5000); };
	const file = async (e, k) => { const f = e.currentTarget.files?.[0]; if (f && f.size < 65536) im[k] = await f.text(); };
	const line = (k) => k.name.startsWith('authorized_keys:');
</script>

{#snippet publics()}
	<table class="ct"><thead><tr><th>{$t('common.name')}</th><th>{$t('ssk.status')}</th><th>{$t('common.actions')}</th></tr></thead><tbody>{#each keys ?? [] as k (k.name)}<tr><td>{line(k) ? k.comment || k.name : k.name}<small>{k.type}{k.bits ? ' ' + k.bits : ''} · {k.fingerprint}</small></td><td>{$t(k.authorized ? 'ssk.authorized' : 'ssk.not_authorized')}</td><td class="ac"><button class="linkbtn" disabled={!!busy} onclick={() => del(k)}><Trash2 size={13} /> {$t('common.delete')}</button><button class="linkbtn" onclick={() => show(k, false)}><Eye size={13} /> {$t('ssk.view')}</button><button class="linkbtn" onclick={() => manage(k)}><Wrench size={13} /> {$t('ssk.manage_one')}</button></td></tr>{:else}<tr><td colspan="3" class="none">{$t(keys ? 'ssk.none_public' : 'common.loading')}</td></tr>{/each}</tbody></table>
{/snippet}
{#snippet privates()}
	<table class="ct"><thead><tr><th>{$t('common.name')}</th><th>{$t('common.actions')}</th></tr></thead><tbody>{#each priv as k (k.name)}<tr><td>{k.name}</td><td class="ac"><button class="linkbtn" disabled={!!busy} onclick={() => del(k)}><Trash2 size={13} /> {$t('common.delete')}</button><button class="linkbtn" onclick={() => show(k, true)}><Eye size={13} /> {$t('ssk.view')}</button></td></tr>{:else}<tr><td colspan="2" class="none">{$t(keys ? 'ssk.none_private' : 'common.loading')}</td></tr>{/each}</tbody></table>
{/snippet}

<PageHead title={$t(root ? 'tools.root_ssh_keys' : 'tools.ssh_access')} icon={root ? KeyRound : undefined} />
<div class="cl">
{#if start}
	<p>{$t('ssk.intro')}</p><p>{$t('ssk.intro2')}</p>
	<div class="alert info"><Info size={18} /><div>{$t('ssk.connect')} <code>ssh {$session?.user?.username ?? ''}@{location.hostname}</code><br />{$t('ssk.shell_note')}</div></div>
	<h2>{$t('ssk.manage')}</h2><p>{$t('ssk.manage_text')}</p>
	<a class="btn primary sh" href={u('/ssh-keys')}><KeyRound size={14} /> {$t('ssk.manage')}</a>
{:else if view === 'list' && root}
	<p>{$t('ssk.root_text')}</p>
	<h4>{$t('ssk.new')}</h4>
	<p class="new"><button class="linkbtn" onclick={() => (view = 'gen')}><CirclePlus size={15} /> {$t('ssk.generate')}</button> <button class="linkbtn" onclick={() => (view = 'imp')}><KeyRound size={15} /> {$t('ssk.import')}</button></p>
	<h4>{$t('ssk.public_keys')}:</h4>
	{@render publics()}
	<h4>{$t('ssk.private_keys')}:</h4>
	{@render privates()}
{:else if view === 'list'}
	<h2 class="first">{$t('ssk.manage')}</h2><p>{$t('ssk.manage_text')}</p>
	<p><button class="btn primary sh" onclick={() => (view = 'gen')}>{$t('ssk.generate')}</button> <button class="btn sh" onclick={() => (view = 'imp')}>{$t('ssk.import')}</button></p>
	<h3>{$t('ssk.kinds')}</h3>
	<p><b>{$t('ssk.public')}:</b> {$t('ssk.public_text')}</p><p><b>{$t('ssk.private')}:</b> {$t('ssk.private_text')}</p>
	<h3>{$t('ssk.public_keys')}</h3>
	{@render publics()}
	<div class="callout"><b>{$t('ipb.note')}</b> {$t('ssk.auth_note')}</div>
	<h3>{$t('ssk.private_keys')}</h3>
	{@render privates()}
	<p class="back"><a href={u('/ssh')}><CircleArrowLeft size={15} /> {$t('common.go_back')}</a></p>
{:else}
	{#if view === 'gen'}<h2 class="first">{$t('ssk.gen_title')}</h2><p>{$t('ssk.gen_text')}</p>
		<form onsubmit={generate}>
			<label for="gn"><b>{$t('ssk.name')}</b></label><input id="gn" class="w bl" bind:value={g.name} required maxlength="64" pattern="[A-Za-z0-9._\-]+" spellcheck="false" autocapitalize="off" /><small>{$t('ssk.name_help')}</small>
			<PasswordPair bind:value={g.passphrase} id="gp" optional />
			<label for="gt"><b>{$t('ssk.type')}</b></label><select id="gt" class="w bl" bind:value={g.type}><option value="rsa">RSA</option><option value="ed25519">Ed25519</option></select>
			{#if g.type === 'rsa'}<label for="gb"><b>{$t('ssk.size')}</b></label><select id="gb" class="w bl" bind:value={g.bits}>{#each [2048, 3072, 4096] as b}<option value={b}>{b}</option>{/each}</select><small>{$t('ssk.size_help')}</small>{/if}
			<button class="btn primary sh" disabled={!!busy} aria-busy={busy === 'gen'}>{$t('ssk.generate_btn')}</button></form>
	{:else if view === 'imp'}<h2 class="first">{$t('ssk.import_title')}</h2><p>{$t('ssk.import_text')}</p>
		<form onsubmit={imported}>
			<label for="in"><b>{$t('ssk.import_name')}</b></label><input id="in" class="w bl" bind:value={im.name} required maxlength="64" pattern="[A-Za-z0-9._\-]+" spellcheck="false" autocapitalize="off" />
			<label for="ip"><b>{$t('ssk.import_pass')}</b></label><input id="ip" class="w bl" type="password" bind:value={im.passphrase} maxlength="256" autocomplete="off" />
			{#each ['private_key', 'public_key'] as k}<label for={k}><b>{$t('ssk.paste_' + k)}</b></label><textarea id={k} rows="7" bind:value={im[k]} required={k === 'public_key' && !im.private_key} spellcheck="false"></textarea><label class="fl">{$t('ssl.or_file')} <input type="file" onchange={(e) => file(e, k)} /></label>{/each}<small>{$t('ssk.public_help')}</small>
			<button class="btn primary sh" disabled={!!busy} aria-busy={busy === 'imp'}>{$t('ssk.import_btn')}</button></form>
	{:else if view === 'auth'}<h2 class="first">{$t('ssk.auth_title')}</h2><p>{$t(one.k.authorized ? 'ssk.auth_is_on' : 'ssk.auth_is_off', { name: one.k.name })}</p>
		<button class="btn primary sh" disabled={!!busy} aria-busy={busy === 'auth'} onclick={() => auth(!one.k.authorized)}>{$t(one.k.authorized ? 'ssk.deauthorize' : 'ssk.authorize')}</button>
	{:else}<h2 class="first">{$t(one.isPriv ? 'ssk.private' : 'ssk.public')}: {one.k.name}</h2>
		<textarea rows="12" readonly aria-label={one.k.name}>{one.text}</textarea><p><button class="btn sh" onclick={() => dl(one.text, one.isPriv ? one.k.name : one.k.name.replace(/[^\w.-]/g, '_') + '.pub')}><Download size={14} /> {$t('ssk.download')}</button></p>
		{#if one.isPriv}<h3>{$t('ssk.ppk')}</h3><p>{$t('ssk.ppk_text')}</p>
			{#if ppk}<textarea rows="12" readonly aria-label="ppk">{ppk}</textarea><p><button class="btn sh" onclick={() => dl(ppk, one.k.name + '.ppk')}><Download size={14} /> {$t('ssk.download')}</button></p>
			{:else}<form onsubmit={convert}>{#if one.encrypted}<label for="pp"><b>{$t('ssk.passphrase')}</b></label><input id="pp" class="w bl" type="password" bind:value={pass} required autocomplete="off" />{/if}<button class="btn primary sh" disabled={!!busy} aria-busy={busy === 'ppk'}>{$t('ssk.convert')}</button></form>{/if}{/if}
	{/if}
	<p class="back"><button class="linkbtn" onclick={() => (view = 'list')}><CircleArrowLeft size={15} /> {$t('common.go_back')}</button></p>
{/if}
</div>

<style>
	h4 { margin: 26px 0 8px; font-size: 13px; } .new { display: flex; gap: 90px; }
	small { display: block; color: var(--muted); } .bl { display: block; margin-bottom: 10px; } .bl + small { margin: -4px 0 16px; } textarea { display: block; width: 760px; max-width: 100%; font: 12px/16px monospace; margin-bottom: 10px; } .fl { margin: 0 0 18px !important; } .ac .linkbtn { margin-right: 20px; } .back a { display: inline-flex; gap: 4px; align-items: center; } .alert { max-width: 860px; }
</style>
