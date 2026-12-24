<script>
	// Contact Manager: which notices the administrator gets, and how.
	import { Contact } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { u } from '$lib/nav.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import Tabs from '$lib/components/Tabs.svelte';
	const LEVELS = ['disabled', 'low', 'medium', 'high'];
	let d = $state(null), was = '', tab = $state('ways'), busy = $state(''), picked = $state([]);
	const name = (a) => $t('ct.a_' + a.kind);
	const take = (r) => { d = r; d.alerts.sort((a, b) => name(a).localeCompare(name(b))); was = JSON.stringify(d); picked = []; };
	api.get('/admin/contacts').then(take).catch(showErr);
	async function save(e) {
		e.preventDefault(); busy = 'save';
		const o = JSON.parse(was);
		const diff = (l, ol, key, val) => Object.fromEntries(l.filter((x) => ol.find((y) => y[key] === x[key])[val] !== x[val]).map((x) => [x[key], x[val]]));
		try { take(await api.put('/admin/contacts', { receives: diff(d.ways, o.ways, 'way', 'receives'), alerts: diff(d.alerts, o.alerts, 'kind', 'importance') })); ok('common.saved'); } catch (err) { showErr(err); }
		busy = '';
	}
	async function test(w) { busy = w; try { await api.post(`/admin/contacts/${w}/test`); ok('ct.sent'); } catch (e) { showErr(e); } busy = ''; }
	const setAll = (v) => { for (const a of d.alerts) if (picked.includes(a.kind)) a.importance = v; };
</script>

<PageHead title={$t('tools.contact_manager')} icon={Contact} />
<p>{$t('ct.intro')}</p>
{#if d}
<form onsubmit={save}>
	<Tabs bind:value={tab} items={[["ways", $t("ct.ways")], ["alerts", $t("ct.alerts")]]} label={$t("tools.contact_manager")} />
	{#if tab === 'ways'}
		<p>{$t('ct.where')} <a href={u('/settings#contact')}>{$t('tools.basic_setup')}</a></p>
		<div class="tw"><table class="lt"><thead><tr><th>{$t('ct.type')}</th><th>{$t('ct.receives')}</th><th>{$t('ct.dest')}</th><th>{$t('common.actions')}</th></tr></thead><tbody>
			{#each d.ways as w (w.way)}<tr><td><b>{$t('ct.w_' + w.way)}</b></td><td><select aria-label={$t('ct.w_' + w.way)} bind:value={w.receives}>{#each ['all', 'medium', 'high', 'none'] as r}<option value={r}>{$t('ct.r_' + r)}</option>{/each}</select></td>
				<td>{w.destination || $t(w.set ? 'ct.set' : 'ct.r_none')}</td><td><a href={u('/settings#contact')}>{$t('common.edit')}</a> &nbsp; <button type="button" class="linkbtn" disabled={!w.set || !!busy} aria-busy={busy === w.way} onclick={() => test(w.way)}>{$t('ct.test')}</button></td></tr>{/each}</tbody></table></div>
	{:else}
		<div class="bulk"><span>{$t('ct.bulk')}</span>{#each LEVELS as l}<button type="button" class="btn sm" disabled={!picked.length} onclick={() => setAll(l)}>{$t('ct.i_' + l)}</button>{/each}</div>
		<div class="tw"><table class="lt"><thead><tr><th class="cb"><input type="checkbox" aria-label={$t('common.select_all')} checked={picked.length === d.alerts.length} onchange={(e) => (picked = e.currentTarget.checked ? d.alerts.map((a) => a.kind) : [])} /></th><th>{$t('ct.alert')}</th><th>{$t('ct.importance')}</th></tr></thead><tbody>
			{#each d.alerts as a (a.kind)}<tr><td class="cb"><input type="checkbox" aria-label={name(a)} bind:group={picked} value={a.kind} /></td><td>{name(a)}</td><td><select aria-label={name(a)} bind:value={a.importance}>{#each LEVELS as l}<option value={l}>{$t('ct.i_' + l)}{l === a.default ? ' (' + $t('tw.default') + ')' : ''}</option>{/each}</select></td></tr>{/each}</tbody></table></div>
	{/if}
	<button class="btn primary sv" disabled={!!busy} aria-busy={busy === 'save'}>{$t('common.save')}</button>
</form>
{:else}<p aria-busy="true">{$t('common.loading')}</p>{/if}

<style>
	select { min-width: 180px; } .cb { width: 34px; } .sv { margin-top: 16px; } .bulk { display: flex; gap: 8px; align-items: center; margin: 14px 0; font-size: 14px; }
</style>
