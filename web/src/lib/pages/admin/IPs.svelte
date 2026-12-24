<script>
	// IP Functions (/ips/<task>).
	import { Network, CircleCheck, CircleX } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { u } from '$lib/nav.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok, ask, showWarnings, errText } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import Tabs from '$lib/components/Tabs.svelte';
	import NotFound from '$lib/pages/NotFound.svelte';
	let { params } = $props();
	const T = { ipv6: 'ipv6_ranges', add: 'add_ip', 'assign-ipv6': 'assign_ipv6', remote: 'remote_ips', migrate: 'ip_migration', rebuild: 'rebuild_ip_pool', usage: 'ip_usage', list: 'list_ips', reserved: 'reserved_ips' };
	const MASKS = Array.from({ length: 25 }, (_, i) => 32 - i).map((n) => [n, [0, 1, 2, 3].map((o) => 256 - 2 ** (8 - Math.max(0, Math.min(8, n - o * 8)))).join('.')]);
	const task = $derived(params.task);
	let d = $state(null), busy = $state(false), res = $state(null), tab = $state('mail'), q = $state('');
	let f = $state({}), plan = $state(null), job = $state(null);
	async function load() {
		d = null;
		try {
			if (task === 'ipv6') d = await api.get('/admin/ip6-ranges');
			else if (task === 'assign-ipv6') d = await api.get('/admin/ip6-accounts');
			else if (task === 'remote') { const r = await api.get('/admin/remote-ips'); d = { mail: r.mail.join('\n'), dns: r.dns.join('\n') }; }
			else if (['usage', 'list', 'reserved'].includes(task)) { const r = await api.get('/admin/ip-pool'); if (task === 'reserved') r.ips = r.ips.filter((x) => !x.main); d = r; }
			else d = {};
		} catch (e) { showErr(e); }
	}
	$effect(() => { task; res = null; plan = null; job = null; q = ''; f = { addresses: '', prefix: 24, exclude: '', name: '', cidr: '', reserved: false, note: '', range: '0', pick: '' }; load(); });
	async function run(fn) { if (busy) return; busy = true; try { await fn(); } catch (e) { showErr(e); } busy = false; }
	const submit = (fn) => (e) => { e.preventDefault(); run(fn); };
	const add = submit(async () => { res = null; res = await api.post('/admin/ip-pool', { addresses: f.addresses, prefix: Number(f.prefix), exclude: f.exclude }); });
	const addRange = submit(async () => { d = await api.post('/admin/ip6-ranges', { name: f.name, cidr: f.cidr, reserved: f.reserved, note: f.note }); ok('ipx.range_added', { name: f.name }); f.name = f.cidr = f.note = ''; f.reserved = false; });
	const delRange = (x) => ask('ipx.range_confirm', { name: x.name }) && run(async () => { d = await api.del('/admin/ip6-ranges/' + x.id); ok('ipx.range_gone', { name: x.name }); });
	const remove = (x) => ask('ipx.del_confirm', { ip: x.ip }) && run(async () => { await api.post('/admin/ips/remove', { ip: x.ip, prefix: x.prefix, dev: x.dev }); ok('ipx.deleted', { ip: x.ip }); await load(); });
	const saveReserved = submit(async () => { await api.put('/admin/ip-pool/reserved', { reserved: d.ips.filter((x) => x.reserved).map((x) => ({ ip: x.ip, reason: x.reason })) }); ok('ipx.saved'); await load(); });
	const saveRemote = submit(async () => { const l = (s) => s.split(/[\s,]+/).filter(Boolean); const r = await api.put('/admin/remote-ips', { mail: l(d.mail), dns: l(d.dns) }); d = { mail: r.mail.join('\n'), dns: r.dns.join('\n') }; ok('ipx.saved'); });
	const rebuild = () => run(async () => { res = await api.post('/admin/ip-pool/rebuild'); });
	const chosen = $derived(d?.accounts?.find((a) => String(a.id) === f.pick));
	const shown = $derived((d?.accounts ?? []).filter((a) => !q || (a.username + ' ' + a.domain).toLowerCase().includes(q.toLowerCase())));
	const six = (enabled) => run(async () => { const id = f.pick; const r = await api.put('/admin/accounts/' + id + '/ip6', { enabled, range_id: Number(f.range) }); showWarnings(r); ok(enabled ? 'ipx.six_on' : 'ipx.six_off', { user: chosen.username, ip: r.ip }); d = await api.get('/admin/ip6-accounts'); });
	const makePlan = submit(async () => { plan = await api.post('/admin/ip-migration/plan', { addresses: f.addresses, prefix: Number(f.prefix), exclude: '' }); });
	const pairs = $derived((plan?.pairs ?? []).filter((p) => p.new));
	const migrate = () => ask('ipx.mig_confirm') && run(async () => {
		const r = await api.post('/admin/ip-migration', { pairs: pairs.map((p) => ({ old: p.old, new: p.new, prefix: p.prefix })) });
		do { await new Promise((x) => setTimeout(x, 1500)); job = await api.get('/jobs/' + r.job); } while (['queued', 'running'].includes(job.status));
	});
	const note = (x) => x.main ? $t('ipx.n_main') : x.ip === d.shared_ip6 ? $t('ipx.n_six') : x.accounts.length ? $t('ipx.n_used', { names: x.accounts.join(', ') }) : x.reserved ? $t('ipx.n_reserved') + (x.reason ? ': ' + x.reason : '') : $t('ipx.n_free');
