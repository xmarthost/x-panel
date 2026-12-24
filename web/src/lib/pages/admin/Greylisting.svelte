<script>
	// Greylisting: unknown senders of suspicious mail are asked to come back later.
	import { Clock } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import Tabs from '$lib/components/Tabs.svelte';
	import Switch from '$lib/components/Switch.svelte';
	let d = $state(null), tab = $state('conf'), busy = $state(''), f = $state({}), ip = $state(''), rep = $state(null), sel = $state([]), open = $state({});
	const val = (k) => d.settings.find((x) => x.key === k)?.value ?? '';
	function take(r) { d = r; f = { mg_delay: +val('mg_delay'), mg_expire: +val('mg_expire'), mg_spf: val('mg_spf') === '1' }; sel = []; }
	api.get('/admin/greylisting').then(take).catch(showErr);
	async function put(what, values) {
		if (busy) return;
		busy = what;
		try { take(await api.put('/admin/greylisting', { values })); ok('tw.saved'); } catch (e) { showErr(e); }
		busy = '';
	}
	const on = $derived(d && val('mg_on') === '1');
	const hosts = $derived(d ? val('mg_trusted').split('\n').filter(Boolean) : []);
	const setHosts = (l) => put('hosts', { mg_trusted: l.join('\n') });
	const add = async (e) => { e.preventDefault(); await setHosts([...hosts, ...ip.split(/[\s,]+/).filter(Boolean)]); if (!busy) ip = ''; };
	const trust = (id, yes) => put('prov', { mg_known: d.providers.filter((p) => (p.id === id ? yes : p.trusted)).map((p) => p.id).join('\n') });
	const pick = (x) => { if (x === 'rep' && !rep) load(); };
	const load = () => api.get('/admin/greylisting/report?delayed=1').then((r) => (rep = r.entries)).catch(showErr);
</script>

<PageHead title={$t('tools.greylisting')} icon={Clock} />
<p class="lead">{$t('grl.lead')}</p>
{#if d}
	<p class="sw"><Switch {on} label={$t('tools.greylisting')} disabled={!!busy} onchange={(x) => put('on', { mg_on: x ? '1' : '0' })} /> {$t(on ? 'grl.is_on' : 'grl.is_off')}</p>
	<Tabs items={[['conf', $t('grl.conf')], ['hosts', $t('grl.hosts')], ['prov', $t('grl.prov')], ['rep', $t('grl.rep')]]} bind:value={tab} label={$t('tools.greylisting')} onpick={pick} />
	{#if tab === 'conf'}
		<form class="cf" onsubmit={(e) => { e.preventDefault(); put('conf', { mg_delay: String(f.mg_delay), mg_expire: String(f.mg_expire), mg_spf: f.mg_spf ? '1' : '0' }); }}>
			<label for="g1">{$t('grl.delay')}</label><input id="g1" type="number" min="1" max="240" required bind:value={f.mg_delay} /><p class="muted">{$t('grl.delay_h')}</p>
			<label for="g2">{$t('grl.expire')}</label><input id="g2" type="number" min="1" max="2160" required bind:value={f.mg_expire} /><p class="muted">{$t('grl.expire_h')}</p>
			<label class="ck"><input type="checkbox" bind:checked={f.mg_spf} /> {$t('grl.spf')}</label>
			<button class="btn primary" disabled={!!busy} aria-busy={busy === 'conf'}>{$t('common.save')}</button>
		</form>
	{:else if tab === 'hosts'}
		<p>{$t('grl.hosts_text')}</p>
		<form class="ad" onsubmit={add}><input required bind:value={ip} aria-label={$t('grl.ip')} placeholder="192.0.2.10, 198.51.100.0/24" /> <button class="btn primary" disabled={!!busy} aria-busy={busy === 'hosts'}>{$t('mcf.add')}</button></form>
		<table class="lt"><thead><tr><th class="n"><input type="checkbox" checked={hosts.length > 0 && sel.length === hosts.length} aria-label={$t('grl.all')} onchange={(e) => (sel = e.currentTarget.checked ? [...hosts] : [])} /></th><th>{$t('grl.ip')}</th><th class="n"></th></tr></thead><tbody>
			{#each hosts as h (h)}<tr><td class="n"><input type="checkbox" value={h} bind:group={sel} aria-label={h} /></td><td>{h}</td><td class="n"><button type="button" class="linkbtn" disabled={!!busy} onclick={() => setHosts(hosts.filter((x) => x !== h))}>{$t('common.delete')}</button></td></tr>
			{:else}<tr><td colspan="3" class="empty">{$t('grl.no_hosts')}</td></tr>{/each}
		</tbody></table>
		{#if sel.length}<p><button type="button" class="btn" disabled={!!busy} onclick={() => setHosts(hosts.filter((x) => !sel.includes(x)))}>{$t('grl.drop_sel')}</button></p>{/if}
	{:else if tab === 'prov'}
		<p>{$t('grl.prov_text')}</p>
		<table class="lt"><thead><tr><th>{$t('grl.provider')}</th><th>{$t('grl.nets')}</th><th>{$t('grl.updated')}</th><th class="n">{$t('grl.trusted')}</th></tr></thead><tbody>
			{#each d.providers as p (p.id)}<tr><td>{p.name}</td><td>{#if p.nets.length}<button type="button" class="linkbtn" aria-expanded={!!open[p.id]} onclick={() => (open[p.id] = !open[p.id])}>{$t('grl.nets_n', { n: $fmt.num(p.nets.length) })}</button>{#if open[p.id]}<div class="nets">{p.nets.join(' ')}</div>{/if}{:else}<span class="muted">{$t('grl.not_yet')}</span>{/if}</td><td>{p.at ? $fmt.date(p.at) : ''}</td><td class="n"><Switch on={p.trusted} label={p.name} disabled={!!busy} onchange={(x) => trust(p.id, x)} /></td></tr>{/each}
		</tbody></table>
	{:else}
		<p>{$t('grl.rep_text')} <button type="button" class="linkbtn" onclick={load}>{$t('common.refresh')}</button></p>
		<table class="lt"><thead><tr><th>{$t('grl.time')}</th><th>{$t('grl.from')}</th><th>{$t('grl.to')}</th><th>{$t('grl.server')}</th><th>{$t('grl.answer')}</th></tr></thead><tbody>
			{#each rep ?? [] as x, i (i)}<tr><td class="n">{x.time}</td><td>{x.from}</td><td>{x.to}</td><td>{x.host} [{x.ip}]</td><td>{x.reason}</td></tr>
			{:else}<tr><td colspan="5" class="empty">{$t(rep ? 'grl.no_rep' : 'common.loading')}</td></tr>{/each}
		</tbody></table>
	{/if}
{:else}<p class="muted">{$t('common.loading')}</p>{/if}

<style>
	.lead { max-width: 90ch; } .sw { display: flex; gap: 12px; align-items: center; font-weight: 600; }
	.cf { max-width: 460px; } .cf label { display: block; font-weight: 600; } .cf input[type='number'] { width: 160px; } .cf p { margin: 4px 0 16px; } .cf .ck { font-weight: 400; margin-bottom: 16px; }
	.ad { display: flex; gap: 8px; margin-bottom: 12px; } .ad input { width: 340px; max-width: 100%; }
	.n { width: 1%; white-space: nowrap; } .nets { font-size: 12px; margin-top: 4px; overflow-wrap: anywhere; } td { overflow-wrap: anywhere; }
</style>
