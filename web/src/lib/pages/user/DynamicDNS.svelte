<script>
	// Dynamic DNS: names whose address a router or a script at home keeps up to date.
	import { Plus, Copy, CircleArrowLeft, CircleHelp, ChevronRight, Lock, LockOpen, Info } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { u } from '$lib/nav.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import { TableState } from '$lib/table.svelte.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import ListBar from '$lib/components/ListBar.svelte';
	import SortTh from '$lib/components/SortTh.svelte';
	import SideHelp from '$lib/components/SideHelp.svelte';
	import Modal from '$lib/components/Modal.svelte';
	let d = $state(null), q = $state(''), sel = $state([]), view = $state('list'), help = $state(true), busy = $state(''), manual = $state(false), stay = $state(false);
	let f = $state({ name: '', zone_id: 0, description: '', ip: '' }), made = $state(null), note = $state(null);
	async function load() { try { d = await api.get('/user/ddns'); if (!f.zone_id) f.zone_id = d.zones[0]?.id ?? 0; sel = []; } catch (e) { d = { hosts: [], zones: [] }; showErr(e); } }
	load();
	const ips = (h) => [h.last_ipv4, h.last_ipv6].filter(Boolean);
	const tbl = new TableState(() => (d?.hosts ?? []).filter((h) => (h.domain + ' ' + ips(h).join(' ')).includes(q.trim().toLowerCase())).map((h) => ({ ...h, ip: ips(h).join(' ') })), { key: 'domain', size: 20 });
	$effect(() => { q; tbl.reset(); });
	const all = $derived(tbl.page.length > 0 && tbl.page.every((h) => sel.includes(h.id)));
	const url = (r) => location.origin + r.update_path;
	async function create(e) {
		e.preventDefault(); busy = 'new';
		try { const r = await api.post('/user/ddns', { ...f, name: f.name.trim(), zone_id: Number(f.zone_id), ip: manual ? f.ip.trim() : '' }); made = { domain: r.domain, url: url(r) }; f = { name: '', zone_id: f.zone_id, description: '', ip: '' }; await load(); if (!stay) view = 'list'; } catch (e2) { showErr(e2); }
		busy = '';
	}
	async function renew(h) { if (!ask('ddn.renew_q', { domain: h.domain })) return; try { made = { domain: h.domain, url: url(await api.post(`/user/ddns/${h.id}/token`)) }; } catch (e) { showErr(e); } }
	async function drop() { const hs = d.hosts.filter((h) => sel.includes(h.id)); if (!ask('ddn.delete_q', { names: hs.map((h) => h.domain).join(', ') })) return; busy = 'del'; try { for (const h of hs) await api.del('/user/ddns/' + h.id); ok('ddn.deleted'); } catch (e) { showErr(e); } busy = ''; load(); }
	async function saveNote(e) { e.preventDefault(); try { await api.put('/user/ddns/' + note.id, { description: note.text }); ok('common.saved'); note = null; load(); } catch (e2) { showErr(e2); } }
	const act = (e) => { const v = e.currentTarget.value; e.currentTarget.value = ''; if (v === 'del') drop(); };
	const copy = () => navigator.clipboard?.writeText(made.url).then(() => ok('ddn.copied'));
</script>

