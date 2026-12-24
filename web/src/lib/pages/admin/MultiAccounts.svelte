<script>
	// The same change for several accounts: /multi-fn/package (owner, start date, language, package),
	// /multi-fn/ip and /multi-fn/owner (?from=<reseller>).
	import { Users } from '@lucide/svelte';
	import { page } from '$app/state';
	import { api } from '$lib/api.js';
	import { goto } from '$lib/nav.js';
	import { allAccounts } from '$lib/accounts.js';
	import { session } from '$lib/stores.js';
	import { t, locale, languages } from '$lib/i18n/index.js';
	import { showErr, errText, warnText } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import AccountPicker from '$lib/components/AccountPicker.svelte';
	import NotFound from '$lib/pages/NotFound.svelte';
	let { params } = $props();
	const TITLE = { package: 'multi_modify', ip: 'multi_ip', owner: 'multi_owner' };
	const BY = ['domain', 'user', 'owner', 'package', 'locale'];
	let isAdmin = $derived($session?.user?.role === 'admin');
	let from = $derived(page.url.searchParams.get('from') ?? '');
	let all = $state(null), pkgs = $state([]), ips = $state([]), server = $state('');
	let on = $state([]), busy = $state(false), res = $state([]), sel = $state('');
	let step2 = $state(false), pick = $state({}); // ip: account id -> new address
	let by = $state('user'), q = $state('');
	let f = $state({ owner: '', y: '', m: '', d: '', lang: '-', pkg: '' });
	const load = () => allAccounts().then((a) => (all = a.filter((x) => x.system_user))).catch(showErr);
	load();
	if (params.fn === 'package') api.get('/admin/packages').then((p) => (pkgs = p)).catch(showErr);
	if (params.fn === 'ip') api.get('/admin/ips').then((r) => { server = r.server_ip; const taken = r.assignments.map((x) => x.ip); ips = r.interfaces.filter((i) => i.name !== 'lo').flatMap((i) => i.addrs.map((x) => x.ip)).filter((x) => !x.includes(':') && x !== r.server_ip && !taken.includes(x)); }).catch(showErr);
	const langName = (c) => languages.find((l) => l.code === c)?.name ?? (c || $t('newacc.server_default'));
	const field = { domain: (a) => a.primary_domain, user: (a) => a.username, owner: (a) => a.owner_name || 'root', package: (a) => a.package_name ?? '', locale: (a) => langName(a.lang) };
	let resellers = $derived((all ?? []).filter((a) => a.role === 'reseller'));
	let owners = $derived([{ id: 0, username: 'root' }, ...resellers]);
	let rows = $derived(params.fn === 'owner' ? (all ?? []).filter((a) => (from === '0' ? !resellers.some((r) => r.id === a.owner_id) : String(a.owner_id) === from)) : (all ?? []));
	let chosen = $derived(rows.filter((a) => on.includes(a.id)));
	const match = (add) => { const s = q.trim().toLowerCase(); if (!s) return; const hit = rows.filter((a) => field[by](a).toLowerCase().includes(s)).map((a) => a.id); on = add ? [...new Set([...on, ...hit])] : on.filter((x) => !hit.includes(x)); };
	const months = $derived(Array.from({ length: 12 }, (_, i) => new Intl.DateTimeFormat($locale, { month: 'long', timeZone: 'UTC' }).format(new Date(Date.UTC(2024, i, 1)))));
	const years = Array.from({ length: new Date().getFullYear() - 1999 }, (_, i) => new Date().getFullYear() - i);
	let someDate = $derived(!!(f.y || f.m || f.d));
	let date = $derived.by(() => { // noon, so that every time zone shows the same day
		if (!(f.y && f.m && f.d)) return null;
		const d = new Date(Date.UTC(+f.y, f.m - 1, +f.d, 12));
		return d.getUTCDate() === +f.d && d.getTime() <= Date.now() + 86400000 ? Math.floor(d.getTime() / 1000) : null;
	});
	let what = $derived({ ...(f.owner !== '' ? { owner_id: Number(f.owner) } : {}), ...(date !== null ? { created_at: date } : {}), ...(f.lang !== '-' ? { lang: f.lang } : {}), ...(f.pkg ? { package_id: Number(f.pkg) } : {}) });
	async function run(job) {
		busy = true; res = [];
		for (const a of chosen) {
			try { const r = await job(a); res.push({ a, ok: true, text: [$t('sys.st_ok'), ...(r?.warnings ?? []).map(warnText)].join(' ') }); } catch (e) { res.push({ a, ok: false, text: errText(e) }); }
		}
		on = on.filter((id) => res.some((r) => !r.ok && r.a.id === id)); // what failed stays ticked
		step2 = false; busy = false;
		await load();
	}
	const change = (e) => { e.preventDefault(); run((a) => api.put('/admin/accounts/' + a.id + '/modify', what)); };
	let doubled = $derived(chosen.some((a) => pick[a.id] && chosen.some((b) => b.id !== a.id && pick[b.id] === pick[a.id])));
	function toIps() { pick = Object.fromEntries(chosen.map((a) => [a.id, a.dedicated_ip ? a.ip : ''])); res = []; step2 = true; }
