<script>
	// Initial Quota Setup: disk limits of the accounts, enforced by the kernel.
	import { HardDrive } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { u } from '$lib/nav.js';
	import { showErr } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let x = $state(null), busy = $state(false), done = $state(null);
	const load = () => api.get('/admin/quota-setup').then((r) => (x = r.mounts)).catch(showErr);
	load();
	let todo = $derived((x ?? []).some((m) => m.supported && !m.on));
	async function go() {
		busy = true;
		try { done = await api.post('/admin/quota-setup'); await load(); } catch (e) { showErr(e); }
		busy = false;
	}
</script>

<PageHead title={$t('tools.quota_setup')} desc={$t('support.quota_desc')} icon={HardDrive} />
{#if !x}<p class="muted">{$t('common.loading')}</p>
{:else}
	<table class="lt"><thead><tr><th>{$t('support.partition')}</th><th>{$t('support.fs')}</th><th>{$t('support.quotas')}</th></tr></thead>
		<tbody>{#each x as m}<tr class:warn={!m.on}><td>{m.mount}</td><td>{m.type}</td><td>{$t(m.on ? 'support.q_on' : m.supported ? 'support.q_off' : 'support.q_no')}</td></tr>{/each}</tbody></table>
	{#if done?.reboot}<div class="callout">{$t('support.q_reboot')} <a href={u('/reboot')}>{$t('groups.system_reboot')}</a></div>{/if}
	{#if todo && !done}
		<div class="callout info">{$t('support.q_warn')}</div>
		<button class="btn primary" disabled={busy} aria-busy={busy} onclick={go}>{$t('support.q_go')}</button>
	{:else if !todo && x.every((m) => m.on)}<div class="callout good">{$t('support.q_fine')}</div>{/if}
	{#if done?.log}<pre>{done.log}</pre>{/if}
{/if}

<style>
	pre { white-space: pre-wrap; font-size: 12px; }
</style>
