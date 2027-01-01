<script>
	// EasyApache 4: packages of Apache and PHP, profiles, a guided change with review and live log.
	import { onMount, onDestroy } from 'svelte';
	import { Feather, HelpCircle, Save, Search, ChevronDown, Info, Download, Upload, Share, List, X } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { u } from '$lib/nav.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import Modal from '$lib/components/Modal.svelte';
	import { phpOld, phpNum, phpPkg, isAlt } from '$lib/php.js';
	import Switch from '$lib/components/Switch.svelte';

	const KIND = { mpm: 'mpm', modules: 'module', php: 'php', extensions: 'ext', additional: 'extra' };
	const STEPS = ['mpm', 'modules', 'php', 'extensions', 'additional', 'review'];
	const old = phpOld;
	const short = (n) => n.replace(/^ea-apache24-/, '').replace(/^(ea|alt)-/, '');
	const verName = (v) => 'PHP ' + phpNum(v) + (isAlt(v) ? ' (alt)' : '');
	const verOf = (n) => { const m = n.match(/^(ea|alt)-php(\d)(\d+)(?:-|$)/); return m ? (m[1] === 'alt' ? 'alt-' : '') + m[2] + '.' + m[3] : ''; };
	let st = $state(null), pk = $state(null), view = $state('home'), step = $state('mpm'), sel = $state(new Set()), fit = $state(false), upgrade = $state(false), title = $state('');
	let viewing = $state(null), asked = $state(''), edit = $state(false);
	let q = $state(''), size = $state(10), pg = $state(0), vers = $state([]), plan = $state(null), planErr = $state(''), busy = $state(''), info = $state(''), tips = $state(false), help = $state(false), form = $state(null), up = $state(null), logEl = $state(), timer, alive = true;
	onDestroy(() => { alive = false; clearTimeout(timer); });

	const byName = $derived(new Map((pk ?? []).map((p) => [p.name, p])));
	const have = $derived((pk ?? []).filter((p) => p.installed)), updates = $derived((pk ?? []).filter((p) => p.update));
	const phpHave = $derived(have.filter((p) => p.kind === 'php').map((p) => p.php)), outdated = $derived(phpHave.filter(old));
	async function loadPk() { try { pk = (await api.get('/admin/easyapache/packages')).packages; } catch (e) { pk = []; showErr(e); } }
	async function load() {
		try { st = await api.get('/admin/easyapache'); } catch (e) { st = { enabled: false, profiles: [] }; return showErr(e); }
		if (!st.enabled) return;
		if (st.running) { view = 'run'; follow(); }
		loadPk();
	}
	onMount(load);

	// the packages of a list under headings: Apache, each PHP version, the rest
	function groups(list) {
		const g = {};
		for (const n of [...list].sort()) {
			const m = verOf(n), a = n.startsWith('ea-apache24');
			const k = m ? verName(m) : a ? 'Apache 2.4' : $t('ea.s_additional'), v = n.replace(/^(ea|alt)-(php\d+|apache24)-?/, '').replace(/^(ea|alt)-/, '');
			(g[k] ??= []); if (v) g[k].push(v);
		}
		return Object.entries(g).sort(([a], [b]) => (a[0] === 'A' ? -1 : b[0] === 'A' ? 1 : a.startsWith('PHP') === b.startsWith('PHP') ? a.localeCompare(b) : a.startsWith('PHP') ? -1 : 1));
	}
	// Extensions for a new version: what all installed versions have in common, and what most websites need.
	const USUAL = ['bcmath', 'calendar', 'curl', 'exif', 'fileinfo', 'ftp', 'gd', 'gettext', 'gmp', 'iconv', 'intl', 'mbstring', 'mysqlnd', 'opcache', 'pdo', 'posix', 'soap', 'sockets', 'sodium', 'xml', 'zip'];
	const USUAL_ALT = ['bcmath', 'dba', 'gd', 'imap', 'intl', 'ioncube-loader', 'mbstring', 'mysql-meta', 'mysqlnd', 'opcache', 'pdo', 'pear', 'pecl-ext', 'pgsql', 'process', 'soap', 'sodium', 'xml'];
	const BASE = /^(ea-php\d+-php-(cli|fpm|common)|alt-php\d+-(cli|common|php-fpm|fpm))$/;
	function extsFor(p) {
		const al = isAlt(p.php), end = al ? '-' : '-php-', usual = al ? USUAL_ALT : USUAL, pre = p.name + end, others = phpHave.filter((v) => v !== p.php && isAlt(v) === al).map((v) => phpPkg(v) + end);
		return pk.filter((x) => x.php === p.php && x.kind === 'ext' && x.name.startsWith(pre) && !BASE.test(x.name)).filter((x) => { const e = x.name.slice(pre.length); return usual.includes(e) || (others.length && others.every((o) => byName.get(o + e)?.installed)); });
	}
	function only(p) { const n = new Set(sel); for (const x of extsFor(p)) n.delete(x.name); sel = n; asked = ''; }
	function pickExt(x) { const n = new Set(sel); if (!n.delete(x.name)) n.add(x.name); sel = n; }

	const contains = (names) => [names.includes('ea-apache24') && 'Apache 2.4', ...names.filter((n) => /^(ea|alt)-php\d+$/.test(n)).sort((a, b) => (b[0] === 'e') - (a[0] === 'e') || a.localeCompare(b)).map(verOf).map((v) => verName(v) + (old(v) ? ` (${$t('ea.outdated')})` : ''))].filter(Boolean).join(', ');

	const key = (p) => (p.vendor ?? '') + '/' + p.id + p.custom;
	// packages of a profile that this server does not have
	const unsupported = (p) => (pk?.length ? [...p.pkgs.filter((n) => !byName.has(n)), ...(p.skipped ?? [])].sort() : []);

	// ---- change
	function start(names, name, isProfile) { sel = new Set(names); fit = isProfile; upgrade = false; title = name; view = 'edit'; go('mpm'); }
	const customize = () => start(have.map((p) => p.name), '', false);
	const fromProfile = (p) => start([...p.pkgs.filter((n) => byName.has(n)), ...have.filter((x) => x.kind === 'other').map((x) => x.name)], p.name, true);
	const change = () => ({
		install: [...sel].filter((n) => byName.has(n) && !byName.get(n).installed),
		remove: have.filter((p) => !sel.has(p.name) && p.kind !== 'other' && !p.needed).map((p) => p.name), upgrade, fit
	});
	function go(s) { step = s; asked = ''; q = ''; pg = 0; vers = [...new Set((pk ?? []).filter((p) => p.kind === 'ext' && sel.has(phpPkg(p.php))).map((p) => p.php))]; if (s === 'review') review(); }
	async function review() { plan = null; planErr = ''; try { plan = await api.post('/admin/easyapache/review', change()); } catch (e) { planErr = e.code || 'error'; showErr(e); } }
	function toggle(p) {
		const n = new Set(sel);
		if (n.has(p.name)) {
			n.delete(p.name);
			if (p.kind === 'php') { for (const x of pk) if (x.php === p.php) n.delete(x.name); if (asked === p.name) asked = ''; }
		} else {
			if (p.kind === 'mpm') for (const x of pk) if (x.kind === 'mpm') n.delete(x.name);
			n.add(p.name);
			if (p.kind === 'php') { // the box under the row asks whether the extensions stay selected
				for (const x of pk) if (x.php === p.php && x.kind === 'ext' && (BASE.test(x.name) || (p.installed && x.installed))) n.add(x.name);
				if (!p.installed) { for (const x of extsFor(p)) n.add(x.name); asked = p.name; edit = false; }
			}
		}
		sel = n;
	}
	const allVers = $derived([...new Set((pk ?? []).filter((p) => p.kind === 'php').map((p) => p.php))]);
	const rows = $derived((pk ?? []).filter((p) => p.kind === KIND[step] && (step !== 'extensions' || vers.includes(p.php)) && (!q.trim() || (p.name + ' ' + p.summary).toLowerCase().includes(q.trim().toLowerCase()))));
	const paged = $derived(['modules', 'php', 'extensions', 'additional'].includes(step)), pages = $derived(Math.max(1, Math.ceil(rows.length / size))), shown = $derived(paged ? rows.slice(pg * size, (pg + 1) * size) : rows);
	const label = (p) => sel.has(p.name) ? (p.installed ? 'ea.unaffected' : 'ea.will_install') : p.installed ? 'ea.will_remove' : '';
	const next = $derived(STEPS[STEPS.indexOf(step) + 1]);
	async function provision() {
		busy = 'go';
		try { await api.post('/admin/easyapache', change()); st = { ...st, log: '', result: '', running: true }; view = 'run'; follow(); } catch (e) { showErr(e); }
		busy = '';
	}
	async function follow() {
		try { st = await api.get('/admin/easyapache'); } catch { /* Apache or the agent is being restarted */ }
		if (logEl) logEl.scrollTop = logEl.scrollHeight;
		if (!alive) return;
		if (st.running) timer = setTimeout(follow, 1500); else loadPk();
	}
	async function update() { sel = new Set(have.map((p) => p.name)); fit = false; title = ''; upgrade = true; view = 'edit'; go('review'); }
	function done() { view = 'home'; load(); }

	// ---- profiles
	const slug = (s) => s.trim().toLowerCase().replace(/[^a-z0-9_-]+/g, '-').replace(/^-+|-+$/g, '').slice(0, 60);
	const saveForm = (names, where) => (form = { where, name: '', file: '', desc: '', tags: contains(names).replaceAll(` (${$t('ea.outdated')})`, ''), over: false, pkgs: names });
	async function put(profile, overwrite) { await api.put('/admin/easyapache/profiles', { profile, overwrite }); st = { ...st, profiles: (await api.get('/admin/easyapache')).profiles }; ok('ea.saved', { name: profile.name }); }
	async function save(e) {
		e.preventDefault(); busy = 'save';
		try { await put({ id: form.file || slug(form.name), name: form.name, desc: form.desc, version: '1.0', tags: form.tags.split(',').map((x) => x.trim()).filter(Boolean), pkgs: form.pkgs }, form.over); form = null; } catch (x) { showErr(x); }
		busy = '';
	}
	async function pick(e) {
		const f = e.target.files?.[0]; if (!f) return;
		try { const p = JSON.parse(await f.text()); if (!Array.isArray(p.pkgs)) throw 0; up = { ...up, p, file: up.file || slug(f.name.replace(/\.json$/i, '')) }; } catch { e.target.value = ''; showErr({ code: 'ea4_profile_invalid' }); }
	}
	async function upload(e) {
		e.preventDefault(); busy = 'up';
		try { const p = up.mode === 'url' ? await api.post('/admin/easyapache/profiles/fetch', { url: up.url }) : up.p; await put({ id: up.file || p.id, name: String(p.name || up.file), desc: String(p.desc ?? ''), version: String(p.version ?? ''), tags: (p.tags ?? []).map(String), pkgs: p.pkgs }, up.over); up = null; } catch (x) { showErr(x); }
		busy = '';
	}
	function download(p) {
		const a = document.createElement('a'); a.href = URL.createObjectURL(new Blob([JSON.stringify({ name: p.name, desc: p.desc, version: p.version, tags: p.tags, pkgs: p.pkgs }, null, 3) + '\n'], { type: 'application/json' }));
		a.download = (p.vendor ? p.vendor + '-' : '') + p.id + '.json'; a.click(); setTimeout(() => URL.revokeObjectURL(a.href), 1000);
	}
	async function del(p) { if (!ask('ea.delete_q', { name: p.name })) return; try { await api.del('/admin/easyapache/profiles/' + p.id); st = { ...st, profiles: st.profiles.filter((x) => x !== p) }; ok('ea.deleted', { name: p.name }); } catch (e) { showErr(e); } }
	const provisionProfile = (p) => { fromProfile(p); go('review'); };
