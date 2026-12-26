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
		const out = [];
		for (const s of mine) { busy = s.name; try { await api.post(`/admin/services/${s.unit}/restart`); out.push({ s, ok: true }); } catch (e) { out.push({ s, ok: false, text: errText(e) }); } }
		await load();
		res = out.map((r) => { const now = list.find((x) => x.unit === r.s.unit); return { ...r, ok: r.ok && now?.active === 'active', since: now?.since_unix }; }); busy = '';
	}
</script>

{#if !re}<NotFound />{:else}
<PageHead {title} icon={RefreshCw} />
{#if busy}<p role="status" class="w" aria-busy="true">{$t('rst.wait', { name: busy })}</p>
{:else if res}
	{#each res as r}<div class="alert {r.ok ? 'ok' : 'error'}" role="status">{#if r.ok}<CircleCheck size={18} />{:else}<CircleX size={18} />{/if}<div><b>{r.s.name}</b>: {r.ok ? $t('rst.ok') : r.text || $t('rst.down')}{#if r.since}<br /><span class="small">{$t('rst.since', { time: new Date(r.since * 1000).toLocaleString() })}</span>{/if}</div></div>{/each}
	<p><a href={u('/service-status')}>{$t('tools.service_status')}</a></p>
{:else if list && !mine.length}<p>{$t('rst.missing')}</p>
{:else if list}
	<p>{$t('rst.q', { names: mine.map((s) => s.name).join(', ') })}</p>{#if params.service === 'http' || params.service === 'db'}<p class="muted">{$t('rst.short')}</p>{/if}
	<button class="btn primary" onclick={go}>{$t('rst.yes')}</button>
{:else}<p class="muted">{$t('common.loading')}</p>{/if}
{/if}
