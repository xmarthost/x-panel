<script>
	// Zone Editor: the domains, with a short form for the usual records.
	import { Search, Settings, Plus, Lock, Wrench, RefreshCw, ChevronDown } from '@lucide/svelte';
	import { u } from '$lib/nav.js';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	import { TableState } from '$lib/table.svelte.js';
	import { dnsName, dnsRecordProblem, dnsCompose, blankRecord } from '$lib/validate.js';
	import { changeZone } from '$lib/zone.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import SortTh from '$lib/components/SortTh.svelte';
	import Modal from '$lib/components/Modal.svelte';
	let zones = $state(null), search = $state(''), menu = $state(false), open = $state(false), busy = $state(false);
	let f = $state({ zone: '', type: 'A', name: '', rec: { value: '' } });
	async function load() { try { zones = (await api.get('/user/domains')).filter((x) => x.kind !== 'sub'); } catch (e) { zones = []; showErr(e); } }
	load();
	const tbl = new TableState(() => (zones ?? []).filter((z) => z.name.includes(search.trim().toLowerCase())), { key: 'name', size: 20 });
	function form(zone, type) { f = { zone, type, name: '', rec: type === 'MX' ? { priority: '', host: '' } : blankRecord(type) }; open = true; }
	const nm = $derived(f.type === 'MX' ? { fqdn: f.zone, problem: null } : dnsName(f.name, f.zone));
	const problem = $derived((f.type !== 'MX' && !f.name.trim() ? 'val.required' : nm.problem) ?? dnsRecordProblem(f.type, f.rec));
	const an = $derived(f.type === 'A' || f.type === 'MX' ? 'zed.add_an' : 'zed.add_a');
	async function save(e) {
		e.preventDefault(); if (problem) return;
		busy = true;
		try { await changeZone(f.zone, [{ from: null, to: { name: nm.fqdn, type: f.type, ttl: 14400, content: dnsCompose(f.type, f.rec) } }]); ok('dns.saved'); open = false; } catch (err) { showErr(err); }
		busy = false;
	}
</script>

<svelte:window onclick={(e) => { if (menu && !e.target.closest?.('.g')) menu = false; }} />

