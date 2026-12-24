<script>
	// One change for one account (/account-fn/<fn>) or for several (/multi-fn/<fn>): choose, set, save.
	import { UserCog } from '@lucide/svelte';
	import { page } from '$app/state';
	import { api } from '$lib/api.js';
	import { bare } from '$lib/nav.js';
	import { allAccounts } from '$lib/accounts.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, errText, ok, warnText, ask } from '$lib/util.js';
	import { fromApi, toApi, showLimit } from '$lib/limits.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import AccountPicker from '$lib/components/AccountPicker.svelte';
	import LimitInput from '$lib/components/LimitInput.svelte';
	import PasswordField from '$lib/components/PasswordField.svelte';
	import NotFound from '$lib/pages/NotFound.svelte';
	let { params } = $props();
	const multi = bare(page.url.pathname).startsWith('/multi-fn/');
	const mod = (id, body) => api.put('/admin/accounts/' + id + '/modify', body);
	const flags = (id, body) => api.put('/admin/accounts/' + id + '/flags', body);
	const yes = (v) => $t(v ? 'fn.yes' : 'fn.no');
	const FN = {
		suspension: { title: 'manage_suspension', note: ['acc.status', (a) => (a.status === 'suspended' ? $t('fn.suspended') + (a.suspend_reason ? ': ' + a.suspend_reason : '') : $t('fn.active'))] },
		password: { title: 'change_password', run: (a) => api.post('/admin/accounts/' + a.id + '/password', { password: f.password }) },
		quota: { title: 'quota_modification', note: ['pkg.disk', (a) => showLimit(a.quota_mb, 'MB')], load: (a) => { f.lim = fromApi(a.quota_mb, 1024); }, run: (a) => mod(a.id, { limits: { disk_mb: toApi(f.lim) } }) },
		bandwidth: { title: 'limit_bandwidth', run: (a) => mod(a.id, { limits: { bandwidth_mb: toApi(f.lim) } }) },
		'reset-bandwidth': { title: 'reset_bandwidth', desc: 'fn.reset_bw_desc', run: (a) => mod(a.id, { limits: { bandwidth_mb: null } }) },
		demo: { title: 'manage_demo', desc: 'fn.demo_desc', note: ['fn.demo', (a) => yes(a.demo)], toggle: ['demo', (a, on) => flags(a.id, { demo: on })] },
		'force-password': { title: 'force_password', desc: 'fn.force_desc', many: true, note: ['fn.must_change', (a) => yes(a.must_change_password)], toggle: ['must_change_password', (a, on) => flags(a.id, { must_change_password: on })] },
		owner: { title: multi ? 'multi_owner' : 'change_owner', note: ['acc.owner', (a) => a.owner_name || 'root'], run: (a) => mod(a.id, { owner_id: Number(f.owner) }) },
		package: { title: multi ? 'multi_modify' : 'upgrade_account', note: ['acc.package', (a) => a.package_name || '—'], run: (a) => mod(a.id, { package_id: Number(f.pkg) }) },
		ip: { title: multi ? 'multi_ip' : 'change_ip', note: ['fn.ip', (a) => a.ip], run: (a) => api.put('/admin/accounts/' + a.id + '/ip', { ip: f.ip }) },
		rearrange: { title: 'rearrange_account', desc: 'fn.move_desc', note: ['fn.partition', (a) => a.partition], run: (a) => api.post('/admin/accounts/' + a.id + '/move', { partition: f.part }) }
	};
	let fn = $derived(FN[params.fn]);
	let many = $derived(multi || !!fn?.many);
	let accounts = $state([]);
	let packages = $state([]);
	let ips = $state([]);
	let parts = $state([]);
	let sel = $state('');
	let vals = $state([]);
	let f = $state({ password: '', lim: { unl: false, n: 1024 }, owner: '0', pkg: '', ip: '', part: '', reason: '', lock: false });
	let busy = $state(false);
	let results = $state([]);
	let one = $derived(accounts.find((a) => String(a.id) === sel));
	let chosen = $derived(many ? accounts.filter((a) => vals.includes(a.id)) : one ? [one] : []);
	const load = () => allAccounts().then((a) => { accounts = a; const id = page.url.searchParams.get('id'); if (id && !sel && !many) sel = id; const from = Number(page.url.searchParams.get('from')); if (from && multi && params.fn === 'owner' && !vals.length) vals = a.filter((x) => x.owner_id === from && x.id !== from).map((x) => x.id); }).catch(showErr);
	load();
	$effect(() => {
		if (params.fn === 'package') api.get('/admin/packages').then((p) => { packages = p; f.pkg = String(p[0]?.id ?? ''); }).catch(showErr);
		if (params.fn === 'ip') api.get('/admin/ips').then((r) => { const used = r.assignments.map((x) => x.ip); ips = r.interfaces.filter((i) => i.name !== 'lo').flatMap((i) => i.addrs.map((x) => x.ip)).filter((ip) => ip !== r.server_ip && !ip.startsWith('fe80') && !used.includes(ip)); }).catch(showErr);
		if (params.fn === 'rearrange') api.get('/admin/partitions').then((r) => { parts = r.partitions ?? r; }).catch(showErr);
	});
	$effect(() => { if (one) fn?.load?.(one); });
	let owners = $derived([{ id: 0, username: 'root' }, ...accounts.filter((a) => a.role === 'reseller')]);
	async function run(job) {
		if (busy) return;
		busy = true; results = [];
		for (const a of chosen) {
			try { const r = await job(a); results.push({ a, ok: true, warn: (r?.warnings ?? []).map(warnText) }); } catch (e) { results.push({ a, ok: false, err: errText(e) }); }
		}
		busy = false;
		if (results.every((r) => r.ok)) ok('common.saved');
		f.password = '';
		load();
	}
	const suspend = () => run((a) => api.post('/admin/accounts/' + a.id + '/suspend', { reason: f.reason, lock: f.lock }));
	const unsuspend = () => run((a) => api.post('/admin/accounts/' + a.id + '/unsuspend'));
