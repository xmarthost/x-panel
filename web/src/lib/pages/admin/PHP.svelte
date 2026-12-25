<script>
	import { Code2, Download, Trash2, Loader2, Wrench } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { u } from '$lib/nav.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok, ask, showWarnings } from '$lib/util.js';
	import { allDomains } from '$lib/accounts.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import Modal from '$lib/components/Modal.svelte';
	import SortTh from '$lib/components/SortTh.svelte';
	import ListBar from '$lib/components/ListBar.svelte';
	import { TableState } from '$lib/table.svelte.js';
	import { phpLabel, phpInstalled } from '$lib/php.js';
	let tab = $state('system');
	let data = $state(null);
	let busy = $state('');
	let def = $state('');
	async function load() { try { data = await api.get('/admin/php'); def = data.default; } catch (e) { showErr(e); } }
	load();
	async function act(v, a) {
		if (a === 'remove' && !ask('aphp.confirm_remove', { v })) return;
		busy = v;
		try { await api.post(`/admin/php/${v}/${a}`); ok(a === 'install' ? 'aphp.installed' : 'aphp.removed', { v }); load(); } catch (e) { showErr(e); }
		busy = '';
	}
	async function setDefault() { try { const r = await api.put('/admin/settings', { default_php: def }); ok('common.saved'); showWarnings(r); load(); } catch (e) { showErr(e); def = data.default; } }

	// ---- PHP Handlers (EasyApache 4)
	const ea4 = $derived(!!data?.versions.some((v) => v.name));
	const label = (v) => phpLabel(v, data?.versions);
	const HANDLER = { none: 'none', lsapi: 'lsapi', cgi: 'cgi', suphp: 'suphp' };
	async function setHandler(v, e) {
		const h = e.currentTarget.value;
		busy = v.version;
		try { await api.put(`/admin/php/${v.version}/handler`, { handler: h }); ok('aphp.handler_set', { v: label(v.version), h: HANDLER[h] ?? h }); } catch (x) { showErr(x); }
		await load();
		busy = '';
	}
	const hasFpm = (d) => data.versions.find((v) => v.version === (d.php_version || data.default))?.fpm ?? true;

	// ---- User Domain Settings
	let doms = $state(null);
	let q = $state('');
	let sel = $state([]);
	let bulk = $state('');
	let installed = $derived(phpInstalled(data?.versions).map((v) => v.version));
	const loadDoms = () => allDomains('kind=main,addon,sub').then((d) => (doms = d.filter((x) => x.kind !== 'alias' && x.docroot))).catch(showErr);
	function show(x) { tab = x; if (x === 'domains' && !doms) loadDoms(); }
	let shown = $derived((doms ?? []).filter((d) => (d.name + ' ' + d.username).toLowerCase().includes(q.trim().toLowerCase())));
	const tbl = new TableState(() => shown, { key: 'name', size: 20 });
	$effect(() => { q; tbl.reset(); });
	let all = $derived(tbl.page.length > 0 && tbl.page.every((d) => sel.includes(d.id)));
	async function put(list, v) {
		busy = 'dom';
		let n = 0;
		try { for (const d of list) { await api.put('/admin/as/' + d.user_id + '/user/domains/' + d.id, { php_version: v }); n++; } } catch (e) { showErr(e); }
		if (n) ok('php.changed_n', { n });
		busy = ''; sel = []; bulk = ''; loadDoms();
	}
	const picked = () => doms.filter((d) => sel.includes(d.id));
	let fpm = $state(null);
	let fpmOpen = $state(false);
	async function openFpm(d) {
		const v = d.php_version || data.default;
		try { fpm = { d, v, ...(await api.get(`/admin/accounts/${d.user_id}/php-fpm/${v}`)) }; fpmOpen = true; } catch (e) { showErr(e); }
	}
	async function saveFpm(e) {
		e.preventDefault();
		try { await api.put(`/admin/accounts/${fpm.d.user_id}/php-fpm/${fpm.v}`, { max_children: fpm.max_children || 0, idle_timeout: fpm.idle_timeout || 0, max_requests: fpm.max_requests || 0 }); ok('common.saved'); fpmOpen = false; } catch (err) { showErr(err); }
	}
</script>

