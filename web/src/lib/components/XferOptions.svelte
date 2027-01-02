<script>
	// What an import takes over. o: the options of the request (without the archive).
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	let { o = $bindable(), remote = false } = $props();
	let packages = $state([]);
	// with remote the DNS zones have a switch of their own
	let PARTS = $derived(remote ? ['home', 'databases', 'mail', 'ftp', 'cron', 'ssl', 'reseller'] : ['home', 'databases', 'mail', 'dns', 'ftp', 'cron', 'ssl']);
	api.get('/admin/packages').then((p) => (packages = Array.isArray(p) ? p : (p.packages ?? p.items ?? []))).catch(() => {});
</script>

<label class="f">{$t('xfer.package')}<select bind:value={o.package_id}><option value={0}>{$t('xfer.package_auto')}</option>{#each packages as p}<option value={p.id}>{p.name}</option>{/each}</select></label>
{#if !o.package_id}<label class="k"><input type="checkbox" bind:checked={o.make_package} /> {$t('xfer.make_package')}</label>{/if}
<fieldset><legend>{$t('xfer.parts')}</legend>{#each PARTS as p}<label class="k"><input type="checkbox" checked={!o['skip_' + p]} onchange={(e) => (o['skip_' + p] = !e.currentTarget.checked)} /> {$t('xfer.part_' + p)}</label>{/each}</fieldset>
{#if remote}<label class="k"><input type="checkbox" bind:checked={o.keep_archive} /> {$t('xfer.keep_archive')}</label>{/if}

<style>
	.f { display: grid; gap: 5px; max-width: 557px; margin-bottom: 10px; font-weight: 600; font-size: 13px; } .f select { font-weight: 400; }
	fieldset { border: 0; margin: 12px 0; padding: 0; } legend { font-weight: 600; font-size: 13px; padding: 0; margin-bottom: 6px; }
	.k { display: flex; gap: 8px; align-items: center; margin: 5px 0; font-size: 13.5px; }
</style>
