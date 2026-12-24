<script>
	// The records of one zone: a row for each record, edited in place, saved one by one or together.
	import { Search, Settings, Plus, Pencil, Trash2, Save, RefreshCw, ChevronDown } from '@lucide/svelte';
	import { u } from '$lib/nav.js';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok, ask, qs, errText } from '$lib/util.js';
	import { TableState } from '$lib/table.svelte.js';
	import { dnsName, dnsRecordProblem, dnsCompose, dnsParse, blankRecord, byteLen } from '$lib/validate.js';
	import { loadZone, changeZone } from '$lib/zone.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import SortTh from '$lib/components/SortTh.svelte';
	import RecordFields from '$lib/components/RecordFields.svelte';

	let { params } = $props();
	const ADD = ['A', 'AAAA', 'CAA', 'CNAME', 'DMARC', 'HTTPS', 'SVCB', 'MX', 'TXT', 'SRV'], TTL = 14400;
	let zone = $state(null), failed = $state(null), rows = $state([]), fresh = $state([]);
	let search = $state(''), filter = $state(''), menu = $state(''), busy = $state(false), seq = 0;
	async function load(keep = []) {
		try {
			zone = await loadZone(params.domain); failed = null;
			const open = new Map(keep.map((r) => [r.name + r.type + r.content, r.edit]));
			rows = zone.records.filter((r) => !hidden(r)).map((r) => ({ ...r, id: ++seq, edit: open.get(r.name + r.type + r.content) ?? null }));
		} catch (e) { failed = e; zone = null; rows = []; }
	}
	load();
	// the server looks after these itself
	const hidden = (r) => r.type === 'SOA' || (r.type === 'NS' && r.name === params.domain);
	const ns = $derived((zone?.records ?? []).filter((r) => r.type === 'NS' && r.name === params.domain).map((r) => r.content.replace(/\.$/, '')));
	const types = $derived(['A', ...['AAAA', 'CAA'].filter((x) => rows.some((r) => r.type === x)), 'CNAME', ...['HTTPS', 'SVCB', 'NS'].filter((x) => rows.some((r) => r.type === x)), 'MX', 'SRV', 'TXT']);
	const tbl = new TableState(() => rows.filter((r) => (!filter || r.type === filter) && (r.name + '.').includes(search.trim().toLowerCase())), { key: '', size: 100 });
	const dirty = $derived([...fresh, ...rows.filter((r) => r.edit)]);

	function add(type = 'A') { menu = ''; fresh = [{ id: ++seq, edit: draft({ name: type === 'DMARC' ? '_dmarc.' + params.domain : '', type, ttl: TTL }) }, ...fresh]; }
	const draft = (r) => ({ name: r.name ? r.name + '.' : '', type: r.type, ttl: r.ttl, rec: r.content === undefined ? blankRecord(r.type) : dnsParse(r.type, r.content), tried: false });
	const drop = (r) => { fresh = fresh.filter((x) => x !== r); };
	const first = qs('add'); if (first && ADD.includes(first)) add(first);
	const nameOf = (e) => dnsName(e.name, params.domain);
	const problem = (e) => nameOf(e).problem ?? (!/^\d+$/.test(String(e.ttl)) || e.ttl < 60 || e.ttl > 604800 ? 'val.dns_ttl' : dnsRecordProblem(e.type, e.rec));
	async function save(list) {
		for (const r of list) r.edit.tried = true;
		if (list.some((r) => problem(r.edit))) return;
		busy = true;
		const plain = (r) => (r.content === undefined ? null : { name: r.name, type: r.type, ttl: r.ttl, content: r.content });
		try {
			await changeZone(params.domain, list.map((r) => ({ from: plain(r), to: { name: nameOf(r.edit).fqdn, type: r.edit.type === 'DMARC' ? 'TXT' : r.edit.type, ttl: Number(r.edit.ttl), content: dnsCompose(r.edit.type, r.edit.rec) } })));
			ok('dns.saved');
			fresh = fresh.filter((r) => !list.includes(r));
			await load(rows.filter((r) => r.edit && !list.includes(r)).map((r) => ({ ...plain(r), edit: r.edit })));
		} catch (e) { showErr(e); }
		busy = false;
	}
	async function del(r) {
		if (!ask('zed.delete_q', { name: r.name, type: r.type })) return;
		busy = true;
		try { await changeZone(params.domain, [{ from: { name: r.name, type: r.type, ttl: r.ttl, content: r.content }, to: null }]); ok('dns.deleted'); await load(rows.filter((x) => x.edit && x !== r)); } catch (e) { showErr(e); }
		busy = false;
	}
	async function reset() {
		menu = '';
		if (!ask('dns.confirm_reset', { zone: params.domain })) return;
		try { await api.post('/user/dns/' + params.domain + '/reset'); ok('dns.reset_done'); fresh = []; load(); } catch (e) { showErr(e); }
	}
	function shut(e) { if (menu && !e.target.closest?.('.mw')) menu = ''; }
