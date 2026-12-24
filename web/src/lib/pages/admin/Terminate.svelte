<script>
	// Terminate Accounts: find, choose whether the DNS zones stay, remove; also several at once.
	import { UserX, Search, CircleCheck, CircleX } from '@lucide/svelte';
	import { page } from '$app/state';
	import { api } from '$lib/api.js';
	import { session } from '$lib/stores.js';
	import { allAccounts } from '$lib/accounts.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, errText, warnText } from '$lib/util.js';
	import { TableState } from '$lib/table.svelte.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import SortTh from '$lib/components/SortTh.svelte';
	import Pager from '$lib/components/Pager.svelte';
	import Modal from '$lib/components/Modal.svelte';
	const root = $derived($session?.user?.role === 'admin');
	let rows = $state(null), q = $state(page.url.searchParams.get('user') ?? ''), only = $state(false), sel = $state([]), keep = $state({}), ask = $state([]), open = $state(false), busy = $state(''), done = $state([]), typed = $state('');
	const load = () => allAccounts().then((a) => (rows = a.filter((x) => x.role !== 'admin'))).catch(showErr);
	load();
	const tbl = new TableState(() => (rows ?? []).filter((a) => (!only || a.status === 'suspended') && (a.username + ' ' + (a.primary_domain ?? '')).toLowerCase().includes(q.trim().toLowerCase())), { key: 'username', size: 50, get: { owner: (a) => a.owner_name || 'root' } });
	$effect(() => { q; only; tbl.reset(); });
	const all = $derived(tbl.page.length > 0 && tbl.page.every((a) => sel.includes(a.id)));
	function start(list) { ask = list; typed = ''; open = true; }
	async function go() {
		const list = ask; busy = 'x'; open = false; done = [];
		for (const a of list) {
			busy = a.username;
			try { const r = await api.del('/admin/accounts/' + a.id + (keep[a.id] ? '?keep_dns=1' : '')); done.push({ a, ok: true, text: [$t(keep[a.id] ? 'ter.gone_dns' : 'ter.gone'), ...(r?.warnings ?? []).map(warnText)].join(' ') }); }
			catch (e) { done.push({ a, ok: false, text: errText(e) }); }
		}
		busy = ''; sel = []; load();
	}
	const word = $derived(ask.length === 1 ? ask[0].username : String(ask.length));
</script>

<PageHead title={$t('tools.terminate_account')} icon={UserX} />
<p>{$t('ter.intro')}</p>
<div class="callout">{$t('ter.warn1')}<br /><br />{$t('ter.warn2')}</div>
{#if done.length || busy}<div class="card" role="status" style="margin-bottom:16px"><div class="card-body">{#each done as r}<div class="rs">{#if r.ok}<CircleCheck size={16} color="var(--green)" />{:else}<CircleX size={16} color="var(--red)" />{/if} <b>{r.a.username}</b> ({r.a.primary_domain}): {r.text}</div>{/each}{#if busy}<div class="rs" aria-busy="true">{$t('ter.working', { user: busy })}</div>{/if}</div></div>{/if}
<button class="btn danger solid" disabled={!sel.length || !!busy} onclick={() => start(rows.filter((a) => sel.includes(a.id)))}>{$t('ter.remove_sel')}</button>
<div class="find"><input type="search" bind:value={q} placeholder={$t('common.search')} aria-label={$t('ter.search')} /><span aria-hidden="true"><Search size={16} /></span></div>
<div class="n">{$t('common.range', { from: tbl.from, to: tbl.to, total: tbl.total })}</div>
<label class="only"><input type="checkbox" bind:checked={only} /> {$t('ter.only')}</label>
<div class="tw"><table class="lt">
	<thead><tr><th style="width:36px"><input type="checkbox" aria-label={$t('common.select_all')} checked={all} onchange={(e) => (sel = e.currentTarget.checked ? [...new Set([...sel, ...tbl.page.map((a) => a.id)])] : sel.filter((i) => !tbl.page.some((a) => a.id === i)))} /></th><SortTh {tbl} key="username" label={$t('common.username')} /><SortTh {tbl} key="primary_domain" label={$t('acc.domain')} /><SortTh {tbl} key="owner" label={$t('acc.owner')} /><SortTh {tbl} key="status" label={$t('ter.state')} />{#if root}<th>{$t('ter.keep')}</th>{/if}<th><span class="sr-only">{$t('common.actions')}</span></th></tr></thead>
	<tbody>{#each tbl.page as a (a.id)}<tr class:warn={a.status === 'suspended'}><td><input type="checkbox" aria-label={a.username} checked={sel.includes(a.id)} onchange={(e) => (sel = e.currentTarget.checked ? [...sel, a.id] : sel.filter((i) => i !== a.id))} /></td><td>{a.username}</td><td>{a.primary_domain || '—'}</td><td>{a.owner_name || 'root'}</td><td>{$t(a.status === 'suspended' ? 'fn.suspended' : a.status === 'active' ? 'fn.active' : 'ter.other')}</td>{#if root}<td><input type="checkbox" aria-label={$t('ter.keep') + ': ' + a.username} bind:checked={keep[a.id]} /></td>{/if}<td><div class="acts"><button class="btn line" disabled={!!busy} onclick={() => start([a])}>{$t('ter.remove')}</button></div></td></tr>
	{:else}<tr><td class="empty" colspan="7">{$t(rows ? 'sys.none' : 'common.loading')}</td></tr>{/each}</tbody>
</table></div>
<Pager {tbl} sizes={[20, 50, 100, 200]} />

<Modal bind:open title={$t('tools.terminate_account')} width={560}>
	<p>{$t('ter.confirm', { n: ask.length })}</p>
	<ul>{#each ask as a}<li><b>{a.username}</b> ({a.primary_domain}){#if keep[a.id]}{" · " + $t("ter.keep")}{/if}</li>{/each}</ul>
	<label class="field"><span>{$t('ter.type', { word })}</span><input bind:value={typed} autocomplete="off" /></label>
	{#snippet footer()}<button class="btn" onclick={() => (open = false)}>{$t('common.cancel')}</button><button class="btn danger solid" disabled={typed.trim() !== word} onclick={go}>{$t('ter.yes')}</button>{/snippet}
</Modal>

<style>.find { display: flex; width: 284px; max-width: 100%; margin-top: 8px; } .find input { flex: 1; min-width: 0; height: 34px; border-radius: 4px 0 0 4px; } .find span { display: grid; place-items: center; width: 40px; border: 1px solid var(--border-strong); border-left: 0; border-radius: 0 4px 4px 0; } .n { width: 284px; max-width: 100%; text-align: right; font-size: 12px; margin: 6px 0; } .only { display: flex; gap: 8px; align-items: center; margin: 10px 0 16px; } .rs { display: flex; gap: 6px; align-items: center; margin: 5px 0; } ul { max-height: 220px; overflow: auto; padding-left: 18px; }</style>
