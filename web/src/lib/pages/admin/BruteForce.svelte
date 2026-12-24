<script>
	// Protection against guessed passwords: settings, lists, countries and reports.
	import { ShieldAlert, Search } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t, locale, fmt } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import { countries } from '$lib/countries.js';
	import { norm } from '$lib/search.js';
	import { TableState } from '$lib/table.svelte.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import Tabs from '$lib/components/Tabs.svelte';
	import OnOff from '$lib/components/OnOff.svelte';
	import BruteList from '$lib/components/BruteList.svelte';
	import ListBar from '$lib/components/ListBar.svelte';
	import SortTh from '$lib/components/SortTh.svelte';

	let d = $state(null), f = $state(null), tab = $state('conf'), busy = $state(false);
	const take = (r) => { d = r; f = { ...r.conf }; };
	const load = () => api.get('/admin/brute-force/config').then(take).catch(showErr);
	load();
	async function put(change, msg = 'common.saved') {
		busy = true;
		try { take(await api.put('/admin/brute-force/config', change)); ok(msg); } catch (e) { showErr(e); }
		busy = false;
	}
	const toggle = (on) => (on || ask('brf.sure_off')) && put({ ...d.conf, on }, on ? 'brf.now_on' : 'brf.now_off');
	const save = (e) => { e.preventDefault(); put({ ...f, on: d.conf.on }); };

	// countries
	let cc = $state(null), cq = $state(''), cf = $state('all'), cs = $state({}), cbusy = $state(false);
	const names = $derived(new Map(countries($locale)));
	const land = (c) => (c ? (names.get(c) ?? c) + ' (' + c + ')' : '');
	const cl = $derived([...names].map(([code, name]) => ({ code, name, status: cc?.countries[code] ?? '' })).filter((c) => (cf === 'all' || (cf === 'none' ? !c.status : c.status === cf)) && norm(c.name + ' ' + c.code).includes(norm(cq))));
	const ct = new TableState(() => cl, { key: 'name', paged: false });
	const cp = $derived(cl.filter((c) => cs[c.code]).map((c) => c.code));
	async function setCC(codes, status) {
		cbusy = true;
		try { cc = await api.put('/admin/brute-force/countries', { codes, status }); cs = {}; ok('common.saved'); } catch (e) { showErr(e); cc = { ...cc }; }
		cbusy = false;
	}

	// reports
	let rep = $state('failed'), rows = $state(null), rq = $state(''), minutes = $state(0);
	const REPORTS = ['failed', 'users', 'ips', 'day'];
	const list = $derived((rows ?? []).filter((r) => norm([r.user, r.ip, r.service, land(r.country)].join(' ')).includes(norm(rq))));
	const rt = new TableState(() => list, { key: 'start', dir: -1, size: 20 });
	const left = (r) => Math.max(0, Math.ceil((r.end - Date.now() / 1000) / 60));
	const service = (v) => ({ panel: 'xPanel', whm: 'xPanel WHM', webmail: 'Webmail', sshd: 'SSH', dovecot: 'Dovecot', postfix: 'SMTP', 'pure-ftpd': 'FTP' })[v] ?? v;
	function report() { rows = null; const r = rep; api.get('/admin/brute-force/reports/' + r).then((x) => { if (r === rep) { rows = x.rows; minutes = x.minutes; } }).catch(showErr); }
	async function clear() {
		if (!ask('brf.sure_clear')) return;
		try { await api.post('/admin/brute-force/clear'); ok('brf.cleared'); } catch (e) { showErr(e); }
		report();
	}
	async function unblock(r) {
		try { await api.post('/admin/brute-force/unblock', rep === 'users' ? { user: r.user } : { ip: r.ip }); ok('brf.unblocked'); } catch (e) { showErr(e); }
		report();
	}
	$effect(() => { if (tab === 'countries' && !cc) api.get('/admin/brute-force/countries').then((r) => (cc = r)).catch(showErr); });
	$effect(() => { if (tab === 'history') { rep; report(); } });
	const note = $derived(rep === 'day' ? $t('brf.r_day_text') : $t('brf.r_' + rep + '_text', { n: rep === 'failed' ? minutes : rep === 'users' ? d?.conf.user_minutes : d?.conf.ip_minutes }));
</script>