<PageHead title={$t('tools.zone_editor')} />
<div class="cl">
	<p class="cr">{$t('zed.domains')}</p>
	<p>{$t('zed.lead')}</p>
	<h2>{$t('zed.domains')}</h2>
	<div class="top"><div class="ig sr"><input type="search" bind:value={search} oninput={() => tbl.reset()} placeholder={$t('zed.by_domain')} aria-label={$t('zed.by_domain')} /><span class="at"><Search size={13} /></span></div>
		<div class="pg">{#each [['<<', 1, 'first_page'], ['<', tbl.pageNo - 1, 'prev_page'], ['>', tbl.pageNo + 1, 'next_page'], ['>>', tbl.pages, 'last_page']] as [s, n, l], i}<button disabled={i < 2 ? tbl.pageNo <= 1 : tbl.pageNo >= tbl.pages} onclick={() => tbl.go(n)} aria-label={$t('common.' + l)}>{s}</button>{/each}</div></div>
	<p class="cnt">{$t('zed.shown', { from: tbl.from, to: tbl.to, total: tbl.total })}</p>
	<div class="g"><button class="btn sh" aria-label={$t('zed.settings')} aria-expanded={menu} onclick={() => (menu = !menu)}><Settings size={14} /> <ChevronDown size={12} /></button>{#if menu}<div class="mn"><small>{$t('zed.per_page')}</small><div class="sz">{#each [10, 20, 50, 100] as x}<button class:on={tbl.size === x} onclick={() => { tbl.setSize(x); menu = false; }}>{x}</button>{/each}</div><button class="rf" onclick={() => { menu = false; load(); }}><RefreshCw size={12} /> {$t('zed.refresh')}</button></div>{/if}</div>
	<div class="tw"><table class="ct zt"><thead><tr><SortTh {tbl} key="name" label={$t('domains.domain')} style="width:18%" /><th>{$t('common.actions')}</th></tr></thead>
		<tbody>{#each tbl.page as z (z.name)}<tr><td>{z.name}</td><td>{#each ['A', 'CNAME', 'MX'] as ty}<button class="ob" onclick={() => form(z.name, ty)}><Plus size={13} /> {$t('zed.x_record', { type: ty })}</button>{/each}<a class="ob" href={u('/dns/' + z.name + '/dnssec')}><Lock size={12} fill="currentColor" /> DNSSEC</a><a class="ob" href={u('/dns/' + z.name)}><Wrench size={12} fill="currentColor" /> {$t('common.manage')}</a></td></tr>
		{:else}<tr><td colspan="2" class="none">{$t(zones ? 'zed.no_domains' : 'common.loading')}</td></tr>{/each}</tbody></table></div>
</div>

<Modal bind:open title={$t(an + '_for', { type: f.type, zone: f.zone })} width={498}>
	<form id="zq" onsubmit={save} class="fm">
		{#if f.type === 'MX'}<label for="zp"><b>{$t('dns.priority')}</b></label><input id="zp" bind:value={f.rec.priority} inputmode="numeric" placeholder={$t('zed.integer')} required /><label for="zd"><b>{$t('zed.destination')}</b></label><input id="zd" bind:value={f.rec.host} placeholder={$t('zed.fqdn')} required autocapitalize="off" spellcheck="false" />
		{:else}<label for="zn"><b>{$t('dns.name')}</b></label><input id="zn" bind:value={f.name} onblur={() => { if (f.name && !nm.problem) f.name = nm.fqdn + '.'; }} placeholder="example.{f.zone}." required autocapitalize="off" spellcheck="false" />
			<label for="zv"><b>{f.type === 'A' ? $t('zed.address') : 'CNAME'}</b></label><input id="zv" bind:value={f.rec.value} placeholder={f.type === 'A' ? '203.0.113.11' : $t('zed.fqdn')} required autocapitalize="off" spellcheck="false" />{/if}
		{#if problem && (f.name || f.rec.priority) && (f.rec.value || f.rec.host)}<small class="field-err">{$t(problem, { zone: f.zone })}</small>{/if}
	</form>
	{#snippet footer()}<button class="btn primary" form="zq" disabled={busy || !!problem} aria-busy={busy}>{$t(an, { type: f.type })}</button><button class="linkbtn" onclick={() => (open = false)}>{$t('common.cancel')}</button>{/snippet}
</Modal>

<style>
	.cr { margin: -14px 0 22px !important; color: var(--muted); } .cl h2 { margin: 0 0 14px; }
	.top { display: flex; justify-content: space-between; align-items: center; gap: 12px; } .sr { width: 364px; max-width: 100%; } .sr .at { padding: 0 13px; } .cnt { text-align: right; margin: 5px 0 12px !important; }
	.pg { display: flex; } .pg button { height: 34px; min-width: 41px; background: var(--card); border: 1px solid var(--border); margin-left: -1px; color: var(--link); cursor: pointer; } .pg button:disabled { color: var(--muted); cursor: default; }
	.g { position: relative; display: flex; justify-content: flex-end; margin-bottom: 8px; } .mn { position: absolute; top: 38px; right: 0; z-index: 6; background: var(--card); border: 1px solid var(--border-strong); border-radius: 4px; box-shadow: var(--shadow-lg); padding: 8px 14px; } .mn small { text-transform: uppercase; } .sz { display: flex; padding: 6px 0 10px; } .sz button { border: 1px solid var(--border-strong); background: var(--card); color: var(--text); margin-left: -1px; padding: 5px 9px; cursor: pointer; font: inherit; font-size: 13px; } .sz .on { background: var(--primary); color: var(--primary-text); } .rf { background: none; border: 0; font: inherit; color: var(--text); cursor: pointer; padding: 0; }
	.zt :global(th) { font-weight: 400; border-top: 1px solid #555; } .zt :global(.sortbtn) { color: var(--link); } .zt td { vertical-align: middle; padding: 10px 8px; }
	.ob { display: inline-flex; gap: 4px; align-items: center; font: inherit; font-size: 13px; padding: 5px 10px; border: 1px solid var(--primary); border-radius: 3px; background: var(--card); color: var(--link); cursor: pointer; margin-right: 13px; } .ob:hover { background: var(--card-2); text-decoration: none; }
	.fm { display: grid; gap: 5px; } .fm input { height: 34px; margin-bottom: 18px; }
</style>
