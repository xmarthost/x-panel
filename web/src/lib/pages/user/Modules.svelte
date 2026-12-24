<script>
	// PHP PEAR Packages and Perl Modules in the home of the account.
	import { onDestroy } from 'svelte';
	import { api } from '$lib/api.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import { TableState } from '$lib/table.svelte.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import NotFound from '$lib/pages/NotFound.svelte';
	import SortTh from '$lib/components/SortTh.svelte';
	import Pager from '$lib/components/Pager.svelte';
	let { params } = $props();
	const kind = $derived(params.kind), pear = $derived(kind === 'pear');
	let own = $state(null), sys = $state(null), hits = $state(null), q = $state(''), name = $state(''), busy = $state(''), log = $state(null), alive = true;
	onDestroy(() => (alive = false));
	const base = $derived('/user/modules/' + kind);
	async function load() { try { own = await api.get(base); } catch (e) { own ??= { items: [], tool: true, path: '' }; showErr(e); } }
	$effect(() => { if (kind === 'pear' || kind === 'perl') { own = sys = hits = log = null; q = name = ''; load(); } });
	const mine = new TableState(() => own?.items ?? [], { key: 'name', size: 50 }), all = new TableState(() => sys ?? [], { key: 'name', size: 50 }), found = new TableState(() => hits?.items ?? [], { key: '', size: 50 });
	async function search(text) { busy = text === null ? 'all' : 'find'; try { hits = await api.get(`${base}/search?q=` + encodeURIComponent(text ?? '')); found.reset(); } catch (e) { showErr(e); } busy = ''; }
	async function system() { if (sys) { sys = null; return; } busy = 'sys'; try { sys = (await api.get(base + '?system=1')).items; all.reset(); } catch (e) { showErr(e); } busy = ''; }
	async function change(n, remove) {
		busy = (remove ? '-' : '+') + n; log = { name: n, remove, text: '', state: 'running' };
		try {
			const { job } = remove ? await api.del(`${base}/${encodeURIComponent(n)}`) : await api.post(base, { name: n });
			for (;;) {
				await new Promise((r) => setTimeout(r, 1500)); if (!alive) return;
				const j = await api.get('/jobs/' + job);
				if (['queued', 'running', 'pending'].includes(j.status)) continue;
				const r = j.result ?? {};
				if (r.ok) { log = { ...log, state: 'ok', text: r.output }; ok(remove ? 'mod.removed' : 'mod.installed', { name: n }); if (!remove) name = ''; }
				else { log = { ...log, state: 'error', text: r.output || '' }; showErr({ code: r.code || j.error_code || 'mod_failed' }); }
				break;
			}
			await load();
		} catch (e) { log = null; showErr(e); }
		busy = '';
	}
	const remove = (n) => { if (ask('mod.remove_q', { name: n })) change(n, true); };
</script>

