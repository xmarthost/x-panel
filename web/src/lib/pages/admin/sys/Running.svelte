<script>
	// Show Current Running Processes: the program file and the directory of each one.
	import { Activity } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let rows = $state(null);
	api.get('/admin/processes/files').then((r) => (rows = r.processes)).catch(showErr);
</script>

<PageHead title={$t('tools.running_processes')} icon={Activity} />
{#if rows}
	<div class="tw"><table class="ct">
		<thead><tr><th>{$t('sys.pid')}</th><th>{$t('common.name')}</th><th>{$t('sys.file')}</th><th>{$t('sys.cwd')}</th><th>{$t('sys.cmdline')}</th></tr></thead>
		<tbody>{#each rows as p (p.pid)}<tr><td>{p.pid}</td><td>{p.name}</td><td>{p.file}</td><td>{p.cwd}</td><td>{p.command}</td></tr>{/each}</tbody>
	</table></div>
{:else}<p class="muted">{$t('common.loading')}</p>{/if}

<style>td { overflow-wrap: anywhere; vertical-align: top; } td:first-child, td:nth-child(2) { white-space: nowrap; } td:last-child { min-width: 280px; }</style>
