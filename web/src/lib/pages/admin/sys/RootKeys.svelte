<script>
	import { KeyRound, Plus } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let keys = $state(null);
	let add = $state('');
	api.get('/admin/root-keys').then((r) => (keys = r.keys)).catch(showErr);
	async function put(body, msg) { try { keys = (await api.put('/admin/root-keys', body)).keys; ok(msg); return true; } catch (e) { showErr(e); return false; } }
	async function submit(e) { e.preventDefault(); if (await put({ add: add.trim(), remove: '' }, 'sys.key_added')) add = ''; }
	const remove = (k) => ask('sys.key_remove_confirm', { name: k.comment || k.fingerprint }) && put({ add: '', remove: k.fingerprint }, 'common.deleted');
</script>

<PageHead title={$t('tools.root_ssh_keys')} desc={$t('sys.keys_desc')} icon={KeyRound} />
{#if keys}
	<div class="stack">
		<div class="card tw"><table class="table small">
			<thead><tr><th>{$t('sys.key_comment')}</th><th>{$t('sys.key_type')}</th><th>{$t('sys.key_fp')}</th><th></th></tr></thead>
			<tbody>{#each keys as k}<tr><td>{k.comment || '—'}</td><td>{k.type}</td><td class="mono">{k.fingerprint}</td><td class="right"><button class="linkbtn danger" onclick={() => remove(k)}>{$t('common.delete')}</button></td></tr>{:else}<tr><td colspan="4" class="empty">{$t('sys.no_keys')}</td></tr>{/each}</tbody>
		</table></div>
		<form class="card" onsubmit={submit}><div class="card-head"><Plus size={16} /><h2>{$t('sys.key_import')}</h2></div><div class="card-body">
			<label class="field"><span>{$t('sys.key_public')}</span><textarea class="mono" rows="4" bind:value={add} required placeholder="ssh-ed25519 AAAA… name"></textarea></label>
			<button class="btn primary">{$t('sys.key_import')}</button>
		</div></form>
	</div>
{/if}
