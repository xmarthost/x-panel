<script>
	// The smaller DNS functions of the server: /dns-tasks/<task>
	import { Globe } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { u, goto } from '$lib/nav.js';
	import { allDomains } from '$lib/accounts.js';
	import { waitJob } from '$lib/jobs.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import { onDestroy } from 'svelte';
	import PageHead from '$lib/components/PageHead.svelte';
	import NotFound from '$lib/pages/NotFound.svelte';
	let { params } = $props();
	const task = params.task;
	const TITLE = { add: 'add_zone', template: 'zone_templates', ttl: 'zone_ttl', cleanup: 'dns_cleanup', hostname: 'hostname_a', nameservers: 'nameserver_report', 'mail-auth': 'dkim_spf_global' };
	let alive = true;
	onDestroy(() => (alive = false));
	let d = $state(null);
	let busy = $state(false);
	let f = $state({ domain: '', ip: '', text: '', ttl: 14400, q: '' });
	let pick = $state([]);
	let res = $state(null);
	const LOAD = {
		add: () => api.get('/admin/hostname-record').then((r) => { f.ip = r.ip; return r; }),
		template: () => api.get('/admin/zone-template').then((r) => { f.text = r.text; return r; }),
		ttl: () => allDomains('zones=1&kind=main,addon,alias'),
		cleanup: () => api.get('/admin/dns-cleanup'),
		hostname: () => api.get('/admin/hostname-record'),
		nameservers: () => api.get('/admin/nameserver-report'),
		'mail-auth': async () => ({})
	};
	const load = () => LOAD[task]?.().then((r) => (d = r)).catch(showErr);
	load();
	async function run(fn) { if (busy) return; busy = true; try { await fn(); } catch (e) { showErr(e); } busy = false; }
	const add = () => run(async () => { const r = await api.post('/admin/dns-zones', { domain: f.domain, ip: f.ip }); ok('zones.added', { zone: r.name }); goto('/dns-zones'); });
	const saveTpl = (text) => run(async () => { d = await api.put('/admin/zone-template', { text }); f.text = d.text; ok('common.saved'); });
	const setTTL = () => run(async () => {
		let out = [];
		for (let i = 0; i < pick.length; i += 25) out = out.concat((await api.post('/admin/dns-ttl', { domains: pick.slice(i, i + 25), ttl: Number(f.ttl) })).results);
		res = out;
	});
	const cleanup = () => ask('zones.cleanup_confirm', { n: pick.length }) && run(async () => { await api.post('/admin/dns-cleanup', { zones: pick }); pick = []; ok('common.deleted'); load(); });
	const hostRec = () => run(async () => { d = await api.post('/admin/hostname-record'); ok('common.saved'); });
	const auth = () => run(async () => {
		const j = await waitJob((await api.post('/admin/mail-auth')).job, { alive: () => alive });
		if (j?.status === 'succeeded') res = j.result.domains; else if (j) throw { code: 'job_failed' };
	});
	const st = (v) => (v === 'present' || v === 'added' ? $t(v === 'added' ? 'zones.added_state' : 'zones.present') : v);
</script>

