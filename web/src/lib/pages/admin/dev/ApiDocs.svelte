<script>
	// API Documentation: every function of this server, from its own description.
	import { BookOpen } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { page } from '$app/state';
	import { u } from '$lib/nav.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import { showErr } from '$lib/util.js';
	let doc = $state(null), fn = $state(null), q = $state(''), open = $state('');
	fetch(u('/openapi.json')).then((r) => (r.ok ? r.json() : Promise.reject(new Error(r.statusText)))).then((d) => (doc = d)).catch(showErr);
	api.get('/admin/compat/functions').then((r) => (fn = r)).catch(() => {});
	let ops = $derived(Object.entries(doc?.paths ?? {}).flatMap(([path, m]) => Object.entries(m).filter(([k]) => ['get', 'post', 'put', 'patch', 'delete'].includes(k)).map(([method, o]) => ({ path, method: method.toUpperCase(), tag: o.tags?.[0] ?? '', text: o.summary ?? '', body: o.requestBody?.content?.['application/json']?.schema?.$ref?.split('/').pop() }))));
	// two books: the server (administrators) and one account
	const user = $derived(page.url.searchParams.get('for') === 'user');
	let hits = $derived(ops.filter((o) => !(user ? /\/admin\//  : /\/user\//).test(o.path) && (!q || (o.path + ' ' + o.text + ' ' + o.method).toLowerCase().includes(q.toLowerCase()))));
	let tags = $derived([...new Set(hits.map((o) => o.tag))].sort());
	const fields = (n) => Object.entries(doc?.components?.schemas?.[n]?.properties ?? {}).map(([k, v]) => k + ': ' + (v.type ?? 'object')).join(', ');
</script>

<PageHead title={$t(user ? 'tools.api_docs_user' : 'tools.api_docs')} desc={$t('devt.api_desc')} icon={BookOpen} />
<p>{$t('devt.api_auth')} <a href={u('/api-tokens')}>{$t('tools.admin_tokens')}</a> · <a href={u('/openapi.json')} target="_blank" rel="noopener">openapi.json</a></p>
<pre>curl -H "Authorization: Bearer TOKEN" https://{location.hostname}:{user ? '2083/api/v1/user/domains' : '2087/api/v1/admin/accounts'}</pre>
<input class="input" type="search" bind:value={q} placeholder={$t('common.search')} aria-label={$t('common.search')} />
{#if !doc}<p class="muted">{$t('common.loading')}</p>
{:else}
	{#each tags as g (g)}
		{@const l = hits.filter((o) => o.tag === g)}
		<h3><button class="linkbtn" aria-expanded={!!q || open === g} onclick={() => (open = open === g ? '' : g)}>{g} ({l.length})</button></h3>
		{#if q || open === g}
			<table class="lt"><thead><tr><th>{$t('devt.method')}</th><th>{$t('devt.path')}</th><th>{$t('devt.does')}</th></tr></thead>
				<tbody>{#each l as o}<tr><td>{o.method}</td><td class="p">{o.path}</td><td>{o.text}{#if o.body && fields(o.body)}<div class="muted">{fields(o.body)}</div>{/if}</td></tr>{/each}</tbody></table>
		{/if}
	{:else}<p>{$t('common.none')}</p>{/each}
{/if}
{#if fn}
	<h2>{$t('devt.layer')}</h2>
	<p>{$t('devt.layer_api')}</p>
	{#each user ? [['uapi', fn.uapi], ['cpapi2', fn.api2]] : [['whmapi1', fn.whm]] as [n, l]}<h3>{n}</h3><p class="fn">{#each l as x}<code>{x}</code>{' '}{/each}</p>{/each}
{/if}

<style>
	.p { font-family: monospace; font-size: 12px; word-break: break-all; }
	.fn { line-height: 2; overflow-wrap: anywhere; }
	input { max-width: 420px; margin: 8px 0 12px; }
	pre { white-space: pre-wrap; }
</style>
