<script>
	import { HardDrive } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let d = $state(null);
	api.get('/admin/disks').then((r) => (d = r)).catch(showErr);
	const pct = (a, b) => (b ? Math.round((a / b) * 100) : 0);
</script>

<PageHead title={$t('tools.current_disk_usage')} desc={$t('sys.disk_desc')} icon={HardDrive} />
{#if d}
	<div class="stack">
		<div class="card tw"><div class="card-head"><h2>{$t('sys.disk_info')}</h2></div><table class="table small">
			<thead><tr><th>{$t('sys.device')}</th><th>{$t('sys.size')}</th><th>{$t('sys.used')}</th><th>{$t('sys.available')}</th><th>{$t('sys.percent_used')}</th><th>{$t('sys.inodes_used')}</th><th>{$t('sys.mount_point')}</th></tr></thead>
			<tbody>{#each d.filesystems as f}<tr><td class="mono">{f.device}</td><td>{$fmt.bytes(f.size)}</td><td>{$fmt.bytes(f.used)}</td><td>{$fmt.bytes(f.avail)}</td>
				<td><div class="bar"><span style="width:{pct(f.used, f.size)}%" class:hot={pct(f.used, f.size) >= 90}></span></div> {pct(f.used, f.size)}%</td><td>{pct(f.inodes_used, f.inodes)}%</td><td class="mono">{f.mount}</td></tr>{/each}</tbody>
		</table></div>
		<div class="card tw"><div class="card-head"><h2>{$t('sys.io_stats')}</h2></div><table class="table small">
			<thead><tr><th>{$t('sys.device')}</th><th>{$t('sys.tps')}</th><th>{$t('sys.read_s')}</th><th>{$t('sys.write_s')}</th><th>{$t('sys.read_total')}</th><th>{$t('sys.write_total')}</th></tr></thead>
			<tbody>{#each d.io as x}<tr><td class="mono">{x.device}</td><td>{x.tps.toFixed(1)}</td><td>{$fmt.bytes(x.read_per_sec)}</td><td>{$fmt.bytes(x.write_per_sec)}</td><td>{$fmt.bytes(x.read_total)}</td><td>{$fmt.bytes(x.written_total)}</td></tr>{:else}<tr><td colspan="6" class="empty">{$t('sys.none')}</td></tr>{/each}</tbody>
		</table></div>
	</div>
{/if}

<style>
	.bar { display: inline-block; width: 110px; height: 8px; border-radius: 4px; background: var(--border); overflow: hidden; vertical-align: middle; }
	.bar span { display: block; height: 100%; background: var(--primary); }
	.bar .hot { background: var(--red-strong); }
</style>
