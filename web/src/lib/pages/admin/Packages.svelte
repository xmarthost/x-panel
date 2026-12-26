<script>
	// Add a Package (/packages/add), Edit a Package (/packages) and Delete a Package (/packages/delete).
	import { Package, Info, Loader2 } from '@lucide/svelte';
	import { page } from '$app/state';
	import { tick, untrack } from 'svelte';
	import { bare } from '$lib/nav.js';
	import { api } from '$lib/api.js';
	import { t, languages } from '$lib/i18n/index.js';
	import { session } from '$lib/stores.js';
	import { showErr, ask, showWarnings } from '$lib/util.js';
	import { customValidity } from '$lib/a11y.js';
	import { toApi, isUnlimited, sendWithLimits, noteValues } from '$lib/limits.js';
	import { LIMITS, PROCESS, KEYS, mayBeUnlimited, startLimits, nameProblem } from '$lib/packages.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import LimitRow from '$lib/components/LimitRow.svelte';

	let mode = $derived(bare(page.url.pathname).split('/')[2] ?? 'edit');
	let me = $derived($session?.user);
	let isAdmin = $derived(me?.role === 'admin');
	let all = $state(null);
	// R2-UX-03: a reseller only works with the packages it owns
	let list = $derived((all ?? []).filter((p) => isAdmin || p.owner_id === me?.id));
	let sel = $state(0);
	let f = $state(null); // the open form
	let done = $state(''); // what was just done
	let doneEl = $state();
	let busy = $state(false);
	let problem = $derived(f && !f.id ? nameProblem(f.name) : null);
	async function load() { try { all = await api.get('/admin/packages'); noteValues(all, KEYS); } catch (e) { showErr(e); } }
	load();
	const blank = () => ({ name: '', lim: startLimits(isAdmin, $session?.ui?.package), shell: 'none', dedicated_ip: false, lang: '', php_version: '', feature_list: 'default' });
	// CloudLinux: its own limits instead of the ones of the panel
	const LVE = [['speed', 'pkgf.lve_speed', 1, 25600], ['pmem_mb', 'pkgf.lve_pmem', 0, 1e7], ['vmem_mb', 'pkgf.lve_vmem', 0, 1e7], ['ep', 'pkgf.lve_ep', 0, 1e5], ['nproc', 'pkgf.lve_nproc', 0, 1e6], ['io', 'pkgf.lve_io', 0, 1e8], ['iops', 'pkgf.lve_iops', 0, 1e7], ['inodes_soft', 'pkgf.lve_isoft', 0, 1e9], ['inodes_hard', 'pkgf.lve_ihard', 0, 1e9]];
	let lve = $state(null), lveOn = $state(false), lveV = $state({}), lveWas = '';
	const lveKey = () => JSON.stringify(lveOn && lveV);
	const loadLVE = () => isAdmin && api.get('/admin/lve/packages').then((r) => { lve = r; if (f) lveForm(f.id ? f.name : ''); }).catch(showErr);
	function lveForm(name) {
		if (!lve?.active) return;
		const own = lve.packages[name];
		lveOn = !!own && LVE.some(([k]) => own[k] !== lve.default[k]);
		lveV = { ...(own ?? lve.default) }; lveWas = lveKey();
	}
	async function saveLVE(id) {
		if (!lve?.active || lveKey() === lveWas) return;
		await api.put('/admin/lve/packages/' + id, { limits: lveOn ? lveV : null });
		lve = await api.get('/admin/lve/packages');
	}
	$effect(() => { if (me) untrack(loadLVE); });
	let lists = $state([]);
	api.get('/admin/feature-lists').then((r) => (lists = r.lists.filter((x) => x.name !== 'disabled'))).catch(showErr);
	$effect(() => { const m = mode; done = ''; sel = 0; f = m === 'add' ? blank() : null; untrack(() => lveForm('')); });

	function open() {
		const p = list.find((x) => x.id == sel);
		if (!p) return;
		const start = startLimits(true);
		done = '';
		lveForm(p.name);
		f = { id: p.id, name: p.name, version: p.version, php_version: p.php_version ?? '', shell: p.shell ?? 'none', dedicated_ip: !!p.dedicated_ip, lang: p.lang ?? '', feature_list: p.feature_list || 'default',
			lim: Object.fromEntries(KEYS.map((k) => [k, isUnlimited(p[k]) ? { unl: true, n: start[k].n } : { unl: false, n: p[k] }])) };
	}
	async function say(text) { done = text; await tick(); doneEl?.focus(); scrollTo(0, 0); }
	async function save(e) {
		e.preventDefault();
		if (problem) return;
		busy = true;
		const body = { name: f.name.trim(), php_version: f.php_version, shell: f.shell, dedicated_ip: f.dedicated_ip, lang: f.lang, feature_list: f.feature_list };
		for (const k of KEYS) body[k] = toApi(f.lim[k]);
		if (f.id) body.version = f.version;
		try {
			const r = await sendWithLimits((b) => (f.id ? api.put('/admin/packages/' + f.id, b) : api.post('/admin/packages', b)), body, KEYS);
			showWarnings(r);
			try { await saveLVE(f.id || r.id); } catch (x) { showErr(x); }
			const text = $t(f.id ? 'pkgf.saved' : 'pkgf.added', { name: r?.name ?? body.name });
			f = f.id ? null : blank();
			lveForm('');
			await load();
			await say(text);
		} catch (err) { showErr(err); }
		busy = false;
	}
	async function del(e) {
		e.preventDefault();
		const p = list.find((x) => x.id == sel);
		if (!p || !ask('pkg.confirm_delete', { name: p.name })) return;
		busy = true;
		try { await api.del('/admin/packages/' + p.id); sel = 0; await load(); await say($t('pkgf.deleted', { name: p.name })); } catch (err) { showErr(err); }
		busy = false;
	}
	let title = $derived($t(mode === 'add' ? 'tools.add_package' : mode === 'delete' ? 'tools.delete_package' : 'tools.packages'));
