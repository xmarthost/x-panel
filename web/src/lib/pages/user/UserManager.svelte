<script>
	// User Manager: every login of the account and what it may use.
	import { Star, UserRound, Mail, HardDrive, ArrowLeftRight, Plus, Pencil, KeyRound, Trash2 } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { u } from '$lib/nav.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	import { TableState } from '$lib/table.svelte.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import ListBar from '$lib/components/ListBar.svelte';
	import PasswordPair from '$lib/components/PasswordPair.svelte';
	let d = $state(null), q = $state(''), open = $state({}), pw = $state(''), busy = $state(false);
	async function load() { try { d = await api.get('/user/user-manager'); } catch (e) { d ??= { users: [] }; showErr(e); } }
	load();
	const tbl = new TableState(() => (d?.users ?? []).filter((x) => (x.login + ' ' + x.full_name).toLowerCase().includes(q.trim().toLowerCase())), { key: 'login', size: 20 });
	$effect(() => { q; tbl.reset(); });
	const show = (login, what) => { open = open.login === login && open.what === what ? {} : { login, what }; pw = ''; };
	const at = (x) => '/user/user-manager/' + encodeURIComponent(x.login);
	async function run(fn, msg, login) { busy = true; try { await fn(); ok(msg, { login }); open = {}; await load(); } catch (e) { showErr(e); } busy = false; }
	const setPw = (e, x) => { e.preventDefault(); run(() => api.put(at(x), { full_name: x.full_name, contact: x.contact, password: pw, mail: x.mail && {}, ftp: x.ftp && { dir: x.ftp.dir }, webdisk: x.webdisk && { dir: x.webdisk.dir, readonly: x.webdisk.readonly } }), 'um.pw_changed', x.login); };
	const has = (x) => [['mail', Mail, x.main ? d.mail : x.mail], ['ftp', ArrowLeftRight, x.main ? d.ftp : x.ftp], ['webdisk', HardDrive, x.main ? d.webdisk : x.webdisk]];
</script>

<PageHead title={$t('tools.user_manager')} />
<div class="cl">
	<p>{$t('um.intro')}</p>
	<ListBar {tbl} bind:search={q} onreload={load}>{#snippet right()}<a class="btn primary sh" href={u('/user-manager/add')}><Plus size={14} /> {$t('um.add')}</a>{/snippet}</ListBar>
	{#each tbl.page as x (x.login)}
		<section class="um">
			<span class="pic">{#if x.main}<Star size={34} />{:else}<UserRound size={34} />{/if}</span>
			<div class="who"><b>{x.login}</b>{#if x.full_name}<small>{x.full_name}</small>{/if}{#if x.main}<small>{$t('um.main')}</small>{/if}
				<div class="ac">{#if x.main}<a href={u('/preferences')}><Pencil size={13} /> {$t('common.edit')}</a><a href={u('/security')}><KeyRound size={13} /> {$t('ftp.change_pw')}</a>
					{:else}<a href={u('/user-manager/edit/' + encodeURIComponent(x.login))}><Pencil size={13} /> {$t('common.edit')}</a><button class="linkbtn" aria-expanded={open.login === x.login && open.what === 'pw'} onclick={() => show(x.login, 'pw')}><KeyRound size={13} /> {$t('ftp.change_pw')}</button><button class="linkbtn" aria-expanded={open.login === x.login && open.what === 'del'} onclick={() => show(x.login, 'del')}><Trash2 size={13} /> {$t('common.delete')}</button>{/if}</div></div>
			<div class="sv">{#each has(x) as [id, Icon, on]}<span class:on role="img" aria-label={$t('um.s_' + id) + ': ' + $t(on ? 'common.enabled' : 'common.disabled')} title={$t('um.s_' + id) + ': ' + $t(on ? 'common.enabled' : 'common.disabled')}><Icon size={36} strokeWidth={1.6} /></span>{/each}</div>
			{#if open.login === x.login}<div class="sub">
				{#if open.what === 'pw'}<form onsubmit={(e) => setPw(e, x)}><p>{$t('um.pw_all')}</p><PasswordPair bind:value={pw} id="up" /><button class="btn primary sh" disabled={busy} aria-busy={busy}>{$t('ftp.change_pw')}</button> <button type="button" class="linkbtn" onclick={() => (open = {})}>{$t('common.cancel')}</button></form>
				{:else}<p>{$t('um.del_q', { login: x.login })}</p><button class="btn primary sh" disabled={busy} aria-busy={busy} onclick={() => run(() => api.del(at(x)), 'um.deleted', x.login)}>{$t('common.delete')}</button> <button class="linkbtn" onclick={() => (open = {})}>{$t('common.cancel')}</button>{/if}</div>{/if}
		</section>
	{:else}<p>{$t(d ? 'um.none' : 'common.loading')}</p>{/each}
</div>

<style>
	.um { display: grid; grid-template-columns: 60px minmax(0, 1fr) auto; gap: 12px; align-items: center; padding: 14px 16px; border-bottom: 1px solid var(--border); background: var(--card); } .um:nth-of-type(odd) { background: #f6f6f6; }
	:global(:root[data-theme='dark']) .um:nth-of-type(odd) { background: var(--card-2); }
	.pic { color: #777; display: grid; place-items: center; } small { display: block; color: var(--muted); } b { overflow-wrap: anywhere; }
	.ac { display: flex; flex-wrap: wrap; gap: 6px 16px; margin-top: 8px; } .ac > :global(*) { display: inline-flex; gap: 4px; align-items: center; }
	.sv { display: flex; gap: 18px; } .sv span { color: #c4c4c4; } .sv .on { color: #0d76bd; } .sub { grid-column: 2 / -1; padding: 10px 0; }
	@media (max-width: 640px) { .um { grid-template-columns: 40px minmax(0, 1fr); } .sv { grid-column: 2; } }
</style>
