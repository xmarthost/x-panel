<script>
	// The smaller DNS functions of the server: /dns-tasks/<task>
	import { Globe } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { goto } from '$lib/nav.js';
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
<PageHead title={$t('tools.' + TITLE[task])} icon={Globe} />
<div class="cl">
<p>{$t('zones.' + task.replace('-', '_') + '_desc')}</p>
{#if !d}<p class="muted">{$t('common.loading')}</p>
{:else if task === 'add'}
	<form onsubmit={(e) => { e.preventDefault(); add(); }}>
		<label for="z-ip"><b>{$t('v11.address')}</b></label><input id="z-ip" class="mid" bind:value={f.ip} required />
		<label for="z-dom"><b>{$t('acc.domain')}</b></label><input id="z-dom" class="mid" bind:value={f.domain} required placeholder="example.com" autocapitalize="off" spellcheck="false" />
		<button class="btn primary" disabled={busy} aria-busy={busy}>{$t('zones.add_go')}</button>
	</form>
{:else if task === 'template'}
	<form onsubmit={(e) => { e.preventDefault(); saveTpl(f.text); }}>
		<p>{$t('zones.template_help')}</p>
		<dl>{#each ['domain', 'ip', 'ns', 'dkim'] as k}<dt><code>{'{' + k + '}'}</code></dt><dd>{$t('zones.var_' + k)}</dd>{/each}</dl>
		<textarea class="mono" bind:value={f.text} spellcheck="false" aria-label={$t('tools.zone_templates')}></textarea>
		<button class="btn primary" disabled={busy} aria-busy={busy}>{$t('common.save')}</button> <button type="button" class="btn" disabled={busy || d.text === d.default} onclick={() => saveTpl('')}>{$t('zones.template_reset')}</button>
	</form>
{:else if task === 'ttl'}
	<form onsubmit={(e) => { e.preventDefault(); setTTL(); }}>
		<input type="search" class="mid" bind:value={f.q} placeholder={$t('common.search')} aria-label={$t('zones.filter')} />
		<div class="lst"><label><input type="checkbox" checked={pick.length === d.length && d.length > 0} onchange={(e) => (pick = e.currentTarget.checked ? d.map((x) => x.name) : [])} /> <b>{$t('common.all')}</b></label>
			{#each d.filter((x) => x.name.includes(f.q.trim().toLowerCase())) as z (z.id)}<label><input type="checkbox" bind:group={pick} value={z.name} /> <b>{z.name}</b>{z.username === 'root' ? '' : ` (${z.username})`}</label>{/each}</div>
		<label for="z-ttl"><b>TTL ({$t('zones.seconds')})</b></label><input id="z-ttl" class="mid" type="number" min="60" max="604800" bind:value={f.ttl} required />
		<button class="btn primary" disabled={busy || !pick.length} aria-busy={busy}>{$t('zones.ttl_go')}</button>
	</form>
	{#if res}<div class="callout" class:good={res.every((r) => !r.error)} role="status">{#each res as r}<div><b>{r.domain}</b>: {r.error ? $t('sys.st_failed') + ' ' + r.error : $t('sys.st_ok')}</div>{/each}</div>{/if}
{:else if task === 'cleanup'}
	{#if d.zones.length}
		<div class="callout">{$t('zones.cleanup_found', { n: d.zones.length, total: d.total })}</div>
		<div class="tw"><table class="gt"><thead><tr><th><input type="checkbox" aria-label={$t('common.select_all')} checked={pick.length === d.zones.length} onchange={(e) => (pick = e.currentTarget.checked ? d.zones.map((z) => z.zone) : [])} /></th><th>{$t('zones.in_zone')}</th><th>{$t('acc.owner')}</th></tr></thead>
			<tbody>{#each d.zones as z}<tr><td class="c"><input type="checkbox" bind:group={pick} value={z.zone} aria-label={z.zone} /></td><td>{z.zone}</td><td>{z.owner || '—'}</td></tr>{/each}</tbody></table></div>
		<button class="btn danger solid mt" disabled={busy || !pick.length} aria-busy={busy} onclick={cleanup}>{$t('zones.cleanup_go')}</button>
	{:else}<div class="callout good">{$t('zones.cleanup_none', { total: d.total })}</div>{/if}
{:else if task === 'hostname'}
	<dl><dt>{$t('zones.hostname')}</dt><dd>{d.hostname || '—'}</dd><dt>{$t('v11.address')}</dt><dd>{d.ip}</dd><dt>{$t('zones.in_zone')}</dt><dd>{d.zone || $t('zones.new_zone')}</dd>
		<dt>{$t('zones.resolves')}</dt><dd>{d.resolves.join(', ') || $t('zones.no_address')}</dd></dl>
	<div class="callout" class:good={d.resolves.includes(d.ip)}>{$t(d.resolves.includes(d.ip) ? 'zones.host_ok' : 'zones.host_missing')}</div>
	<button class="btn primary" disabled={busy || !d.hostname} aria-busy={busy} onclick={hostRec}>{$t('zones.add_entry')}</button>
{:else if task === 'nameservers'}
	<div class="tw"><table class="ct"><thead><tr><th>{$t('zones.nameserver')}</th><th>{$t('v11.address')}</th><th>{$t('zones.zone_count')}</th></tr></thead>
		<tbody>{#each d.nameservers as n}<tr><td>{n.name} {#if n.configured}<span class="badge green">{$t('zones.this_server')}</span>{/if}</td><td>{n.addresses.join(', ') || $t('zones.no_address')}</td>
			<td><details><summary>{n.zones.length}</summary>{n.zones.join(', ')}</details></td></tr>{:else}<tr><td colspan="3">{$t('sys.none')}</td></tr>{/each}</tbody></table></div>
	{#if d.unread.length}<div class="callout">{$t('zones.unread')}: {d.unread.join(', ')}</div>{/if}
{:else}
	<button class="btn primary" disabled={busy} aria-busy={busy} onclick={auth}>{busy ? $t('sys.working') : $t('zones.auth_go')}</button>
	{#if res}<div class="tw mt"><table class="ct"><thead><tr><th>{$t('acc.domain')}</th><th>DKIM</th><th>SPF</th></tr></thead><tbody>{#each res as r}<tr><td>{r.domain}</td><td>{st(r.dkim)}</td><td>{st(r.spf)}</td></tr>{:else}<tr><td colspan="3">{$t('sys.none')}</td></tr>{/each}</tbody></table></div>{/if}
{/if}
</div>
{/if}

<style>
	.mid { display: block; width: 366px; max-width: 100%; height: 34px; margin-bottom: 16px; }
	.lst { max-width: 920px; height: 350px; overflow-y: auto; border: 1px solid var(--border-strong); border-radius: 3px; background: var(--card); margin-bottom: 18px; }
	.lst label { display: flex; gap: 12px; align-items: center; min-height: 34px; padding: 7px 14px; margin: 0; border-bottom: 1px solid var(--border); }
	.lst label:nth-child(even) { background: var(--card-2); }
	textarea { display: block; width: 100%; max-width: 920px; height: 350px; margin-bottom: 16px; font-size: 13px; }
	dl { display: grid; grid-template-columns: max-content 1fr; gap: 8px 24px; margin: 0 0 18px; }
	dt { font-weight: 700; }
	dd { margin: 0; }
	.mt { margin-top: 16px; }
</style>