</script>

<svelte:window onclick={shut} onkeydown={(e) => e.key === 'Escape' && (menu = '')} />

{#snippet editor(r)}
	{@const e = r.edit}{@const n = nameOf(e)}{@const p = problem(e)}
	<tr class="ed"><td><input bind:value={e.name} onblur={() => { if (e.name && !n.problem) e.name = n.fqdn + '.'; }} placeholder={$t('zed.valid_name')} aria-label={$t('dns.name')} aria-invalid={e.tried && n.problem ? 'true' : undefined} autocapitalize="off" spellcheck="false" /></td>
		<td><input bind:value={e.ttl} inputmode="numeric" aria-label="TTL" aria-invalid={e.tried && p === 'val.dns_ttl' ? 'true' : undefined} /></td>
		<td><select value={e.type} aria-label={$t('dns.type')} onchange={(x) => { e.type = x.currentTarget.value; e.rec = blankRecord(e.type); if (e.type === 'DMARC' && !e.name) e.name = '_dmarc.' + params.domain + '.'; }}>{#each r.type === 'NS' ? ['NS', ...ADD] : ADD as x}<option>{x}</option>{/each}</select></td>
		<td class="rf"><RecordFields type={e.type} bind:rec={e.rec} bad={e.tried && !!p && !n.problem && p !== 'val.dns_ttl'} id="r{r.id}" />
			{#if e.tried && p}<small class="field-err" role="alert">{$t(p, { zone: params.domain })}</small>{:else if e.type === 'TXT' && byteLen(e.rec.value) > 255}<small>{$t('dns.txt_split', { n: Math.ceil(byteLen(e.rec.value) / 255) })}</small>{/if}</td>
		<td class="ac"><button class="btn primary sh" disabled={busy} aria-busy={busy} onclick={() => save([r])}>{$t('zed.save_record')}</button><button class="linkbtn" onclick={() => (r.content === undefined ? drop(r) : (r.edit = null))}>{$t('common.cancel')}</button></td></tr>
{/snippet}

<PageHead title={$t('tools.zone_editor')} />
<div class="cl">
	<nav class="cr" aria-label={$t('tools.zone_editor')}><a href={u('/dns')}>{$t('zed.domains')}</a> <i>/</i> <span aria-current="page">{$t('zed.manage_zone')}</span></nav>
	<p>{$t('zed.lead')}</p>
	<h2>{$t('zed.records_for', { zone: params.domain })}</h2>
	{#if failed}
		<div class="alert error" role="alert"><div><b>{$t(failed.code === 'pdns_error' || failed.code === 'zone_not_found' || failed.status === 404 ? 'dns.zone_missing' : 'dns.load_failed')}</b><div class="small">{errText(failed)}</div>
			<div class="row" style="margin-top:8px"><button class="btn sm" onclick={() => load()}>{$t('dns.retry')}</button><button class="btn sm" onclick={reset}>{$t('zed.reset')}</button></div></div></div>
	{:else}
		<p class="ns">{$t('zed.nameservers')} {#each ns as x}<b>{x}</b> {/each}</p>
		<div class="top"><div class="ig sr"><input type="search" bind:value={search} oninput={() => tbl.reset()} placeholder={$t('zed.by_name')} aria-label={$t('zed.by_name')} /><span class="at"><Search size={13} /></span></div>
			<div class="pg">{#each [['<<', 1, 'first_page'], ['<', tbl.pageNo - 1, 'prev_page'], ['>', tbl.pageNo + 1, 'next_page'], ['>>', tbl.pages, 'last_page']] as [s, n, l], i}<button disabled={i < 2 ? tbl.pageNo <= 1 : tbl.pageNo >= tbl.pages} onclick={() => tbl.go(n)} aria-label={$t('common.' + l)}>{s}</button>{/each}</div></div>
		<div class="top"><div class="fl" role="group" aria-label={$t('dns.filter_type')}><b>{$t('zed.filter')}</b> {#each ['', ...types] as x}<button class:on={filter === x} aria-pressed={filter === x} onclick={() => { filter = x; tbl.reset(); }}>{x || $t('common.all')}</button>{/each}</div>
			<span>{$t('zed.shown', { from: tbl.from, to: tbl.to, total: tbl.total })}</span></div>
		<div class="top bt"><div class="mw"><button class="btn sh" aria-expanded={menu === 'a'} onclick={() => (menu = menu === 'a' ? '' : 'a')}>{$t('common.actions')} <ChevronDown size={12} /></button>{#if menu === 'a'}<div class="mn l"><button onclick={reset}>{$t('zed.reset')}</button></div>{/if}</div>
			<div class="rt"><button class="btn primary sh" disabled={!dirty.length || busy} aria-busy={busy} onclick={() => save(dirty)}><Save size={13} /> {$t('zed.save_all')}</button>
				<div class="mw sp"><button class="btn sh" onclick={() => add()}><Plus size={14} /> {$t('dns.add_record')}</button><button class="btn sh" aria-label={$t('dns.type')} aria-expanded={menu === 't'} onclick={() => (menu = menu === 't' ? '' : 't')}><ChevronDown size={12} /></button>{#if menu === 't'}<div class="mn">{#each ADD as x}<button onclick={() => add(x)}>{$t('zed.add_type', { type: x })}</button>{/each}</div>{/if}</div>
				<div class="mw"><button class="btn sh" aria-label={$t('zed.settings')} aria-expanded={menu === 's'} onclick={() => (menu = menu === 's' ? '' : 's')}><Settings size={14} /> <ChevronDown size={12} /></button>{#if menu === 's'}<div class="mn"><small>{$t('zed.per_page')}</small><div class="sz">{#each [10, 20, 50, 100, 500, 1000] as x}<button class:on={tbl.size === x} onclick={() => { tbl.setSize(x); menu = ''; }}>{x}</button>{/each}</div><button onclick={() => { menu = ''; load(rows.filter((r) => r.edit)); }}><RefreshCw size={12} /> {$t('zed.refresh')}</button></div>{/if}</div></div></div>
		<div class="tw"><table class="ct zt"><thead><tr><SortTh {tbl} key="name" label={$t('dns.name')} /><SortTh {tbl} key="ttl" label="TTL" style="width:11.5%" /><SortTh {tbl} key="type" label={$t('dns.type')} style="width:8%" /><th style="width:36%">{$t('dns.record')}</th><th style="width:16%">{$t('common.actions')}</th></tr></thead>
			<tbody>{#each fresh as r (r.id)}{@render editor(r)}{/each}
				{#each tbl.page as r (r.id)}{#if r.edit}{@render editor(r)}{:else}{@const p = dnsParse(r.type, r.content)}<tr><td>{r.name}.</td><td>{r.ttl}</td><td>{r.type}</td>
					<td>{#if r.type === 'MX'}<b>{$t('dns.priority')}:</b> {p.priority}<br /><b>{$t('zed.destination')}:</b> {p.host}{:else if r.type === 'SRV'}<b>{$t('dns.priority')}:</b> {p.priority}<br /><b>{$t('dns.weight')}:</b> {p.weight}<br /><b>{$t('dns.port')}:</b> {p.port}<br /><b>{$t('dns.target')}:</b> {p.host}{:else if r.type === 'CAA'}<b>{$t('dns.flag')}:</b> {p.flag}<br /><b>{$t('dns.tag')}:</b> {p.tag}<br /><b>{$t('dns.caa_value')}:</b> {p.value}{:else if r.type === 'SVCB' || r.type === 'HTTPS'}<b>{$t('dns.priority')}:</b> {p.priority}<br /><b>{$t('dns.target')}:</b> {p.host}<br /><b>{$t('zed.params')}:</b> {p.params}{:else}{p.value}{/if}</td>
					<td><button class="ob" onclick={() => (r.edit = draft(r))} aria-label={$t('dns.edit_named', { name: r.name, type: r.type })}><Pencil size={12} /> {$t('common.edit')}</button> <button class="ob red" disabled={busy} onclick={() => del(r)} aria-label={$t('dns.delete_named', { name: r.name, type: r.type })}><Trash2 size={12} /> {$t('common.delete')}</button></td></tr>{/if}
				{:else}{#if !fresh.length}<tr><td colspan="5" class="none">{$t(zone ? 'zed.none' : 'common.loading')}</td></tr>{/if}{/each}</tbody></table></div>
	{/if}
</div>

<style>
	.cr { margin: -14px 0 22px; } .cr i { color: #999; margin: 0 4px; } .cl h2 { margin: 0 0 6px; } .ns { margin: 0 0 6px; } .ns b { background: #888; color: #fff; border-radius: 9px; font-size: 12px; line-height: 16px; padding: 1px 7px; font-weight: 600; }
	.top { display: flex; justify-content: space-between; align-items: center; gap: 12px; margin-bottom: 8px; flex-wrap: wrap; } .bt { margin: 14px 0 8px; } .sr { width: 407px; max-width: 100%; } .sr .at { padding: 0 13px; }
	.pg { display: flex; } .pg button { height: 34px; min-width: 41px; background: var(--card); border: 1px solid var(--border); margin-left: -1px; color: var(--link); cursor: pointer; } .pg button:disabled { color: var(--muted); cursor: default; }
	.fl { padding-left: 5px; } .fl button { background: none; border: 0; padding: 2px 6px; margin-left: 7px; color: var(--link); font: inherit; border-radius: 4px; cursor: pointer; } .fl .on, .sz .on { background: var(--primary); color: var(--primary-text); }
	.rt { display: flex; gap: 4px; } .mw { position: relative; } .sp { display: flex; } .sp > .btn:first-child { border-radius: 4px 0 0 4px; } .sp > .btn:nth-child(2) { border-radius: 0 4px 4px 0; border-left: 0; padding: 0 8px; }
	.mn { position: absolute; top: 38px; right: 0; z-index: 6; background: var(--card); border: 1px solid var(--border-strong); border-radius: 4px; box-shadow: var(--shadow-lg); padding: 6px 0; min-width: 190px; } .mn.l { left: 0; right: auto; } .mn > button { display: flex; gap: 6px; align-items: center; width: 100%; text-align: left; background: none; border: 0; padding: 6px 20px; font: inherit; color: var(--text); cursor: pointer; } .mn > button:hover { background: var(--card-2); } .mn small { display: block; padding: 2px 14px; text-transform: uppercase; }
	.sz { display: flex; padding: 6px 14px 10px; } .sz button { border: 1px solid var(--border-strong); background: var(--card); color: var(--text); margin-left: -1px; padding: 5px 9px; cursor: pointer; font: inherit; font-size: 13px; }
	.zt :global(td) { padding: 12px 8px; } .zt :global(th) { font-weight: 400; border-top: 1px solid #555; } .zt :global(.sortbtn) { color: var(--link); } .zt :global(.dim) { display: none; }
	.ed td { background: #dcebf7 !important; padding: 8px 4px; vertical-align: top; } .ed td:first-child { border-left: 2px solid var(--primary); } :global(:root[data-theme='dark']) .ed td { background: var(--card-2) !important; } .ed td > input, .ed td > select { width: 100%; height: 34px; } .rf small { display: block; margin-top: 4px; }
	.ac .linkbtn { display: block; margin: 8px 10px; }
	.ob { display: inline-flex; gap: 4px; align-items: center; font: inherit; font-size: 13px; padding: 5px 9px; border: 1px solid var(--primary); border-radius: 3px; background: var(--card); color: var(--link); cursor: pointer; margin-right: 6px; } .ob.red { border-color: #c9302c; color: #c9302c; } .ob:hover { background: var(--card-2); }
</style>
