<script>
	// Own links to external providers. Both panels.
	import { KeyRound } from '@lucide/svelte';
	import { page } from '$app/state';
	import { onMount } from 'svelte';
	import { api } from '$lib/api.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { goto } from '$lib/nav.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let d = $state(null), busy = $state(false);
	const load = () => api.get('/account/external').then((r) => (d = r)).catch(showErr);
	onMount(() => {
		const q = page.url.searchParams, bad = q.get('ext_error');
		if (bad) showErr({ code: /^[a-z_]{1,40}$/.test(bad) ? bad : 'internal_error' });
		else if (q.get('linked')) ok('ext.linked');
		if (bad || q.get('linked')) goto('/external-login', { replaceState: true });
		load();
	});
	async function link(p) {
		busy = true;
		try { location.href = (await api.post(`/account/external/${p.id}/link`)).url; }
		catch (e) { showErr(e); busy = false; }
	}
	async function unlink(p) {
		if (!ask('ext.unlink_sure', { name: p.name })) return;
		busy = true;
		try { await api.del('/account/external/' + p.id); await load(); } catch (e) { showErr(e); }
		busy = false;
	}
</script>

<PageHead title={$t('ext.mine')} icon={KeyRound} />
<p>{$t('ext.mine_text')}</p>
{#if !d}<p class="muted">{$t('common.loading')}</p>{:else if !d.providers.length}<div class="callout info">{$t('ext.none')}</div>{:else}
	<table class="lt"><thead><tr>{#each ['provider', 'identity', 'used'] as k}<th><b>{$t('ext.' + k)}</b></th>{/each}<th><b>{$t('common.actions')}</b></th></tr></thead><tbody>
		{#each d.providers as p (p.id)}{@const l = d.links.filter((x) => x.provider === p.id)}<tr><td>{p.name}</td>
			<td>{#each l as x}<div>{x.name}</div>{:else}<span class="muted">{$t('ext.not_linked')}</span>{/each}</td>
			<td>{#each l as x}<div>{$fmt.date(x.used_at)}</div>{/each}</td>
			<td>{#if l.length}<button class="linkbtn" disabled={busy} onclick={() => unlink(p)}>{$t('ext.unlink')}</button>{:else}<button class="linkbtn" disabled={busy} onclick={() => link(p)}>{$t('ext.link')}</button>{/if}</td></tr>{/each}</tbody></table>
{/if}
