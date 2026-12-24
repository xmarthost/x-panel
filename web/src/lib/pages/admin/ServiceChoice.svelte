<script>
	// Which FTP server or nameserver runs, or none.
	import { ListChecks } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { loadSession } from '$lib/stores.js';
	import { showErr, ok } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let { params } = $props();
	const s = $derived(params.service);
	let d = $state(null), pick = $state('on'), sure = $state(false), busy = $state(false);
	const take = (r) => { d = r; pick = r.on ? 'on' : 'off'; sure = false; };
	$effect(() => { d = null; api.get('/admin/service-choice/' + s).then(take).catch(showErr); });
	async function save(e) {
		e.preventDefault(); busy = true;
		try { take(await api.put('/admin/service-choice/' + s, { on: pick === 'on' })); await loadSession(); ok('tw.saved'); } catch (err) { showErr(err); }
		busy = false;
	}
	const rows = $derived([['on', s === 'ftp' ? 'Pure-FTPd' : 'PowerDNS'], ['off', $t('tw.off_disabled')]]);
	const points = (k) => $t('svx.' + k).split('\n').filter(Boolean);
</script>

<PageHead title={$t('tools.' + s + '_selection')} icon={ListChecks} />
<p>{$t('svx.choice_' + s)}</p>
{#if d && !d.installed}<div class="callout info">{$t('errors.not_installed')}</div>
{:else if d}
	<form onsubmit={save}>
		<table class="lt"><thead><tr><th></th><th>{$t('svx.server')}</th><th>{$t('svx.pro')}</th><th>{$t('svx.con')}</th></tr></thead><tbody>
			{#each rows as [k, name]}<tr><td class="n"><input type="radio" id="c-{k}" value={k} bind:group={pick} /></td><td class="n"><label for="c-{k}"><b>{name}</b></label>{#if (d.on ? 'on' : 'off') === k}<br /><span class="muted">{$t('svx.current')}</span>{/if}</td>
				<td><ul>{#each points('pro_' + s + '_' + k) as x}<li>{x}</li>{/each}</ul></td><td><ul>{#each points('con_' + s + '_' + k) as x}<li>{x}</li>{/each}</ul></td></tr>{/each}
		</tbody></table>
		{#if s === 'dns' && pick === 'off'}<label class="su"><input type="checkbox" bind:checked={sure} required /> {$t('svx.dns_sure')}</label>{/if}
		<p><button class="btn primary" disabled={busy || (s === 'dns' && pick === 'off' && !sure)} aria-busy={busy}>{$t('common.save')}</button></p>
	</form>
{:else}<p class="muted">{$t('common.loading')}</p>{/if}

<style>.n { width: 1%; white-space: nowrap; } ul { margin: 0; padding-left: 18px; } td { vertical-align: top !important; } .su { display: block; margin: 16px 0; font-weight: 400; } td label { margin: 0; }</style>