</script>

{#snippet table(cols)}
	<div class="tw"><table class="gt">
		<thead><tr><th><input type="checkbox" aria-label={$t('common.select_all')} checked={rows.length > 0 && rows.every((a) => on.includes(a.id))} onchange={(e) => (on = e.currentTarget.checked ? rows.map((a) => a.id) : [])} /></th>{#each cols as c}<th>{c[0]}</th>{/each}</tr></thead>
		<tbody>{#each rows as a (a.id)}<tr><td class="c"><input type="checkbox" bind:group={on} value={a.id} aria-label={a.username} /></td>{#each cols as c}<td>{c[1](a)}</td>{/each}</tr>
		{:else}<tr><td colspan={cols.length + 1}>{$t('sys.none')}</td></tr>{/each}</tbody>
	</table></div>
{/snippet}

{#if !TITLE[params.fn]}<NotFound />{:else}
	<PageHead title={$t('tools.' + TITLE[params.fn])} icon={Users} />
	<div class="cl">
		{#if res.length}<div class="callout" class:good={res.every((r) => r.ok)} role="status">{#each res as r}<div><b>{r.a.username}</b> ({r.a.primary_domain}): {r.text}</div>{/each}</div>{/if}
		{#if !all}<p class="muted">{$t('common.loading')}</p>
		{:else if params.fn === 'package'}
			<div class="sp">
				{@render table([[$t('domains.domain'), field.domain], [$t('shellx.user'), field.user], [$t('acc.owner'), field.owner], [$t('acc.package'), field.package], [$t('newacc.locale'), field.locale]])}
				<form class="by" onsubmit={(e) => { e.preventDefault(); match(true); }}>
					{#each BY as k}<label><input type="radio" bind:group={by} value={k} /> {$t('fn.by_' + k)}</label>{/each}
					<input type="search" bind:value={q} aria-label={$t('common.search')} />
					<button class="btn">{$t('fn.match')}</button><button type="button" class="btn" onclick={() => match(false)}>{$t('fn.unmatch')}</button>
				</form>
			</div>
			<form class="set" onsubmit={change}>
				{#if isAdmin}
					<label for="ma-o">{$t('acc.owner')}</label><select id="ma-o" bind:value={f.owner}><option value="">{$t('fn.pick_owner')}</option>{#each owners as o}<option value={String(o.id)}>{o.username}</option>{/each}</select>
					<span>{$t('fn.start_date')}</span><span class="dt"><select bind:value={f.m} aria-label={$t('fn.pick_month')}><option value="">{$t('fn.pick_month')}</option>{#each months as m, i}<option value={i + 1}>{m}</option>{/each}</select>
						<select bind:value={f.d} aria-label={$t('fn.pick_day')}><option value="">{$t('fn.pick_day')}</option>{#each { length: 31 } as _, i}<option value={i + 1}>{i + 1}</option>{/each}</select>
						<select bind:value={f.y} aria-label={$t('fn.pick_year')}><option value="">{$t('fn.pick_year')}</option>{#each years as y}<option value={y}>{y}</option>{/each}</select>
						{#if someDate && date === null}<small class="field-err">{$t('fn.bad_date')}</small>{/if}</span>
				{/if}
				<label for="ma-l">{$t('newacc.locale')}</label><select id="ma-l" bind:value={f.lang}><option value="-">{$t('fn.pick_locale')}</option><option value="">{$t('newacc.server_default')}</option>{#each languages as l}<option value={l.code}>{l.name}</option>{/each}</select>
				<label for="ma-p">{$t('acc.package')}</label><select id="ma-p" bind:value={f.pkg}><option value="">{$t('fn.pick_package')}</option>{#each pkgs as p}<option value={String(p.id)}>{p.name}</option>{/each}</select>
				<p>{$t('fn.only_change')}</p>
				<button class="btn primary" disabled={busy || !chosen.length || !Object.keys(what).length || (someDate && date === null)} aria-busy={busy}>{$t('fn.b_change')}</button>
			</form>
		{:else if params.fn === 'ip' && !step2}
			{@render table([[$t('domains.domain'), field.domain], [$t('shellx.user'), field.user], [$t('acc.owner'), field.owner], ['IP', (a) => a.ip]])}
			<button class="btn primary mt" disabled={busy || !chosen.length} onclick={toIps}>{$t('fn.b_ips')}</button>
		{:else if params.fn === 'ip'}
			<form onsubmit={(e) => { e.preventDefault(); run((a) => api.put('/admin/accounts/' + a.id + '/ip', { ip: pick[a.id] })); }}>
				<div class="tw"><table class="gt"><thead><tr><th>{$t('shellx.user')}</th><th>{$t('domains.domain')}</th><th>{$t('fn.ip_now')}</th><th>{$t('fn.new_ip')}</th></tr></thead>
					<tbody>{#each chosen as a (a.id)}<tr><td>{a.username}</td><td>{a.primary_domain}</td><td>{a.ip}</td><td><select bind:value={pick[a.id]} aria-label={a.username}><option value="">{server} ({$t('fn.main_shared')})</option>{#each a.dedicated_ip ? [a.ip, ...ips] : ips as i}<option value={i}>{i}</option>{/each}</select></td></tr>{/each}</tbody></table></div>
				{#if doubled}<p class="field-err">{$t('fn.ip_twice')}</p>{/if}
				<div class="callout">{$t('fn.ip_warn')}</div>
				<button class="btn primary" disabled={busy || doubled} aria-busy={busy}>{$t('fn.b_change')}</button> <button type="button" class="linkbtn" onclick={() => (step2 = false)}>{$t('fn.back')}</button>
			</form>
		{:else if !from}
			<p>{$t('fn.owner_from')}</p>
			<form onsubmit={(e) => { e.preventDefault(); goto('/multi-fn/owner?from=' + sel); }}><AccountPicker accounts={resellers} first={[{ id: 0, username: 'root' }]} bind:value={sel} /><button class="btn primary go" disabled={!sel}>{$t('fn.submit')}</button></form>
		{:else}
			<p>{$t('fn.owner_list', { who: owners.find((o) => String(o.id) === from)?.username ?? '' })}</p>
			{@render table([[$t('domains.domain'), field.domain], [$t('shellx.user'), field.user], [$t('acc.package'), field.package]])}
			<form class="set mt" onsubmit={change}><label for="ma-n">{$t('fn.new_owner')}</label><select id="ma-n" bind:value={f.owner} required><option value="">{$t('fn.pick_owner')}</option>{#each owners.filter((o) => String(o.id) !== from) as o}<option value={String(o.id)}>{o.username}</option>{/each}</select>
				<button class="btn primary" disabled={busy || !chosen.length || f.owner === ''} aria-busy={busy}>{$t('fn.b_change')}</button></form>
			<p style="margin-top:16px"><button type="button" class="linkbtn" style="margin:0" onclick={() => { on = []; res = []; f.owner = ''; goto('/multi-fn/owner'); }}>{$t('fn.back')}</button></p>
		{/if}
	</div>
{/if}

<style>
	.sp { display: flex; gap: 26px; align-items: flex-start; flex-wrap: wrap; margin-bottom: 28px; }
	.by { display: grid; gap: 4px; justify-items: start; }
	.by label { display: flex; gap: 8px; align-items: center; margin: 0; }
	.by input[type='search'] { width: 135px; height: 26px; }
	.set { display: grid; grid-template-columns: max-content minmax(0, max-content); gap: 7px 14px; align-items: center; }
	.set > label, .set > span:first-of-type { font-weight: 600; font-size: 13px; margin: 0; }
	.set select { width: auto; height: 28px; max-width: 100%; padding-block: 2px; }
	.set p, .set button { grid-column: 1 / -1; justify-self: start; }
	.set p { margin: 10px 0; }
	.dt { display: flex; gap: 6px; flex-wrap: wrap; align-items: center; }
	.mt { margin-top: 14px; }
	.btn.go { margin-top: 34px; }
	.linkbtn { margin-left: 8px; }
</style>
