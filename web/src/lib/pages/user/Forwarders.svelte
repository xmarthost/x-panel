<script>
	// Forwarders: the lists, "Add a New Forwarder" and "Add a New Domain Forwarder".
	import { Forward, Trash2, CircleArrowLeft } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok, ask, qs } from '$lib/util.js';
	import { TableState } from '$lib/table.svelte.js';
	import { EMAIL_LOCAL_PATTERN } from '$lib/validate.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import PageKeys from '$lib/components/PageKeys.svelte';
	import Destination from '$lib/components/Destination.svelte';

	let { realm } = $props();
	const web = realm === 'webmail'; // one mailbox: another address only
	let list = $state(null);
	let domains = $state([]);
	let own = $state('');
	let view = $state(qs('new') === '1' ? 'add' : 'list'); // list | add | domain
	let managing = $state('');
	let typed = $state('');
	let search = $state('');
	let busy = $state(false);
	let f = $state({ source: '', domain: '', destination: '', other: '' });

	async function load() {
		try { let accounts; [list, { domains, accounts }] = await Promise.all([api.get('/user/email/forwarders'), api.get('/user/email/accounts')]); f.domain ||= domains[0] ?? ''; if (web) own = accounts[0]?.email ?? ''; }
		catch (e) { list ??= []; showErr(e); }
	}
	load();
	const mine = (x) => !managing || x.source.endsWith('@' + managing);
	const tbl = new TableState(() => (list ?? []).filter((x) => !x.source.startsWith('@') && mine(x) && (x.source + ' ' + x.destination).toLowerCase().includes(search)), { key: 'source', size: 10 });
	let whole = $derived((list ?? []).filter((x) => x.source.startsWith('@') && x.destination.startsWith('@') && mine(x)));
	const shown = (d) => (d.startsWith(':fail:') ? $t('dst.to_fail', { text: d.slice(6).trim() }) : d === ':system:' ? $t('dst.to_system') : d === ':blackhole:' ? $t('dst.to_blackhole') : d.startsWith('|') ? $t('dst.to_pipe', { program: d.slice(1) }) : d.replace(/^@/, ''));

	function go(v) { f = { source: own.split('@')[0], domain: managing || domains[0] || '', destination: '', other: '' }; view = v; scrollTo(0, 0); }
	async function save(e) {
		e.preventDefault(); busy = true;
		const body = view === 'add' ? { source: f.source.trim(), domain: f.domain, destination: f.destination } : { source: '*', domain: f.domain, destination: '@' + f.other.trim().replace(/^@/, '') };
		try { await api.post('/user/email/forwarders', body); ok('fwd.added', { src: (view === 'add' ? body.source : '') + '@' + f.domain }); view = 'list'; load(); }
		catch (err) { showErr(err); }
		busy = false;
	}
	async function del(x) {
		if (!ask('fwd.confirm_delete', { src: x.source, dst: shown(x.destination) })) return;
		try { await api.del('/user/email/forwarders/' + x.id); ok('common.deleted'); load(); } catch (err) { showErr(err); }
	}
</script>

