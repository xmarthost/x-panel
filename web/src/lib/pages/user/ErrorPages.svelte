<script>
	// Error Pages: own pages for the error codes of a site.
	import { CircleArrowLeft } from '@lucide/svelte';
	import { tick } from 'svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import Tabs from '$lib/components/Tabs.svelte';
	// the names HTTP itself gives the codes
	const NAMES = { 400: 'Bad Request', 401: 'Unauthorized', 402: 'Payment Required', 403: 'Forbidden', 404: 'Not Found', 405: 'Method Not Allowed', 406: 'Not Acceptable', 407: 'Proxy Authentication Required', 408: 'Request Timeout', 409: 'Conflict', 410: 'Gone', 411: 'Length Required', 412: 'Precondition Failed', 413: 'Content Too Large', 414: 'URI Too Long', 415: 'Unsupported Media Type', 416: 'Range Not Satisfiable', 417: 'Expectation Failed', 421: 'Misdirected Request', 422: 'Unprocessable Content', 423: 'Locked', 424: 'Failed Dependency', 425: 'Too Early', 426: 'Upgrade Required', 428: 'Precondition Required', 429: 'Too Many Requests', 431: 'Request Header Fields Too Large', 451: 'Unavailable For Legal Reasons', 500: 'Internal Server Error', 501: 'Not Implemented', 502: 'Bad Gateway', 503: 'Service Unavailable', 504: 'Gateway Timeout', 505: 'HTTP Version Not Supported', 506: 'Variant Also Negotiates', 507: 'Insufficient Storage', 508: 'Loop Detected', 510: 'Not Extended', 511: 'Network Authentication Required' };
	const TAGS = [['referrer', 'HTTP_REFERER'], ['ip', 'REMOTE_ADDR'], ['url', 'REQUEST_URI'], ['server', 'SERVER_NAME'], ['browser', 'HTTP_USER_AGENT'], ['code', 'REDIRECT_STATUS']];
	let sites = $state(null), id = $state(0), tab = $state('common'), code = $state(''), text = $state(''), busy = $state(false), box = $state();
	api.get('/user/web/extras').then((r) => { sites = r.domains ?? []; id = sites[0]?.id ?? 0; }).catch((e) => { sites = []; showErr(e); });
	const site = $derived((sites ?? []).find((s) => s.id === id));
	const codes = $derived((site?.error_codes ?? []).map(String).filter((c) => tab === 'all' || ['400', '401', '403', '404', '500'].includes(c)));
	function edit(c) { code = c; text = site.error_pages?.[c] ?? ''; }
	async function put(v) {
		busy = true;
		try { const pages = { ...site.error_pages, [code]: v }; const r = await api.put(`/user/web/${id}/error-pages`, { pages: Object.fromEntries(Object.entries(pages).filter(([, x]) => x?.trim())) }); sites = sites.map((s) => (s.id === r.id ? r : s)); ok(v ? 'epg.saved' : 'epg.removed', { code }); code = ''; } catch (e) { showErr(e); }
		busy = false;
	}
	async function insert(name) { const s = `<!--#echo var="${name}" -->`, a = box.selectionStart, b = box.selectionEnd; text = text.slice(0, a) + s + text.slice(b); await tick(); box.focus(); box.setSelectionRange(a + s.length, a + s.length); }
</script>

<PageHead title={$t('tools.error_pages')} />
<div class="cl">
{#if !code}
	<p>{$t('epg.intro')}</p><p>{$t('epg.intro2')}</p>
	<h2>{$t('epg.step1')}</h2><label for="es"><b>{$t('epg.managing')}</b></label><select id="es" class="w" bind:value={id} disabled={!sites?.length}>{#each sites ?? [] as s}<option value={s.id}>{s.domain}</option>{:else}<option value={0}>{$t(sites ? 'zed.no_domains' : 'common.loading')}</option>{/each}</select>
	<h2>{$t('epg.step2', { domain: site?.domain ?? '' })}</h2>
	<Tabs items={[['common', $t('epg.common')], ['all', $t('epg.all')]]} bind:value={tab} label={$t('tools.error_pages')} />
	<ul>{#each codes as c}<li><button class="linkbtn" onclick={() => edit(c)}>{c} ({NAMES[c] ?? 'HTTP'})</button>{#if site.error_pages?.[c]} <span class="badge green">{$t('epg.own')}</span>{/if}</li>{/each}</ul>
{:else}
	<h2 class="first">{$t('epg.editing', { code, domain: site.domain })}</h2>
	<p>{$t('epg.tags')}</p>
	<div class="tg">{#each TAGS as [k, v]}<button type="button" class="btn sh" onclick={() => insert(v)}>{$t('epg.t_' + k)}</button>{/each}</div>
	<form onsubmit={(e) => { e.preventDefault(); put(text); }}>
		<label for="ep"><b>{$t('epg.html')}</b></label><textarea id="ep" bind:this={box} rows="18" bind:value={text} maxlength="65536" required spellcheck="false"></textarea>
		<button class="btn primary sh" disabled={busy} aria-busy={busy}>{$t('common.save')}</button>
		{#if site.error_pages?.[code]}<button type="button" class="btn sh" disabled={busy} onclick={() => ask('epg.remove_q', { code }) && put('')}>{$t('epg.default')}</button>{/if}
	</form>
	<p class="back"><button class="linkbtn" onclick={() => (code = '')}><CircleArrowLeft size={15} /> {$t('common.go_back')}</button></p>
{/if}
</div>

<style>ul { list-style: none; margin: 0; padding: 0; } li { padding: 7px 0; } .tg { display: flex; flex-wrap: wrap; gap: 8px; margin-bottom: 20px; } textarea { display: block; width: 100%; font: 13px/18px monospace; margin-bottom: 14px; }</style>
