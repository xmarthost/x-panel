<script>
	import { Users } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let d = $state(null);
	let add = $state('');
	let del = $state('');
	api.get('/admin/wheel').then((r) => (d = r)).catch(showErr);
	async function set(user, member) { try { d = await api.put('/admin/wheel', { user, member }); add = del = ''; ok('common.saved'); } catch (e) { showErr(e); } }
</script>

<PageHead title={$t('tools.wheel_users')} desc={$t('sys.wheel_desc')} icon={Users} />
{#if d}
	<div class="grid2">
		<form class="card" onsubmit={(e) => { e.preventDefault(); set(add, true); }}><div class="card-head"><h2>{$t('sys.wheel_add')}</h2></div><div class="card-body">
			<select bind:value={add} size="8" aria-label={$t('sys.wheel_add')}>{#each d.users as u}<option>{u}</option>{/each}</select>
			<button class="btn primary" style="margin-top:12px" disabled={!add}>{$t('sys.wheel_add_btn')}</button>
		</div></form>
		<form class="card" onsubmit={(e) => { e.preventDefault(); set(del, false); }}><div class="card-head"><h2>{$t('sys.wheel_members', { group: d.group })}</h2></div><div class="card-body">
			<select bind:value={del} size="8" aria-label={$t('sys.wheel_members', { group: d.group })}>{#each d.members as u}<option>{u}</option>{/each}</select>
			<button class="btn danger" style="margin-top:12px" disabled={!del}>{$t('sys.wheel_del_btn')}</button>
		</div></form>
	</div>
{/if}
