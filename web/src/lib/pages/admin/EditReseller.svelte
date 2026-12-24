<script>
	// Edit Reseller: name servers, how many accounts, and every privilege.
	import { UserCog } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { goto } from '$lib/nav.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok, qs, ask } from '$lib/util.js';
	import { showLimit } from '$lib/limits.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import NsInputs from '$lib/components/NsInputs.svelte';
	import PrivBox from '$lib/components/PrivBox.svelte';
	const id = qs('id');
	let resellers = $state([]), pick = $state('');
	let cat = $state(null), cur = $state(null), f = $state(null), busy = $state(false);
	let list = $state(''), as = $state('');
	const open = () => ({ n: 0, on: false });
	const lim = (v, d) => ({ on: v >= 0, n: v >= 0 ? v : d });
	function fill(l) {
		f = { accounts: lim(l.max_accounts, 10), res: l.disk_mb >= 0 || l.bandwidth_mb >= 0, disk: l.disk_mb >= 0 ? l.disk_mb : 10240, disk_over: l.disk_over, bw: l.bandwidth_mb >= 0 ? l.bandwidth_mb : 102400, bw_over: l.bandwidth_over,
			pkgs: l.packages_on, count: Object.values(l.package_counts).some((n) => n >= 0), p: Object.fromEntries(cur.packages.map((p) => { const n = l.package_counts[p.id]; return [p.id, n === undefined ? open() : { on: true, n: Math.max(n, 0) }]; })), privs: [...l.privs], ns: [...l.nameservers] };
	}
	async function init() {
		try {
			if (!id) { resellers = await api.get('/admin/resellers'); pick = String(resellers[0]?.id ?? ''); cat = {}; return; }
			[cat, cur] = await Promise.all([api.get('/admin/privileges'), api.get('/admin/resellers/' + id + '/limits')]);
			fill(cur.limits);
		} catch (e) { showErr(e); }
	}
	init();
	const loadList = () => { const l = list === '*' ? cat.standard : cat.lists.find((x) => x.name === list)?.privs; if (l) f.privs = [...l]; };
	async function act(fn) { if (busy) return; busy = true; try { await fn(); } catch (e) { showErr(e); } busy = false; }
	const saveList = () => act(async () => { const n = as.trim(); cat = await api.put('/admin/privilege-lists/' + encodeURIComponent(n), { privs: f.privs }); list = n; as = ''; ok('rsl.list_saved', { name: n }); });
	const delList = () => ask('rsl.list_confirm', { name: list }) && act(async () => { cat = await api.del('/admin/privilege-lists/' + encodeURIComponent(list)); list = ''; });
	// would the package fit into what is left?
	const fits = (p) => !f.res || (f.disk_over || (p.disk_mb >= 0 && p.disk_mb <= f.disk)) && (f.bw_over || (p.bandwidth_mb >= 0 && p.bandwidth_mb <= f.bw));
	const save = (e) => { e.preventDefault(); act(async () => {
		const counts = {};
		for (const [k, v] of Object.entries(f.p)) if (v.on) counts[k] = f.count ? Number(v.n) : -1;
		const r = await api.put('/admin/resellers/' + id + '/limits', { max_accounts: f.accounts.on ? Number(f.accounts.n) : -1, disk_mb: f.res ? Number(f.disk) : -1, disk_over: f.disk_over, bandwidth_mb: f.res ? Number(f.bw) : -1, bandwidth_over: f.bw_over, packages_on: f.pkgs, package_counts: counts, privs: f.privs, nameservers: f.ns });
		cur.limits = r.limits; fill(r.limits); ok('common.saved');
	}); };
</script>

