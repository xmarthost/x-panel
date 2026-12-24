<script>
	// When the server's own jobs (updates, backups) start.
	import { CalendarCog } from '@lucide/svelte';
	import { u } from '$lib/nav.js';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	const FIELDS = ['minute', 'hour', 'day', 'month', 'weekday'];
	const JOBS = [['updates', '/update-prefs'], ['backup', '/backups']];
	let d = $state(null), busy = $state('');
	api.get('/admin/cron-times').then((r) => (d = r)).catch(showErr);
	async function save(e, job) {
		e.preventDefault(); busy = job;
		try { d = { ...d, [job]: (await api.put('/admin/cron-times', { job, time: d[job].map((x) => x.trim()) }))[job] }; ok('common.saved'); } catch (err) { showErr(err); }
		busy = '';
	}
</script>

<PageHead title={$t('tools.cron_times')} icon={CalendarCog} />
<div class="c">
	<p>{$t('crt.intro')}</p>
	<ul>{#each FIELDS as f}<li><b>{$t('crt.' + f)}</b> — {$t('crt.' + f + '_h')}</li>{/each}</ul>
	<p>{$t('crt.example')} <code>15 21 * * *</code></p>
	{#if d}
		<p>{$t('crt.now', { x: d.now })}</p>
		{#each JOBS as [job, to] (job)}
			<form class="gbox" onsubmit={(e) => save(e, job)}>
				<h2>{$t('crt.' + job)}</h2>
				<p>{$t('crt.' + job + '_h')}</p>
				{#if !d[job + '_on']}<div class="callout">{$t('crt.off')} <a href={u(to)}>{$t(job === 'backup' ? 'tools.admin_backups' : 'tools.update_prefs')}</a></div>{/if}
				{#each FIELDS as f, i}
					<div class="r"><label for="{job}-{f}">{$t('crt.' + f)}</label><input id="{job}-{f}" bind:value={d[job][i]} required maxlength="40" spellcheck="false" autocomplete="off" /></div>
				{/each}
				<button class="btn primary" disabled={!!busy} aria-busy={busy === job}>{$t('common.save')}</button>
			</form>
		{/each}
	{/if}
</div>

<style>
	.c { font-size: 13.5px; max-width: 820px; } ul { margin: 0 0 12px; padding-left: 22px; } li { margin: 3px 0; }
	form { margin: 18px 0; padding: 16px; } h2 { font-size: 16px; margin: 0 0 8px; }
	.r { display: flex; align-items: center; gap: 12px; margin-bottom: 8px; } .r label { width: 90px; } .r input { width: 180px; }
</style>
