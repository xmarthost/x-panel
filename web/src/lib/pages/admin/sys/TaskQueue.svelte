<script>
	// Task Queue Monitor: background jobs that wait or run, and what finished last.
	import { onDestroy } from 'svelte';
	import { ListChecks } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let d = $state(null);
	const load = () => api.get('/admin/tasks').then((r) => (d = r)).catch(showErr);
	load(); const timer = setInterval(() => { if (!document.hidden) load(); }, 5000); onDestroy(() => clearInterval(timer));
	const when = (n) => new Date(n * 1000).toLocaleString();
</script>

{#snippet table(l, none, time)}<table class="ct"><thead><tr><th>{$t('tsk.id')}</th><th>{$t('tsk.kind')}</th><th>{$t('tsk.owner')}</th><th>{$t('sst.status')}</th><th>{$t('tsk.added')}</th><th>{$t(time)}</th></tr></thead><tbody>{#each l as x (x.id)}<tr><td class="mono small">{x.id}</td><td>{x.kind}</td><td>{x.owner || 'root'}</td><td>{$t('tsk.s_' + x.status)}{#if x.error}<br /><span class="small er">{x.error}</span>{/if}</td><td>{when(x.created_at)}</td><td>{when(x.updated_at)}</td></tr>{:else}<tr><td class="none" colspan="6">{$t(none)}</td></tr>{/each}</tbody></table>{/snippet}

<PageHead title={$t('tools.task_queue')} desc={$t('tsk.desc')} icon={ListChecks} />
{#if d}<h2>{$t('tsk.open')}</h2>{@render table(d.open, 'tsk.empty', 'tsk.changed')}
	<h2>{$t('tsk.done')}</h2>{@render table(d.done, 'sys.none', 'tsk.finished')}
{:else}<p class="muted">{$t('common.loading')}</p>{/if}

<style>h2 { font-size: 18px; font-weight: 400; margin: 26px 0 8px; } h2:first-of-type { margin-top: 6px; } .er { color: var(--red-text); }</style>