<PageHead title={$t('fwd.title')} icon={Forward} />
<div class="cl">
{#if view === 'list'}
	{#if !web}<label for="mng"><b>{$t('fwd.managing')}</b></label>
	<select id="mng" class="w" bind:value={managing}><option value="">{$t('fwd.all_domains')}</option>{#each domains as d}<option>{d}</option>{/each}</select>{/if}
	<h2>{$t('fwd.create_title')}</h2>
	<button class="btn primary sh" disabled={!domains.length} onclick={() => go('add')}>{$t('fwd.add')}</button>{#if !web} <button class="btn primary sh" disabled={!domains.length} onclick={() => go('domain')}>{$t('fwd.add_domain')}</button>{/if}
	<h2>{$t('fwd.list_title')}</h2>
	<p>{$t('fwd.list_text')}</p>
	<form class="find" role="search" onsubmit={(e) => { e.preventDefault(); search = typed.trim().toLowerCase(); tbl.reset(); }}><input type="search" class="w" bind:value={typed} placeholder={$t('common.search')} aria-label={$t('common.search')} /><button class="btn primary sh">{$t('common.go')}</button></form>
	<div class="tw"><table class="ct">
		<thead><tr><th style="width:35%">{$t('fwd.address')}</th><th style="width:35%">{$t('fwd.forward_to')}</th><th>{$t('common.actions')}</th></tr></thead>
		<tbody>{#each tbl.page as x (x.id)}<tr><td>{x.source}</td><td>{shown(x.destination)}</td><td><button class="linkbtn" onclick={() => del(x)} aria-label={$t('fwd.delete_named', { src: x.source })}><Trash2 size={13} /> {$t('common.delete')}</button></td></tr>
		{:else}<tr><td colspan="3" class="none">{list ? $t('fwd.none') : $t('common.loading')}</td></tr>{/each}</tbody>
	</table></div>
	<PageKeys {tbl} />
	{#if !web}<h2>{$t('fwd.domain_title')}</h2>
	<p>{$t('fwd.domain_text')}</p>
	<div class="tw"><table class="ct">
		<thead><tr><th style="width:32%">{$t('domains.domain')}</th><th style="width:41%">{$t('fwd.forward_to')}</th><th>{$t('common.delete')}</th></tr></thead>
		<tbody>{#each whole as x (x.id)}<tr><td>{x.source.slice(1)}</td><td>{shown(x.destination)}</td><td><button class="linkbtn" onclick={() => del(x)} aria-label={$t('fwd.delete_named', { src: x.source })}><Trash2 size={13} /> {$t('common.delete')}</button></td></tr>
		{:else}<tr><td colspan="3" class="none">{list ? $t('fwd.none_domain') : $t('common.loading')}</td></tr>{/each}</tbody>
	</table></div>{/if}
{:else}
	<form onsubmit={save}>
		<h2 class="first">{$t(view === 'add' ? 'fwd.add_title' : 'fwd.add_domain_title')}</h2>
		{#if view === 'add'}
			<h3>{$t('fwd.address_h')}</h3>
			<label for="fsrc"><b>{$t('fwd.address_label')}</b></label>
			<div class="ig w2"><input id="fsrc" bind:value={f.source} readonly={web} required maxlength="63" autocapitalize="off" spellcheck="false" pattern={EMAIL_LOCAL_PATTERN} data-err="errors.invalid_email_local" /><span class="at">@</span></div>
			<label for="fdom"><b>{$t('domains.domain')}</b></label>
			<select id="fdom" class="w2" bind:value={f.domain}>{#each domains as d}<option>{d}</option>{/each}</select>
			<h3>{$t('fwd.destination')}</h3>
			{#if web}<label for="fto"><b>{$t('dst.address')}</b></label><input id="fto" type="email" class="w2 gap" bind:value={f.destination} required maxlength="254" />{:else}<Destination bind:value={f.destination} />{/if}
		{:else}
			<p>{$t('fwd.domain_help')}</p>
			<label for="fdom2"><b>{$t('domains.domain')}</b></label>
			<select id="fdom2" class="w2" bind:value={f.domain}>{#each domains as d}<option>{d}</option>{/each}</select>
			<label for="foth"><b>{$t('fwd.domain_to')}</b></label>
			<input id="foth" class="w2 gap" bind:value={f.other} required maxlength="253" placeholder="example.com" autocapitalize="off" spellcheck="false" />
		{/if}
		<button class="btn primary sh" disabled={busy}>{$t(view === 'add' ? 'fwd.add' : 'fwd.add_domain')}</button>
		<p class="back"><button type="button" class="linkbtn" onclick={() => (view = 'list')}><CircleArrowLeft size={14} /> {$t('dlv.back')}</button></p>
	</form>
{/if}
</div>
