<script>
	// Service Manager: which services run, and which ones are started again when they stop.
	import { Cpu } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let list = $state(null), was = $state({}), busy = $state(false);
	const take = (r) => { list = r.services; was = Object.fromEntries(list.map((x) => [x.unit, x.enabled])); };
	api.get('/admin/service-manager').then(take).catch(showErr);
	const about = (n) => { const k = 'svm.a_' + n.toLowerCase().replace(/[^a-z]+/g, '_').replace(/^php_.*/, 'php').replace(/_$/, ''); return $t(k) === k ? '' : $t(k); };
	async function save(e) {
		e.preventDefault();
		const stop = list.filter((x) => was[x.unit] && !x.enabled).map((x) => x.name);
		if (stop.length && !ask('svm.ask', { names: stop.join(', ') })) return;
		busy = true;
		try { take(await api.put('/admin/service-manager', { services: list.map(({ unit, enabled, monitor }) => ({ unit, enabled, monitor })) })); ok('tw.saved'); } catch (err) { showErr(err); }
		busy = false;
	}
</script>

<PageHead title={$t('tools.service_manager')} icon={Cpu} />
{#if list}
	<form onsubmit={save}>
		<p>{$t('svm.text')}</p>
		<table class="lt"><thead><tr><th class="n">{$t('svm.enabled')}</th><th class="n">{$t('svm.monitor')}</th><th>{$t('svm.info')}</th></tr></thead><tbody>
			{#each list as x (x.unit)}<tr><td class="n"><input type="checkbox" bind:checked={x.enabled} disabled={x.fixed} aria-label={$t('svm.enabled') + ': ' + x.name} /></td>
				<td class="n"><input type="checkbox" bind:checked={x.monitor} disabled={!x.enabled || x.fixed} aria-label={$t('svm.monitor') + ': ' + x.name} /></td>
				<td><b>{x.name}</b> {#if x.enabled && was[x.unit] && x.active !== 'active'}<span class="badge red">{$t('svm.down')}</span>{/if}<div class="muted">{about(x.name)}</div></td></tr>{/each}
		</tbody></table>
		<p><button class="btn primary" disabled={busy} aria-busy={busy}>{$t('common.save')}</button></p>
	</form>
{:else}<p class="muted">{$t('common.loading')}</p>{/if}

<style>.n { width: 1%; white-space: nowrap; text-align: center !important; }</style>
