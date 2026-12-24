<script>
	// Plugin File Generator: an entry for the tools page of the accounts.
	import { FileCode } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { userGroups } from '$lib/tools.js';
	import { showErr } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let f = $state({ id: '', name: '', group: 'software', url: '', order: 1, feature: true, new_tab: false, icon: '', icon_type: '' });
	let busy = $state(false), made = $state('');
	async function pick(e) {
		const x = e.target.files[0];
		if (!x) return;
		f.icon_type = x.name.toLowerCase().endsWith('.svg') ? 'svg' : 'png';
		const b = new Uint8Array(await x.arrayBuffer());
		let s = '';
		for (const c of b) s += String.fromCharCode(c);
		f.icon = btoa(s);
	}
	async function make(e) {
		e.preventDefault();
		busy = true;
		try {
			const r = await api.post('/admin/plugin-file', f);
			const a = document.createElement('a');
			a.href = URL.createObjectURL(new Blob([Uint8Array.from(atob(r.data), (c) => c.charCodeAt(0))], { type: 'application/gzip' }));
			a.download = made = r.name;
			a.click();
			setTimeout(() => URL.revokeObjectURL(a.href), 1000);
		} catch (x) { showErr(x); }
		busy = false;
	}
</script>

<PageHead title={$t('tools.plugin_file')} desc={$t('devt.file_desc')} icon={FileCode} />
<form class="wform" onsubmit={make}>
	<div class="wbox">
		<div class="wrow"><label class="l" for="p-n">{$t('devt.title')}</label><div><input class="t" id="p-n" maxlength="60" required bind:value={f.name} /></div></div>
		<div class="wrow"><label class="l" for="p-i">{$t('devt.name')}</label><div><input class="t" id="p-i" pattern="[a-z][a-z0-9_\-]*" maxlength="40" required bind:value={f.id} /><p class="muted">{$t('devt.name_hint')}</p></div></div>
		<div class="wrow"><label class="l" for="p-g">{$t('devt.group')}</label><div><select id="p-g" bind:value={f.group}>{#each userGroups as g}<option value={g.id}>{$t('groups.' + g.id)}</option>{/each}</select></div></div>
		<div class="wrow"><label class="l" for="p-u">{$t('devt.page')}</label><div><input class="t" id="p-u" required bind:value={f.url} placeholder="my_tool/index.live.php" /><p class="muted">{$t('devt.page_hint')} <code>/usr/local/cpanel/base/frontend/jupiter/</code></p></div></div>
		<div class="wrow"><label class="l" for="p-o">{$t('devt.order')}</label><div><input class="t" id="p-o" type="number" min="0" max="9999" required bind:value={f.order} /></div></div>
		<div class="wrow"><label class="l" for="p-p">{$t('devt.icon')}</label><div><input id="p-p" type="file" accept=".png,.svg" required onchange={pick} /><p class="muted">{$t('devt.icon_hint')}</p></div></div>
		<div class="wrow"><span class="l">{$t('devt.options')}</span><div><label class="wchk"><input type="checkbox" bind:checked={f.feature} /> {$t('devt.feature')}</label><label class="wchk"><input type="checkbox" bind:checked={f.new_tab} /> {$t('devt.new_tab')}</label></div></div>
	</div>
	<button class="btn primary" disabled={busy || !f.icon} aria-busy={busy}>{$t('devt.make')}</button>
</form>
{#if made}<div class="callout good" role="status">{$t('devt.made')}<pre>/usr/local/cpanel/scripts/install_plugin {made}</pre></div>{/if}
