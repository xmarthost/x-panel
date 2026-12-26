<script>
	// Copy accounts straight from another server over SSH, or send accounts to
	// it. Servers can be linked, so that their password is entered once.
	import { ArrowRightLeft, Trash2 } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { goto } from '$lib/nav.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { norm } from '$lib/search.js';
	import { showErr, ask, ok } from '$lib/util.js';
	import { TableState } from '$lib/table.svelte.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import ListBar from '$lib/components/ListBar.svelte';
	import SortTh from '$lib/components/SortTh.svelte';
	import XferOptions from '$lib/components/XferOptions.svelte';
	import ARecords from '$lib/components/ARecords.svelte';
	let s = $state({ host: '', port: 22, user: 'root', auth: 'password', secret: '', allow_private: false });
	let o = $state({ package_id: 0, make_package: true, a_records: 'all' });
	let servers = $state([]), linked = $state(0), keep = $state(false), way = $state('in'), force = $state(false);
	let list = $state(null), sel = $state([]), q = $state(''), busy = $state(false), adv = $state(false);
	const tbl = new TableState(() => (list ?? []).filter((a) => !q || norm(a.username + ' ' + a.domain).includes(norm(q))), { key: 'domain', size: 50 });
	let free = $derived((list ?? []).filter((a) => way === 'out' || !a.exists));
	let all = $derived(free.length > 0 && sel.length === free.length);
	let host = $derived(linked ? servers.find((x) => x.id === linked)?.host : s.host.trim());
	const server = () => (linked ? { server_id: linked } : { ...s, host: s.host.trim(), port: Number(s.port) });
	async function load() {
		try { servers = (await api.get('/admin/xfer/servers')).servers; if (servers.length && !linked) linked = servers[0].id; } catch (e) { showErr(e); }
	}
	load();
	async function scan(e) {
		e.preventDefault(); busy = true;
		try {
			if (!linked && keep) {
				await api.post('/admin/xfer/servers', server());
				servers = (await api.get('/admin/xfer/servers')).servers;
				const h = s.host.trim().toLowerCase();
				linked = servers.find((x) => x.host === h && x.port === Number(s.port) && x.user === s.user)?.id ?? 0;
				if (linked) s.secret = '';
				ok('xfer.linked_ok');
			}
			const there = (await api.post('/admin/xfer/remote/accounts', server())).accounts;
			if (way === 'in') list = there;
			else {
				const taken = new Set(there.map((a) => a.username));
				list = (await api.get('/admin/accounts')).map((a) => ({ username: a.username, domain: a.primary_domain ?? '', owner: a.owner ?? 'root', plan: a.package_name ?? '', exists: taken.has(a.username) }));
			}
			sel = [];
		} catch (err) { showErr(err); }
		busy = false;
	}
	async function copy() {
		if (!(await ask(way === 'in' ? 'xfer.copy_confirm' : force ? 'xfer.push_confirm_force' : 'xfer.push_confirm', { n: sel.length, host }))) return;
		busy = true;
		try {
			if (way === 'in') await api.post('/admin/xfer/remote/copy', { server: server(), accounts: sel, options: o });
			else await api.post('/admin/xfer/remote/push', { server: server(), accounts: sel, overwrite: force });
			s.secret = ''; goto('/transfer-review');
		} catch (err) { showErr(err); }
		busy = false;
	}
	async function unlink(x) {
		if (!(await ask('xfer.unlink_confirm', { host: x.host }))) return;
		try { await api.del('/admin/xfer/servers/' + x.id); if (linked === x.id) linked = 0; load(); } catch (err) { showErr(err); }
	}
</script>