{#if kind !== 'pear' && kind !== 'perl'}<NotFound />{:else}
<PageHead title={$t(pear ? 'tools.pear' : 'tools.perl_modules')} />
<div class="cl">
	<h2 class="first">{$t(pear ? 'mod.pear_title' : 'mod.perl_title')}</h2><p>{$t(pear ? 'mod.pear_text' : 'mod.perl_text')}</p>
	{#if own && !own.tool}<div class="alert warn"><div>{$t('errors.mod_tool_missing')}</div></div>{/if}
	<h2>{$t('mod.path')}</h2><p>{$t('mod.path_text')}</p><p><b>{$t('mod.path_is')}</b> <code>{own?.path ?? '…'}</code></p>
	<h2>{$t(pear ? 'mod.use_pear' : 'mod.use_perl')}</h2><p>{$t(pear ? 'mod.use_pear_text' : 'mod.use_perl_text')}</p>
	<pre>{pear ? `set_include_path('${own?.path ?? ''}' . PATH_SEPARATOR . get_include_path());` : `use lib '${own?.path ?? ''}/lib/perl5';`}</pre>
	<h2>{$t(pear ? 'mod.find_pear' : 'mod.find_perl')}</h2>
	<form class="fd" onsubmit={(e) => { e.preventDefault(); search(q.trim()); }}><input class="w" type="search" bind:value={q} required maxlength="100" aria-label={$t('common.search')} /><button class="btn primary sh" disabled={!!busy} aria-busy={busy === 'find'}>{$t('common.go')}</button><span>{$t('mod.or')}</span><button type="button" class="btn sh" disabled={!!busy} aria-busy={busy === 'all'} onclick={() => search(null)}>{$t('mod.show_all')}</button></form>
	{#if hits}<p>{$t(hits.total > hits.items.length ? 'mod.hits_cut' : 'mod.hits', { n: $fmt.num(hits.total), shown: $fmt.num(hits.items.length) })}</p>
		<table class="ct"><thead><tr><th style="width:30%">{$t('mod.name')}</th><th style="width:12%">{$t('mod.version')}</th><th>{$t(pear ? 'common.description' : 'mod.dist')}</th><th style="width:110px">{$t('common.actions')}</th></tr></thead><tbody>{#each found.page as x (x.name)}<tr><td>{x.name}</td><td>{x.version || '—'}</td><td>{x.info}</td><td><button class="linkbtn" disabled={!!busy || !own?.tool} onclick={() => change(x.name, false)}>{$t('mod.install')}</button></td></tr>{:else}<tr><td colspan="4" class="none">{$t('mod.no_hits')}</td></tr>{/each}</tbody></table><Pager {...{ tbl: found }} />{/if}
	<h2>{$t(pear ? 'mod.inst_pear' : 'mod.inst_perl')}</h2><p>{$t(pear ? 'mod.inst_pear_text' : 'mod.inst_perl_text')}</p>
	<form class="fd" onsubmit={(e) => { e.preventDefault(); change(name.trim(), false); }}><input class="w" bind:value={name} required maxlength="200" aria-label={$t('mod.name')} placeholder={pear ? 'Mail' : 'JSON::XS'} autocapitalize="off" spellcheck="false" /><button class="btn primary sh" disabled={!!busy || !own?.tool} aria-busy={busy.startsWith('+')}>{$t('mod.install_now')}</button></form>
	{#if log}<div class="lg" role="status"><b>{$t(log.state === 'running' ? (log.remove ? 'mod.removing' : 'mod.installing') : log.state === 'ok' ? 'mod.done' : 'mod.failed', { name: log.name })}</b>{#if log.text}<pre>{log.text}</pre>{/if}</div>{/if}
	<h2>{$t(pear ? 'mod.have_pear' : 'mod.have_perl')}</h2>
	<table class="ct"><thead><tr><SortTh tbl={mine} key="name" label={$t('mod.name')} /><SortTh tbl={mine} key="version" label={$t('mod.version')} /><th style="width:160px">{$t('common.actions')}</th></tr></thead><tbody>{#each mine.page as x (x.name)}<tr><td>{x.name}</td><td>{x.version}</td><td><button class="linkbtn" disabled={!!busy} onclick={() => change(x.name, false)}>{$t('mod.again')}</button> &nbsp; <button class="linkbtn" disabled={!!busy} onclick={() => remove(x.name)}>{$t('common.delete')}</button></td></tr>{:else}<tr><td colspan="3" class="none">{$t(own ? 'mod.none' : 'common.loading')}</td></tr>{/each}</tbody></table><Pager {...{ tbl: mine }} />
	<p class="sy"><button class="btn sh" disabled={!!busy} aria-busy={busy === 'sys'} aria-expanded={!!sys} onclick={system}>{$t(sys ? 'mod.hide_sys' : 'mod.show_sys')}</button></p>
	{#if sys}<table class="ct"><thead><tr><SortTh tbl={all} key="name" label={$t('mod.name')} /><SortTh tbl={all} key="version" label={$t('mod.version')} /></tr></thead><tbody>{#each all.page as x (x.name)}<tr><td>{x.name}</td><td>{x.version || '—'}</td></tr>{:else}<tr><td colspan="2" class="none">{$t('mod.no_hits')}</td></tr>{/each}</tbody></table><Pager {...{ tbl: all }} />{/if}
</div>{/if}

<style>.fd { display: flex; gap: 14px; align-items: center; flex-wrap: wrap; margin: 12px 0 20px; } pre { background: var(--card); border: 1px solid #ddd; border-radius: 4px; padding: 10px 12px; margin: 0 0 16px; white-space: pre-wrap; overflow-wrap: anywhere; max-height: 320px; overflow: auto; } .lg { margin-bottom: 16px; } .lg pre { margin-top: 8px; } .sy { margin-top: 22px !important; }</style>
