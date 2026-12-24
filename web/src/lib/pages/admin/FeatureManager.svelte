<script>
	// Feature lists: which tools the accounts of a package see and may use.
	import { ListChecks, Search } from '@lucide/svelte';
	import { page } from '$app/state';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { u, goto } from '$lib/nav.js';
	import { norm } from '$lib/search.js';
	import { session } from '$lib/stores.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let d = $state(null), name = $state(''), sel = $state('default'), on = $state([]), q = $state(''), busy = $state(false);
	let me = $derived($session?.user);
	let edit = $derived(page.url.searchParams.get('list'));
	let list = $derived(d?.lists.find((l) => l.name === edit));
	let picked = $derived(d?.lists.find((l) => l.name === sel));
	const fixed = (n) => n === 'default' || n === 'disabled';
	// "disabled" names what is taken away from everybody: a tick there means "disabled".
	let inverse = $derived(edit === 'disabled');
	let all = $derived((d?.features ?? []).map((id) => [id, $t('tools.' + id)]).sort((a, b) => a[1].localeCompare(b[1])));
	let shown = $derived(all.filter(([, l]) => !q || norm(l).includes(norm(q))));
	let full = $derived(all.length > 0 && on.length === all.length);
	api.get('/admin/feature-lists').then((r) => (d = r)).catch(showErr);
	$effect(() => { if (list) { on = d.features.filter((f) => list.off.includes(f) === inverse); q = ''; } });
	async function run(fn) { busy = true; try { d = await fn(); return true; } catch (e) { showErr(e); return false; } finally { busy = false; } }
	async function add(e) {
		e.preventDefault();
		if (await run(() => api.post('/admin/feature-lists', { name, off: [] }))) { const n = d.name; name = ''; goto('/feature-manager?list=' + encodeURIComponent(n)); }
	}
	async function del() {
		if (!ask('ftm.sure', { name: sel, n: picked.packages })) return;
		if (await run(() => api.del('/admin/feature-lists/' + encodeURIComponent(sel)))) { sel = 'default'; ok('common.deleted'); }
	}
	async function save(e) {
		e.preventDefault();
		const off = d.features.filter((f) => on.includes(f) === inverse);
		if (await run(() => api.put('/admin/feature-lists/' + encodeURIComponent(edit), { off }))) { ok('common.saved'); goto('/feature-manager'); }
	}
</script>

<PageHead title={$t('tools.feature_manager')} icon={ListChecks} />
{#if !d}<p class="muted">{$t('common.loading')}</p>
{:else if edit && !list}<div class="alert error">{$t('errors.not_found')}</div>
{:else if list}
	<p>{$t(inverse ? 'ftm.disabled_text' : edit === 'default' ? 'ftm.default_text' : 'ftm.edit_text', { name: edit })}</p>
	<form class="bx" onsubmit={save}>
		<div class="hd"><label><input type="checkbox" checked={full} indeterminate={on.length > 0 && !full} disabled={!list.mine} onchange={() => (on = full ? [] : [...d.features])} /> {$t('ftm.all', { name: edit })}</label></div>
		<div class="bd">
			<div class="ig sr"><input type="search" bind:value={q} placeholder={$t('common.search')} aria-label={$t('common.search')} onkeydown={(e) => e.key === 'Enter' && e.preventDefault()} /><button type="button" aria-label={$t('common.search')}><Search size={15} /></button></div>
			<ul>{#each shown as [id, l] (id)}<li><label><input type="checkbox" value={id} bind:group={on} disabled={!list.mine} /> {l}</label></li>{:else}<li>{$t('common.none')}</li>{/each}</ul>
		</div>
		<div class="ft"><button class="btn primary" disabled={busy || !list.mine} aria-busy={busy}>{$t('common.save')}</button> <a class="btn" href={u('/feature-manager')}>{$t('common.cancel')}</a></div>
	</form>
{:else}
	<p>{$t('ftm.intro')} <a href={u('/packages')}>{$t('tools.packages')}</a></p>
	<ul class="ex">{#each ['default', 'disabled'] as n}<li><a href={u('/feature-manager?list=' + n)}>{n}</a> — {$t('ftm.' + n + '_text')}</li>{/each}{#if d.lists.some((l) => l.name === 'Mail Only')}<li><a href={u('/feature-manager?list=Mail%20Only')}>Mail Only</a> — {$t('ftm.mail_text')}</li>{/if}</ul>
	<p>{$t(me?.role === 'admin' ? 'ftm.prefix' : 'pkg.prefix_help', { prefix: me?.username + '_' })}</p>
	<div class="cols">
		<form onsubmit={add}><h3><label for="fl-n">{$t('ftm.add')}</label></h3><input id="fl-n" bind:value={name} required maxlength="64" placeholder={$t('ftm.new_name')} /><button class="btn primary" disabled={busy || !name.trim()}>{$t('ftm.add_btn')}</button></form>
		<div><h3><label for="fl-s">{$t('ftm.manage')}</label></h3><select id="fl-s" bind:value={sel}>{#each d.lists as l (l.name)}<option value={l.name}>{l.name}</option>{/each}</select>
			<a class="btn primary" href={u('/feature-manager?list=' + encodeURIComponent(sel))}>{$t('common.edit')}</a> <button class="btn primary" disabled={busy || fixed(sel) || !picked?.mine} onclick={del}>{$t('common.delete')}</button></div>
	</div>
{/if}

<style>
	p, .ex { font-size: 13.5px; } .ex { margin: 0 0 14px; padding-left: 36px; line-height: 1.7; } h3 { font-size: 14.5px; font-weight: 500; margin: 0 0 8px; } h3 label { font: inherit; }
	.cols { display: grid; grid-template-columns: repeat(auto-fit, minmax(260px, 368px)); gap: 30px; margin-top: 24px; } .cols input, .cols select { display: block; margin-bottom: 14px; }
	.bx { border: 1px solid var(--border); border-radius: 3px; background: var(--card); } .hd { padding: 20px 16px; background: var(--card-2); border-bottom: 1px solid var(--border); } .bd { padding: 16px; } .ft { padding: 14px 16px; border-top: 1px solid var(--border); }
	.sr { max-width: 545px; margin-bottom: 16px; } label { font-weight: 400; } .bx ul { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 420px), 1fr)); } .bx li { padding: 8px 0; font-size: 13.5px; }
	.bx label { display: inline-flex; gap: 7px; align-items: center; }
</style>