</script>

{#snippet names(list)}<div class="cols">{#each list as n}<span>{short(n)}</span>{/each}</div>{/snippet}
{#snippet saver(where)}{#if form?.where === where}<form class="sv" onsubmit={save}>
	<label>{$t('ea.p_name')}<input bind:value={form.name} required maxlength="100" oninput={() => (form.file = slug(form.name))} /></label>
	<label>{$t('ea.p_file')}<span class="fx"><input bind:value={form.file} required pattern="[a-zA-Z0-9][a-zA-Z0-9_\-]*" maxlength="60" /> .json</span></label>
	<label>{$t('common.description')}<textarea rows="3" bind:value={form.desc} maxlength="1000"></textarea></label>
	<label>{$t('ea.p_tags')}<input bind:value={form.tags} /></label>
	<label class="ck"><input type="checkbox" bind:checked={form.over} /> {$t('ea.overwrite')}</label>
	<div class="bt"><button class="btn primary" aria-busy={busy === 'save'} disabled={!!busy}>{$t(where === 'cur' ? 'ea.convert' : 'common.save')}</button><button type="button" class="btn" onclick={() => (form = null)}>{$t('common.cancel')}</button></div>
</form>{/if}{/snippet}

{#snippet has(list, name, desc)}<p class="ct"><i>{$t('ea.contains')}</i> <b>{contains(list) || '—'}</b><button class="linkbtn" onclick={() => (viewing = { name, desc, pkgs: list })}><List size={14} /> {$t('ea.view_all')}</button></p>{/snippet}

<PageHead title={$t('tools.easyapache')} icon={Feather} />
<div class="ea">
{#if !st}<p aria-busy="true">{$t('common.loading')}</p>
{:else if !st.enabled}
	<div class="callout info"><p>{$t('ea.not_used')}</p><p><a href={u('/php')}>{$t('tools.php_versions')}</a> · <a href={u('/php-extensions')}>{$t('tools.php_extensions')}</a> · <a href={u('/update-packages/software')}>{$t('tools.server_software')}</a></p></div>
{:else}
	<div class="top">
		{#if view === 'home'}<button class="btn primary" disabled={!updates.length} aria-busy={!pk} onclick={update}>{#if !pk}{$t('common.loading')}{:else if updates.length}<span class="cnt">{$fmt.num(updates.length)}</span> {$t('ea.updates')}{:else}{$t('ea.uptodate')}{/if}</button>{/if}
		<div class="dd"><button class="btn" aria-expanded={help} onclick={() => (help = !help)}><HelpCircle size={14} /> {$t('ea.help')} <ChevronDown size={13} /></button>
			{#if help}<div class="menu"><b>{$t('ea.h_basics')}</b><p>{$t('ea.h_basics_t')}</p><b>{$t('ea.h_profile')}</b><p>{$t('ea.h_profile_t')}</p><b>{$t('ea.h_break')}</b><p>{$t('ea.h_break_t')}</p></div>{/if}</div>
		{#if view === 'edit'}<button class="btn" onclick={() => saveForm([...sel], 'top')}><Save size={14} /> {$t('ea.save_as')}</button>{/if}
	</div>

	{#if view === 'home'}
		<section class="now"><div class="pr"><div class="a"><h2>{$t('ea.current')}{#if outdated.length}<button class="tag or" aria-expanded={tips} onclick={() => (tips = !tips)}>{$t('ea.recommend', { n: $fmt.num(outdated.length) })}</button>{/if}</h2>
				{#if pk}{@render has(have.map((p) => p.name), $t('ea.cur_name'), $t('ea.cur_desc'))}{:else}<p aria-busy="true">{$t('common.loading')}</p>{/if}</div>
			<div class="b"><button class="btn primary" disabled={!pk?.length} onclick={customize}>{$t('ea.customize')}</button><button class="btn" disabled={!pk?.length} onclick={() => saveForm(have.map((p) => p.name), 'cur')}><Share size={14} /> {$t('ea.convert_to')}</button>{#if st.log}<div class="dl"><button class="linkbtn" onclick={() => (view = 'run')}>{$t('ea.last_log')}</button></div>{/if}</div></div>
			{@render saver('cur')}</section>
		{#if tips}<div class="tips"><button class="x" aria-label={$t('common.close')} onclick={() => (tips = false)}><X size={17} /></button>{#each outdated as v}<p><b>{verName(v)}</b><br />{$t('ea.tip_old', { v: phpNum(v) })}</p>{/each}<hr /><button class="btn" onclick={() => (tips = false)}>{$t('ea.hide_tips')}</button></div>{/if}
		<div class="ph"><h2>{$t('ea.profiles')}</h2><button class="btn" onclick={() => (up = up ? null : { mode: 'file', url: '', file: '', over: false, p: null })}><Upload size={14} /> {$t('ea.upload')}</button></div>
		<p>{$t('ea.profiles_t')}</p>
		{#if up}<form class="sv bx" onsubmit={upload}>
			<div class="ra"><label class="ck"><input type="radio" value="file" bind:group={up.mode} /> {$t('ea.from_file')}</label><label class="ck"><input type="radio" value="url" bind:group={up.mode} /> {$t('ea.from_url')}</label></div>
			{#if up.mode === 'file'}<label>{$t('ea.choose_file')}<input type="file" accept=".json,application/json" onchange={pick} /></label>{:else}<label>{$t('ea.address')}<input type="url" bind:value={up.url} required pattern="https://.+" placeholder="https://" /></label>{/if}
			<label>{$t('ea.p_file')}<span class="fx"><input bind:value={up.file} pattern="[a-zA-Z0-9][a-zA-Z0-9_\-]*" maxlength="60" /> .json</span></label>
			<label class="ck"><input type="checkbox" bind:checked={up.over} /> {$t('ea.overwrite')}</label>
			<div class="bt"><button class="btn primary" aria-busy={busy === 'up'} disabled={!!busy || (up.mode === 'file' && !up.p)}>{$t('ea.do_upload')}</button><button type="button" class="btn" onclick={() => (up = null)}>{$t('common.cancel')}</button></div>
		</form>{/if}
		<div class="list">{#each st.profiles as p (key(p))}{@const no = unsupported(p)}<div class="pr" class:part={no.length}>
			<div class="a"><b class="nm">{p.name}</b> {#if p.vendor}<span class="tag lb">{p.vendor}</span>{:else}<span class="tag {p.custom ? 'gn' : 'bl'}">{$t(p.custom ? 'ea.own' : 'ea.builtin')}</span>{/if}<button class="iconbtn" title={$t('common.description')} aria-label={$t('common.description')} aria-expanded={info === key(p)} onclick={() => (info = info === key(p) ? '' : key(p))}><Info size={15} /></button>
				{#if info === key(p)}<p>{p.desc || '—'}</p><p class="tg">{#each p.tags as x}<span class="tag gy">{x}</span>{/each}</p>{/if}
				{@render has(p.pkgs, p.name, p.desc)}
					{#if no.length}<p class="un">{$t('ea.unsupported')}</p><details><summary>{$t('ea.unsupported_n', { n: $fmt.num(no.length) })}</summary><ul>{#each no as n}<li>{n}</li>{/each}</ul></details>{/if}</div>
			<div class="b"><button class="btn" disabled={!pk?.length} onclick={() => fromProfile(p)}>{$t('ea.customize')}</button><button class="btn" disabled={!pk?.length} onclick={() => provisionProfile(p)}>{$t('ea.provision')}</button><div class="dl">{#if p.custom}<button class="linkbtn" onclick={() => del(p)}>{$t('common.delete')}</button>{/if}<button class="linkbtn" onclick={() => download(p)}><Download size={14} /> {$t('common.download')}</button></div></div>
		</div>{/each}</div>

	{:else if view === 'edit'}
		{@render saver('top')}
		{#if title}<p>{$t('ea.based_on', { name: title })}</p>{/if}
		<div class="wz"><nav>{#each STEPS as s}<button class:on={step === s} aria-current={step === s ? 'step' : undefined} onclick={() => go(s)}>{$t('ea.s_' + s)}</button>{/each}<button class="bk" onclick={() => (view = 'home')}>{$t('ea.back')}</button></nav>
		<div class="main"><h2>{$t('ea.s_' + step)}</h2>
			{#if step === 'review'}
				{#if planErr}<div class="callout warn">{$t('errors.' + planErr)}</div>
				{:else if !plan}<p aria-busy="true">{$t('ea.resolving')}</p>
				{:else if plan.conflict}<div class="callout warn"><b>{$t('ea.conflict')}</b><pre>{plan.conflict}</pre></div>
				{:else}
					{#if plan.missing.length}<div class="callout warn">{$t('ea.missing', { list: plan.missing.map(short).join(', ') })}</div>{/if}
					{#each [['install', 'gr'], ['upgrade', 'bu'], ['remove', 'ye']] as [k, c]}<section class="rv {c}"><h3>{$t('ea.r_' + k)}</h3><div>{#if plan[k].length}{@render names(plan[k].map((x) => x.name))}{:else}{$t('ea.r_no_' + k)}{/if}</div></section>{/each}
					<section class="rv"><h3>{$t('ea.r_same')}</h3><div>{@render names(have.filter((p) => !plan.remove.some((x) => x.name === p.name) && !plan.upgrade.some((x) => x.name === p.name)).map((p) => p.name))}</div></section>
					{#if plan.download}<p>{$t('ea.download', { size: $fmt.bytes(plan.download) })}</p>{/if}
					<div class="bt"><button class="btn primary" disabled={!!busy || plan.missing.length > 0 || !(plan.install.length + plan.remove.length + plan.upgrade.length)} aria-busy={busy === 'go'} onclick={provision}>{$t('ea.provision')}</button><button class="btn" onclick={() => saveForm([...sel], 'top')}><Save size={14} /> {$t('ea.save_as')}</button></div>
				{/if}
			{:else}
				{#if step === 'php' && outdated.length}<div class="callout">{$t('ea.old_note')}</div>{/if}
				{#if step === 'extensions'}<div class="vf"><b>{$t('ea.by_php')}</b>{#each allVers as v}<label class="ck"><input type="checkbox" value={v} bind:group={vers} onchange={() => (pg = 0)} /> {phpPkg(v).replace(/^ea-/, '')}</label>{/each}</div>{/if}
				{#if step !== 'mpm'}<div class="fl"><span class="se"><input type="search" bind:value={q} oninput={() => (pg = 0)} placeholder={$t('common.search')} aria-label={$t('common.search')} /><span><Search size={14} /></span></span>
					{#if paged}<span class="ps">{$t('ea.page_size')} <select bind:value={size} onchange={() => (pg = 0)}>{#each [10, 20, 50, 100, 500] as n}<option value={n}>{n}</option>{/each}</select><span class="pgs"><button disabled={pg === 0} aria-label={$t('ea.first')} onclick={() => (pg = 0)}>&lt;&lt;</button><button disabled={pg === 0} aria-label={$t('ea.prev')} onclick={() => pg--}>&lt;</button><button disabled={pg >= pages - 1} aria-label={$t('ea.next')} onclick={() => pg++}>&gt;</button><button disabled={pg >= pages - 1} aria-label={$t('ea.last')} onclick={() => (pg = pages - 1)}>&gt;&gt;</button></span></span>{/if}</div>
					{#if paged}<p class="sh">{$t('ea.showing', { a: rows.length ? pg * size + 1 : 0, b: Math.min((pg + 1) * size, rows.length), n: rows.length })}</p>{/if}{/if}
				<div class="it">{#each shown as p (p.name)}<div class="r" class:has={p.installed} class:new={!p.installed && sel.has(p.name)}><div class="n"><b>{short(p.name)}</b>{#if isAlt(p.php ?? '')}<span class="tag lb">alt</span>{/if}{#if p.php && old(p.php)}<span class="tag re">{$t('ea.outdated')}</span>{/if}{#if p.installed}<span class="tag gn">{$t('ea.installed')}</span>{/if}<p>{p.summary}</p></div><div class="v">{p.installed || p.version}</div>
					<div class="s"><Switch on={sel.has(p.name)} disabled={p.needed && !!p.installed} label={short(p.name)} onchange={() => toggle(p)} /> <span>{#if p.needed && p.installed}{$t('ea.needed')}{:else if label(p)}{$t(label(p))}{/if}</span></div>
					{#if asked === p.name}{@const ex = extsFor(p)}<div class="ask" role="group" aria-label={short(p.name)}><p>{$t('ea.ask', { n: $fmt.num(ex.length) })}</p>
						{#if edit}<b class="ce">{$t('ea.common')}</b><p>{$t('ea.common_t')}</p><div class="ex">{#each ex as x (x.name)}<label><input type="checkbox" checked={sel.has(x.name)} onchange={() => pickExt(x)} /> {short(x.name)}</label>{/each}</div>{/if}
						<div class="as"><button class="btn primary" onclick={() => (asked = '')}>{$t('ea.with_ext', { v: verName(p.php).slice(4) })}</button><button class="btn" onclick={() => only(p)}>{$t('ea.only_php', { v: verName(p.php).slice(4) })}</button>{#if !edit}<button class="linkbtn" onclick={() => (edit = true)}>{$t('common.edit')}</button>{/if}</div></div>{/if}</div>{:else}<p class="no">{$t('ea.nothing')}</p>{/each}</div>
				<div class="bt sp"><button class="btn primary" onclick={() => go(next)}>{$t('common.next')}</button><button class="btn" onclick={() => { saveForm([...sel], 'top'); scrollTo(0, 0); }}><Save size={14} /> {$t('ea.save_as')}</button></div>
			{/if}
		</div></div>

	{:else}
		<h2>{$t(st.running ? 'ea.running' : 'ea.last_log')}</h2>
		{#if st.running}<div class="callout info" aria-busy="true">{$t('ea.running_t')}</div>{:else if st.result}<div class="callout {st.result === 'ok' ? 'good' : 'warn'}">{$t('ea.res_' + st.result)}</div>{/if}
		<pre class="log" bind:this={logEl}>{st.log || '…'}</pre>
		{#if !st.running}<button class="btn primary" onclick={done}>{$t('ea.done')}</button>{/if}
	{/if}
{/if}
</div>

<Modal open={!!viewing} title={$t('ea.view_profile')} width={500} initial="h3" onclose={() => (viewing = null)}>
	{#if viewing}<div class="vp"><h3 tabindex="-1">{viewing.name}</h3>{#if viewing.desc}<p>{viewing.desc}</p>{/if}<hr />
		{#each groups(viewing.pkgs) as [g, list]}<h4>{g}{#if old(g.slice(4, 7))} <span class="tag re">{$t('ea.outdated')}</span>{/if}</h4><ul>{#each list as n}<li>{n}</li>{/each}</ul>{/each}</div>{/if}
	{#snippet footer()}<button class="btn" onclick={() => (viewing = null)}>{$t('common.close')}</button>{/snippet}
</Modal>

<style>
	.ea { max-width: 920px; } .cnt { background: #fff; color: #428bca; border-radius: 10px; font-size: 11.5px; font-weight: 700; line-height: 1; padding: 3px 7px; } h2 { font-size: 16px; font-weight: 600; margin: 0 0 12px; } .top { display: flex; justify-content: flex-end; gap: 6px; margin: 4px 0 20px; } .dd { position: relative; }
	.menu { position: absolute; right: 0; top: 100%; z-index: 5; width: 380px; max-width: 80vw; padding: 12px 16px; background: var(--card); border: 1px solid var(--border-strong); border-radius: 4px; box-shadow: 0 4px 14px rgb(0 0 0 / .18); } .menu p { margin: 2px 0 10px; }
	.now { border: 1px solid #428bca; border-radius: 4px; background: var(--card); margin-bottom: 20px; padding: 0 16px; } .now .pr { border: 0; padding: 12px 0; } .now h2 { margin: 0 0 6px; font-weight: 400; } .now .sv { border-top: 1px solid var(--border); }
	.tips { position: relative; background: #f7f3d9; color: #4a4320; border: 1px solid #e5c365; border-radius: 4px; padding: 16px; margin: -20px 0 26px; } .tips p { margin: 0 24px 10px 0; } .tips hr { border: 0; border-top: 1px solid #e5dcae; margin: 12px 0; } .tips .x { position: absolute; right: 12px; top: 12px; border: 0; background: none; color: inherit; cursor: pointer; padding: 2px; }
	.ct { margin: 8px 0 0; line-height: 1.9; } .ct i { font-size: 12px; margin-right: 4px; } .ct b { font-size: 12px; } .ct .linkbtn { margin-left: 14px; } .linkbtn :global(svg) { vertical-align: -2px; } .nm { font-size: 14px; }
	.ask { grid-column: 1 / -1; background: #d9eaf7; color: #31617f; border: 1px solid #6ea3cc; padding: 14px 15px; } .r .ask p { margin: 0 0 10px; font-size: 13px; color: inherit; } .ask .as { border-top: 1px solid #bcd6e8; padding-top: 10px; display: flex; gap: 6px; align-items: center; } .as .linkbtn { margin-left: 10px; } .ce { font-size: 15px; display: block; margin-bottom: 6px; } .ex { display: grid; grid-template-columns: repeat(3, 1fr); gap: 8px 12px; margin: 4px 0 14px; } .ex label { font-weight: 600; font-size: 13px; overflow-wrap: anywhere; }
	.vp h3 { outline: none; font-size: 16px; font-weight: 400; margin: 6px 0; } .vp h4 { font-size: 14.5px; font-weight: 400; margin: 16px 0 4px 10px; } .vp ul { list-style: none; margin: 0 0 0 20px; padding: 0; line-height: 1.45; } .vp hr { border: 0; border-top: 1px solid var(--border); }
	.tag { font-size: 10.5px; font-weight: 700; line-height: 1; padding: 3px 5px; border-radius: 3px; color: #fff; background: #5f6b76; margin-left: 4px; border: 0; white-space: nowrap; } .tag.or { background: #b45f06; font-size: 12.5px; padding: 3px 7px; cursor: pointer; } .tag.re { background: #c9302c; } .tag.gn { background: #3d8b3d; } .tag.bl { background: #327a99; } .tag.lb { background: #27738c; } .tg .tag { margin: 0 4px 0 0; }
	.bt { display: flex; gap: 8px; margin: 14px 0; } .bt.sp { justify-content: space-between; } .ph { display: flex; justify-content: space-between; align-items: center; } .ph h2 { margin: 0; }
	.cols { columns: 3; margin: 8px 0; font-size: 12.5px; } .cols span { display: block; overflow-wrap: anywhere; } .list { border: 1px solid var(--border-strong); border-radius: 4px; background: var(--card); margin-top: 16px; } .list .pr { padding: 14px 16px; min-height: 98px; } .list .pr:last-child { border-bottom: 0; } .pr { display: flex; justify-content: space-between; gap: 16px; border-bottom: 1px solid var(--border); } .pr p { margin: 6px 0; } .list .part { background: #fcf8e3; color: #4a4320; border-left: 4px solid #e8a33d; } .part details { font-size: 12.5px; } .part summary { cursor: pointer; } .part ul { columns: 2; margin: 6px 0 0; } .a { min-width: 0; flex: 1; } .b { display: flex; flex-wrap: wrap; gap: 6px; align-content: flex-start; justify-content: flex-end; max-width: 330px; } .b .btn { min-height: 34px; } .dl { flex-basis: 100%; display: flex; gap: 14px; justify-content: flex-end; padding: 4px 12px 0 0; } .iconbtn { vertical-align: middle; border: 0; background: none; padding: 2px; }
	.sv { padding: 4px 0 8px; max-width: 460px; } .sv > label:not(.ck) { display: block; font-weight: 600; margin: 10px 0; } .sv input:not([type='checkbox'], [type='radio']), .sv textarea { display: block; width: 100%; font-weight: 400; margin-top: 4px; } .sv .fx { display: flex; gap: 6px; align-items: center; font-weight: 400; } .bx { border: 1px solid var(--border); background: var(--card); padding: 10px 16px; margin: 10px 0 18px; max-width: none; } .ra { display: flex; gap: 22px; } .ck { font-weight: 400; display: inline-flex; gap: 6px; align-items: center; }
	.wz { display: grid; grid-template-columns: 208px 1fr; gap: 30px; } .wz nav { display: flex; flex-direction: column; } .wz nav button { text-align: left; font-size: 14px; background: none; border: 0; border-radius: 4px; padding: 10px 12px; color: var(--link, #2a6496); cursor: pointer; } .wz nav .on { background: #428bca; color: #fff; } .wz nav .bk { margin-top: 14px; font-size: 12.5px; } .main { min-width: 0; }
	.it { border: 1px solid var(--border); background: var(--card); } .r { display: grid; grid-template-columns: 1fr 215px 142px; gap: 10px; padding: 16px 15px 18px; border-top: 1px solid var(--border); border-left: 3px solid transparent; } .r:first-child { border-top: 0; } .r.has, .r.new { border-left-color: #5cb85c; } .r.has .v { color: #3c6e3c; } .r p { margin: 10px 0 0; font-size: 12.5px; color: var(--muted); } .n { min-width: 0; overflow-wrap: anywhere; } .v { font-weight: 600; font-size: 13px; color: var(--link, #2a6496); overflow-wrap: anywhere; } .s { font-size: 12.5px; } .no { padding: 14px; margin: 0; }
	.fl { display: flex; justify-content: space-between; align-items: center; gap: 10px; flex-wrap: wrap; } .se { display: flex; } .se input { width: 288px; max-width: 60vw; border-radius: 4px 0 0 4px; } .se span { display: grid; place-items: center; padding: 0 9px; border: 1px solid var(--border-strong); border-left: 0; border-radius: 0 4px 4px 0; background: var(--card); } .ps { display: flex; align-items: center; gap: 8px; font-weight: 600; font-size: 12.5px; } .ps select { width: 66px; } .pgs button { border: 1px solid var(--border-strong); background: var(--card); padding: 6px 10px; margin-left: -1px; cursor: pointer; } .pgs button:disabled { opacity: .5; cursor: default; } .sh:is(p) { text-align: right; font-size: 12px; margin: 8px 0; } .vf { display: flex; flex-wrap: wrap; gap: 6px 14px; margin-bottom: 12px; } .fl { margin-bottom: 10px; }
	.rv { border: 1px solid var(--border); background: var(--card); margin-bottom: 14px; } .rv h3 { margin: 0; font-size: 13px; font-weight: 400; padding: 9px 12px; background: var(--card-2); } .rv > div { padding: 10px 12px; font-size: 12.5px; } .rv.gr h3 { background: #dff0d8; color: #2b542c; } .rv.bu h3 { background: #d9edf7; color: #245269; } .rv.ye h3 { background: #fcf8e3; color: #66512c; }
	pre { white-space: pre-wrap; overflow-wrap: anywhere; } .log { background: var(--card); border: 1px solid var(--border); padding: 10px 12px; height: 420px; overflow: auto; font-size: 12.5px; }
	@media (max-width: 720px) { .ex { grid-template-columns: 1fr 1fr; } .wz { grid-template-columns: minmax(0, 1fr); } .cols { columns: 2; } .r { grid-template-columns: minmax(0, 1fr); } .pr { flex-direction: column; } .b { justify-content: flex-start; } }
</style>