</script>

<PageHead {title} icon={Package} />

{#if done}<div class="wnote ok" role="status" tabindex="-1" bind:this={doneEl}><Info size={20} aria-hidden="true" /> <span>{done}</span></div>{/if}

{#if f}
	{#if !f.id}<div class="wnote"><Info size={20} aria-hidden="true" /> <span>{isAdmin ? $t('pkgf.note') : $t('pkg.prefix_help', { prefix: me.username + '_' })}</span></div>{/if}
	<form class="wform" onsubmit={save}>
		<section class="wbox"><div>
			<div class="wrow"><label class="l" for="pkg-name">{$t('pkgf.name')}</label><div>
				<input id="pkg-name" class="wide" bind:value={f.name} required maxlength={isAdmin ? 64 : 63 - me.username.length} disabled={!!f.id} use:customValidity={problem} aria-invalid={problem ? 'true' : undefined} autocapitalize="off" spellcheck="false" />
				{#if problem}<small class="field-err">{$t(problem)}</small>{/if}</div></div>
		</div></section>
		<section class="wbox"><div><h2 class="b">{$t('pkgf.resources')}</h2>
			{#each LIMITS as [k, l, min, , , max]}<LimitRow id={'pkg-' + k} label={$t(l)} {min} {max} wide bind:value={f.lim[k]} allowUnlimited={mayBeUnlimited(isAdmin, k)} />{/each}
		</div></section>
		<section class="wbox"><div><h2 class="b">{$t('pkgf.settings')}</h2>
			<div class="wrow"><div class="l">{$t('pkgf.options')}</div><div class="opt">
				<label><input type="checkbox" bind:checked={f.dedicated_ip} /> {$t('pkgf.dedicated_ip')}</label>
				<label><input type="checkbox" checked={f.shell !== 'none'} onchange={(e) => (f.shell = e.currentTarget.checked ? 'normal' : 'none')} /> {$t('pkgf.shell')}</label>
				{#if f.shell !== 'none'}<label class="sub"><input type="checkbox" checked={f.shell === 'jailed'} onchange={(e) => (f.shell = e.currentTarget.checked ? 'jailed' : 'normal')} /> {$t('pkgf.jailed')}</label>{/if}
			</div></div>
			<div class="wrow"><label class="l" for="pkg-fl">{$t('ftm.list')}</label><div><select id="pkg-fl" bind:value={f.feature_list}>{#each lists as l (l.name)}<option value={l.name}>{l.name}</option>{:else}<option value={f.feature_list}>{f.feature_list}</option>{/each}</select></div></div>
			<div class="wrow"><label class="l" for="pkg-lang">{$t('newacc.locale')}</label><div><select id="pkg-lang" bind:value={f.lang}><option value="">{$t('newacc.server_default')}</option>{#each languages as l}<option value={l.code}>{l.name}</option>{/each}</select></div></div>
		</div></section>
		{#if lve?.active}<section class="wbox"><div><h2 class="b">{$t('pkgf.extensions')}</h2>
			<div class="wrow"><div class="l">{$t('pkgf.lve')}</div><div class="opt"><label><input type="checkbox" bind:checked={lveOn} /> {$t('pkgf.lve_own')}</label></div></div>
			{#each LVE as [k, l, min, max]}<div class="wrow"><label class="l" for="lve-{k}">{$t(l)}</label><div><input id="lve-{k}" type="number" {min} {max} step="1" required={lveOn} disabled={!lveOn} bind:value={lveV[k]} /></div></div>{/each}
			<p class="small muted">{$t('pkgf.lve_help')}</p>
		</div></section>
		{:else}<section class="wbox"><div><h2 class="b">{$t('pkgf.process')}</h2>
			{#each PROCESS as [k, l, min, , , max]}<LimitRow id={'pkg-' + k} label={$t(l)} {min} {max} wide bind:value={f.lim[k]} allowUnlimited={isAdmin} />{/each}
		</div></section>{/if}
		<button class="btn primary go" disabled={busy}>{#if busy}<Loader2 size={15} class="spin" />{/if} {$t(f.id ? 'common.save' : 'pkgf.add')}</button>
		{#if f.id}<button type="button" class="btn" onclick={() => (f = null)}>{$t('common.cancel')}</button>{/if}
	</form>
{:else if all && !list.length}
	<p>{$t('pkgf.none')}</p>
{:else if all}
	<form class="wform" onsubmit={mode === 'delete' ? del : (e) => { e.preventDefault(); open(); }}>
		<section class="wbox"><div>
			<div class="pick" class:side={mode === 'delete'}><label class="l" for="pkg-sel">{$t('pkgf.package')}</label>
				<select id="pkg-sel" size="7" bind:value={sel} required ondblclick={() => mode !== 'delete' && open()}>{#each list as p}<option value={p.id}>{p.name} ({$t('pkgf.accounts', { n: p.accounts })})</option>{/each}</select></div>
		</div></section>
		<button class="btn primary go" disabled={busy || !sel}>{$t(mode === 'delete' ? 'common.delete' : 'common.edit')}</button>
	</form>
{/if}

<style>
	.wnote:focus { outline: none; }
	.wnote.ok { background: #3f7f4a; border-color: #35703f; }
	.go { min-width: 110px; height: 30px; font-weight: 400; margin-left: 4px; }
	.opt { display: grid; gap: 2px; }
	.opt label { display: flex; gap: 6px; align-items: center; }
	.opt .sub { margin-left: 20px; }
	.pick { border-top: 2px solid #ddd; padding-top: 14px; }
	.pick .l { display: block; font-weight: 700; margin-bottom: 4px; font-size: 14px; }
	.pick.side { display: grid; grid-template-columns: 234px 1fr; }
	.pick select { width: 100%; height: 120px; padding: 2px; }
	.pick.side select { width: auto; min-width: 148px; justify-self: start; }
</style>
