<script>
	// Metrics Editor: which statistics programs run for which domain.
	import { Info } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr } from '$lib/util.js';
	import { TableState } from '$lib/table.svelte.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import SortTh from '$lib/components/SortTh.svelte';
	import Switch from '$lib/components/Switch.svelte';
	let d = $state(null), busy = $state('');
	const NAMES = { awstats: 'Awstats', webalizer: 'Webalizer' };
	api.get('/user/stats/programs').then((x) => (d = x)).catch((e) => { d = { installed: [], domains: [] }; showErr(e); });
	const tbl = new TableState(() => d?.domains ?? [], { key: 'domain', size: 200 });
	async function set(r, p) { const on = !r.programs[p]; busy = r.domain + p; try { await api.put('/user/stats/programs', { domain: r.domain, program: p, on }); r.programs[p] = on; } catch (e) { showErr(e); } busy = ''; }
</script>

<PageHead title={$t('tools.metrics_editor')} />
<div class="cl">
	<p>{$t('met.editor_intro')}</p>
	{#if d && !d.installed.length}<div class="note"><span><Info size={18} /></span><div>{$t('met.not_installed')}</div></div>
	{:else}<div class="note"><span><Info size={18} /></span><div>{$t(d?.fixed ? 'errors.stats_fixed' : 'met.editor_note')}</div></div>
		<table class="ct"><thead><tr><SortTh {tbl} key="domain" label={$t('domains.domain')} />{#each d?.installed ?? [] as p}<th>{NAMES[p]}</th>{/each}</tr></thead>
			<tbody>{#each tbl.page as r (r.domain)}<tr><td>{r.domain}</td>{#each d.installed as p}<td><Switch on={r.programs[p]} label={r.domain + ' ' + NAMES[p]} disabled={d.fixed || busy === r.domain + p} onchange={() => set(r, p)} /></td>{/each}</tr>
			{:else}<tr><td colspan="3" class="none">{$t(d ? 'zed.no_domains' : 'common.loading')}</td></tr>{/each}</tbody></table>{/if}
</div>
