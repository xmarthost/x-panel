<script>
	import { FolderTree } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let d = $state(null), rows = $state([]), busy = $state(false);
	function take(r) { d = r.settings; rows = r.hosts.map((h) => ({ ...h, ex: d.exclude.includes(h.host), users: (d.users[h.host] ?? []).join(' ') })); }
	api.get('/admin/userdir').then(take).catch(showErr);
	async function save(e) {
		e.preventDefault(); busy = true;
		const users = Object.fromEntries(rows.map((r) => [r.host, r.users.split(/[\s,]+/).filter(Boolean)]).filter(([, l]) => l.length));
		try { take(await api.put('/admin/userdir', { on: d.on, protect: d.protect, exclude: rows.filter((r) => r.ex).map((r) => r.host), users })); ok('common.saved'); } catch (err) { showErr(err); }
		busy = false;
	}
</script>

<PageHead title={$t('tools.userdir_tweak')} icon={FolderTree} />
<p>{$t('udir.intro')}</p><p>{$t('udir.traffic')}</p><p>{$t('udir.protect_text')}</p>
{#if !d}<p class="muted">{$t('common.loading')}</p>{:else}<form onsubmit={save}>
	<p><label><input type="checkbox" bind:checked={d.on} /> {$t('udir.on')}</label></p>
	<p><label><input type="checkbox" bind:checked={d.protect} disabled={!d.on} /> {$t('udir.protect')}</label></p>
	<table class="lt"><thead><tr>{#each ['host', 'exclude', 'users'] as k}<th><b>{$t('udir.' + k)}</b></th>{/each}</tr></thead><tbody>
		{#each rows as r (r.host)}<tr><td>{r.host === 'DefaultHost' ? $t('udir.default') : r.host} ({r.user})</td>
			<td><input type="checkbox" bind:checked={r.ex} disabled={!d.on || !d.protect} aria-label={$t('udir.exclude') + ' ' + r.host} /></td>
			<td><input class="u" bind:value={r.users} disabled={!d.on || !d.protect || r.ex} spellcheck="false" aria-label={$t('udir.users') + ' ' + r.host} /></td></tr>{/each}</tbody></table>
	<p><button class="btn primary" disabled={busy} aria-busy={busy}>{$t('common.save')}</button></p>
</form>{/if}

<style>
	p { max-width: 900px; font-size: 14px; } label { font-weight: 400; } .lt { max-width: 900px; } .u { min-height: 0; height: 26px; padding: 2px 6px; max-width: 320px; }
</style>
