<script>
	// Name, pictures, colours and links of the hosting panel and webmail.
	import { Palette } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import Tabs from '$lib/components/Tabs.svelte';
	const PICS = ['logo', 'logo_light', 'favicon'];
	let d = $state(null), f = $state({}), tab = $state('pictures'), busy = $state('');
	const fill = (r) => { d = r; };
	function reset(r) { fill(r); f = Object.fromEntries(['company', 'primary', 'sidebar', 'docs_url', 'help_url', 'privacy_url'].map((k) => [k, r[k] ?? ''])); }
	api.get('/admin/customization').then(reset).catch(showErr);
	async function save(e) { e.preventDefault(); busy = 'save'; try { reset(await api.put('/admin/customization', f)); ok('common.saved'); } catch (err) { showErr(err); } busy = ''; }
	async function pick(kind, e) {
		const file = e.currentTarget.files?.[0]; e.currentTarget.value = '';
		if (!file) return;
		busy = kind;
		try {
			if (file.size > 262144) throw { code: 'too_long', max: 262144 };
			const url = await new Promise((yes, no) => { const r = new FileReader(); r.onload = () => yes(String(r.result)); r.onerror = no; r.readAsDataURL(file); });
			fill(await api.put('/admin/customization/' + kind, { data: url.split(',')[1] ?? '' })); ok('common.saved');
		} catch (err) { showErr(err); }
		busy = '';
	}
	async function drop(kind) { if (!ask('brand.reset_ask')) return; busy = kind; try { fill(await api.del('/admin/customization/' + kind)); } catch (err) { showErr(err); } busy = ''; }
</script>

<PageHead title={$t('tools.customization')} icon={Palette} />
<p>{$t('brand.intro')}</p>
{#if d}
<Tabs items={['pictures', 'colors', 'links', 'name'].map((k) => [k, $t('brand.tab_' + k)])} bind:value={tab} label={$t('tools.customization')} />
{#if tab === 'pictures'}
	<div class="pics">{#each PICS as k}<section class="cl">
		<h2>{$t('brand.' + k)}</h2><p>{$t('brand.' + k + '_h')}</p>
		<div class="prev" class:dark={k === 'logo'}>{#if d[k]}<img src={d[k]} alt={$t('brand.' + k)} />{:else}<span>{$t('brand.own')}</span>{/if}</div>
		<label class="btn" class:off={!!busy} aria-busy={busy === k}>{$t('brand.choose')}<input type="file" accept="image/png,image/jpeg" disabled={!!busy} onchange={(e) => pick(k, e)} /></label>
		{#if d[k]}<button class="btn" disabled={!!busy} onclick={() => drop(k)}>{$t('brand.reset')}</button>{/if}
	</section>{/each}</div>
	<p class="muted">{$t('brand.limits')}</p>
{:else}<form onsubmit={save}>
	{#if tab === 'colors'}
		{#each ['primary', 'sidebar'] as k}<div class="row"><label for="c-{k}"><b>{$t('brand.' + k)}</b></label>
			<div class="col"><input type="color" aria-label={$t('brand.' + k)} value={f[k] || (k === 'primary' ? '#2f74b0' : '#202654')} oninput={(e) => (f[k] = e.currentTarget.value)} /><input id="c-{k}" bind:value={f[k]} placeholder={k === 'primary' ? '#2f74b0' : '#202654'} maxlength="7" />
			{#if f[k]}<button type="button" class="linkbtn" onclick={() => (f[k] = '')}>{$t('brand.default')}</button>{/if}</div></div>{/each}
		<p class="muted">{$t('brand.colors_h')}</p>
	{:else if tab === 'links'}
		{#each ['docs_url', 'help_url', 'privacy_url'] as k}<label for="l-{k}"><b>{$t('brand.' + k)}</b></label><input id="l-{k}" type="url" placeholder="https://" maxlength="500" bind:value={f[k]} />{/each}
		<p class="muted">{$t('brand.links_h')}</p>
	{:else}<label for="b-name"><b>{$t('brand.company')}</b></label><input id="b-name" maxlength="60" bind:value={f.company} placeholder="xPanel" /><p class="muted">{$t('brand.company_h')}</p>{/if}
	<button class="btn primary" disabled={!!busy} aria-busy={busy === 'save'}>{$t('common.save')}</button>
</form>{/if}
{:else}<p class="muted">{$t('common.loading')}</p>{/if}

<style>
	p { font-size: 13.5px; margin: 6px 0 12px; } h2 { font-size: 15px; margin: 0; } form { max-width: 560px; margin-top: 18px; } form > input { width: 100%; margin: 4px 0 14px; }
	.pics { display: grid; grid-template-columns: repeat(auto-fill, minmax(270px, 1fr)); gap: 18px; margin: 18px 0 8px; } .pics section { background: var(--card); border: 1px solid var(--border); border-radius: 4px; padding: 15px; }
	.prev { height: 90px; display: grid; place-items: center; border: 1px solid var(--border); background: #fff; color: #555; margin-bottom: 12px; padding: 10px; font-size: 13px; } .prev.dark { background: #202654; color: #fff; } .prev img { max-width: 100%; max-height: 68px; }
	label.btn { cursor: pointer; display: inline-flex; align-items: center; width: auto; } label.btn input { position: absolute; opacity: 0; width: 1px; height: 1px; } label.btn:focus-within { outline: 2px solid var(--accent); } .off { opacity: 0.6; }
	.row { margin-bottom: 14px; } .col { display: flex; gap: 8px; align-items: center; margin-top: 4px; } .col input[type='color'] { width: 46px; padding: 2px; } .col input:not([type]) { width: 130px; }
</style>
