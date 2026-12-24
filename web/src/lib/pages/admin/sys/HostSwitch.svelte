<script>
	// One host security switch per page: /host/compilers, /host/smtp_restrict …
	import { Shield } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { u } from '$lib/nav.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import NotFound from '$lib/pages/NotFound.svelte';
	let { params } = $props();
	const PAGES = { compilers: 'compiler_access', traceroute: 'traceroute_tweak', forkbomb: 'fork_bomb', smtp_restrict: 'smtp_restrictions', ssh_password: 'ssh_password_auth' };
	let key = $derived(params.key);
	let list = $state(null), busy = $state(false), users = $state(false), add = $state(''), del = $state('');
	let x = $derived(list?.find((i) => i.key === key));
	let root = $derived(list?.find((i) => i.key === 'ssh_root_login'));
	$effect(() => { key; users = false; });
	api.get('/admin/host-tweaks').then((r) => (list = r.tweaks)).catch(showErr);
	async function set(k, on, user = '') {
		busy = true;
		try { list = (await api.put('/admin/host-tweaks', { key: k, on, user })).tweaks; add = del = ''; ok('common.saved'); } catch (e) { showErr(e); }
		busy = false;
	}
</script>

{#snippet button(k, on, text)}<button class="btn primary" disabled={busy} aria-busy={busy} onclick={() => set(k, on)}>{$t(text)}</button>{/snippet}

{#if PAGES[key]}
	<PageHead title={$t('tools.' + PAGES[key])} icon={Shield} />
	{#if !list}<p class="muted">{$t('common.loading')}</p>
	{:else if !x?.available}<p>{$t('sys.sw_' + key + '_desc')}</p><div class="callout">{$t('sys.sw_unavailable')}</div>
	{:else if key === 'compilers'}
		<p>{$t('sys.sw_compilers_desc')}</p>
		{#if !users}
			<div class="gbox nar"><h3>{$t('sys.status')}</h3><div>{$t(x.on ? 'sys.comp_on' : 'sys.comp_off')}</div><h3>{$t('sys.configure')}</h3><div>
				{@render button('compilers', !x.on, x.on ? 'sys.comp_disable' : 'sys.comp_enable')}
				{#if !x.on}<p class="more"><button class="linkbtn" onclick={() => (users = true)}>{$t('sys.comp_users')}</button></p>{/if}
			</div></div>
		{:else}
			<form class="gbox" onsubmit={(e) => { e.preventDefault(); set('compiler_user', false, del); }}><h3><label for="c-del">{$t('sys.comp_del')}</label></h3><div>
				<select id="c-del" size="8" bind:value={del}>{#each x.allowed ?? [] as a}<option>{a}</option>{/each}</select>
				<button class="btn primary" disabled={!del || busy}>{$t('sys.wheel_del_btn')}</button></div></form>
			<form class="gbox" onsubmit={(e) => { e.preventDefault(); set('compiler_user', true, add); }}><h3><label for="c-add">{$t('sys.comp_add')}</label></h3><div>
				<select id="c-add" size="8" bind:value={add}>{#each x.users ?? [] as a}<option>{a}</option>{/each}</select>
				<button class="btn primary" disabled={!add || busy}>{$t('sys.wheel_add_btn')}</button></div></form>
			<button class="linkbtn" onclick={() => (users = false)}>{$t('common.back')}</button>
		{/if}
	{:else if key === 'traceroute'}
		<p>{$t('sys.sw_traceroute_desc')}</p>
		<h2>{$t('sys.trace_status')}</h2>
		<div class="callout info">{$t(x.on ? 'sys.trace_on' : 'sys.trace_off')}</div>
		<table class="lt"><thead><tr><th><b>{$t('sys.binary')}</b></th><th><b>{$t('sys.permissions')}</b></th></tr></thead><tbody>
			{#each x.programs ?? [] as p}<tr><td>{p.path}</td><td>{p.mode}</td></tr>{/each}</tbody></table>
		<p class="after">{@render button('traceroute', !x.on, x.on ? 'sys.disable' : 'sys.enable')}</p>
	{:else if key === 'forkbomb'}
		<h4>{$t('sys.description')}</h4>
		<p>{$t('sys.sw_forkbomb_desc')}</p><p>{$t('sys.fork_advice')}</p>
		<p class="st">{$t('sys.status')}: <span class={x.on ? 'yes' : 'no'}>{$t(x.on ? 'sys.enabled' : 'sys.disabled')}</span> {@render button('forkbomb', !x.on, x.on ? 'sys.fork_disable' : 'sys.fork_enable')}</p>
	{:else if key === 'smtp_restrict'}
		<p>{$t('sys.sw_smtp_restrict_desc')}</p>
		<p><b>{$t(x.on ? 'sys.smtp_on' : 'sys.smtp_off')}</b></p>
		{@render button('smtp_restrict', !x.on, x.on ? 'sys.disable' : 'sys.enable')}
	{:else}
		<p><b>{$t(x.on ? 'sys.sshpw_on' : 'sys.sshpw_off')}</b> {$t('sys.sshpw_advice')} <a href={u('/root-keys')}>{$t('tools.root_ssh_keys')}</a></p>
		{@render button('ssh_password', !x.on, x.on ? 'sys.sshpw_disable' : 'sys.sshpw_enable')}
		{#if root?.available}
			<h2>{$t('sys.sw_ssh_root_login')}</h2>
			<p>{$t(root.on ? 'sys.sshroot_on' : 'sys.sshroot_off')}</p>
			<button class="btn primary" disabled={busy} onclick={() => { if (!root.on || ask('sys.sshroot_sure')) set('ssh_root_login', !root.on); }}>{$t(root.on ? 'sys.disable' : 'sys.enable')}</button>
		{/if}
	{/if}
{:else}<NotFound />{/if}

<style>
	h2 { font-size: 17px; font-weight: 400; margin: 28px 0 12px; } h4 { margin: 20px 0 8px; font-size: 14px; }
	.nar { width: 247px; } .more { margin: 10px 0 0; } .more button { text-align: left; } .after { margin-top: 20px; } .st { margin: 30px 18px; } .yes { color: var(--green-text, #3c763d); } .no { color: var(--red-text); }
	select { display: block; width: auto; min-width: 110px; padding: 2px 4px; background-image: none; margin-bottom: 4px; }
</style>
