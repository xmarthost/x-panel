<script>
	// Server Profile: what this server is used for.
	import { Server } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let x = $state(null), pick = $state(''), busy = $state(false);
	let p = $derived(x?.profiles.find((i) => i.id === pick));
	const take = (r) => { x = r; pick = r.profile; };
	api.get('/admin/server-profile').then(take).catch(showErr);
	async function save(e) {
		e.preventDefault();
		if (!ask('support.prof_sure')) return;
		busy = true;
		try { take(await api.put('/admin/server-profile', { profile: pick })); ok('common.saved'); } catch (y) { showErr(y); }
		busy = false;
	}
</script>

<PageHead title={$t('tools.server_profile')} desc={$t('support.prof_desc')} icon={Server} />
{#if !x}<p class="muted">{$t('common.loading')}</p>
{:else}
	<p>{$t('support.prof_now')} <b>{$t('support.prof_' + x.profile)}</b></p>
	<form onsubmit={save}>
		<fieldset><legend class="vh">{$t('tools.server_profile')}</legend>
			{#each x.profiles as i}<label class="pr"><input type="radio" name="prof" value={i.id} bind:group={pick} disabled={i.id !== 'standard' && x.accounts > 0 && x.profile !== i.id} /> <span><b>{$t('support.prof_' + i.id)}</b>{#if i.id === 'standard'} ★{/if}<br /><span class="muted">{$t('support.prof_' + i.id + '_d')}</span></span></label>{/each}
		</fieldset>
		{#if x.accounts > 0}<div class="callout info">{$t('errors.profile_accounts')}</div>{/if}
		{#if p}
			<div class="gbox nar"><h3>{$t('support.prof_on')}</h3><div>{p.on.join(', ')}</div><h3>{$t('support.prof_off')}</h3><div>{p.off.join(', ') || $t('support.prof_none')}</div></div>
		{/if}
		<button class="btn primary" disabled={busy || pick === x.profile} aria-busy={busy}>{$t('support.prof_save')}</button>
	</form>
{/if}

<style>
	fieldset { border: 0; padding: 0; margin: 0 0 16px; }
	.pr { display: flex; gap: 10px; align-items: flex-start; padding: 8px 0; }
	.vh { position: absolute; clip-path: inset(50%); width: 1px; height: 1px; overflow: hidden; }
</style>