<PageHead title={$t('tools.transfer_tool')} icon={ArrowRightLeft} />
{#if !list}
<form onsubmit={scan}>
	<h2>{$t('xfer.direction')}</h2>
	<label class="k"><input type="radio" bind:group={way} value="in" /> <span>{$t('xfer.way_in')}<small>{$t('xfer.way_in_h')}</small></span></label>
	<label class="k"><input type="radio" bind:group={way} value="out" /> <span>{$t('xfer.way_out')}<small>{$t('xfer.way_out_h')}</small></span></label>
	<h2>{$t('xfer.remote_info')}</h2>
	{#each servers as x (x.id)}<div class="srv"><label class="k"><input type="radio" bind:group={linked} value={x.id} /> <span>{x.host}<small>{x.user}, {$t('xfer.remote_port')} {x.port} · {$t('xfer.linked_since', { date: $fmt.date(x.created_at) })}</small></span></label><button type="button" class="iconbtn" aria-label={$t('xfer.unlink', { host: x.host })} title={$t('xfer.unlink', { host: x.host })} onclick={() => unlink(x)}><Trash2 size={14} /></button></div>{/each}
	{#if servers.length}<label class="k"><input type="radio" bind:group={linked} value={0} /> {$t('xfer.new_server')}</label>{/if}
	{#if !linked}
	<label class="f">{$t('xfer.remote_addr')}<input required bind:value={s.host} autocomplete="off" spellcheck="false" /></label>
	<label class="f">{$t('xfer.remote_port')}<input class="s" type="number" min="1" max="65535" required bind:value={s.port} /></label>
	<h2>{$t('xfer.auth')}</h2>
	<p>{$t('xfer.root_only')}</p>
	<b>{$t('xfer.auth_method')}</b>
	<label class="k"><input type="radio" bind:group={s.auth} value="password" /> {$t('xfer.auth_password')}</label>
	<label class="k"><input type="radio" bind:group={s.auth} value="key" /> {$t('xfer.auth_key')}</label>
	{#if s.auth === 'key'}<label class="f">{$t('xfer.secret_key')}<textarea rows="6" required bind:value={s.secret} autocomplete="off" spellcheck="false"></textarea></label>
	{:else}<label class="f">{$t('xfer.root_password')}<input type="password" required bind:value={s.secret} autocomplete="new-password" /></label>{/if}
	<label class="k"><input type="checkbox" bind:checked={keep} /> <span>{$t('xfer.link')}<small>{$t('xfer.link_h')}</small></span></label>
	{#if !keep}<p>{$t('xfer.secret_note')}</p>{/if}
	<h2>{$t('xfer.advanced')} <button type="button" class="btn sm" aria-expanded={adv} onclick={() => (adv = !adv)}>{$t(adv ? 'xfer.hide' : 'xfer.show')}</button></h2>
	{#if adv}<label class="k"><input type="checkbox" bind:checked={s.allow_private} /> {$t('xfer.allow_private')}</label>{/if}
	{/if}
	<button class="btn primary go" disabled={busy} aria-busy={busy}>{$t(way === 'in' ? 'xfer.scan' : 'xfer.connect')}</button>
</form>
{:else}
	<p>{$t(way === 'in' ? 'xfer.found' : 'xfer.found_out', { n: list.length, host })} <button class="linkbtn" onclick={() => (list = null)}>{$t('xfer.other_server')}</button></p>
	<h2>{$t('xfer.accounts')}</h2>
	<ListBar {tbl} bind:search={q} />
	<table class="lt"><thead><tr><th class="c"><input type="checkbox" checked={all} onchange={() => (sel = all ? [] : free.map((a) => a.username))} aria-label={$t('common.all')} /></th><SortTh {tbl} key="domain" label={$t('acc.domain')} /><SortTh {tbl} key="username" label={$t('acc.username')} /><SortTh {tbl} key="owner" label={$t('xfer.owner')} /><SortTh {tbl} key="plan" label={$t('xfer.package')} /></tr></thead><tbody>
		{#each tbl.page as a (a.username)}<tr class:warn={a.exists}><td class="c"><input type="checkbox" bind:group={sel} value={a.username} disabled={a.exists && way === 'in'} aria-label={a.username} /></td><td>{a.domain}{#if a.exists}<small>{$t(way === 'in' ? 'xfer.exists' : 'xfer.exists_there')}</small>{/if}</td><td>{a.username}</td><td>{a.owner}</td><td>{a.plan}</td></tr>
		{:else}<tr><td colspan="5" class="empty">{$t('xfer.no_accounts')}</td></tr>{/each}</tbody></table>
	{#if way === 'in'}
	<h2>{$t('xfer.a_records')}</h2>
	<ARecords bind:value={o.a_records} />
	<h2>{$t('xfer.options')}</h2>
	<XferOptions bind:o remote />
	<p>{$t('xfer.source_untouched')}</p>
	{:else}
	<h2>{$t('xfer.options')}</h2>
	<label class="k"><input type="checkbox" bind:checked={force} /> <span>{$t('xfer.push_force')}<small>{$t('xfer.push_force_h')}</small></span></label>
	<p>{$t('xfer.push_untouched')}</p>
	{/if}
	<button class="btn primary go" disabled={busy || !sel.length} aria-busy={busy} onclick={copy}>{$t(way === 'in' ? 'xfer.copy' : 'xfer.push', { n: sel.length })}</button>
{/if}

<style>
	h2 { font-size: 17px; font-weight: 400; margin: 26px 0 14px; padding-bottom: 6px; border-bottom: 1px solid var(--border); } form > h2:first-child { margin-top: 0; }
	.f { display: grid; gap: 6px; max-width: 557px; margin-bottom: 16px; font-weight: 600; font-size: 13px; } .s { width: 166px; } p, b { font-size: 13.5px; }
	.k { display: flex; gap: 8px; align-items: center; margin: 7px 0 10px; font-size: 13.5px; } .go { margin-top: 14px; } .c { width: 34px; text-align: center; } td small, .k small { display: block; color: var(--text-2); font-size: 12.5px; } .srv { display: flex; align-items: center; gap: 10px; }
</style>
