<script>
	// The pages visitors see instead of a website.
	import { FileText } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import Tabs from '$lib/components/Tabs.svelte';
	import Modal from '$lib/components/Modal.svelte';
	let pages = $state(null), tab = $state('default'), text = $state({}), busy = $state(false), view = $state(false), brand = $state({});
	let cur = $derived(pages?.find((p) => p.name === tab));
	function take(r, only) { pages = r.pages; for (const p of r.pages) if (!only || only === p.name) text[p.name] = p.content; }
	api.get('/admin/web-templates').then((r) => take(r)).catch(showErr);
	api.get('/admin/customization').then((r) => (brand = r)).catch(() => {});
	const esc = (v) => v.replace(/[&<>"']/g, (c) => '&#' + c.charCodeAt(0) + ';');
	// like Fill in templates/pages.go
	const fill = (s) => s.replace(/\[% IF contact %\]([\s\S]*?)\[% END %\]/g, (_, x) => (brand.help_url ? x : ''))
		.replaceAll('[% company %]', () => esc(brand.company || 'your hosting provider')).replaceAll('[% contact %]', () => esc(brand.help_url || ''));
	async function put(content) {
		busy = true;
		try { take(await api.put('/admin/web-templates/' + tab, { content }), tab); ok('common.saved'); } catch (e) { showErr(e); }
		busy = false;
	}
	async function reset() { if (await ask('wtp.reset_ask')) put(null); }
	async function upload(e) {
		const f = e.target.files[0]; if (!f) return;
		if (f.size > 512 * 1024) showErr({ code: 'invalid_web_page' }); else text[tab] = await f.text();
		e.target.value = '';
	}
</script>

<PageHead title={$t('tools.web_templates')} icon={FileText} />
<p>{$t('wtp.intro')}</p>
<Tabs bind:value={tab} label={$t('tools.web_templates')} items={['default', 'suspended', 'bandwidth'].map((n) => [n, $t('wtp.' + n)])} />
{#if cur}
	<p>{$t('wtp.' + tab + '_text')}</p>
	<p class="muted">{$t('wtp.file')} <code>/var/lib/xpanel/webtemplates/{tab}.tmpl</code></p>
	<p class="muted">{$t('wtp.marks')} <code>[% company %]</code> <code>[% contact %]</code> <code>[% IF contact %] … [% END %]</code></p>
	<textarea class="code" rows="22" spellcheck="false" aria-label={$t('wtp.' + tab)} bind:value={text[tab]}></textarea>
	<div class="b">
		<button class="btn" disabled={busy || text[tab] === cur.content} onclick={() => (text[tab] = cur.content)}>{$t('wtp.revert')}</button>
		<button class="btn" onclick={() => (view = true)}>{$t('wtp.preview')}</button>
		<button class="btn primary" disabled={busy || text[tab] === cur.content} aria-busy={busy} onclick={() => put(text[tab])}>{$t('common.save')}</button>
		<button class="btn" disabled={busy || !cur.changed} onclick={reset}>{$t('wtp.reset')}</button>
	</div>
	<label class="u">{$t('wtp.upload')} <input type="file" accept=".html,.htm,.tmpl,text/html" onchange={upload} /></label>
{:else}<p>{$t('common.loading')}</p>{/if}
<Modal bind:open={view} title={$t('wtp.preview')} width={900}><iframe title={$t('wtp.preview')} sandbox="" srcdoc={fill(text[tab] ?? '')}></iframe></Modal>

<style>
	p { font-size: 13.5px; } textarea { width: 100%; font-family: var(--mono, monospace); font-size: 12.5px; } .b { display: flex; flex-wrap: wrap; gap: 8px; margin: 12px 0 18px; }
	.u { display: block; font-weight: 600; } .u input { display: block; width: auto; margin-top: 6px; font-weight: 400; } iframe { width: 100%; height: 440px; border: 1px solid var(--border); background: #fff; }
</style>
