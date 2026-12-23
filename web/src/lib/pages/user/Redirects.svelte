<script>
	// Redirects: send visitors of a domain or of one page to another address.
	import { ArrowRightLeft, Trash2 } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import { TableState } from '$lib/table.svelte.js';
	import { matches } from '$lib/search.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import PageKeys from '$lib/components/PageKeys.svelte';
	let list = $state(null), domains = $state([]), busy = $state(false), typed = $state(''), search = $state('');
	const blank = () => ({ code: 301, domain_id: 0, path: '', target: '', www: 'both', wildcard: false });
	let f = $state(blank());
	async function load() { try { [list, domains] = await Promise.all([api.get('/user/redirects'), api.get('/user/domains')]); } catch (e) { list ??= []; showErr(e); } }
	load();
	const tbl = new TableState(() => (list ?? []).filter((r) => !search || matches([r.domain, r.path, r.target].join(' '), search)), { key: 'domain', size: 10 });
	async function add(e) {
		e.preventDefault(); busy = true;
		const to = f.target.trim();
		try { await api.post('/user/redirects', { ...f, www: f.domain_id ? f.www : 'both', target: /^https?:\/\//i.test(to) ? to : 'http://' + to }); ok('rdr.added'); f = blank(); await load(); } catch (err) { showErr(err); }
		busy = false;
	}
	async function del(r) {
		if (!ask('rdr.confirm', { from: (r.domain || $t('rdr.all')) + '/' + r.path })) return;
		try { await api.del('/user/redirects/' + r.id); ok('rdr.deleted'); load(); } catch (e) { showErr(e); }
	}
	const re = (r) => (r.path ? '^' + r.path.replace(/[.*+?^${}()|[\]\\]/g, '\\$&') + (r.wildcard ? '(?:/(.*))?$' : '/?$') : r.wildcard ? '^/(.*)$' : '^/$');
</script>

<PageHead title={$t('tools.redirects')} icon={ArrowRightLeft} />
<div class="cl">
	<p>{$t('rdr.lead')}</p>
	<h2>{$t('rdr.add_title')}</h2>
	<p>{$t('rdr.add_text')}</p>
	<form class="fm" onsubmit={add}>
		<label for="rc"><b>{$t('rdr.type')}</b></label><select id="rc" class="w" bind:value={f.code}><option value={301}>{$t('rdr.permanent')}</option><option value={302}>{$t('rdr.temporary')}</option></select>
		<label for="rd"><b>https?://(www.)?</b></label><select id="rd" class="w" bind:value={f.domain_id}><option value={0}>** {$t('rdr.all')} **</option>{#each domains as d}<option value={d.id}>{d.name}</option>{/each}</select>
		<div class="ig w p"><span class="ad">/</span><input bind:value={f.path} maxlength="1000" aria-label={$t('rdr.path')} autocapitalize="off" spellcheck="false" /></div>
		<label for="rt"><b>{$t('rdr.to')}</b></label><input id="rt" class="w" bind:value={f.target} required maxlength="2000" autocapitalize="off" spellcheck="false" />
		<fieldset disabled={!f.domain_id}><legend>{$t('rdr.www')}</legend>
			{#each ['only', 'both', 'no'] as k}<label><input type="radio" name="www" value={k} bind:group={f.www} /> {$t('rdr.www_' + k)}</label>{/each}</fieldset>
		<label class="wc"><input type="checkbox" bind:checked={f.wildcard} /> {$t('rdr.wildcard')}</label>
		<button class="btn primary sh" disabled={busy}>{$t('common.add')}</button>
	</form>
	<div class="nt"><b>{$t('rdr.note')}</b><ul><li>{$t('rdr.note_wild')}</li><li>{$t('rdr.note_loop')}</li></ul></div>
	<h2>{$t('rdr.list_title')}</h2>
	<form class="find" role="search" onsubmit={(e) => { e.preventDefault(); search = typed.trim(); tbl.reset(); }}><input type="search" class="w s" bind:value={typed} placeholder={$t('common.search')} aria-label={$t('common.search')} /><button class="btn primary sh">{$t('common.go')}</button></form>
	<div class="tw"><table class="ct">
		<thead><tr><th>{$t('domains.domain')}</th><th>{$t('rdr.dir')}</th><th>{$t('rdr.regex')}</th><th>{$t('rdr.url')}</th><th>{$t('rdr.status')}</th><th>{$t('rdr.type')}</th><th>{$t('rdr.match_www')}</th><th>{$t('rdr.wild')}</th><th>{$t('common.actions')}</th></tr></thead>
		<tbody>{#each tbl.page as r (r.id)}<tr><td>{r.domain || $t('rdr.all')}</td><td>/{r.path}</td><td><code>{re(r)}</code></td><td>{r.target}</td><td>{r.code}</td><td>{$t(r.code === 302 ? 'rdr.temp' : 'rdr.perm')}</td><td>{$t('rdr.m_' + r.www)}</td><td>{$t(r.wildcard ? 'common.yes' : 'common.no')}</td><td><button class="linkbtn" onclick={() => del(r)} aria-label={$t('common.delete') + ' ' + r.domain + '/' + r.path}><Trash2 size={13} /> {$t('common.delete')}</button></td></tr>
		{:else}<tr><td colspan="9" class="none">{$t(list ? 'rdr.none' : 'common.loading')}</td></tr>{/each}</tbody></table></div>
	<PageKeys {tbl} />
</div>

<style>
	.fm { display: grid; justify-items: start; } .fm > label { margin-top: 12px; } .p { margin-top: 28px; display: flex; } .ad { padding: 0 13px; display: grid; place-items: center; background: #eee; border: 1px solid #ccc; border-right: 0; border-radius: 4px 0 0 4px; } .p input { flex: 1; border-radius: 0 4px 4px 0; }
	fieldset { border: 0; padding: 0; margin: 14px 0 0; display: grid; } fieldset:disabled { opacity: .6; } legend { font-weight: 600; padding: 0; margin-bottom: 6px; } .wc { margin: 14px 0; } .nt { margin-top: 14px; } .nt ul { margin: 0; padding-left: 40px; }
	.s { width: 292px; }
</style>
