<script>
	// Edit System Mail Preferences: where the mail of root and other system users goes.
	import { Mail } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let users = $state(null), busy = $state('');
	api.get('/admin/system-mail').then((r) => (users = r.users)).catch(showErr);
	async function save(e, x) { e.preventDefault(); busy = x.user; try { await api.put('/admin/system-mail/' + x.user, { to: x.to }); ok('common.saved'); } catch (err) { showErr(err); } busy = ''; }
</script>

<PageHead title={$t('tools.system_mail')} icon={Mail} />
<ul class="nt">{#each [1, 2, 3] as n}<li>{$t('smail.n_' + n)}</li>{/each}</ul>
{#each users ?? [] as x (x.user)}
	<form onsubmit={(e) => save(e, x)}><label for="sm-{x.user}">{$t('smail.for', { user: x.user })}</label><div><input id="sm-{x.user}" bind:value={x.to} required={x.user === 'root'} spellcheck="false" /> <button class="btn primary" disabled={!!busy} aria-busy={busy === x.user}>{$t('smail.save', { user: x.user })}</button></div></form>
{:else}<p aria-busy="true">{$t('common.loading')}</p>{/each}

<style>
	.nt { padding-left: 22px; margin: 0 0 20px; } form { margin-bottom: 18px; } form div { display: flex; gap: 10px; flex-wrap: wrap; } input { width: 420px; max-width: 100%; }
</style>
