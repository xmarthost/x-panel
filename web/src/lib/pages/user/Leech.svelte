<script>
	// Leech Protection: a login of a protected folder that too many places use is stopped.
	import { Pencil, Lock, CircleArrowLeft } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { u } from '$lib/nav.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	import { loadSites, showing, ruleOf, replaced, dirAsked } from '$lib/websites.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import FolderTable from '$lib/components/FolderTable.svelte';
	import FolderMenu from '$lib/components/FolderMenu.svelte';
	let sites = $state(null), path = $state(''), cur = $state(null), hidden = $state(false), busy = $state('');
	let max = $state(4), url = $state(''), mail = $state(false), email = $state(''), off = $state(true);
	loadSites().then((r) => { sites = r; const dir = dirAsked(r); if (dir && !cur) edit({ path: dir }); }).catch((e) => { sites = []; showErr(e); });
	const rule = (p) => ruleOf(sites, p, 'privacy');
	const now = $derived(cur ? rule(cur.path) : null);
	function edit(e) { cur = e; const r = rule(e.path); max = r?.leech_max || 4; url = r?.leech_url ?? ''; email = r?.leech_email ?? ''; mail = !!email; off = r?.leech_max ? r.leech_disable !== false : true; }
	async function each(what, fn, msg) { busy = what; try { for (const x of showing(sites, cur.path)) { if (!(x.s.privacy ?? []).some((p) => p.path === x.url)) continue; const r = await fn(x); if (r?.id) sites = replaced(sites, r); } ok(msg); } catch (e) { showErr(e); } busy = ''; }
	const save = (n) => each(n ? 'on' : 'off', ({ s, url: p }) => api.put(`/user/web/${s.id}/leech`, { path: p, leech_max: n, url: url.trim(), email: mail ? email.trim() : '', disable: off }), n ? 'lch.saved' : 'lch.stopped');
	const again = (name) => each('u' + name, ({ s, url: p }) => api.post(`/user/web/${s.id}/leech/enable`, { path: p, user: name }), 'lch.again_ok');
</script>

<PageHead title={$t('tools.leech_protection')} />
<div class="cl">
{#if !cur}
	<p>{$t('lch.intro')}</p><p>{$t('lch.walk')}</p>
	<FolderTable bind:path self {hidden}>
		{#snippet bar()}<FolderMenu bind:hidden />{/snippet}
		{#snippet head()}<th style="width:25%">{$t('lch.protected')}</th><th style="width:19%">{$t('common.actions')}</th>{/snippet}
		{#snippet row(e)}{@const r = rule(e.path)}<td>{#if r?.leech_max}<Lock size={13} /> {$t('common.yes')}{:else}{$t('common.no')}{/if}</td><td><button class="btn sm ob" disabled={!showing(sites, e.path).length} title={showing(sites, e.path).length ? undefined : $t('prv.no_site')} onclick={() => edit(e)}><Pencil size={13} /> {$t('common.edit')}</button></td>{/snippet}
	</FolderTable>
{:else}
	<p>{$t('lch.intro')}</p>
	<p><b>{$t(now?.leech_max ? 'lch.is_on' : 'lch.is_off', { dir: '/' + cur.path })}</b></p>
	{#if !now}<div class="callout">{$t('lch.need_pw')} <a href={u('/web/privacy')}>{$t('tools.directory_privacy')}</a></div>
	{:else}
		<h2>{$t('lch.setup')}</h2>
		<form onsubmit={(e) => { e.preventDefault(); save(Number(max)); }}>
			<label for="lm"><b>{$t('lch.max')}</b></label><input id="lm" class="w" type="number" min="1" max="1000" required bind:value={max} /><small>{$t('lch.max_help')}</small>
			<label for="lu"><b>{$t('lch.url')}</b></label><input id="lu" class="w" type="url" bind:value={url} placeholder="https://" /><small>{$t('lch.url_help')}</small>
			<label class="ck"><input type="checkbox" bind:checked={mail} /> {$t('lch.mail')}</label><input class="w" type="email" aria-label={$t('lch.mail')} disabled={!mail} required={mail} bind:value={email} />
			<label class="ck" style="margin-top:16px!important"><input type="checkbox" bind:checked={off} /> {$t('lch.disable')}</label><small class="in">{$t('lch.disable_help')}</small>
			<button class="btn primary sh" disabled={!!busy} aria-busy={busy === 'on'}>{$t(now.leech_max ? 'common.save' : 'common.enable')}</button>
			{#if now.leech_max}<button type="button" class="btn sh" disabled={!!busy} aria-busy={busy === 'off'} onclick={() => save(0)}>{$t('common.disable')}</button>{/if}
		</form>
		{#if now.disabled?.length || now.leeched?.length}<h2>{$t('lch.caught')}</h2><table class="ct us"><thead><tr><th>{$t('common.username')}</th><th>{$t('common.actions')}</th></tr></thead><tbody>{#each [...new Set([...(now.disabled ?? []), ...(now.leeched ?? [])])] as n}<tr><td>{n}</td><td><button class="linkbtn" disabled={!!busy} aria-busy={busy === 'u' + n} onclick={() => again(n)}>{$t('lch.again')}</button></td></tr>{/each}</tbody></table>{/if}
	{/if}
	<p class="back"><button class="linkbtn" onclick={() => (cur = null)}><CircleArrowLeft size={15} /> {$t('common.go_back')}</button></p>
{/if}
</div>

<style>small { display: block; color: var(--muted); margin: 6px 0 16px; } small.in { margin-left: 20px; } .ck { margin: 4px 0 8px !important; } input.w { display: block; } .us { max-width: 760px; } .ob { text-transform: uppercase; } .callout { max-width: 760px; }</style>
