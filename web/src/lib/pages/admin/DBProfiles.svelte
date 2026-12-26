<script>
	// Manage Database Profiles: the database server the accounts use, this one or another.
	import { Server } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	const P = '/admin/database-profiles', blank = () => ({ name: '', host: '', port: 3306, user: '', password: '', ssh_port: 22, ssh_user: 'root', ssh_password: '' });
	let d = $state(null), f = $state(blank()), how = $state('login'), busy = $state(''), print = $state('');
	const load = async () => { try { d = await api.get(P); } catch (e) { showErr(e); } };
	load();
	async function run(what, fn) { if (busy) return; busy = what; try { await fn(); } catch (e) { showErr(e); } busy = ''; }
	const at = (x, what) => `${P}/${encodeURIComponent(x.name)}${what}`;
	const validate = (x) => run('v' + x.name, async () => { await api.post(at(x, '/validate')); ok('dbp.valid', { name: x.name }); });
	const activate = (x) => ask('dbp.activate_q', { name: x.name }) && run('a' + x.name, async () => { await api.post(at(x, '/activate')); ok('dbp.activated', { name: x.name }); await load(); });
	const del = (x) => ask('dbp.del_q', { name: x.name }) && run('d' + x.name, async () => { await api.del(at(x, '')); await load(); });
	const save = (e) => { e.preventDefault(); run('save', async () => {
		const b = { name: f.name, host: f.host, port: f.port, user: f.user, password: how === 'login' ? f.password : '' };
		if (how === 'ssh') b.ssh = { port: f.ssh_port, user: f.ssh_user, password: f.ssh_password, fingerprint: print };
		const r = await api.post(P, b);
		if (r.fingerprint) { print = r.fingerprint; return; } // shown for confirmation; the password was not sent yet
		ok('dbp.saved', { name: f.name }); f = blank(); print = ''; await load();
	}); };
	const other = () => { print = ''; };
</script>

<PageHead title={$t('tools.db_profiles')} icon={Server} />
<p>{$t('dbp.intro')}</p>
<div class="note"><b>{$t('dbp.note')}</b> {$t('dbp.not_moved')}</div>
<table class="ct"><thead><tr><th>{$t('dbp.name')}</th><th>{$t('dbp.host')}</th><th>{$t('dbp.port')}</th><th>{$t('dbp.user')}</th><th>{$t('dbp.version')}</th><th>{$t('common.actions')}</th></tr></thead><tbody>
	{#each d?.profiles ?? [] as x (x.name)}<tr><td>{x.name}{#if x.active} <span class="badge ok">{$t('dbp.active')}</span>{/if}</td><td>{x.host}</td><td>{x.port}</td><td>{x.user}</td><td>{x.version || '—'}</td>
		<td class="acts"><button class="linkbtn" disabled={!!busy} aria-busy={busy === 'v' + x.name} onclick={() => validate(x)}>{$t('dbp.validate')}</button>
			{#if !x.active}<button class="linkbtn" disabled={!!busy} aria-busy={busy === 'a' + x.name} onclick={() => activate(x)}>{$t('dbp.activate')}</button>
				{#if x.name !== 'localhost'}<button class="linkbtn" disabled={!!busy} onclick={() => del(x)}>{$t('common.delete')}</button>{/if}{/if}</td></tr>
	{:else}<tr><td colspan="6" class="none">{$t('common.loading')}</td></tr>{/each}
</tbody></table>

<h2>{$t('dbp.add')}</h2>
<form onsubmit={save} class="pf">
	<fieldset><legend>{$t('dbp.how')}</legend>
		<label><input type="radio" value="login" bind:group={how} onchange={other} /> {$t('dbp.how_login')}</label>
		<label><input type="radio" value="ssh" bind:group={how} onchange={other} /> {$t('dbp.how_ssh')}</label></fieldset>
	<label class="field"><span>{$t('dbp.name')}</span><input bind:value={f.name} required maxlength="64" pattern="[A-Za-z0-9][A-Za-z0-9._\-]*" autocapitalize="off" spellcheck="false" /></label>
	<label class="field"><span>{$t('dbp.host')}</span><input bind:value={f.host} oninput={other} required autocapitalize="off" spellcheck="false" placeholder="db.example.com" /></label>
	<label class="field"><span>{$t('dbp.port')}</span><input type="number" min="1" max="65535" bind:value={f.port} required /></label>
	<label class="field"><span>{$t(how === 'ssh' ? 'dbp.user_new' : 'dbp.user')}</span><input bind:value={f.user} required maxlength="32" pattern="[A-Za-z0-9_.\-]+" autocapitalize="off" autocomplete="off" spellcheck="false" /></label>
	{#if how === 'login'}<label class="field"><span>{$t('dbp.password')}</span><input type="password" bind:value={f.password} required autocomplete="new-password" /></label>
		<p class="small muted">{$t('dbp.rights')}</p>
	{:else}
		<label class="field"><span>{$t('dbp.ssh_port')}</span><input type="number" min="1" max="65535" bind:value={f.ssh_port} oninput={other} required /></label>
		<label class="field"><span>{$t('dbp.ssh_user')}</span><input bind:value={f.ssh_user} required autocapitalize="off" autocomplete="off" spellcheck="false" /></label>
		<label class="field"><span>{$t('dbp.ssh_password')}</span><input type="password" bind:value={f.ssh_password} required autocomplete="new-password" /></label>
		<p class="small muted">{$t('dbp.ssh_help')}</p>
		{#if print}<div class="note" role="alert"><b>{$t('dbp.fingerprint')}</b><br /><code>{print}</code><br />{$t('dbp.fingerprint_q')}</div>{/if}
	{/if}
	<button class="btn primary" disabled={!!busy} aria-busy={busy === 'save'}>{$t(print ? 'dbp.confirm' : 'common.save')}</button>
</form>

<style>
	.note { border: 1px solid var(--border); border-left: 4px solid var(--warning, #f5a623); padding: 10px 14px; margin: 0 0 16px; } .pf { max-width: 460px; } .pf .field { display: block; margin-bottom: 10px; } .pf .field input { width: 100%; }
	fieldset { border: 0; padding: 0; margin: 0 0 12px; } legend { font-weight: 700; margin-bottom: 6px; } fieldset label { display: flex; gap: 6px; align-items: center; font-weight: 400; margin: 0 0 6px; } .acts { white-space: nowrap; } code { word-break: break-all; }
</style>