</script>

{#if !fn}<NotFound />{:else}
	<PageHead title={$t('tools.' + fn.title)} desc={fn.desc ? $t(fn.desc) : ''} icon={UserCog} />
	<div class="stack">
		<AccountPicker {accounts} bind:value={sel} bind:values={vals} multi={many} note={fn.note ? { label: $t(fn.note[0]), of: fn.note[1] } : null} />
		<form class="card" onsubmit={(e) => { e.preventDefault(); if (fn.run) run(fn.run); }}><div class="card-body" style="max-width:560px">
			{#if params.fn === 'password'}<PasswordField bind:value={f.password} id="fnpw" />{/if}
			{#if params.fn === 'quota' || params.fn === 'bandwidth'}<LimitInput id="fnlim" label={$t(params.fn === 'quota' ? 'pkg.disk' : 'pkg.bandwidth')} unit="MB" min={1} bind:value={f.lim} />{/if}
			{#if params.fn === 'owner'}<label class="field"><span>{$t('fn.new_owner')}</span><select bind:value={f.owner} required>{#each owners as o}<option value={String(o.id)}>{o.username}</option>{/each}</select></label>{/if}
			{#if params.fn === 'package'}<label class="field"><span>{$t('fn.new_package')}</span><select bind:value={f.pkg} required>{#each packages as p}<option value={String(p.id)}>{p.name}</option>{/each}</select></label>{/if}
			{#if params.fn === 'ip'}<label class="field"><span>{$t('fn.new_ip')}</span><select bind:value={f.ip}><option value="">{$t('fn.shared_ip')}</option>{#each ips as i}<option value={i}>{i}</option>{/each}</select></label>{/if}
			{#if params.fn === 'rearrange'}<label class="field"><span>{$t('fn.new_partition')}</span><select bind:value={f.part} required>{#each parts as p}<option value={p.path ?? p}>{p.path ?? p}{p.free_bytes ? ' (' + $fmt.bytes(p.free_bytes) + ')' : ''}</option>{/each}</select></label>{/if}
			{#if params.fn === 'suspension'}
				<label class="field"><span>{$t('acc.reason')}</span><input bind:value={f.reason} maxlength="200" /></label>
				<label class="row" style="margin-bottom:14px"><input type="checkbox" bind:checked={f.lock} /> {$t('fn.lock')}</label>
				<button type="button" class="btn danger" disabled={busy || one?.status !== 'active'} onclick={suspend}>{$t('fn.suspend')}</button>
				<button type="button" class="btn" disabled={busy || one?.status !== 'suspended'} onclick={unsuspend}>{$t('fn.unsuspend')}</button>
			{:else if fn.toggle}
				<button type="button" class="btn primary" disabled={busy || !chosen.length} onclick={() => run((a) => fn.toggle[1](a, true))}>{$t('sys.enable')}</button>
				<button type="button" class="btn" disabled={busy || !chosen.length} onclick={() => run((a) => fn.toggle[1](a, false))}>{$t('sys.disable')}</button>
			{:else}<button class="btn primary" disabled={busy || !chosen.length}>{busy ? $t('sys.working') : $t('common.save')}</button>{/if}
		</div></form>
		{#if results.length}<div class="card tw"><table class="table small"><tbody>{#each results as r}<tr><td>{r.a.username}</td><td>{r.a.primary_domain}</td><td><span class="badge {r.ok ? 'green' : 'red'}">{r.ok ? $t('sys.st_ok') : $t('sys.st_failed')}</span> {r.err ?? r.warn.join(' ')}</td></tr>{/each}</tbody></table></div>{/if}
	</div>
{/if}
