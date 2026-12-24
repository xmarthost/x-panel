<script>
	import { Package } from '@lucide/svelte';
	import { page } from '$app/state';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let rebuild = $derived(page.url.searchParams.get('rebuild') === '1');
	let names = $state('');
	let busy = $state(false);
	let res = $state(null);
	async function go(e) {
		e.preventDefault();
		busy = true; res = null;
		try { res = rebuild ? await api.post('/admin/rpmdb', {}) : await api.post('/admin/distro-packages', { names: names.split(/[\s,]+/).filter(Boolean) }); } catch (err) { showErr(err); }
		busy = false;
	}
</script>

<PageHead title={$t(rebuild ? 'tools.rebuild_rpmdb' : 'tools.distro_packages')} icon={Package} />
<div class="cl"><p>{$t(rebuild ? 'sys.rpmdb_desc' : 'sys.pkg_desc')}</p>
<form onsubmit={go}>
	{#if !rebuild}<label for="pk"><b>{$t('sys.pkg_names')}</b></label><input id="pk" style="display:block;width:366px;max-width:100%;height:34px;margin-bottom:16px" bind:value={names} required placeholder="htop ncdu" autocapitalize="off" spellcheck="false" />{/if}
	<button class="btn primary" disabled={busy} aria-busy={busy}>{busy ? $t('sys.working') : $t(rebuild ? 'sys.rpmdb_go' : 'sys.pkg_install')}</button>
</form>
</div>
{#if res}<section style="margin-top:24px"><div><p><span class="badge {res.status === 'ok' ? 'green' : 'red'}">{$t('sys.st_' + res.status)}</span></p>{#if res.output}<pre class="mono small" style="white-space:pre-wrap">{res.output}</pre>{/if}</div></section>{/if}
