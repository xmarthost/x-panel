<script>
	// Email Routing: whether this server keeps a domain's mail or passes it on.
	import { untrack } from 'svelte';
	import { Route, Info, SquareChevronDown } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { u } from '$lib/nav.js';
	import { showErr, ok } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let { params } = $props();
	let data = $state(null);
	let name = $state(untrack(() => params?.domain ?? '')); // set when the administrator chose the domain
	let mode = $state('');
	let busy = $state(false);
	let more = $state({});
	async function load() { try { data = await api.get('/user/email/routing'); if (!data.domains.some((d) => d.domain === name)) name = data.domains[0]?.domain ?? ''; mode = cur?.mode ?? ''; } catch (e) { showErr(e); } }
	let cur = $derived(data?.domains.find((d) => d.domain === name));
	load();
	async function save(e) {
		e.preventDefault(); busy = true;
		try {
			const r = await api.put('/user/email/routing/' + encodeURIComponent(name), { mode });
			ok(r.status === 'not_installed' ? 'v11.routing_saved_pending' : 'v11.routing_saved', { domain: name, mode: $t('v11.routing_' + r.effective) });
			await load();
		} catch (err) { showErr(err); }
		busy = false;
	}
</script>

<PageHead title={$t('tools.email_routing')} icon={Route} />
<div class="cl">
	<p>{$t('rte.lead')}</p>
	<div class="note"><span><Info size={16} /></span><div><b>{$t('rte.note')}</b> {$t('rte.mx_text')} <a href={u('/dns')}>{$t('tools.zone_editor')}</a></div></div>
	{#if data && !cur}<p>{$t('v11.no_mail_domains')}</p>{:else if cur}
		<form onsubmit={save}>
			<h4>{$t('domains.domain')}</h4>
			{#if data.domains.length > 1}<select class="w dm" bind:value={name} onchange={() => (mode = cur.mode)} aria-label={$t('domains.domain')}>{#each data.domains as d}<option>{d.domain}</option>{/each}</select>{:else}<p class="dm">{name}</p>{/if}
			<p class="dm mx">MX: {cur.mx.join(', ') || '—'}{#if cur.mx.length}{' '}({$t(cur.mx_local ? 'v11.mx_local' : 'v11.mx_remote')}){/if}</p>
			<h4>{$t('rte.configure')}</h4>
			{#each data.modes as m}
				<div class="o"><label><input type="radio" name="mode" value={m} bind:group={mode} /> <span class:on={m === cur.mode}>{$t('rte.' + m)}</span></label><button type="button" class="linkbtn" aria-expanded={!!more[m]} onclick={() => (more[m] = !more[m])}>{$t('rte.more')} <SquareChevronDown size={16} /></button></div>
				{#if more[m]}<p class="ex">{$t('rte.' + m + '_help')}{#if m === 'auto' && cur.mode === 'auto'} {$t('rte.auto_now', { mode: $t('rte.' + cur.effective) })}{/if}</p>{/if}
			{/each}
			<button class="btn primary sh ch" disabled={busy || mode === cur.mode}>{$t('common.change')}</button>
			<p class="b">{$t('rte.bold')}</p>
		</form>
	{/if}
</div>

<style>
	h4 { font-size: 18px; font-weight: 600; margin: 26px 0 10px; }
	.dm { margin-left: 15px; }
	.mx { font-size: 13px; color: var(--muted); }
	.o { display: flex; gap: 16px; align-items: center; margin: 0 0 18px 15px; line-height: 21px; }
	.o label { display: flex; gap: 8px; align-items: center; }
	.o .linkbtn { display: inline-flex; gap: 4px; align-items: center; }
	.on { font-weight: 600; }
	.ex { margin: -8px 0 18px 38px; max-width: 640px; color: var(--text-2); font-size: 13.5px; }
	.ch { margin-left: 5px; }
	.b { margin: 5px 0 0 5px; color: var(--muted); }
</style>
