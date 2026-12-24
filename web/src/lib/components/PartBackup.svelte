<script>
	// One kind of partial backup: what can be downloaded, or the form to restore it. kind: home | database | forwarders | filters
	import { apiPath, upload } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ask } from '$lib/util.js';
	let { kind, restore = false, names = [], title = true } = $props();
	let file = $state(null), sent = $state(0), busy = $state(false), res = $state(null);
	const href = (name) => apiPath('/user/backups/part/' + kind + (name ? '?name=' + encodeURIComponent(name) : ''));
	const ACCEPT = { home: '.tar.gz,.tgz,.tar,.zip,.bz2,.gz', database: '.sql,.gz', forwarders: '', filters: '.gz,.json' };
	async function send(e) {
		e.preventDefault();
		const f = file?.[0]; if (!f || !ask('bkp.sure_' + kind, { file: f.name })) return;
		const form = new FormData(); form.append('file', f, f.name);
		busy = true; res = null; sent = 0;
		try { res = await upload('/user/backups/part/' + kind, form, (n) => (sent = Math.min(100, Math.round((n / f.size) * 100)))); } catch (err) { showErr(err); }
		busy = false;
	}
</script>

{#if title}<h3>{$t((restore ? 'bkp.restore_' : 'bkp.download_') + kind)}</h3>{/if}
{#if !restore}
	{#if kind === 'home'}<a class="btn primary sh" href={href()} download>{$t('bkp.home')}</a>
	{:else}<table class="ct"><thead><tr><th>{$t('bkp.head_' + kind)}</th></tr></thead><tbody>
		{#if kind === 'filters'}<tr><td><a href={href()} download>{$t('bkp.filter_file')}</a></td></tr>
		{:else}{#each names as n}<tr><td><a href={href(n)} download>{n}</a></td></tr>{:else}<tr><td class="none">{$t('bkp.nothing')}</td></tr>{/each}{/if}
	</tbody></table>{/if}
{:else}
	<form onsubmit={send}>
		<input type="file" bind:files={file} accept={ACCEPT[kind]} required aria-label={$t('bkp.restore_' + kind)} />
		<div><button class="btn primary sh" disabled={busy} aria-busy={busy}>{$t('bkp.upload')}</button>{#if busy}<span role="status">{sent < 100 ? sent + '%' : $t('bkp.restoring')}</span>{/if}</div>
		{#if res}<p class="done" role="status">{#if kind === 'home'}{$t('bkp.ok_home')}{:else if kind === 'database'}{$t(res.created ? 'bkp.ok_db_new' : 'bkp.ok_db', { db: res.database })}{:else}{$t('bkp.ok_list', { added: res.added, kept: res.kept, failed: res.failed.length })}{/if}</p>
			{#if res.failed?.length}<ul>{#each res.failed as x}<li>{x}</li>{/each}</ul>{/if}{/if}
	</form>
{/if}

<style>
	h3 { margin-top: 26px !important; } form div { margin: 14px 0 0; display: flex; gap: 12px; align-items: center; } input { border: 0; padding: 0; height: auto; background: none; max-width: 100%; }
	.done { margin: 12px 0 0 !important; color: var(--green); font-weight: 600; } ul { margin: 6px 0; }
</style>
