<script>
	// Apache Handlers and MIME Types: the same page with another value per extension.
	import { Trash2 } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { bare } from '$lib/nav.js';
	import { page } from '$app/state';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import { TableState } from '$lib/table.svelte.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import SortTh from '$lib/components/SortTh.svelte';
	import ListBar from '$lib/components/ListBar.svelte';
	const mime = $derived(/\/mime$/.test(bare(page.url.pathname)));
	const kind = $derived(mime ? 'mim' : 'hdl');
	let d = $state(null), val = $state(''), exts = $state(''), busy = $state(''), q = $state('');
	api.get('/user/web/account').then((r) => (d = r)).catch((e) => { d = { mime: [], handlers: [], system_mime: [], handler_names: [] }; showErr(e); });
	// one line per value, with all its extensions
	const own = $derived.by(() => { const m = {}; for (const x of (mime ? d?.mime : d?.handlers) ?? []) (m[mime ? x.type : x.handler] ??= []).push(x.ext); return Object.entries(m).map(([v, e]) => ({ v, ext: e.sort().map((x) => '.' + x).join(' '), e })); });
	const sys = $derived(mime ? (d?.system_mime ?? []).map((x) => ({ v: x.type, ext: x.exts.split(' ').map((e) => '.' + e).join(' ') })) : d ? [{ v: 'PHP-FPM', ext: '.php' }] : []);
	const mine = new TableState(() => own, { key: 'v', size: 200 }), all = new TableState(() => sys.filter((x) => (x.v + ' ' + x.ext).includes(q.trim().toLowerCase())), { key: 'v', size: 20 });
	$effect(() => { q; all.reset(); });
	async function put(rows, msg, what) { busy = what; try { d = await api.put('/user/web/account/' + (mime ? 'mime' : 'handlers'), mime ? { types: rows } : { handlers: rows }); ok(msg); return true; } catch (e) { showErr(e); return false; } finally { busy = ''; } }
	const row = (ext, v) => (mime ? { ext, type: v } : { ext, handler: v });
	async function add(e) { e.preventDefault(); const list = [...new Set(exts.toLowerCase().split(/[\s,]+/).map((x) => x.replace(/^\.+/, '')).filter(Boolean))]; const rest = ((mime ? d.mime : d.handlers) ?? []).filter((x) => !list.includes(x.ext)); if (await put([...rest, ...list.map((x) => row(x, val.trim()))], kind + '.added', 'add')) { val = ''; exts = ''; } }
	const drop = (x) => ask(kind + '.remove_q', { name: x.v }) && put(((mime ? d.mime : d.handlers) ?? []).filter((y) => !x.e.includes(y.ext)), kind + '.removed', x.v);
</script>

{#snippet cols(tb, act)}<thead><tr><SortTh tbl={tb} key="v" label={$t(kind + '.value')} /><SortTh tbl={tb} key="ext" label={$t('hdl.exts')} />{#if act}<th>{$t('common.actions')}</th>{/if}</tr></thead>{/snippet}
<PageHead title={$t(mime ? 'tools.mime_types' : 'tools.apache_handlers')} />
<div class="cl">
	<p>{$t(kind + '.intro')}</p>
	<h2>{$t(kind + '.create')}</h2>
	<form onsubmit={add}>
		<label for="wv"><b>{$t(kind + '.value')}</b></label>{#if mime}<input id="wv" class="w bl" bind:value={val} required maxlength="120" placeholder="application/example" spellcheck="false" autocapitalize="off" />{:else}<select id="wv" class="w bl" required bind:value={val}><option value="">{$t('hdl.pick')}</option>{#each d?.handler_names ?? [] as h}<option value={h}>{h} – {$t('v11.handler_' + h.replace('-', '_'))}</option>{/each}</select>{/if}
		<label for="we"><b>{$t('hdl.exts')}</b></label><input id="we" class="w bl" bind:value={exts} required spellcheck="false" autocapitalize="off" /><small>{$t('hdl.exts_help')}</small>
		<button class="btn primary sh" disabled={!!busy || !d} aria-busy={busy === 'add'}>{$t('hdl.add')}</button>
	</form>
	<h2>{$t(kind + '.own')}</h2>
	<table class="ct">{@render cols(mine, true)}<tbody>{#each mine.page as x (x.v)}<tr><td>{x.v}</td><td>{x.ext}</td><td><button class="linkbtn" disabled={!!busy} onclick={() => drop(x)}><Trash2 size={13} /> {$t('common.delete')}</button></td></tr>{:else}<tr><td colspan="3" class="none">{$t(d ? kind + '.none' : 'common.loading')}</td></tr>{/each}</tbody></table>
	<h2>{$t(kind + '.system')}</h2><p>{$t(kind + '.system_text')}</p>
	{#if mime}<ListBar tbl={all} bind:search={q} />{/if}
	<table class="ct">{@render cols(all, false)}<tbody>{#each all.page as x (x.v)}<tr><td style="width:50%">{x.v}</td><td>{x.ext}</td></tr>{:else}<tr><td colspan="2" class="none">{$t(d ? 'common.none' : 'common.loading')}</td></tr>{/each}</tbody></table>
</div>

<style>.bl { display: block; margin-bottom: 14px; } small { display: block; color: var(--muted); margin: -6px 0 16px; }</style>
