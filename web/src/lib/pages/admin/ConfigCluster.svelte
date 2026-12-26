<script>
	// Configuration Cluster: servers that get the settings of this one.
	import { Waypoints } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import Modal from '$lib/components/Modal.svelte';
	let d = $state(null), f = $state(null), open = $state(false), busy = $state(''), groups = $state([]), ids = $state([]), res = $state(null);
	const load = async () => { try { d = await api.get('/admin/config-cluster'); ids = d.servers.map((x) => x.id); } catch (e) { showErr(e); } };
	load();
	const edit = (x) => { f = { id: x?.id, server: x?.server ?? '', user: x?.user ?? 'root', token: '' }; open = true; };
	async function save(e) {
		e.preventDefault(); busy = 'save';
		try { const b = { server: f.server, user: f.user, token: f.token }; await (f.id ? api.put('/admin/config-cluster/' + f.id, b) : api.post('/admin/config-cluster', b)); open = false; ok('common.saved'); await load(); } catch (x) { showErr(x); }
		busy = '';
	}
	async function del(x) { if (!ask('cc.del_q', { server: x.server })) return; try { await api.del('/admin/config-cluster/' + x.id); await load(); } catch (e) { showErr(e); } }
	async function copy(e) {
		e.preventDefault();
		if (!ask('cc.copy_q', { n: ids.length })) return;
		busy = 'copy'; res = null;
		try { res = (await api.post('/admin/config-cluster/copy', { groups, ids })).results; await load(); } catch (x) { showErr(x); }
		busy = '';
	}
</script>

<PageHead title={$t('tools.config_cluster')} icon={Waypoints} />
{#if d}<div class="cl">
	<p>{$t('cc.intro')}</p>
	<p><button class="btn primary" onclick={() => edit()}>{$t('cc.add')}</button></p>
	<table class="ct"><thead><tr><th>{$t('cc.server')}</th><th>{$t('cc.user')}</th><th>{$t('cc.last')}</th><th>{$t('common.actions')}</th></tr></thead><tbody>
		{#each d.servers as x (x.id)}<tr><td>{x.server}</td><td>{x.user}</td><td>{x.last_copy ? $fmt.date(x.last_copy) : '—'}{#if x.last_error}<br /><span class="field-err">{x.last_error}</span>{/if}</td>
			<td><button class="linkbtn" onclick={() => edit(x)}>{$t('common.edit')}</button> <button class="linkbtn" onclick={() => del(x)}>{$t('common.delete')}</button></td></tr>
		{:else}<tr><td colspan="4" class="none">{$t('cc.none')}</td></tr>{/each}
	</tbody></table>
	{#if d.servers.length}
		<h2>{$t('cc.copy')}</h2><p>{$t('cc.copy_desc')}</p>
		<form onsubmit={copy}><div class="two">
			<fieldset><legend>{$t('cc.what')}</legend>{#each d.groups as g}<label><input type="checkbox" value={g} bind:group={groups} /> {$t('cc.g_' + g)}</label>{/each}</fieldset>
			<fieldset><legend>{$t('cc.to')}</legend>{#each d.servers as x (x.id)}<label><input type="checkbox" value={x.id} bind:group={ids} /> {x.server}</label>{/each}</fieldset>
		</div><button class="btn primary" disabled={!!busy || !groups.length || !ids.length} aria-busy={busy === 'copy'}>{$t('cc.copy')}</button></form>
		{#if res}<div role="status">{#each res as r (r.server)}<h3>{r.server}</h3><ul>{#each Object.entries(r.done) as [g, n]}<li>{$t('cc.g_' + g)}: {$t(n ? 'cc.done' : 'cc.same')}</li>{/each}{#each Object.entries(r.failed) as [g, m]}<li class="field-err">{$t('cc.g_' + g)}: {m}</li>{/each}</ul>{/each}</div>{/if}
	{/if}
</div>{/if}
<Modal bind:open title={$t(f?.id ? 'cc.edit' : 'cc.add')}>
	<form onsubmit={save} id="ccf">
		<label class="field"><span>{$t('cc.server')}</span><input bind:value={f.server} required autocapitalize="off" spellcheck="false" placeholder="server.example.com" /></label>
		<label class="field"><span>{$t('cc.user')}</span><input bind:value={f.user} required autocapitalize="off" spellcheck="false" /></label>
		<label class="field"><span>{$t('cc.token')}</span><input type="password" autocomplete="off" bind:value={f.token} required={!f.id} placeholder={f.id ? $t('cc.token_keep') : 'xpt_…'} /></label>
		<p class="small muted">{$t('cc.token_help')}</p>
	</form>
	{#snippet footer()}<button class="btn" type="button" onclick={() => (open = false)}>{$t('common.cancel')}</button><button class="btn primary" form="ccf" disabled={!!busy} aria-busy={busy === 'save'}>{$t('common.save')}</button>{/snippet}
</Modal>

<style>
	.two { display: flex; flex-wrap: wrap; gap: 18px 50px; margin-bottom: 14px; } fieldset { border: 0; padding: 0; margin: 0; } legend { font-weight: 700; margin-bottom: 6px; } label { display: flex; gap: 6px; align-items: center; font-weight: 400; margin: 0 0 6px; }
	.field { display: block; }
</style>