{#if !TITLE[task]}<NotFound />{:else}
<PageHead title={$t('tools.' + TITLE[task])} desc={$t('zones.' + task.replace('-', '_') + '_desc')} icon={Globe} />
{#if d}
	{#if task === 'add'}
		<form class="card" onsubmit={(e) => { e.preventDefault(); add(); }}><div class="card-body" style="max-width:520px">
			<label class="field"><span>{$t('v11.address')}</span><input class="mono" bind:value={f.ip} required /></label>
			<label class="field"><span>{$t('acc.domain')}</span><input bind:value={f.domain} required placeholder="example.com" autocapitalize="off" spellcheck="false" /></label>
			<button class="btn primary" disabled={busy}>{$t('tools.add_zone')}</button>
		</div></form>
	{:else if task === 'template'}
		<form class="card" onsubmit={(e) => { e.preventDefault(); saveTpl(f.text); }}><div class="card-body">
			<p class="small muted">{$t('zones.template_help')} <code>{'{domain} {ip} {ns} {dkim}'}</code></p>
			<textarea class="mono" rows="14" bind:value={f.text} spellcheck="false" aria-label={$t('tools.zone_templates')}></textarea>
			<div class="row" style="margin-top:12px"><button class="btn primary" disabled={busy}>{$t('common.save')}</button><button type="button" class="btn" disabled={busy || d.text === d.default} onclick={() => saveTpl('')}>{$t('zones.template_reset')}</button></div>
		</div></form>
	{:else if task === 'ttl'}
		<form class="card" onsubmit={(e) => { e.preventDefault(); setTTL(); }}><div class="card-body">
			<label class="field" style="max-width:260px"><span>TTL ({$t('zones.seconds')})</span><input type="number" min="60" max="604800" bind:value={f.ttl} required /></label>
			<input type="search" bind:value={f.q} placeholder={$t('zones.filter')} aria-label={$t('zones.filter')} style="max-width:320px;margin-bottom:8px" />
			<div class="lst"><label><input type="checkbox" checked={pick.length === d.length && d.length > 0} onchange={(e) => (pick = e.currentTarget.checked ? d.map((x) => x.name) : [])} /> <b>{$t('common.all')}</b></label>
				{#each d.filter((x) => x.name.includes(f.q.trim().toLowerCase())) as z (z.id)}<label><input type="checkbox" bind:group={pick} value={z.name} /> {z.name}</label>{/each}</div>
			<button class="btn primary" disabled={busy || !pick.length}>{busy ? $t('sys.working') : $t('tools.zone_ttl')}</button>
		</div></form>
		{#if res}<div class="card tw" style="margin-top:16px"><table class="table small"><tbody>{#each res as r}<tr><td>{r.domain}</td><td><span class="badge {r.error ? 'red' : 'green'}">{r.error ? $t('sys.st_failed') : $t('sys.st_ok')}</span> {r.error ?? ''}</td></tr>{/each}</tbody></table></div>{/if}
	{:else if task === 'cleanup'}
		<div class="card"><div class="card-body">
			<p>{$t('zones.cleanup_found', { n: d.zones.length, total: d.total })}</p>
			{#if d.zones.length}
				<div class="lst">{#each d.zones as z}<label><input type="checkbox" bind:group={pick} value={z.zone} /> {z.zone} {#if z.owner}<span class="muted small">({z.owner})</span>{/if}</label>{/each}</div>
				<button class="btn danger" disabled={busy || !pick.length} onclick={cleanup}>{$t('zones.cleanup_go')}</button>
			{/if}
		</div></div>
	{:else if task === 'hostname'}
		<div class="card"><div class="card-body">
			<div class="kv"><div>{$t('zones.hostname')}</div><div class="mono">{d.hostname || '—'}</div><div>{$t('v11.address')}</div><div class="mono">{d.ip}</div><div>{$t('zones.in_zone')}</div><div class="mono">{d.zone || $t('zones.new_zone')}</div>
				<div>{$t('zones.resolves')}</div><div class="mono">{d.resolves.join(', ') || $t('zones.no_address')} <span class="badge {d.resolves.includes(d.ip) ? 'green' : 'amber'}">{d.resolves.includes(d.ip) ? $t('sys.st_ok') : $t('zones.not_yet')}</span></div></div>
			<button class="btn primary" style="margin-top:14px" disabled={busy || !d.hostname} onclick={hostRec}>{$t('zones.add_entry')}</button>
		</div></div>
	{:else if task === 'nameservers'}
		<div class="card tw"><table class="table small"><thead><tr><th>{$t('zones.nameserver')}</th><th>{$t('v11.address')}</th><th>{$t('zones.zones')}</th></tr></thead>
			<tbody>{#each d.nameservers as n}<tr><td class="mono">{n.name} {#if n.configured}<span class="badge green">{$t('zones.this_server')}</span>{/if}</td><td class="mono">{n.addresses.join(', ') || $t('zones.no_address')}</td>
				<td><details><summary>{n.zones.length}</summary>{n.zones.join(', ')}</details></td></tr>{/each}</tbody></table></div>
		{#if d.unread.length}<div class="alert warn" style="margin-top:14px">{$t('zones.unread')}: {d.unread.join(', ')}</div>{/if}
		<p style="margin-top:12px"><a href={u('/settings')}>{$t('tools.nameservers')}</a></p>
	{:else}
		<div class="card"><div class="card-body"><button class="btn primary" disabled={busy} onclick={auth}>{busy ? $t('sys.working') : $t('zones.auth_go')}</button></div></div>
		{#if res}<div class="card tw" style="margin-top:16px"><table class="table small"><thead><tr><th>{$t('acc.domain')}</th><th>DKIM</th><th>SPF</th></tr></thead><tbody>{#each res as r}<tr><td>{r.domain}</td><td>{st(r.dkim)}</td><td>{st(r.spf)}</td></tr>{/each}</tbody></table></div>{/if}
	{/if}
{/if}
{/if}

<style>
	.lst { display: grid; gap: 4px; max-height: 340px; overflow-y: auto; border: 1px solid var(--border); border-radius: var(--radius); padding: 10px 12px; margin-bottom: 14px; }
	textarea { width: 100%; }
</style>
