<script>
	// MultiPHP INI Editor of the server: the settings every account starts with, per PHP version.
	import { Settings2 } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	import { phpInstalled, phpLabel } from '$lib/php.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import IniEditor from '$lib/components/IniEditor.svelte';
	let versions = $state([]);
	let v = $state('');
	let mode = $state('basic');
	let data = $state(null);
	let busy = $state(false);
	api.get('/admin/php').then((r) => (versions = phpInstalled(r.versions))).catch(showErr);
	async function load() { data = null; if (!v) return; const w = v; try { const r = await api.get('/admin/php-defaults/' + v); if (w === v) data = r; } catch (e) { showErr(e); } }
	async function save(body) {
		busy = true;
		try { await api.put('/admin/php-defaults/' + v, { version: v, settings: body.settings }); ok('ini.server_saved'); await load(); } catch (e) { showErr(e); }
		busy = false;
	}
</script>

<PageHead title={$t('tools.php_ini_editor')} icon={Settings2} />
<div class="alert info">{$t('ini.server_note')}</div>
<div class="tabs" role="tablist">{#each ['basic', 'editor'] as m}<button class="btn ghost" role="tab" aria-selected={mode === m} onclick={() => { mode = m; load(); }}>{$t('ini.mode_' + m)}</button>{/each}</div>
<h2><label for="ver">{$t(mode === 'basic' ? 'ini.server_basic' : 'ini.server_editor')}</label></h2>
<select id="ver" bind:value={v} onchange={load} style="max-width:320px;margin-bottom:14px"><option value="">{$t('ini.choose_version')}</option>{#each versions as x}<option value={x.version}>{phpLabel(x.version, versions)}</option>{/each}</select>
{#if data}{#key data}<IniEditor {mode} keys={data.keys} settings={data.settings} effective={data.effective} {save} {busy} />{/key}
{:else if !v}<div class="alert info">{$t('ini.choose_version_first')}</div>{/if}

<style>h2 { margin: 4px 0 8px; }</style>
