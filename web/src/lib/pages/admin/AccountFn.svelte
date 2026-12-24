<script>
	// One change for one account: /account-fn/<fn> chooses the account, ?id=<account> shows the form.
	import { UserCog } from '@lucide/svelte';
	import { page } from '$app/state';
	import { api } from '$lib/api.js';
	import { u, goto } from '$lib/nav.js';
	import { allAccounts, allDomains } from '$lib/accounts.js';
	import { session } from '$lib/stores.js';
	import { waitJob } from '$lib/jobs.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, errText, warnText } from '$lib/util.js';
	import { fromApi, toApi } from '$lib/limits.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import AccountPicker from '$lib/components/AccountPicker.svelte';
	import PasswordBox from '$lib/components/PasswordBox.svelte';
	import NotFound from '$lib/pages/NotFound.svelte';
	import { onDestroy } from 'svelte';
	let { params } = $props();
	// fn -> [title, button of the first step]
	const FN = {
		ip: ['change_ip', 'change'], bandwidth: ['limit_bandwidth', 'limit'], suspension: ['manage_suspension', 'continue'], demo: ['manage_demo', 'modify'],
		quota: ['quota_modification', 'modify'], rearrange: ['rearrange_account', 'rearrange'], package: ['upgrade_account', 'modify'], password: ['change_password', '']
	};
	let fn = $derived(FN[params.fn]);
	let id = $derived(page.url.searchParams.get('id') ?? '');
	let isAdmin = $derived($session?.user?.role === 'admin');
	const MB = 1048576;
	let alive = true;
	onDestroy(() => (alive = false));

	let accounts = $state(null);
	let sel = $state('');
	let one = $derived((accounts ?? []).find((a) => String(a.id) === id));
	let who = $derived(one ? `${one.username} (${one.primary_domain})` : '');
	let busy = $state('');
	let msg = $state(null); // { ok, text, warn }
	const load = async () => { try { accounts = (await allAccounts()).filter((a) => a.system_user); } catch (e) { showErr(e); } };
	load();
	const open = (to) => { msg = null; goto('/account-fn/' + params.fn + (to ? '?id=' + to : '')); };
	async function run(key, job, text) {
		if (busy) return;
		busy = key; msg = null;
		try { const r = await job(); msg = { ok: true, text, warn: (r?.warnings ?? []).map(warnText) }; await load(); } catch (e) { msg = { ok: false, text: errText(e), warn: [] }; }
		busy = '';
	}
	const mod = (a, body) => api.put('/admin/accounts/' + a.id + '/modify', body);

	// what the second step of a function shows
	let lims = $state({}); // quota and bandwidth: account id -> { unl, n }
	let used = $state(0), pkgs = $state([]), pkg = $state(''), addrs = $state([]), ip = $state(''), names = $state([]), parts = $state([]), part = $state('');
	let reason = $state(''), lock = $state(false), pw = $state(''), again = $state('');
	let rows = $derived(params.fn === 'quota' && id === 'all' ? (accounts ?? []) : one ? [one] : []);
	let noQuota = $derived(parts.length > 0 && rows.some((a) => parts.find((p) => p.path === a.partition)?.quota === false));
	let current = $derived(pkgs.find((p) => p.id === one?.package_id));
	$effect(() => {
		for (const a of rows) lims[a.id] ??= fromApi(params.fn === 'quota' ? a.quota_mb : a.bandwidth_mb, 250);
	});
	let ready = '';
	$effect(() => {
		if (!one || ready === params.fn + id) return;
		ready = params.fn + id;
		const a = one;
		const want = {
			package: async () => { pkgs = await api.get('/admin/packages'); pkg = String(a.package_id ?? pkgs[0]?.id ?? ''); },
			bandwidth: async () => {
				const r = await api.get('/admin/bandwidth');
				used = (r.accounts.find((x) => x.id === a.id)?.ftp_bytes ?? 0) + r.domains.filter((d) => d.user === a.username).reduce((n, d) => n + d.bytes, 0);
			},
			ip: async () => {
				const [r, d] = await Promise.all([api.get('/admin/ips'), allDomains('q=' + encodeURIComponent(a.username))]);
				names = d.filter((x) => x.user_id === a.id).map((x) => x.name);
				const taken = r.assignments.filter((x) => x.user_id !== a.id).map((x) => x.ip);
				addrs = [{ ip: '', text: r.server_ip + ' (' + $t('fn.main_shared') + ')' }, ...r.interfaces.filter((i) => i.name !== 'lo').flatMap((i) => i.addrs.map((x) => x.ip))
					.filter((x) => !x.includes(':') && x !== r.server_ip && !taken.includes(x)).map((x) => ({ ip: x, text: x }))];
				ip = a.dedicated_ip ? a.ip : '';
			}
		};
		want[params.fn]?.().catch(showErr);
	});
	let asked = false;
	$effect(() => {
		if (!isAdmin || asked || (params.fn !== 'rearrange' && params.fn !== 'quota')) return;
		asked = true;
		api.get('/admin/partitions').then((r) => (parts = r.partitions ?? [])).catch(() => {});
	});
	let others = $derived(parts.filter((p) => p.path !== one?.partition));
	$effect(() => { if (!others.some((p) => p.path === part)) part = others[0]?.path ?? ''; });

	const saveLimit = (a) => run(a.id, () => mod(a, { limits: { [params.fn === 'quota' ? 'disk_mb' : 'bandwidth_mb']: toApi(lims[a.id]) } }), $t('fn.saved_for', { who: a.username }));
	async function move() {
		await run('x', async () => {
			const r = await api.post('/admin/accounts/' + one.id + '/move', { partition: part });
			const j = await waitJob(r.job_id ?? r.job, { alive: () => alive });
			if (j?.status === 'failed') throw { code: String(j.error || 'internal_error').split(':')[0].trim() };
			return j?.result;
		}, $t('fn.moved', { who, to: part }));
	}
	function password(e) {
		e.preventDefault();
		const a = accounts.find((x) => String(x.id) === sel);
		if (!a || pw !== again) return;
		run('x', () => api.post('/admin/accounts/' + a.id + '/password', { password: pw }), $t('fn.pw_changed', { who: a.username })).then(() => { if (msg?.ok) pw = again = ''; });
	}
