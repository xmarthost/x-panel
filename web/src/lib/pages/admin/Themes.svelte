<script>
	// Default theme of each interface.
	import { u } from '$lib/nav.js';
	import { LayoutTemplate } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let d = $state(null), f = $state({}), existing = $state(false), busy = $state('');
	const fill = (r) => { d = r; f = { ...r.default }; };
	api.get('/admin/themes').then(fill).catch(showErr);
	async function save(area) { busy = area; try { fill(await api.put('/admin/themes', { area, theme: f[area], existing: area === 'user' && existing })); existing = false; ok('common.saved'); } catch (e) { showErr(e); } busy = ''; }
</script>

<PageHead title={$t('tools.theme_manager')} icon={LayoutTemplate} />
<p>{$t('thm.intro')}</p>
{#if d}<div class="g">{#each ['user', 'login', 'webmail'] as a}<section>
	<h2>{$t('thm.' + a)}</h2>
	<fieldset><legend class="sr-only">{$t('thm.' + a)}</legend>{#each ['light', 'dark', 'system'] as x}<label><input type="radio" name="t-{a}" value={x} bind:group={f[a]} /> {$t('thm.' + x)}{#if a === 'user' && d.accounts[x]}&nbsp;<span class="muted">{$t('thm.used', { n: $fmt.num(d.accounts[x]) })}</span>{/if}</label>{/each}</fieldset>
	{#if a === 'user'}<label class="ex"><input type="checkbox" bind:checked={existing} /> {$t('thm.existing')}</label>{/if}
	<button class="btn primary" disabled={!!busy || (f[a] === d.default[a] && !(a === 'user' && existing))} aria-busy={busy === a} onclick={() => save(a)}>{$t('common.save')}</button>
</section>{/each}</div>
<p>{$t('thm.look')} <a href={u('/customization')}>{$t('tools.customization')}</a></p>
{:else}<p class="muted">{$t('common.loading')}</p>{/if}

<style>p { font-size: 13.5px; } .g { display: grid; grid-template-columns: repeat(auto-fill, minmax(280px, 1fr)); gap: 18px; margin: 18px 0; } section { background: var(--card); border: 1px solid var(--border); border-radius: 4px; padding: 15px; } h2 { font-size: 15px; margin: 0 0 10px; } fieldset { border: 0; padding: 0; margin: 0 0 12px; } label { display: block; margin-bottom: 8px; font-size: 13.5px; } .ex { border-top: 1px solid var(--border); padding-top: 10px; }</style>
