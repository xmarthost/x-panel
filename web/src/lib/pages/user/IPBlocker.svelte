<script>
	// IP Blocker: visitors that no site of the account answers.
	import { Trash2 } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import { TableState } from '$lib/table.svelte.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import SortTh from '$lib/components/SortTh.svelte';
	import Pager from '$lib/components/Pager.svelte';
	let list = $state(null), addr = $state(''), busy = $state('');
	api.get('/user/web/account').then((r) => (list = r.blocks)).catch((e) => { list = []; showErr(e); });
	const tbl = new TableState(() => list ?? [], { key: 'first', size: 10 });
	async function add(e) { e.preventDefault(); busy = 'add'; try { list = (await api.post('/user/web/account/ip-blocker', { address: addr.trim() })).blocks; ok('ipb.added', { ip: addr.trim() }); addr = ''; } catch (e2) { showErr(e2); } busy = ''; }
	async function drop(b) { if (!ask('ipb.remove_q', { ip: b.setting })) return; busy = b.setting; try { list = (await api.post('/user/web/account/ip-blocker/remove', { setting: b.setting, first: b.first })).blocks; ok('ipb.removed', { ip: b.setting }); } catch (e) { showErr(e); } busy = ''; }
</script>

<PageHead title={$t('tools.ip_blocker')} />
<div class="cl">
	<p>{$t('ipb.intro')}</p>
	<h2>{$t('ipb.add_title')}</h2>
	<form onsubmit={add}><label for="ip"><b>{$t('ipb.label')}</b></label><input id="ip" class="w one" bind:value={addr} required maxlength="253" spellcheck="false" autocapitalize="off" /><button class="btn primary sh" disabled={!!busy} aria-busy={busy === 'add'}>{$t('ipb.add')}</button></form>
	<div class="alert info nt"><div><b>{$t('ipb.note')}</b> {$t('ipb.formats')}<ul><li>{$t('ipb.f_one')}<br /><code>192.0.2.10</code>, <code>2001:db8::1</code></li><li>{$t('ipb.f_range')}<br /><code>192.0.2.10-192.0.2.40</code></li><li>{$t('ipb.f_short')}<br /><code>192.0.2.10-40</code></li><li>{$t('ipb.f_cidr')}<br /><code>192.0.2.0/24</code>, <code>2001:db8::/32</code></li><li>{$t('ipb.f_stem')}<br /><code>192.</code></li><li>{$t('ipb.f_host')}<br /><code>host.example.com</code></li></ul></div></div>
	<h2>{$t('ipb.current')}</h2>
	<table class="ct"><thead><tr><SortTh {tbl} key="setting" label={$t('ipb.setting')} /><SortTh {tbl} key="first" label={$t('ipb.first')} /><SortTh {tbl} key="last" label={$t('ipb.last')} /><th>{$t('common.actions')}</th></tr></thead>
		<tbody>{#each tbl.page as b (b.setting + b.first)}<tr><td>{b.setting}</td><td>{b.first}</td><td>{b.last}</td><td><button class="linkbtn" disabled={!!busy} onclick={() => drop(b)}><Trash2 size={13} /> {$t('common.delete')}</button></td></tr>{:else}<tr><td colspan="4" class="none">{$t(list ? 'ipb.none' : 'common.loading')}</td></tr>{/each}</tbody></table>
	<Pager {tbl} />
</div>

<style>.one { display: block; margin-bottom: 14px; } .nt { margin-top: 24px; } ul { margin: 10px 0 0; padding-left: 20px; } li { margin-bottom: 6px; }</style>