</script>

{#snippet mask()}
	<label for="ipm"><b>{$t('ipx.mask')}</b></label>
	<select id="ipm" class="w gap" bind:value={f.prefix}>{#each MASKS as m}<option value={m[0]}>{m[1]} (/{m[0]})</option>{/each}</select>
{/snippet}

{#if !T[task]}<NotFound />{:else}
<PageHead title={$t('tools.' + T[task])} icon={Network} />
<div class="cl">
{#if !d}<p class="muted">{$t('common.loading')}</p>
{:else if task === 'add'}
	<p>{$t('ipx.add_desc')}</p>
	<form onsubmit={add}>
		<label for="ipa"><b>{$t('ipx.new_ip')}</b></label><input id="ipa" class="w" bind:value={f.addresses} required />
		<p class="hint gap">{$t('ipx.add_hint')}</p>
		{@render mask()}
		<label for="ipx"><b>{$t('ipx.exclude')}</b></label><textarea id="ipx" class="w gap" rows="4" bind:value={f.exclude}></textarea>
		<button class="btn primary" disabled={busy} aria-busy={busy}>{$t('ipx.submit')}</button>
	</form>
	{#if res}<h2>{$t('ipx.result')}</h2><table class="ct" style="max-width:640px"><tbody>{#each res.results as x}<tr><td class="mono">{x.ip}</td><td>{#if x.error}<CircleX size={15} color="var(--red)" /> {errText({ code: x.error })}{:else}<CircleCheck size={15} color="var(--green)" /> {$t('ipx.added')}{/if}</td></tr>{/each}</tbody></table>{/if}
{:else if task === 'list'}
	<p>{$t('ipx.list_desc')} <a href={u('/ips/add')}>{$t('tools.add_ip')}</a></p>
	<table class="lt"><thead><tr><th>{$t('ipx.iface')}</th><th>{$t('ipx.ip')}</th><th>{$t('ipx.notes')}</th><th>{$t('ipx.actions')}</th></tr></thead>
		<tbody>{#each d.ips as x}<tr><td>{x.dev}</td><td class="mono">{x.ip}</td><td>{note(x)}</td><td class="acts">{#if x.managed && !x.main && !x.accounts.length && !x.reserved}<button class="linkbtn" onclick={() => remove(x)} disabled={busy}>{$t('common.delete')}</button>{:else if !x.managed}<span class="muted small">{$t('ipx.system')}</span>{:else}—{/if}</td></tr>{/each}</tbody></table>
{:else if task === 'usage'}
	<p>{$t('ipx.usage_desc')}</p>
	<table class="lt use"><thead><tr><th>{$t('ipx.ip')}</th><th>HTTP</th><th>FTP</th><th>{$t('ipx.mail')}</th></tr></thead>
		<tbody>{#each d.ips as x}<tr><td class="mono">{x.ip}{#if x.main}<br /><span class="muted small">{$t('ipx.n_main')}</span>{/if}</td>
			{#each [x.sites, x.ftp, x.mail] as l}<td>{#if l.length > 8}<details><summary>{$t('ipx.count', { n: l.length })}</summary>{#each l as n}<div>{n}</div>{/each}</details>{:else}{#each l as n}<div>{n}</div>{:else}—{/each}{/if}</td>{/each}</tr>{/each}</tbody></table>
{:else if task === 'reserved'}
	<p>{$t('ipx.res_desc')}</p>
	{#if !d.ips.length}<div class="callout"><p>{$t('ipx.res_none')}</p></div>
	{:else}<form onsubmit={saveReserved}><table class="lt" style="max-width:900px"><thead><tr><th style="width:90px">{$t('ipx.res')}</th><th>{$t('ipx.ip')}</th><th>{$t('ipx.reason')}</th></tr></thead>
		<tbody>{#each d.ips as x (x.ip)}<tr><td><input type="checkbox" bind:checked={x.reserved} aria-label={$t('ipx.res') + ' ' + x.ip} disabled={!!x.accounts.length && !x.reserved} /></td><td class="mono">{x.ip}</td><td><input class="w2" maxlength="250" bind:value={x.reason} disabled={!x.reserved} aria-label={$t('ipx.reason') + ' ' + x.ip} />{#if x.accounts.length} <span class="muted small">{note(x)}</span>{/if}</td></tr>{/each}</tbody></table>
		<p></p><button class="btn primary" disabled={busy} aria-busy={busy}>{$t('common.save')}</button></form>{/if}
{:else if task === 'rebuild'}
	<p>{$t('ipx.reb_desc')}</p>
	<button class="btn primary" onclick={rebuild} disabled={busy} aria-busy={busy}>{$t('ipx.proceed')}</button>
	{#if res}<h2>{$t('ipx.result')}</h2><table class="ct" style="max-width:800px"><tbody>
		{#each ['free', 'restored', 'failed', 'forgotten'] as k}<tr><th style="width:320px;text-align:left">{$t('ipx.reb_' + k)}</th><td class="mono">{res[k].join(', ') || '—'}</td></tr>{/each}
		<tr><th style="text-align:left">{$t('ipx.reb_missing')}</th><td>{#each res.missing as x}<div>{x.account}: <span class="mono">{x.ip}</span></div>{:else}—{/each}</td></tr></tbody></table>{/if}
{:else if task === 'remote'}
	<p>{$t('ipx.rem_desc')}</p>
	<Tabs items={[['mail', $t('ipx.rem_mail')], ['dns', $t('ipx.rem_dns')]]} bind:value={tab} label={$t('tools.remote_ips')} />
	<form onsubmit={saveRemote}><p>{$t('ipx.rem_' + tab + '_desc')}</p>
		{#if tab === 'mail'}<textarea class="w gap mono" rows="10" bind:value={d.mail} aria-label={$t('ipx.rem_mail')}></textarea>{:else}<textarea class="w gap mono" rows="10" bind:value={d.dns} aria-label={$t('ipx.rem_dns')}></textarea>{/if}
		<p class="hint gap">{$t('ipx.per_line')}</p><button class="btn primary" disabled={busy} aria-busy={busy}>{$t('common.save')}</button></form>
{:else if task === 'ipv6'}
	<p>{$t('ipx.six_desc')}</p>
	<h2>{$t('ipx.range_add')}</h2>
	<form onsubmit={addRange}>
		<label for="rn"><b>{$t('ipx.range_name')}</b></label><input id="rn" class="w gap" maxlength="64" bind:value={f.name} required />
		<label for="rc"><b>{$t('ipx.range')}</b></label><input id="rc" class="w" bind:value={f.cidr} placeholder="2001:db8:1234::/64" required /><p class="hint gap">{$t('ipx.range_hint')}</p>
		<fieldset class="gap" style="border:0;padding:0"><legend><b>{$t('ipx.avail')}</b></legend>
			<label><input type="radio" bind:group={f.reserved} value={false} /> {$t('ipx.available')}</label><br /><label><input type="radio" bind:group={f.reserved} value={true} /> {$t('ipx.n_reserved')}</label></fieldset>
		<label for="rt"><b>{$t('ipx.notes')}</b></label><textarea id="rt" class="w gap" rows="3" maxlength="250" bind:value={f.note}></textarea>
		<button class="btn primary" disabled={busy} aria-busy={busy}>{$t('ipx.range_add')}</button>
	</form>
	<h2>{$t('ipx.ranges')}</h2>
	<table class="lt"><thead><tr><th>{$t('ipx.range_name')}</th><th>{$t('ipx.range')}</th><th>{$t('ipx.avail')}</th><th>{$t('ipx.accounts')}</th><th>{$t('ipx.notes')}</th><th>{$t('ipx.actions')}</th></tr></thead>
		<tbody>{#each d.ranges as x}<tr><td>{x.name}</td><td class="mono">{x.cidr}</td><td>{x.reserved ? $t('ipx.n_reserved') : $t('ipx.available')}</td><td>{x.used}</td><td>{x.note}</td><td class="acts">{#if !x.used}<button class="linkbtn" onclick={() => delRange(x)} disabled={busy}>{$t('common.delete')}</button>{:else}<span class="muted small">{$t('ipx.in_use')}</span>{/if}</td></tr>{:else}<tr><td colspan="6" class="empty">{$t('ipx.range_none')}</td></tr>{/each}</tbody></table>
{:else if task === 'assign-ipv6'}
	<p>{$t('ipx.asg_desc')} <a href={u('/ips/ipv6')}>{$t('tools.ipv6_ranges')}</a></p>
	<p>{$t('ipx.shared_six')}: <b class="mono">{d.shared_ip6 || $t('ipx.none')}</b></p>
	<label for="acf"><b>{$t('ipx.pick_acc')}</b></label><input id="acf" class="w" bind:value={q} placeholder={$t('common.search')} />
	<select class="w gap" size="10" bind:value={f.pick} aria-label={$t('ipx.pick_acc')}>{#each shown as a}<option value={String(a.id)}>{a.domain} ({a.username})</option>{/each}</select>
	{#if chosen}
		<table class="ct" style="max-width:640px"><tbody><tr><th style="width:200px;text-align:left">{$t('ipx.ip4')}</th><td class="mono">{chosen.ip4}</td></tr><tr><th style="text-align:left">{$t('ipx.ip6')}</th><td class="mono">{chosen.ip6 || '—'}{#if chosen.range} <span class="muted small">({chosen.range})</span>{/if}</td></tr></tbody></table><p></p>
		{#if chosen.ip6}<button class="btn danger" onclick={() => six(false)} disabled={busy} aria-busy={busy}>{$t('ipx.disable')}</button>
		{:else}<label for="rg"><b>{$t('ipx.from')}</b></label><select id="rg" class="w gap" bind:value={f.range}><option value="0" disabled={!d.shared_ip6}>{$t('ipx.shared_six')}{d.shared_ip6 ? ' (' + d.shared_ip6 + ')' : ''}</option>{#each d.ranges.filter((x) => !x.reserved) as x}<option value={String(x.id)}>{x.name} ({x.cidr})</option>{/each}</select>
			<button class="btn primary" onclick={() => six(true)} disabled={busy || (f.range === '0' && !d.shared_ip6)} aria-busy={busy}>{$t('ipx.enable')}</button>{/if}
	{/if}
{:else if task === 'migrate'}
	<p>{$t('ipx.mig_desc')}</p>
	{#if job && !['queued', 'running'].includes(job.status)}
		{#if job.status === 'succeeded'}<div class="alert ok"><div>{$t('ipx.mig_ok', { n: job.result?.zones ?? 0 })}{#each job.result?.failed ?? [] as x}<div>{x}</div>{/each}</div></div>
			<h2>{$t('ipx.mig_next')}</h2><ol><li>{$t('ipx.mig_n1')}</li><li>{$t('ipx.mig_n2')}</li><li>{$t('ipx.mig_n3')} <a href={u('/ips/list')}>{$t('tools.list_ips')}</a></li></ol>
		{:else}<div class="alert error"><div>{errText({ code: job.error })}</div></div>{/if}
	{:else if !plan}
		<form onsubmit={makePlan}><label for="mg"><b>{$t('ipx.mig_new')}</b></label><textarea id="mg" class="w" rows="6" bind:value={f.addresses} required></textarea><p class="hint gap">{$t('ipx.add_hint')}</p>
			{@render mask()}<button class="btn primary" disabled={busy} aria-busy={busy}>{$t('dbs.up_next')}</button></form>
	{:else}
		<table class="lt" style="max-width:900px"><thead><tr><th>{$t('ipx.mig_old')}</th><th>{$t('ipx.mig_to')}</th><th>{$t('ipx.mask')}</th><th>{$t('ipx.notes')}</th></tr></thead>
			<tbody>{#each plan.pairs as p}<tr><td class="mono">{p.old}</td><td><select bind:value={p.new} aria-label={p.old}><option value="">{$t('ipx.mig_keep')}</option>{#each plan.new as n}<option value={n} disabled={p.new !== n && plan.pairs.some((o) => o.new === n)}>{n}</option>{/each}</select></td><td>/{p.prefix}</td><td>{p.main ? $t('ipx.n_main') : $t('ipx.mig_acc', { n: p.accounts })}</td></tr>{/each}</tbody></table>
		<p></p><button class="btn primary" onclick={migrate} disabled={busy || !pairs.length} aria-busy={busy}>{$t('ipx.mig_go')}</button> <button class="btn sh" onclick={() => (plan = null)} disabled={busy}>{$t('dbs.up_prev')}</button>
	{/if}
{/if}
</div>
{/if}

<style>.hint { margin: 4px 0 18px; font-size: 12.5px; color: var(--muted); } .use td { vertical-align: top; } summary { cursor: pointer; color: var(--link); }</style>
