<script>
	// Service Configuration: the web servers, FTP, mailboxes, the panel's own ports and the log files.
	import { Settings2 } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import SettingsForm from '$lib/components/SettingsForm.svelte';
	import PlainSettings from '$lib/components/PlainSettings.svelte';
	let { params } = $props();
	const page = $derived(params.page);
	const WEB = ['web', 'web_index', 'includes', 'web_ips', 'web_memory', 'web_logs'];
	const TOOL = { logs: 'log_rotation', webdisk: 'webdisk_config', webservices: 'webservices_config', ftp: 'ftp_config', mailbox: 'mailserver_config' };
	const LOGS = ['wl_access', 'wl_error', 'wl_apache_error'], SITE = { wl_access: 'access', wl_error: 'error', wl_apache_error: 'apache_error' };
	let d = $state(null), busy = $state(''), sel = $state([]), list = $state([]), add = $state(''), off = $state([]), inc = $state({}), ver = $state({}), extra = $state({});
	const val = (k) => d.settings.find((x) => x.key === k)?.value ?? '';
	const set = (k) => val(k).split('\n').filter(Boolean);
	function take(r) {
		d = r;
		if (page === 'web_index') { list = set('wi_index'); sel = []; }
		if (page === 'web_ips') off = set('wr_reserved');
		if (page === 'logs') { off = set('lr_skip'); extra = { lr_size: +val('lr_size'), lr_keep: +val('lr_keep') }; }
		if (page === 'web_logs') { off = LOGS.filter((k) => val(k) === '0'); extra = { wl_days: +val('wl_days') }; }
		if (page === 'includes') inc = { ...r.files };
	}
	$effect(() => { d = null; api.get(page === 'includes' ? '/admin/apache-includes' : '/admin/service-config/' + page).then(take).catch(showErr); });
	async function send(values) { const r = await api.put('/admin/service-config/' + page, { values }); d = { ...d, ...r }; return r.settings; }
	async function put(values) {
		if (busy) return;
		busy = '1';
		try { take(await api.put('/admin/service-config/' + page, { values })); ok('tw.saved'); } catch (e) { showErr(e); }
		busy = '';
	}
	async function putInclude(name) {
		busy = name;
		try { const r = await api.put('/admin/apache-includes', { name, text: inc[name] ?? '' }); inc[name] = r.files[name] ?? ''; ok('tw.saved'); } catch (e) { showErr(e); }
		busy = '';
	}
	function move(by) {
		const a = [...list];
		for (const x of by < 0 ? a.filter((y) => sel.includes(y)) : a.filter((y) => sel.includes(y)).reverse()) {
			const i = a.indexOf(x), j = i + by;
			if (j < 0 || j >= a.length || sel.includes(a[j])) continue;
			[a[i], a[j]] = [a[j], a[i]];
		}
		list = a;
	}
	function addName() { const x = add.trim(); if (x && !list.includes(x)) list = [...list, x]; add = ''; }
	const flip = (k) => (off = off.includes(k) ? off.filter((x) => x !== k) : [...off, k]);
	const group = $derived({ href: '/group/service_config', text: $t('groups.service_config') });
	const title = $derived(WEB.includes(page) ? $t('svx.t_' + page) : $t('tools.' + (TOOL[page] ?? 'apache_config')));
	const crumbs = $derived({ label: $t('shell.breadcrumbs'), items: [{ href: '/', text: $t('nav.home') }, group, ...(WEB.includes(page) ? [{ href: '/apache-config', text: $t('tools.apache_config') }] : [])] });
</script>

