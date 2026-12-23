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

<PageHead title={$t(rebuild ? 'tools.rebuild_rpmdb' : 'tools.distro_packages')} desc={$t(rebuild ? 'sys.rpmdb_desc' : 'sys.pkg_desc')} icon={Package} />
<form class="card" onsubmit={go}><div class="card-body" style="max-width:640px">
	{#if !rebuild}<label class="field"><span>{$t('sys.pkg_names')}</span><input class="mono" bind:value={names} required placeholder="htop ncdu" /></label>{/if}
	<button class="btn primary" disabled={busy}>{busy ? $t('sys.working') : $t(rebuild ? 'sys.rpmdb_go' : 'sys.pkg_install')}</button>
</div></form>
{#if res}<section class="card" style="margin-top:16px"><div class="card-body"><p><span class="badge {res.status === 'ok' ? 'green' : 'red'}">{$t('sys.st_' + res.status)}</span></p>{#if res.output}<pre class="mono small" style="white-space:pre-wrap">{res.output}</pre>{/if}</div></section>{/if}
