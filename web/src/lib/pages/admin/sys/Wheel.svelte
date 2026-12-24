<script>
	import { Users } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let d = $state(null), add = $state(''), del = $state(''), busy = $state('');
	api.get('/admin/wheel').then((r) => (d = r)).catch(showErr);
	async function set(e, user, member) {
		e.preventDefault(); busy = member ? 'add' : 'del';
		try { d = await api.put('/admin/wheel', { user, member }); add = del = ''; ok('common.saved'); } catch (err) { showErr(err); }
		busy = '';
	}
</script>

<PageHead title={$t('tools.wheel_users')} icon={Users} />
{#if d}
	<form class="gbox" onsubmit={(e) => set(e, del, false)}><h3><label for="w-del">{$t('sys.wheel_del')}</label></h3><div>
		<select id="w-del" size="8" bind:value={del}>{#each d.members as x}<option>{x}</option>{/each}</select>
		<button class="btn primary" disabled={!del || !!busy} aria-busy={busy === 'del'}>{$t('sys.wheel_del_btn')}</button>
	</div></form>
	<form class="gbox" onsubmit={(e) => set(e, add, true)}><h3><label for="w-add">{$t('sys.wheel_add')}</label></h3><div>
		<select id="w-add" size="8" bind:value={add}>{#each d.users as x}<option>{x}</option>{/each}</select>
		<button class="btn primary" disabled={!add || !!busy} aria-busy={busy === 'add'}>{$t('sys.wheel_add_btn')}</button>
	</div></form>
	<p><b>{$t('sys.note')}</b> {$t('sys.wheel_note', { group: d.group })}</p>
{:else}<p class="muted">{$t('common.loading')}</p>{/if}

<style>select { display: block; width: auto; min-width: 110px; padding: 2px 4px; background-image: none; margin-bottom: 4px; }</style>