<PageHead {title} icon={Settings2} {crumbs} />
{#if d}
	{#if page === 'web'}
		<SettingsForm settings={d.settings} save={send} label={title} tabs={false} />
	{:else if page === 'web_index'}
		<p>{$t('svx.index_text')}</p>
		<div class="ix">
			<select multiple size="12" bind:value={sel} aria-label={title}>{#each list as x (x)}<option value={x}>{x}</option>{/each}</select>
			<div class="ib">
				<button type="button" class="btn" disabled={!sel.length} onclick={() => move(-1)}>{$t('svx.up')}</button>
				<form onsubmit={(e) => { e.preventDefault(); addName(); }}><input bind:value={add} maxlength="100" placeholder="index.php" aria-label={$t('svx.file')} /> <button class="btn">{$t('mcf.add')}</button></form>
				<button type="button" class="btn" disabled={!sel.length || sel.length === list.length} onclick={() => { list = list.filter((x) => !sel.includes(x)); sel = []; }}>{$t('svx.remove')}</button>
				<button type="button" class="btn" disabled={!sel.length} onclick={() => move(1)}>{$t('svx.down')}</button>
			</div>
		</div>
		<button class="btn primary" disabled={!!busy} aria-busy={!!busy} onclick={() => put({ wi_index: list.join('\n') })}>{$t('common.save')}</button>
	{:else if page === 'web_ips'}
		<p>{$t('svx.ips_text')}</p>
		<table class="lt nar"><thead><tr><th>{$t('grl.ip')}</th><th>{$t('svx.used_by')}</th><th>{$t('svx.reserved')}</th></tr></thead><tbody>
			{#each d.ips as x (x.ip)}<tr><td>{x.ip}{#if x.main} <span class="muted">({$t('svx.main_ip')})</span>{/if}{#if !x.present} <span class="muted">({$t('svx.gone')})</span>{/if}</td><td>{$t('svx.accounts_n', { n: $fmt.num(x.accounts ?? 0) })}</td><td><input type="checkbox" checked={off.includes(x.ip)} disabled={x.main || x.accounts > 0} aria-label={$t('svx.reserve_of', { ip: x.ip })} onchange={() => flip(x.ip)} /></td></tr>{/each}
		</tbody></table>
		<p><button class="btn primary" disabled={!!busy} aria-busy={!!busy} onclick={() => put({ wr_reserved: off.join('\n') })}>{$t('common.save')}</button></p>
	{:else if page === 'web_logs'}
		<p>{$t('svx.weblogs_text')}</p>
		{#each LOGS as k}<label class="ck"><input type="checkbox" checked={!off.includes(k)} onchange={() => flip(k)} /> {$t('svx.log_' + SITE[k])} <span class="muted">({$t(off.includes(k) ? 'svx.not_rotated' : 'svx.rotated')}, {$fmt.bytes(d.files.sites.find((x) => x.name === SITE[k])?.bytes ?? 0)})</span></label>{/each}
		<label class="nm">{$t('svx.keep_days')} <input type="number" min="1" max="3650" bind:value={extra.wl_days} /></label>
		<button class="btn primary" disabled={!!busy} aria-busy={!!busy} onclick={() => put({ ...Object.fromEntries(LOGS.map((k) => [k, off.includes(k) ? '0' : '1'])), wl_days: String(extra.wl_days) })}>{$t('common.save')}</button>
	{:else if page === 'logs'}
		<p>{$t('svx.logs_text', { mb: extra.lr_size })}</p>
		{#each d.files.panel as x (x.name)}<label class="ck"><input type="checkbox" checked={!off.includes(x.name)} onchange={() => flip(x.name)} /> <span class="mono">{x.name}</span> <span class="muted">({$t(off.includes(x.name) ? 'svx.not_rotated' : 'svx.rotated')}, {$fmt.bytes(x.bytes)})</span></label>
		{:else}<p class="muted">{$t('svx.no_logs')}</p>{/each}
		<label class="nm">{$t('tw.n_lr_size')} <input type="number" min="1" max="100000" bind:value={extra.lr_size} /> MB</label>
		<label class="nm">{$t('tw.n_lr_keep')} <input type="number" min="1" max="1000" bind:value={extra.lr_keep} /></label>
		<button class="btn primary" disabled={!!busy} aria-busy={!!busy} onclick={() => put({ lr_skip: off.join('\n'), lr_size: String(extra.lr_size), lr_keep: String(extra.lr_keep) })}>{$t('common.save')}</button>
	{:else if page === 'includes'}
		<p>{$t('svx.inc_text')}</p>
		<p><b>{$t('svx.inc_version')}</b> {d.version || '—'}<br /><b>{$t('svx.inc_dir')}</b> <span class="mono">{d.dir}</span></p>
		<p>{#each ['pre_main', 'pre_virtualhost', 'post_virtualhost'] as n, i}{i ? ' | ' : ''}<a href="#i-{n}" onclick={(e) => { e.preventDefault(); document.getElementById('i-' + n)?.scrollIntoView(); }}>{$t('svx.i_' + n)}</a>{/each}</p>
		{#each ['pre_main', 'pre_virtualhost', 'post_virtualhost'] as n (n)}
			{@const f = n + '_' + (ver[n] ?? 'global')}
			<div class="inc" id="i-{n}"><h2>{$t('svx.i_' + n)}</h2><p>{$t('svx.ih_' + n)}</p>
				<label for="v-{n}">{$t('svx.inc_for')}</label><select id="v-{n}" value={ver[n] ?? 'global'} onchange={(e) => (ver[n] = e.currentTarget.value)}><option value="global">{$t('svx.inc_all')}</option><option value="2">{d.version || '2.4'}</option></select>
				<p class="mono muted">{d.dir}/{f}.conf</p>
				<textarea rows="9" spellcheck="false" bind:value={inc[f]} aria-label={$t('svx.i_' + n)}></textarea>
				<button class="btn primary" disabled={!!busy} aria-busy={busy === f} onclick={() => putInclude(f)}>{$t('svx.update')}</button></div>
		{/each}
	{:else}
		<p>{$t('svx.x_' + page)}</p>
		<PlainSettings settings={d.settings} save={send} ciphers={d.ciphers} />
	{/if}
{:else}<p class="muted">{$t('common.loading')}</p>{/if}

<style>
	.ix { display: flex; gap: 16px; margin: 14px 0; flex-wrap: wrap; } .ix select { width: 340px; max-width: 100%; height: auto; } .ib { display: flex; flex-direction: column; gap: 8px; align-items: flex-start; } .ib form { display: flex; gap: 6px; }
	.nar { max-width: 760px; } .ck { display: block; margin: 0 0 9px; font-weight: 400; } .nm { display: block; margin: 14px 0; font-weight: 400; } .nm input { width: 110px; margin-left: 6px; }
	.inc { margin: 0 0 28px; padding-top: 10px; border-top: 1px solid var(--border); } .inc h2 { font-size: 18px; font-weight: 600; margin: 8px 0; } .inc p { margin: 4px 0; } .inc textarea { display: block; width: 100%; max-width: 900px; margin: 8px 0; font: 13px/18px monospace; }
</style>