<PageHead title={$t(view === 'new' ? 'ddn.create_title' : 'tools.dynamic_dns')} />
<div class="cl">
{#if made}<div class="alert ok" role="status"><div><b>{made.domain}</b><p class="mb">{$t('ddn.once')}</p><code>{made.url}</code> <button class="btn sm" onclick={copy}><Copy size={13} /> {$t('ddn.copy')}</button><p class="mb">{$t('ddn.use')}</p></div></div>{/if}
{#if view === 'list'}
	<p>{$t('ddn.intro')}</p><p>{$t('ddn.intro2')}</p>
	<ListBar {tbl} bind:search={q} label={$t('ddn.search')} onreload={load}>
		{#snippet left()}<input type="checkbox" checked={all} aria-label={$t('fm.select_all')} onchange={() => (sel = all ? [] : tbl.page.map((h) => h.id))} /> &nbsp; <select class="ax" disabled={!sel.length || !!busy} aria-label={$t('common.actions')} onchange={act}><option value="">{$t('common.actions')}{sel.length ? ` (${sel.length})` : ''}</option><option value="del">{$t('common.delete')}</option></select>{/snippet}
		{#snippet right()}<button class="btn primary sh" disabled={!d?.zones.length} onclick={() => { view = 'new'; made = null; }}><Plus size={14} /> {$t('ddn.create')}</button>{/snippet}
	</ListBar>
	<table class="ct"><thead><tr><th style="width:32px"></th><SortTh {tbl} key="domain" label={$t('domains.domain')} /><SortTh {tbl} key="ip" label={$t('ddn.ip')} /><th>URL</th><th>{$t('ddn.ssl')}</th></tr></thead>
		<tbody>{#each tbl.page as h (h.id)}<tr><td><input type="checkbox" value={h.id} bind:group={sel} aria-label={h.domain} /></td>
			<td><b>{h.domain}</b>{#if h.description}<div>{h.description}</div>{/if}<button class="linkbtn sm" onclick={() => (note = { id: h.id, domain: h.domain, text: h.description })}>{$t('ddn.edit_note')}</button></td>
			<td>{#each ips(h) as i}<div>{i}</div>{:else}{$t('ddn.no_ip')}{/each}{#if h.last_update}<small>{$t('ddn.updated', { time: $fmt.date(h.last_update) })}</small>{/if}</td>
			<td>{$t('ddn.hidden')} <button class="linkbtn" onclick={() => renew(h)}>{$t('ddn.renew')}</button></td>
			<td>{#if h.ssl}<Lock size={13} color="#4a9b4f" /> {$t('ddn.ssl_yes')}{:else}<LockOpen size={13} /> {$t('ddn.ssl_no')}{/if}</td></tr>
		{:else}<tr><td colspan="5" class="none"><Info size={14} /> {$t(!d ? 'common.loading' : q ? 'common.none' : 'ddn.none')}</td></tr>{/each}</tbody></table>
{:else}
	<div class="two"><form class="pnl" onsubmit={create}><h2 class="hd">{$t('ddn.create_box')} <button type="button" class="btn sm" aria-expanded={help} onclick={() => (help = !help)}>{$t(help ? 'ssl.hide_help' : 'ssl.show_help')} <CircleHelp size={13} /></button></h2>
		<div>{#if help}<p>{$t('ddn.create_help')}</p>{/if}
			<label for="dn"><b>{$t('domains.domain')}</b></label>{#if help}<small>{$t('ddn.name_help')}</small>{/if}<div class="ig nm"><input id="dn" bind:value={f.name} required maxlength="63" placeholder="home" spellcheck="false" autocapitalize="off" /><select aria-label={$t('domains.domain')} bind:value={f.zone_id}>{#each d.zones as z}<option value={z.id}>.{z.name}</option>{/each}</select></div>
			<p><button type="button" class="linkbtn" aria-expanded={manual} onclick={() => (manual = !manual)}>{$t('ddn.manual')} <ChevronRight size={13} /></button></p>
			{#if manual}<label for="di"><b>{$t('ddn.ip')}</b></label>{#if help}<small>{$t('ddn.ip_help')}</small>{/if}<input id="di" class="fw" bind:value={f.ip} placeholder="192.0.2.10" />{/if}
			<label for="de"><b>{$t('common.description')}</b></label>{#if help}<small>{$t('ddn.note_help')}</small>{/if}<input id="de" class="fw" bind:value={f.description} maxlength="255" /></div>
		<footer><label><input type="checkbox" bind:checked={stay} /> {$t('ddn.stay')}</label><button class="btn primary sh" disabled={!!busy} aria-busy={busy === 'new'}><Plus size={14} /> {$t('ddn.create')}</button><button type="button" class="linkbtn" onclick={() => (view = 'list')}><CircleArrowLeft size={14} /> {$t('common.go_back')}</button></footer></form>
		<SideHelp links={[{ to: '/dns', text: $t('tools.zone_editor'), icon: ChevronRight }, { to: '/domains', text: $t('tools.domains'), icon: ChevronRight }]} help={[[$t('ddn.q1'), $t('ddn.a1')], [$t('ddn.q2'), $t('ddn.a2')]]} /></div>
{/if}
</div>
{#if note}<Modal open title={note.domain} onclose={() => (note = null)}><form onsubmit={saveNote}><label class="field"><span>{$t('common.description')}</span><input bind:value={note.text} maxlength="255" /></label><button class="btn primary">{$t('common.save')}</button></form></Modal>{/if}

<style>
	.ax { width: 170px; } .mb { margin: 6px 0; } code { overflow-wrap: anywhere; } small { display: block; color: var(--muted); margin: 0 0 6px; } .linkbtn.sm { font-size: 12.5px; }
	.hd { display: flex; justify-content: space-between; align-items: center; } .nm { display: flex; margin-bottom: 14px; } .nm > * { flex: 1; } .fw { width: 100%; margin-bottom: 16px; } footer { background: #f5f5f5; border-top: 1px solid #ddd; padding: 12px 15px; display: flex; flex-wrap: wrap; gap: 14px; align-items: center; } footer label { width: 100%; }
</style>
