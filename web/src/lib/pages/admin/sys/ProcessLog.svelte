<script>
	// Daily Process Log: averages of one day for every user, with the hungriest programs.
	import { ListChecks } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let d = $state(null);
	const load = (day = '') => api.get('/admin/process-log' + (day ? '?day=' + day : '')).then((r) => (d = r)).catch(showErr);
	load();
	const at = $derived(d ? d.days.indexOf(d.day) : -1);
	const older = $derived(d && (at >= 0 ? d.days[at + 1] : d.days.find((x) => x < d.day))), newer = $derived(d && at > 0 ? d.days[at - 1] : null);
</script>

<PageHead title={$t('tools.process_log')} desc={$t('plg.desc')} icon={ListChecks} />
{#if d}
	<div class="nav"><button class="btn" disabled={!older} onclick={() => load(older)}>{$t('plg.older')}</button><select value={d.day} aria-label={$t('plg.day')} onchange={(e) => load(e.currentTarget.value)}>{#each d.days.includes(d.day) ? d.days : [d.day, ...d.days] as x}<option>{x}</option>{/each}</select><button class="btn" disabled={!newer} onclick={() => load(newer)}>{$t('plg.newer')}</button></div>
	<table class="ct"><thead><tr><th>{$t('sys.owner')}</th><th>{$t('acc.domain')}</th><th>{$t('plg.cpu')}</th><th>{$t('plg.mem')}</th><th>{$t('plg.procs')}</th><th style="width:44%">{$t('plg.top')}</th></tr></thead>
		<tbody>{#each d.users as x (x.user)}<tr><td>{x.user}</td><td>{x.domain || '—'}</td><td>{x.cpu.toFixed(2)}</td><td>{x.mem.toFixed(2)}</td><td>{x.procs.toFixed(1)}</td><td>{#each x.top as p}<div class="tp"><span>{p.cpu.toFixed(1)}%</span> {p.command}</div>{/each}</td></tr>{:else}<tr><td class="none" colspan="6">{$t('plg.none')}</td></tr>{/each}</tbody></table>
{:else}<p class="muted">{$t('common.loading')}</p>{/if}

<style>.nav { display: flex; gap: 10px; margin-bottom: 14px; } select { width: 160px; } .tp { font-size: 13px; } .tp span { display: inline-block; min-width: 52px; color: var(--muted); }</style>