<PageHead title={$t('tools.php_versions')} icon={Code2} />
<div class="mt" role="tablist">{#each ['system', 'domains'] as x}<button role="tab" aria-selected={tab === x} onclick={() => show(x)}>{$t('aphp.tab_' + x)}</button>{/each}</div>
{#if data && tab === 'system'}
	<div class="sys">
		<div class="line"><h2><label for="def">{$t('php.version')}</label></h2><select id="def" bind:value={def} onchange={setDefault}>{#each installed as v}<option value={v}>{label(v)}</option>{/each}</select></div>
		<p class="muted small">{$t('aphp.default_help')}</p>
	</div>
	<div class="sys">
		<div class="line"><h2>PHP-FPM</h2>{#if data.versions.find((v) => v.version === data.default)?.fpm ?? true}<span class="badge green">{$t('ini.enabled')}</span>{:else}<span class="badge">{$t('aphp.unavailable')}</span>{/if}</div>
		<p class="muted small">{$t('aphp.fpm_help')}</p>
	</div>
	{#if ea4}
	<h2 class="hh">{$t('aphp.handlers')}</h2>
	<div class="tw sys0 ht"><table class="lt">
		<thead><tr><th>{$t('php.version')}</th><th>{$t('aphp.php_handler')}</th></tr></thead>
		<tbody>{#each phpInstalled(data.versions) as v (v.version)}<tr>
			<td>{label(v.version)}</td>
			<td><select value={v.handler} disabled={!!busy || !v.handlers?.length} aria-label={$t('aphp.php_handler') + ' ' + label(v.version)} onchange={(e) => setHandler(v, e)}>{#each v.handlers ?? [] as h}<option value={h}>{HANDLER[h] ?? h}</option>{/each}</select></td></tr>{/each}</tbody>
	</table></div>
	<p class="muted small">{$t('aphp.handlers_help')}</p>
	<p class="muted small">{$t('aphp.note')} <a href={u('/easyapache')}>{$t('tools.easyapache')}</a></p>
	{:else}
	<div class="tw sys0"><table class="lt">
		<thead><tr><th>{$t('php.version')}</th><th>{$t('aphp.handler')}</th><th>{$t('svc.status')}</th><th>{$t('aphp.sites')}</th><th><span class="sr-only">{$t('common.actions')}</span></th></tr></thead>
		<tbody>{#each data.versions as v}<tr>
			<td>PHP {v.version} {#if v.default}<span class="badge teal">{$t('aphp.distro_default')}</span>{/if}</td>
			<td>{v.installed ? 'PHP-FPM' : '—'}</td>
			<td>{#if v.installed}<span class="badge {v.running ? 'green' : 'amber'}">{v.running ? $t('svc.running') : $t('aphp.installed_state')}</span>{:else}<span class="badge">{$t('aphp.not_installed')}</span>{/if}</td>
			<td>{data.usage[v.version] ?? 0}</td>
			<td class="right">{#if busy === v.version}<Loader2 size={16} class="spin" aria-label={$t('common.loading')} />
				{:else if v.installed}<button class="btn sm danger" disabled={!!busy || v.default} onclick={() => act(v.version, 'remove')} aria-label={$t('aphp.remove') + ' PHP ' + v.version}><Trash2 size={13} /> {$t('aphp.remove')}</button>
				{:else}<button class="btn sm outline" disabled={!!busy} onclick={() => act(v.version, 'install')} aria-label={$t('aphp.install') + ' PHP ' + v.version}><Download size={13} /> {$t('aphp.install')}</button>{/if}</td></tr>{/each}</tbody>
	</table></div>
	<p class="muted small">{$t('aphp.note')} <a href={u('/easyapache')}>{$t('tools.easyapache')}</a></p>
	{/if}
{:else if tab === 'domains'}
	<ListBar {tbl} bind:search={q} onreload={loadDoms} label={$t('aphp.search')} />
	<div class="acts">
		<select bind:value={bulk} disabled={!sel.length || !!busy} aria-label={$t('aphp.set_version')} onchange={() => bulk && put(picked(), bulk)}><option value="">{$t('aphp.set_version')}</option>{#each installed as v}<option value={v}>{label(v)}</option>{/each}</select>
		<button class="btn" disabled={!sel.length || !!busy} onclick={() => put(picked(), '')}>{$t('aphp.set_inherit')}</button>
	</div>
	<div class="tw"><table class="lt">
		<thead><tr><th style="width:36px"><input type="checkbox" checked={all} aria-label={$t('fm.select_all')} onchange={() => (sel = all ? [] : tbl.page.map((d) => d.id))} /></th><SortTh {tbl} key="name" label={$t('domains.domain')} /><SortTh {tbl} key="username" label={$t('aphp.account')} /><SortTh {tbl} key="php_version" label={$t('php.version')} /><th>PHP-FPM</th><th></th></tr></thead>
		<tbody>{#each tbl.page as d (d.id)}<tr>
			<td><input type="checkbox" value={d.id} bind:group={sel} aria-label={d.name} /></td><td>{d.name}</td><td>{d.username}</td>
			<td class="ver"><select value={d.php_version || data.default} disabled={!!busy} aria-label={$t('php.version') + ' ' + d.name} onchange={(e) => put([d], e.currentTarget.value)}>{#each installed as v}<option value={v}>{label(v)}</option>{/each}</select>
				<label class="small"><input type="checkbox" checked={!d.php_version} disabled={!!busy} onchange={(e) => put([d], e.currentTarget.checked ? '' : data.default)} /> {$t('aphp.inherit')}</label></td>
			<td>{#if hasFpm(d)}<span class="badge green">{$t('ini.enabled')}</span>{:else}<span class="badge">{$t('aphp.unavailable')}</span>{/if}</td>
			<td class="right">{#if hasFpm(d)}<button class="btn sm outline" onclick={() => openFpm(d)}><Wrench size={12} /> {$t('aphp.fpm_settings')}</button>{/if}</td></tr>
		{:else}<tr><td colspan="6" class="empty">{$t(doms ? 'common.none' : 'common.loading')}</td></tr>{/each}</tbody>
	</table></div>
{/if}

<Modal bind:open={fpmOpen} title={fpm ? $t('aphp.fpm_settings') + ': ' + fpm.d.username + ' · ' + label(fpm.v) : ''}>
	{#if fpm}<form id="fpm" onsubmit={saveFpm}>
		<p class="small muted">{$t('aphp.fpm_scope')}</p>
		<label class="field"><span>{$t('aphp.fpm_max_requests')}</span><input type="number" min="0" max="100000" bind:value={fpm.max_requests} /></label>
		<label class="field"><span>{$t('aphp.fpm_idle')}</span><input type="number" min="0" max="3600" bind:value={fpm.idle_timeout} /></label>
		<label class="field"><span>{$t('aphp.fpm_children')}</span><input type="number" min="0" max="200" bind:value={fpm.max_children} /></label>
	</form>{/if}
	{#snippet footer()}<button class="btn" onclick={() => (fpmOpen = false)}>{$t('common.cancel')}</button><button class="btn primary" form="fpm">{$t('common.save')}</button>{/snippet}
</Modal>

<style>
	.mt { display: flex; border-bottom: 1px solid var(--border-strong); margin: 6px 0 20px; }
	.mt button { padding: 9px 16px; margin-bottom: -1px; border: 1px solid transparent; border-radius: 4px 4px 0 0; background: none; font: inherit; color: var(--link); cursor: pointer; }
	.mt button[aria-selected='true'] { background: var(--card); border-color: var(--border-strong); border-bottom-color: var(--card); color: var(--text); }
	.sys { max-width: 860px; padding: 16px 20px; background: var(--card); border: 1px solid var(--border-strong); }
	.sys + .sys { border-top: 0; }
	.sys p { margin: 8px 0 0; }
	.sys0 { max-width: 860px; margin-top: 20px; }
	.line { display: flex; align-items: center; gap: 20px; }
	.line h2 { min-width: 140px; margin: 0; font-weight: 400; }
	.line select { width: 220px; }
	.hh { max-width: 860px; margin: 24px 0 0; padding-bottom: 8px; border-bottom: 1px solid var(--border); font-weight: 400; }
	.ht { margin-top: 12px; }
	.ht td:last-child, .ht th:last-child { width: 40%; }
	.ht select { width: 190px; }
	.acts { display: flex; align-items: center; gap: 8px; margin-bottom: 10px; }
	.acts select { width: 200px; }
	.ver { white-space: nowrap; }
	.ver select { width: 190px; margin-right: 8px; }
</style>
