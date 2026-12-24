<script>
	// Lists have no password here: who owns a list manages it by e-mail or in the account.
	import { Users } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let l = $state(null), id = $state(''), owner = $state(''), busy = $state(false);
	const cur = $derived(l?.find((x) => String(x.id) === id));
	const fill = (r) => { l = r.lists ?? []; };
	api.get('/admin/mailing-lists').then(fill).catch(showErr);
	async function save(e) { e.preventDefault(); busy = true; try { fill(await api.put('/admin/mailing-lists/' + id, { owner })); ok('common.saved'); owner = ''; } catch (err) { showErr(err); } busy = false; }
</script>

<PageHead title={$t('tools.list_owners')} icon={Users} />
<p>{$t('lown.intro')}</p>
{#if l?.length}<form onsubmit={save}>
	<label for="lo-l">{$t('lown.list')}</label><select id="lo-l" size={Math.min(8, Math.max(3, l.length))} required bind:value={id}>{#each l as x (x.id)}<option value={String(x.id)}>{x.address} ({x.username})</option>{/each}</select>
	{#if cur}<p>{$t('lown.now')} <b>{cur.owner || '—'}</b></p>{/if}
	<label for="lo-o">{$t('lown.new')}</label><input id="lo-o" type="email" required maxlength="254" bind:value={owner} />
	<button class="btn primary" disabled={busy || !id} aria-busy={busy}>{$t('lown.save')}</button>
</form>{:else if l}<p class="muted">{$t('lown.none')}</p>{:else}<p class="muted">{$t('common.loading')}</p>{/if}

<style>p { font-size: 13.5px; } form { max-width: 520px; } select, input { width: 100%; margin: 4px 0 14px; } label { font-weight: 600; font-size: 13.5px; }</style>
