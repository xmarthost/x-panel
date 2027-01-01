<script>
	// Restart Services: one page for each service, with a question first and the state afterwards.
	import { RefreshCw, CircleCheck, CircleX } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { u } from '$lib/nav.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, errText } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import NotFound from '$lib/pages/NotFound.svelte';
	let { params } = $props();
	const IS = { db: /mariadb|mysql/i, pgsql: /postgresql/i, dns: /powerdns|bind|named/i, ftp: /ftpd/i, http: /^(nginx|apache|litespeed|openlitespeed)$/i, imap: /dovecot/i, mail: /^(postfix|exim)$/i, php: /^PHP .*FPM$/i, ssh: /openssh/i, nginx: /^nginx$/i, spam: /^(rspamd|redis)$/i, virus: /clamav/i, cron: /^cron$/i };
	const re = $derived(IS[params.service]);
	let list = $state(null), busy = $state(''), res = $state(null);
	const load = () => api.get('/admin/services').then((l) => (list = l)).catch((e) => { list = []; showErr(e); });
	load();
	$effect(() => { params.service; res = null; });
	const mine = $derived((list ?? []).filter((s) => re?.test(s.name)));
	const title = $derived($t('tools.restart_' + params.service));
	async function go() {
		res = [];
		for (const s of mine) {
			busy = s.unit;
			const r = { s, ok: true };
			try { await api.post(`/admin/services/${s.unit}/restart`); } catch (e) { r.ok = false; r.text = errText(e); }
			// the panel's own API is away for a moment when it is the one that restarts
			for (let i = 0; i < 4 && !r.now; i++) { try { r.now = await api.get(`/admin/services/${s.unit}/report`); } catch (e) { await new Promise((ok) => setTimeout(ok, 1500)); } }
			r.ok = r.ok && !!r.now?.running;
			res = [...res, r];
		}
		busy = '';
	}
</script>

{#if !re}<NotFound />{:else}
<PageHead title={res ? $t('rst.title', { name: title }) : title} icon={RefreshCw} />
{#if res}
	<div class="out" aria-live="polite" aria-busy={!!busy}>
		{#each res as r (r.s.unit)}
			<p>{$t('rst.wait', { name: r.s.unit })} {$t('rst.done')}</p>
			{#if r.now}<h2>{$t('rst.status')}</h2><p class="in">{r.now.status}</p>
				<h2>{$t('rst.log')}</h2><div class="in log">{#each r.now.log as l}<div>{l}</div>{:else}<div class="muted">{$t('rst.nolog')}</div>{/each}</div>{/if}
			<p class="in end {r.ok ? 'ok' : 'bad'}">{#if r.ok}<CircleCheck size={16} /> {$t('rst.ok', { name: r.s.unit })}{:else}<CircleX size={16} /> {r.text || $t('rst.down', { name: r.s.unit })}{/if}</p>
		{/each}
		{#if busy}<p role="status">{$t('rst.wait', { name: busy })} <span class="dots" aria-hidden="true"></span></p>{/if}
	</div>
{:else if list && !mine.length}<p>{$t('rst.missing')}</p>
{:else if list}
	<p>{$t('rst.q', { names: mine.map((s) => s.name).join(', ') })}</p>{#if params.service === 'http' || params.service === 'db'}<p class="muted">{$t('rst.short')}</p>{/if}
	<button class="btn primary" onclick={go}>{$t('rst.yes')}</button>
{:else}<p class="muted">{$t('common.loading')}</p>{/if}
{/if}

<style>
	.out { font-size: 13px; line-height: 1.55; } .out p { margin: 0 0 14px; } .out h2 { font-size: 13px; font-weight: 700; margin: 0; } .in { margin-left: 14px !important; } .log { margin-bottom: 16px; overflow-wrap: anywhere; }
	.end { display: flex; align-items: center; gap: 8px; margin-bottom: 26px !important; } .ok :global(svg) { color: var(--green); } .bad :global(svg) { color: var(--red); }
	.dots::after { content: ''; animation: d 1.2s steps(4) infinite; } @keyframes d { 0% { content: ''; } 25% { content: '...'; } 50% { content: '......'; } 75% { content: '.........'; } }
</style>
