<script>
	// Functions that start with a domain: Park a Domain and Email Routing Configuration.
	import { api } from '$lib/api.js';
	import { allDomains } from '$lib/accounts.js';
	import { goto } from '$lib/nav.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr } from '$lib/util.js';
	let { fn } = $props(); // park | routing
	let list = $state(null), q = $state(''), pick = $state(''), typed = $state(''), name = $state('');
	let busy = $state(false), done = $state('');
	$effect(() => { allDomains(fn === 'park' ? 'kind=main,addon,sub' : 'kind=main,addon,alias').then((l) => (list = l)).catch(showErr); });
	let hits = $derived((list ?? []).filter((d) => !q || (d.name + ' ' + d.username).includes(q.trim().toLowerCase())));
	const byName = (n) => list?.find((d) => d.name === n.trim().toLowerCase());
	function edit(e) {
		e.preventDefault();
		const d = byName(pick);
		if (d) goto('/for/routing?' + new URLSearchParams({ account: d.user_id, domain: d.name }));
	}
	async function park(e) {
		e.preventDefault();
		const on = typed.trim() || pick, d = byName(on);
		if (!d) return showErr({ code: 'not_found' });
		busy = true; done = '';
		try {
			await api.post('/admin/as/' + d.user_id + '/user/domains', { name: name.trim().toLowerCase(), kind: 'alias', parent_id: d.id });
			done = $t('dfn.parked', { name: name.trim(), on: d.name }); name = '';
		} catch (x) { showErr(x); }
		busy = false;
	}
</script>

{#if !list}<p class="muted">{$t('common.loading')}</p>
{:else if fn === 'park'}
	<p>{$t('dfn.park_lead')}</p>
	{#if done}<div class="callout good" role="status">{done}</div>{/if}
	<form onsubmit={park} onreset={() => { typed = pick = name = ''; }}>
		<h3>{$t('dfn.on')}</h3>
		<label for="d-t">{$t('dfn.type')}</label><input id="d-t" class="input" bind:value={typed} placeholder="example.com" autocapitalize="off" spellcheck="false" />
		<label for="d-s">{$t('dfn.or')}</label>
		<select id="d-s" size="10" bind:value={pick} disabled={!!typed.trim()}>{#each list as d (d.id)}<option value={d.name}>{d.name} ({d.username})</option>{/each}</select>
		<h3>{$t('dfn.new')}</h3>
		<input class="input" bind:value={name} required aria-label={$t('dfn.new')} placeholder="example.net" autocapitalize="off" spellcheck="false" />
		<p class="line"><button class="btn primary" disabled={busy || !(typed.trim() || pick)} aria-busy={busy}>{$t('dfn.submit')}</button> <button class="btn" type="reset">{$t('dfn.reset')}</button></p>
	</form>
{:else}
	<p>{$t('dfn.mx_lead')}</p>
	<form onsubmit={edit}>
		<input type="search" class="input" bind:value={q} placeholder={$t('common.search')} aria-label={$t('common.search')} />
		<div class="lst">{#each hits as d (d.id)}<label><input type="radio" name="dom" value={d.name} bind:group={pick} /> <b>{d.name}</b> ({d.username})</label>{:else}<p>{$t('common.none')}</p>{/each}</div>
		<button class="btn primary" disabled={!pick}>{$t('common.edit')}</button>
	</form>
{/if}

<style>
	label { display: block; margin: 8px 0 4px; }
	.input, select { width: 100%; max-width: 420px; }
	select { height: auto; background-image: none; padding-right: 8px; }
	h3 { margin: 18px 0 6px; }
	.lst { max-width: 560px; max-height: 420px; overflow: auto; border: 1px solid var(--border); padding: 8px 12px; margin: 10px 0 14px; background: var(--card); }
</style>