<PageHead title={$t('tools.edit_reseller')} icon={UserCog} />
{#if !cat}<p aria-busy="true">{$t('common.loading')}</p>
{:else if !id}
	{#if resellers.length}<form class="ln" onsubmit={(e) => { e.preventDefault(); goto('/edit-reseller?id=' + pick); }}><label for="er-one">{$t('rsl.reseller')}</label><select id="er-one" bind:value={pick}>{#each resellers as r}<option value={String(r.id)}>{r.username} ({r.domain})</option>{/each}</select><button class="btn primary">{$t('rsl.go')}</button></form>
	{:else}<p>{$t('rsl.nobody')}</p>{/if}
{:else if f}
<form onsubmit={save}>
	<h2>{$t('rsl.edit', { user: cur.username })}</h2>
	<h3>{$t('rsl.ns')}</h3><p class="hint">{$t('rsl.ns_desc')}</p>
	<NsInputs bind:value={f.ns} server={cur.server_nameservers} />

	<h3>{$t('rsl.limits')}</h3>
	<label class="ck"><input type="checkbox" bind:checked={f.accounts.on} /> {$t('rsl.lim_accounts')}</label>
	{#if f.accounts.on}<div class="in"><label for="er-n">{$t('rsl.lim_accounts_n')}</label> <input id="er-n" type="number" min="0" bind:value={f.accounts.n} /> <span class="hint">{$t('rsl.now', { n: cur.used.accounts })}</span></div>{/if}
	<label class="ck"><input type="checkbox" bind:checked={f.res} /> {$t('rsl.lim_res')}</label>
	{#if f.res}<div class="in">
		<div><label for="er-d">{$t('rsl.max_disk')}</label> <input id="er-d" type="number" min="1" bind:value={f.disk} /> <label class="ck i"><input type="checkbox" bind:checked={f.disk_over} /> {$t('rsl.over')}</label> <span class="hint">{$t('rsl.now_mb', { given: cur.used.disk_mb, used: cur.used.disk_real_mb })}</span></div>
		<div><label for="er-b">{$t('rsl.max_bw')}</label> <input id="er-b" type="number" min="1" bind:value={f.bw} /> <label class="ck i"><input type="checkbox" bind:checked={f.bw_over} /> {$t('rsl.over')}</label> <span class="hint">{$t('rsl.now_mb', { given: cur.used.bandwidth_mb, used: cur.used.bandwidth_real_mb })}</span></div>
		<p class="hint">{$t('rsl.over_desc')}</p>
	</div>{/if}
	<label class="ck"><input type="checkbox" bind:checked={f.pkgs} /> {$t('rsl.lim_pkgs')}</label>
	{#if f.pkgs}<div class="in">
		<label class="ck"><input type="checkbox" bind:checked={f.count} /> {$t('rsl.lim_count')}</label>
		<div class="tw"><table class="gr"><thead><tr><th>{$t('acc.package')}</th><th>{$t('rsl.current')}</th><th>{$t('rsl.may_create')}</th>{#if f.count}<th>{$t('rsl.allowed_n')}</th>{/if}<th>{$t('rsl.fits')}</th></tr></thead>
			<tbody>{#each cur.packages as p (p.id)}<tr><td>{p.name}<br /><span class="hint">{showLimit(p.disk_mb, 'MB')} / {showLimit(p.bandwidth_mb, 'MB')}</span></td><td class="c">{p.used}</td><td class="c"><input type="checkbox" bind:checked={f.p[p.id].on} aria-label={$t('rsl.may_create') + ': ' + p.name} /></td>{#if f.count}<td><input type="number" min="0" bind:value={f.p[p.id].n} disabled={!f.p[p.id].on} aria-label={$t('rsl.allowed_n') + ': ' + p.name} /></td>{/if}<td class="c">{$t(fits(p) ? 'fn.yes' : 'fn.no')}</td></tr>{:else}<tr><td colspan="5">{$t('common.none')}</td></tr>{/each}</tbody></table></div>
	</div>{/if}

	<h3>{$t('rsl.features')}</h3>
	<div class="ln"><label for="er-l">{$t('rsl.load_list')}</label><select id="er-l" bind:value={list} onchange={loadList}><option value="">{$t('rsl.choose')}</option><option value="*">{$t('rsl.standard')}</option>{#each cat.lists as l}<option value={l.name}>{l.name}</option>{/each}</select>{#if list && list !== '*'}<button type="button" class="btn sm" disabled={busy} onclick={delList}>{$t('common.delete')}</button>{/if}</div>
	<PrivBox all={cat.privileges} bind:value={f.privs} />
	<div class="ln"><label for="er-as">{$t('rsl.save_as')}</label><input id="er-as" bind:value={as} maxlength="60" /><button type="button" class="btn" disabled={!as.trim() || busy} onclick={saveList}>{$t('rsl.save_list')}</button></div>
	<button class="btn primary" disabled={busy} aria-busy={busy}>{$t('rsl.save_all')}</button>
</form>
{/if}

<style>
	h2 { font-size: 24px; font-weight: 400; margin: 4px 0 14px; }
	h3 { font-size: 18px; font-weight: 400; margin: 26px 0 10px; }
	.ln { display: flex; gap: 10px; align-items: center; flex-wrap: wrap; margin: 0 0 14px; font-size: 14px; }
	.ln select, .ln input { max-width: 300px; min-width: 200px; }
	.ck { display: flex; gap: 8px; align-items: flex-start; margin: 0 0 9px; font-size: 14px; }
	.ck.i { display: inline-flex; margin: 0; }
	.ck input { margin-top: 2px; }
	.in { margin: 0 0 14px 24px; font-size: 14px; display: grid; gap: 8px; justify-items: start; }
	.in input[type='number'] { width: 130px; }
	.hint { color: var(--muted); font-size: 13px; margin: 0 0 8px; }
	.gr { border-collapse: collapse; background: var(--card); font-size: 13.5px; }
	.gr :is(th, td) { border: 1px solid var(--border-strong); padding: 6px 9px; text-align: left; }
	.gr th { background: var(--card-2); }
	.gr .c { text-align: center; }
</style>
