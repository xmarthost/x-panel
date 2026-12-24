<script>
	// Manage API Tokens: keys with which programs use the panel in the name of this account.
	import { Plus, Trash2, Copy, CircleArrowLeft, CircleHelp, TriangleAlert } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import { TableState } from '$lib/table.svelte.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import ListBar from '$lib/components/ListBar.svelte';
	import SortTh from '$lib/components/SortTh.svelte';
	import SideHelp from '$lib/components/SideHelp.svelte';
	let list = $state(null), q = $state(''), view = $state('list'), help = $state(true), busy = $state(false), made = $state(null);
	const blank = () => ({ name: '', write: true, ends: false, date: '', ips: '' });
	let f = $state(blank());
	async function load() { try { list = (await api.get('/account/tokens')).tokens ?? []; } catch (e) { list = []; showErr(e); } }
	load();
	const tbl = new TableState(() => (list ?? []).filter((x) => x.name.toLowerCase().includes(q.trim().toLowerCase())), { key: 'name', size: 20 });
	$effect(() => { q; tbl.reset(); });
	const pad = (n) => String(n).padStart(2, '0');
	const day = (months, days = 0) => { const d = new Date(); d.setMonth(d.getMonth() + months); d.setDate(d.getDate() + days); return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`; };
	async function create(e) {
		e.preventDefault(); busy = true;
		const body = { name: f.name.trim(), perms: f.write ? ['hosting.read', 'hosting.write'] : ['hosting.read'], ip_allow: f.ips.split(/[\s,]+/).filter(Boolean) };
		if (f.ends) body.expires_at = Math.floor(new Date(f.date + 'T23:59:59').getTime() / 1000);
		try { made = { name: body.name, token: (await api.post('/account/tokens', body)).token }; f = blank(); await load(); } catch (err) { showErr(err); }
		busy = false;
	}
	async function revoke(x) { if (!ask('tok.revoke_q', { name: x.name })) return; try { await api.del('/account/tokens/' + x.id); ok('tok.revoked', { name: x.name }); load(); } catch (e) { showErr(e); } }
	const copy = () => navigator.clipboard?.writeText(made.token).then(() => ok('common.copied'));
</script>

<PageHead title={$t('tools.api_tokens')} />
<div class="cl">
{#if view === 'list'}
	<p>{$t('tok.intro')}</p>
	<ListBar {tbl} bind:search={q} onreload={load}>{#snippet right()}<button class="btn primary sh" onclick={() => { view = 'new'; made = null; }}><Plus size={14} /> {$t('tok.create')}</button>{/snippet}</ListBar>
	<table class="ct"><thead><tr><SortTh {tbl} key="name" label={$t('common.name')} /><SortTh {tbl} key="created_at" label={$t('tok.created')} /><SortTh {tbl} key="expires_at" label={$t('tok.expires')} /><th>{$t('tok.access')}</th><SortTh {tbl} key="last_used_at" label={$t('tok.used')} /><th>{$t('common.actions')}</th></tr></thead>
		<tbody>{#each tbl.page as x (x.id)}<tr><td><b>{x.name}</b><small>{x.prefix}…</small></td><td>{$fmt.date(x.created_at)}</td><td>{x.expires_at ? $fmt.date(x.expires_at) : $t('tok.never')}</td><td>{$t(x.perms.includes('hosting.write') ? 'tok.full' : 'tok.read')}{#if x.ip_allow?.length}<small>{x.ip_allow.join(', ')}</small>{/if}</td><td>{x.last_used_at ? $fmt.date(x.last_used_at) : '—'}</td><td>{#if x.status === 'active'}<button class="linkbtn" onclick={() => revoke(x)}><Trash2 size={13} /> {$t('tok.revoke')}</button>{:else}{$t('tok.ended')}{/if}</td></tr>
		{:else}<tr><td colspan="6" class="none">{$t(list ? 'tok.none' : 'common.loading')}</td></tr>{/each}</tbody></table>
{:else}
	<h2 class="first">{$t('tok.create_title')}</h2><p>{$t('tok.create_text')}</p>
	<div class="two"><div>
		{#if made}<div class="alert ok" role="status"><div><b>{$t('tok.made', { name: made.name })}</b><p class="mb">{$t('tok.once')}</p><code>{made.token}</code> <button class="btn sm" onclick={copy}><Copy size={13} /> {$t('ddn.copy')}</button><p class="mb">{$t('tok.use')} <code>Authorization: Bearer …</code></p></div></div>{/if}
		<form class="pnl" onsubmit={create}><h2 class="hd">{$t('tok.box')} <button type="button" class="btn sm" aria-expanded={help} onclick={() => (help = !help)}>{$t(help ? 'ssl.hide_help' : 'ssl.show_help')} <CircleHelp size={13} /></button></h2>
			<div><label for="tn"><b>{$t('tok.name')}</b></label>{#if help}<small>{$t('tok.name_help')}</small>{/if}<input id="tn" class="fw" bind:value={f.name} required maxlength="64" />
				<b>{$t('tok.expire_q')}</b><label class="rd"><input type="radio" name="e" checked={!f.ends} onchange={() => (f.ends = false)} /> {$t('tok.no_expire')}</label><label class="rd"><input type="radio" name="e" checked={f.ends} onchange={() => { f.ends = true; f.date ||= day(1); }} /> {$t('tok.do_expire')}</label>
				{#if f.ends}<div class="in"><input type="date" aria-label={$t('tok.expires')} bind:value={f.date} min={day(0, 1)} required /> {#each [1, 3, 6, 12] as m}<button type="button" class="linkbtn" onclick={() => (f.date = day(m))}>{$t('tok.m_' + m)}</button> {/each}</div>{/if}
				<b>{$t('tok.access_q')}</b><label class="rd"><input type="radio" name="w" checked={f.write} onchange={() => (f.write = true)} /> {$t('tok.full')}</label><label class="rd"><input type="radio" name="w" checked={!f.write} onchange={() => (f.write = false)} /> {$t('tok.read')}</label>
				<label for="ti" class="up"><b>{$t('tok.ips')}</b></label>{#if help}<small>{$t('tok.ips_help')}</small>{/if}<input id="ti" class="fw" bind:value={f.ips} placeholder="192.0.2.0/24" />
				<div class="alert error"><TriangleAlert size={18} /><div><b>{$t('tok.danger')}</b> {$t('tok.danger_text')}</div></div></div>
			<footer><button class="btn primary sh" disabled={busy} aria-busy={busy}><Plus size={14} /> {$t('tok.create')}</button><button type="button" class="linkbtn" onclick={() => (view = 'list')}><CircleArrowLeft size={14} /> {$t('common.go_back')}</button></footer></form></div>
		<SideHelp help={[1, 2, 3].map((n) => [$t('tok.q_' + n), $t('tok.a_' + n)])} /></div>
{/if}
</div>

<style>
	small { display: block; color: var(--muted); margin: 2px 0 6px; } .mb { margin: 6px 0; } code { overflow-wrap: anywhere; } .hd { display: flex; justify-content: space-between; align-items: center; } .fw { width: 100%; margin-bottom: 16px; } .rd { display: block; margin: 8px 0; } .rd:last-of-type { margin-bottom: 16px; } .in { margin: 0 0 14px 20px; display: flex; flex-wrap: wrap; gap: 12px; align-items: center; } .up { display: block; margin-top: 16px; }
	footer { background: #f5f5f5; border-top: 1px solid #ddd; padding: 12px 15px; display: flex; gap: 16px; align-items: center; }
</style>
