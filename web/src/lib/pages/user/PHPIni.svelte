<script>
	// MultiPHP INI Editor: the home directory (settings of the whole account, per PHP version) or one document root (.user.ini).
	import { Settings2 } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	import { phpLabel } from '$lib/php.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import IniEditor from '$lib/components/IniEditor.svelte';
	let places = $state([]);
	let where = $state('');
	let mode = $state('basic');
	let data = $state(null);
	let busy = $state(false);
	let place = $derived(places.find((p) => p.id === where));
	let homes = $derived(places.filter((p) => p.id.startsWith('home:')).length);
	api.get('/user/php-ini/locations').then((r) => (places = r.locations)).catch(showErr);
	const url = () => (where.startsWith('dom:') ? '/user/php-ini/domain/' + where.slice(4) : '/user/php-ini?version=' + where.slice(5));
	async function load() { data = null; if (!where) return; const w = where; try { const r = await api.get(url()); if (w === where) data = r; } catch (e) { showErr(e); } }
	async function save(body) {
		busy = true;
		try {
			if (where.startsWith('dom:')) await api.put(url(), body);
			else await api.put('/user/php-ini', { version: where.slice(5), settings: body.settings });
			ok('usagex.php_saved');
			await load();
		} catch (e) { showErr(e); }
		busy = false;
	}
</script>

<PageHead title={$t('tools.php_ini')} />
<div class="alert info">{$t('ini.note')}</div>
<div class="tabs" role="tablist">{#each ['basic', 'editor'] as m}<button class="btn ghost" role="tab" aria-selected={mode === m} onclick={() => { mode = m; load(); }}>{$t('ini.mode_' + m)}</button>{/each}</div>
<h2>{$t(mode === 'basic' ? 'ini.basic_title' : 'ini.editor_title')}</h2>
<p class="small muted"><label for="where">{$t('ini.where_help')}</label></p>
<select id="where" bind:value={where} onchange={load} class="where">
	<option value="">{$t('ini.choose')}</option>
	{#each places as p}<option value={p.id}>{p.name || $t('ini.home') + (homes > 1 ? ' (' + phpLabel(p.version) + ')' : '')}</option>{/each}
</select>
{#if place}<div class="path"><span><b>{$t('ini.path')}</b> {place.path}</span><span><b>{$t('php.version')}</b> {phpLabel(place.version)}</span></div>{/if}
{#if data}{#key data}<IniEditor {mode} keys={data.keys} settings={data.settings} effective={data.effective} content={where.startsWith('dom:') ? (data.content ?? '') : null} cap={data.memory_cap_mb} {save} {busy} />{/key}
{:else if !where}<div class="alert info">{$t('ini.choose_first')}</div>{/if}

<style>
	h2 { margin: 4px 0 6px; }
	.where { max-width: 420px; }
	.path { display: flex; flex-wrap: wrap; gap: 8px 60px; background: var(--card-2); border: 1px solid var(--border); padding: 8px 20px; margin: 12px 0; font-size: 13px; }
	.path b { margin-right: 6px; }
	.alert { margin: 12px 0; }
</style>