{#snippet num(k, max)}<label for="b-{k}">{$t('brf.' + k)}</label><input id="b-{k}" class="n" type="number" min={k === 'history_minutes' ? 5 : 1} {max} required bind:value={f[k]} />{/snippet}
{#snippet box(k)}<label class="ck"><input type="checkbox" bind:checked={f[k]} /> {$t('brf.' + k)}</label>{/snippet}

<PageHead title={$t('tools.brute_force')} icon={ShieldAlert} />
<p>{$t('brf.intro')}</p>
{#if !d}<p class="muted">{$t('common.loading')}</p>{:else}
	<div class="sw"><OnOff on={d.conf.on} label={$t('tools.brute_force')} disabled={busy} onchange={toggle} /><i class:on={d.conf.on}></i><span>{$t('brf.is')} <b>{$t(d.conf.on ? 'brf.enabled' : 'brf.disabled')}</b></span></div>
	{#if d.conf.on && d.fail2ban !== 'ok'}<div class="alert warn">{$t('brf.no_f2b')}</div>{/if}
	<Tabs items={['conf', 'allow', 'deny', 'countries', 'history'].map((k) => [k, $t('brf.t_' + k)])} bind:value={tab} label={$t('tools.brute_force')} />

	{#if tab === 'conf'}
		<h2>{$t('brf.t_conf')}</h2>
		<form onsubmit={save}>
			<section><header>{$t('brf.user_box')}<OnOff small on={f.user_on} label={$t('brf.user_box')} onchange={(v) => (f.user_on = v)} /></header><div>
				<p>{$t('brf.user_text')}</p>
				{@render num('user_minutes', 1440)}{@render num('user_max', 1000)}
				<label class="ck"><input type="radio" name="scope" checked={!f.user_remote} onchange={() => (f.user_remote = false)} /> {$t('brf.local')}</label>
				<label class="ck"><input type="radio" name="scope" checked={f.user_remote} onchange={() => (f.user_remote = true)} /> {$t('brf.remote')}</label>
				{@render box('user_root')}
			</div></section>
			<section><header>{$t('brf.ip_box')}<OnOff small on={f.ip_on} label={$t('brf.ip_box')} onchange={(v) => (f.ip_on = v)} /></header><div>
				<p>{$t('brf.ip_text')}</p>
				{@render num('ip_minutes', 1440)}{@render num('ip_max', 1000)}{@render box('ip_firewall')}
			</div></section>
			<section><header>{$t('brf.r_day')}</header><div>{@render num('day_max', 10000)}{@render box('day_firewall')}</div></section>
			<section><header>{$t('brf.history_box')}</header><div>{@render num('history_minutes', 43200)}</div></section>
			<section><header>{$t('brf.notice_box')}</header><div>{@render box('notice_root')}{@render box('notice_known')}{@render box('notice_user')}<div class="callout info"><b>{$t('sys.note')}</b> {$t('brf.notice_note')}</div></div></section>
			<button class="btn primary" disabled={busy} aria-busy={busy}>{$t('common.save')}</button>
		</form>
	{:else if tab === 'allow' || tab === 'deny'}
		{#key tab}<BruteList list={tab} ip={d.ip} listed={d.listed} onchanged={load} />{/key}
	{:else if tab === 'countries'}
		<h2>{$t('brf.countries')}</h2>
		{#if !cc}<p class="muted">{$t('common.loading')}</p>{:else}
			<div class="ig q"><input type="search" bind:value={cq} placeholder={$t('common.search')} aria-label={$t('common.search')} /><button type="button" aria-label={$t('common.search')}><Search size={14} /></button></div>
			<p class="fl"><b>{$t('brf.filter')}</b> {#each ['all', 'allow', 'deny', 'none'] as k}<button class:on={cf === k} aria-pressed={cf === k} onclick={() => (cf = k)}>{$t('brf.c_' + k)}</button>{/each}
				{#if cp.length}<span class="bulk">{$t('brf.selected', { n: cp.length })} {#each ['allow', '', 'deny'] as v}<button class="btn sm" disabled={cbusy} onclick={() => setCC(cp, v)}>{$t('brf.c_' + (v || 'none'))}</button>{/each}</span>{/if}</p>
			<table class="lt cc"><thead><tr><th class="c1"><input type="checkbox" aria-label={$t('common.select_all')} checked={cp.length > 0 && cp.length === cl.length} onchange={(e) => (cs = e.currentTarget.checked ? Object.fromEntries(cl.map((c) => [c.code, true])) : {})} /></th><SortTh tbl={ct} key="name" label={$t('brf.c_name')} /><th>{$t('brf.c_status')}</th></tr></thead><tbody>
				{#each ct.page as c (c.code)}<tr><td><input type="checkbox" aria-label={c.name} bind:checked={cs[c.code]} /></td><td>{c.name} ({c.code}){#if c.code === cc.own} <span class="badge">{$t('brf.c_own')}</span>{/if}</td>
					<td>{#each ['allow', '', 'deny'] as v}<label class="ck" class:em={c.status === v}><input type="radio" name="s-{c.code}" checked={c.status === v} disabled={cbusy} onchange={() => setCC([c.code], v)} /> {$t('brf.c_' + (v || 'none'))}</label>{/each}</td></tr>
				{:else}<tr><td colspan="3">{$t('brf.empty')}</td></tr>{/each}
			</tbody></table>
			<p class="small muted"><a href="https://db-ip.com" target="_blank" rel="noopener noreferrer">IP Geolocation by DB-IP</a></p>
		{/if}
	{:else}
		<div class="rh"><label for="b-r"><b>{$t('brf.pick')}</b></label><select id="b-r" bind:value={rep}>{#each REPORTS as k}<option value={k}>{$t('brf.r_' + k)}</option>{/each}</select><span class="grow"></span>
			<button class="btn" onclick={report}>{$t('common.refresh')}</button><button class="btn primary" onclick={clear}>{$t('brf.clear')}</button></div>
		<h2>{$t('brf.r_' + rep)}</h2><p>{note}</p>
		<ListBar tbl={rt} bind:search={rq} sizes={[20, 50, 100]} />
		<div class="scroll"><table class="lt"><thead><tr>
			{#if rep === 'failed' || rep === 'users'}<SortTh tbl={rt} key="user" label={$t('brf.user')} />{/if}<SortTh tbl={rt} key="ip" label={$t('brf.ip')} /><SortTh tbl={rt} key="country" label={$t('brf.country')} /><SortTh tbl={rt} key="service" label={$t('brf.service')} />
			{#if rep === 'failed'}<SortTh tbl={rt} key="auth" label={$t('brf.auth')} />{/if}<SortTh tbl={rt} key="start" label={$t(rep === 'failed' ? 'brf.login_time' : 'brf.begin')} /><SortTh tbl={rt} key="end" label={$t('brf.end')} /><th>{$t('brf.left')}</th>{#if rep !== 'failed'}<th>{$t('common.actions')}</th>{/if}
		</tr></thead><tbody>
			{#each rt.page as r}<tr>{#if rep === 'failed' || rep === 'users'}<td class="u">{r.user}</td>{/if}<td>{r.ip}</td><td>{land(r.country)}</td><td>{service(r.service)}</td>{#if rep === 'failed'}<td>{r.auth}</td>{/if}
				<td>{$fmt.date(r.start)}</td><td>{r.end ? $fmt.date(r.end) : '—'}</td><td>{r.end ? $fmt.num(left(r)) : '—'}</td>{#if rep !== 'failed'}<td><button class="linkbtn" onclick={() => unblock(r)}>{$t('brf.unblock')}</button></td>{/if}</tr>
			{:else}<tr><td colspan="9">{rows ? $t('brf.empty') : $t('common.loading')}</td></tr>{/each}
		</tbody></table></div>
	{/if}
{/if}

<style>
	h2 { font-size: 17px; font-weight: 400; margin: 0 0 14px; } .sw { display: flex; align-items: center; gap: 10px; font-size: 16px; margin: 16px 0; } .sw i { width: 10px; height: 10px; border-radius: 50%; background: #999; } .sw i.on { background: #5cb82c; box-shadow: 0 0 0 2px #d5efc4; }
	section { background: var(--card); border: 1px solid #ddd; border-radius: 4px; margin-bottom: 20px; } :global(:root[data-theme='dark']) :is(section, header) { border-color: var(--border); }
	header { display: flex; justify-content: space-between; align-items: center; padding: 10px 15px; background: var(--card-2); border-bottom: 1px solid #ddd; border-radius: 3px 3px 0 0; } section > div { padding: 15px; } section p { margin-top: 0; }
	section label { display: block; font-weight: 600; margin: 0 0 5px; } .n { width: 340px; max-width: 100%; margin-bottom: 16px; display: block; } .ck { display: block; font-weight: 400 !important; margin: 6px 0; } .callout { margin: 12px 0 0; }
	.q { width: 340px; max-width: 100%; } .fl { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; } .fl > button { border: 0; background: none; color: var(--link); font: inherit; font-size: 12px; padding: 2px 6px; border-radius: 3px; cursor: pointer; } .fl > button.on { background: #428bca; color: #fff; }
	.bulk { margin-left: auto; display: inline-flex; gap: 6px; align-items: center; } .c1 { width: 1%; } .cc td { vertical-align: middle; } .cc .ck { margin: 3px 0; } .em { font-style: italic; }
	.rh { display: flex; align-items: center; gap: 12px; margin-bottom: 18px; flex-wrap: wrap; } .rh select { width: 200px; } .scroll { overflow-x: auto; } .u { overflow-wrap: anywhere; }
</style>