</script>

{#snippet limit(a)}
	<div class="lim"><label><input type="radio" name={'l' + a.id} value={false} bind:group={lims[a.id].unl} aria-label={$t('limits.set_named', { name: a.username })} /> <input type="number" min="1" step="1" bind:value={lims[a.id].n} onfocus={() => (lims[a.id].unl = false)} aria-label={a.username + ' MB'} /> MB</label>
		<label><input type="radio" name={'l' + a.id} value={true} bind:group={lims[a.id].unl} /> {$t('common.unlimited')}</label></div>
{/snippet}
{#snippet back()}<button type="button" class="linkbtn" onclick={() => open('')}>{$t('fn.back')}</button>{/snippet}

{#if !fn}<NotFound />{:else}
	<PageHead title={$t('tools.' + fn[0])} icon={UserCog} />
	<div class="cl">
		{#if msg}<div class="callout" class:good={msg.ok} role="status">{msg.text}{#each msg.warn as w}<br />{w}{/each}</div>{/if}
		{#if !accounts}<p class="muted">{$t('common.loading')}</p>
		{:else if params.fn === 'password'}
			<form onsubmit={password}>
				<AccountPicker {accounts} bind:value={sel} />
				<div class="pw"><PasswordBox bind:value={pw} id="fn-pw" label={$t('security.new_password')} />
					<label for="fn-pw2">{$t('common.password_again')}</label><input id="fn-pw2" type="password" bind:value={again} required autocomplete="new-password" />
					{#if again && again !== pw}<small class="field-err">{$t('newacc.no_match')}</small>{/if}
					<p class="muted small">{$t('adminx.password_hint')}</p></div>
				<button class="btn primary" disabled={!sel || !pw || pw !== again || !!busy} aria-busy={!!busy}>{$t('fn.change_password')}</button>
			</form>
		{:else if !id}
			{#if params.fn === 'package' || params.fn === 'ip'}<div class="callout info">{$t('fn.ip_note')}</div>{/if}
			{#if params.fn === 'demo'}<p>{$t('fn.demo_desc')}</p>{/if}
			{#if params.fn === 'quota'}<p><button type="button" class="linkbtn" onclick={() => open('all')}>{$t('fn.show_all')}</button></p>{/if}
			<form onsubmit={(e) => { e.preventDefault(); open(sel); }}>
				<AccountPicker {accounts} bind:value={sel} />
				<button class="btn primary go" disabled={!sel}>{$t('fn.b_' + fn[1])}</button>
			</form>
		{:else if !rows.length}<p>{$t('errors.not_found')}</p>{@render back()}
		{:else if params.fn === 'quota' || params.fn === 'bandwidth'}
			{#if noQuota}<div class="callout">{$t('fn.quota_off')}</div>{/if}
			{#if params.fn === 'bandwidth'}<p><i>{$t('fn.bw_note')}</i></p>{/if}
			<div class="tw"><table class="ct">
				<thead><tr><th>{$t('shellx.user')}</th><th>{$t(params.fn === 'quota' ? 'fn.space_used' : 'fn.bw_used')}</th><th>{$t(params.fn === 'quota' ? 'fn.quota' : 'tools.limit_bandwidth')}</th></tr></thead>
				<tbody>{#each rows as a (a.id)}<tr><td>{a.primary_domain} [{a.username}]</td><td class="r">{params.fn === 'bandwidth' ? $fmt.bytes(used) : a.disk_bytes >= 0 ? $fmt.bytes(a.disk_bytes) : '—'}</td>
					<td>{#if lims[a.id]}<form onsubmit={(e) => { e.preventDefault(); saveLimit(a); }}>{@render limit(a)}<button class="btn primary sm" disabled={!!busy} aria-busy={busy === a.id}>{$t('common.save')}</button></form>{/if}</td></tr>{/each}</tbody>
				{#if params.fn === 'quota'}<tfoot><tr><th>{$t('fn.total_used')}</th><th class="r">{$fmt.bytes(rows.reduce((n, a) => n + Math.max(0, a.disk_bytes), 0))}</th><td></td></tr></tfoot>{/if}
			</table></div>
			<p class="end">{@render back()}</p>
		{:else if params.fn === 'suspension'}
			<div class="callout info">{$t('fn.mail_kept')}</div>
			<dl><dt>{$t('shellx.user')}</dt><dd>{one.username}</dd><dt>{$t('domains.domain')}</dt><dd>{one.primary_domain}</dd></dl>
			{#if one.status === 'suspended'}
				<dl><dt>{$t('acc.reason')}</dt><dd>{one.suspend_reason || '—'}</dd><dt>{$t('fn.date_suspended')}</dt><dd>{one.suspended_at ? $fmt.date(one.suspended_at) : '—'}</dd></dl>
				{#if one.suspend_locked}<p>{$t('fn.is_locked')}</p>{/if}
				<button class="btn primary" disabled={!!busy || (one.suspend_locked && !isAdmin)} aria-busy={!!busy} onclick={() => run('x', () => api.post('/admin/accounts/' + one.id + '/unsuspend'), $t('fn.unsuspended', { who }))}>{$t('fn.unsuspend')}</button> {@render back()}
			{:else}
				<form onsubmit={(e) => { e.preventDefault(); run('x', () => api.post('/admin/accounts/' + one.id + '/suspend', { reason: reason.trim(), lock }), $t('fn.suspended_ok', { who })); }}>
					<label for="fn-why"><b>{$t('fn.why')}</b><span class="req">*</span></label><input id="fn-why" class="mid" bind:value={reason} maxlength="200" required />
					{#if isAdmin}<label class="chk"><input type="checkbox" bind:checked={lock} /> <b>{$t('fn.lock')}</b></label>{/if}
					<button class="btn primary" disabled={!!busy} aria-busy={!!busy}>{$t('fn.suspend')}</button> {@render back()}
				</form>
			{/if}
		{:else if params.fn === 'demo'}
			<p>{$t(one.demo ? 'fn.demo_on' : 'fn.demo_off', { who })}</p>
			<button class="btn primary" disabled={!!busy} aria-busy={!!busy} onclick={() => run('x', () => api.put('/admin/accounts/' + one.id + '/flags', { demo: !one.demo }), $t('fn.saved_for', { who: one.username }))}>{$t(one.demo ? 'sys.disable' : 'sys.enable')}</button> {@render back()}
		{:else if params.fn === 'package'}
			<form onsubmit={(e) => { e.preventDefault(); run('x', () => mod(one, { package_id: Number(pkg) }), $t('fn.pkg_done', { who, name: pkgs.find((p) => String(p.id) === pkg)?.name })); }}>
				<p>{$t('fn.pkg_for', { who: one.username })}</p>
				<dl><dt>{$t('fn.pkg_now')}</dt><dd>{current?.name ?? one.package_name ?? '—'}</dd></dl>
				<label for="fn-pkg"><b>{$t('fn.pkg_list')}</b></label><select id="fn-pkg" class="mid" bind:value={pkg} required>{#each pkgs as p}<option value={String(p.id)}>{p.name}</option>{/each}</select>
				<button class="btn primary" disabled={!!busy || !pkg} aria-busy={!!busy}>{$t('fn.b_upgrade')}</button> {@render back()}
			</form>
		{:else if params.fn === 'ip'}
			<form onsubmit={(e) => { e.preventDefault(); run('x', () => api.put('/admin/accounts/' + one.id + '/ip', { ip }), $t('fn.ip_done', { who })); }}>
				<p>{$t('fn.ip_for', { who })}</p>
				<dl><dt>{$t('fn.ip_now')}</dt><dd>{one.ip} ({$t(one.dedicated_ip ? 'fn.dedicated' : 'fn.shared')})</dd><dt>{$t('fn.ip_names')}</dt>{#each names as n}<dd>{n}</dd>{/each}</dl>
				<label for="fn-ip"><b>{$t('fn.new_ip')}</b></label><select id="fn-ip" class="mid" bind:value={ip}>{#each addrs as a}<option value={a.ip}>{a.text}</option>{/each}</select>
				<div class="callout">{$t('fn.ip_warn')}</div>
				<button class="btn primary" disabled={!!busy || !addrs.length} aria-busy={!!busy}>{$t('fn.b_change')}</button> {@render back()}
			</form>
		{:else if params.fn === 'rearrange'}
			<dl class="row"><dt>{$t('acc.username')}</dt><dd>{one.username}</dd><dt>{$t('adminx.primary_domain')}</dt><dd>{one.primary_domain}</dd><dt>{$t('fn.home_now')}</dt><dd>{one.home}</dd><dt>{$t('fn.partition')}</dt><dd>{one.partition}</dd>
				<dt>{$t('fn.space_used')}</dt><dd>{one.disk_bytes >= 0 ? $fmt.bytes(one.disk_bytes) : '—'}</dd></dl>
			{#if others.length}
				<label for="fn-part"><b>{$t('fn.new_partition')}</b></label><select id="fn-part" class="mid" bind:value={part}>{#each others as p}<option value={p.path}>{p.path} ({$t('fn.free', { n: $fmt.bytes(p.free_bytes) })})</option>{/each}</select>
				<p class="muted">{$t('fn.move_note')}</p>
				<button class="btn primary" disabled={!!busy || !part} aria-busy={!!busy} onclick={move}>{busy ? $t('sys.working') : $t('fn.b_rearrange')}</button> {@render back()}
			{:else}<p>{$t('fn.one_partition')}</p>{@render back()}{/if}
		{/if}
	</div>
{/if}

<style>
	.btn.go { margin-top: 34px; }
	.pw { max-width: 350px; margin-top: 26px; }
	.pw label { display: block; font-weight: 600; margin: 14px 0 5px; }
	.pw input { width: 100%; height: 34px; }
	form > .btn:not(.go) { margin-top: 6px; }
	dl { margin: 0 0 14px; }
	dt { font-weight: 700; margin-top: 12px; }
	dd { margin: 4px 0 0; }
	dl.row { display: grid; grid-template-columns: max-content 1fr; gap: 8px 24px; }
	dl.row dt, dl.row dd { margin: 0; }
	.mid { display: block; width: 366px; max-width: 100%; height: 34px; margin-bottom: 16px; }
	.chk { display: flex !important; gap: 8px; align-items: center; margin-bottom: 18px !important; }
	.req { color: var(--red-text); }
	.r { text-align: right; }
	.lim { display: grid; gap: 7px; margin-bottom: 8px; }
	.lim label { display: flex; gap: 8px; align-items: center; margin: 0; }
	.lim input[type='number'] { width: 100px; height: 26px; text-align: right; }
	.end { margin-top: 18px !important; }
	.ct { width: auto; min-width: 460px; }
	.linkbtn { margin-left: 8px; }
</style>
