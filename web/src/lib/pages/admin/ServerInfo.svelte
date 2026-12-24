<script>
	// Server Information: processors, memory, system and disks of this machine.
	import { Info } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let h = $state(null), d = $state(null);
	Promise.all([api.get('/admin/hardware'), api.get('/admin/disks')]).then(([a, b]) => { h = a; d = b; }).catch(showErr);
	const kb = (n) => Math.round(n / 1024);
	const pct = (f) => (f.used + f.avail ? Math.ceil((f.used / (f.used + f.avail)) * 100) : 0);
	const m = $derived(h?.usage);
</script>

<PageHead title={$t('tools.server_info')} icon={Info} />
{#if h && d}
	<section><h2>{$t('srv.processors')}</h2><div>
		{$t('srv.total_processors', { n: h.processors.length })}
		{#each h.processors as p, i}<dl><dt>{$t('srv.processor_n', { n: i + 1 })}</dt><dd><dl>
			<dt>{$t('srv.vendor')}</dt><dd>{p.vendor || '—'}</dd><dt>{$t('common.name')}</dt><dd>{p.name || '—'}</dd>
			<dt>{$t('srv.speed')}</dt><dd>{p.mhz ? p.mhz + ' MHz' : '—'}</dd><dt>{$t('srv.cache')}</dt><dd>{p.cache || '—'}</dd></dl></dd></dl>{/each}
	</div></section>
	<section><h2>{$t('srv.memory_info')}</h2><div>{#each h.memory as l}<p class="mono">{l}</p>{:else}<p>{$fmt.bytes(m.total)}</p>{/each}</div></section>
	<section><h2>{$t('srv.system_info')}</h2><div><p class="mono">{h.uname}</p></div></section>
	<section><h2>{$t('srv.physical_disks')}</h2><div>{#each h.disks as x}<p class="mono">{x.name}: {x.model || '—'}, {$fmt.bytes(x.size)}{x.rotating ? ', ' + $t('srv.rotating') : ''}{x.read_only ? ', ' + $t('srv.read_only') : ''}</p>{:else}<p>{$t('srv.no_disks')}</p>{/each}</div></section>
	<section><h2>{$t('srv.memory_now')}</h2><div class="tw"><table class="mono num">
		<thead><tr><th></th>{#each ['total', 'used', 'free', 'shared', 'buff', 'available'] as k}<th>{$t('srv.m_' + k)}</th>{/each}</tr></thead>
		<tbody><tr><th>{$t('srv.m_mem')}</th>{#each [m.total, m.used, m.free, m.shared, m.cache, m.available] as n}<td>{kb(n)}</td>{/each}</tr>
			<tr><th>{$t('srv.swap')}</th>{#each [m.swap_total, m.swap_used, m.swap_free] as n}<td>{kb(n)}</td>{/each}<td colspan="3"></td></tr>
			<tr><th>{$t('srv.m_all')}</th>{#each [m.total + m.swap_total, m.used + m.swap_used, m.free + m.swap_free] as n}<td>{kb(n)}</td>{/each}<td colspan="3"></td></tr></tbody>
	</table><small>{$t('srv.in_kb')}</small></div></section>
	<section><h2>{$t('tools.current_disk_usage')}</h2><div class="tw"><table class="mono">
		<thead><tr><th>{$t('sys.device')}</th><th>{$t('sys.size')}</th><th>{$t('sys.used')}</th><th>{$t('sys.available')}</th><th>{$t('sys.percent_used')}</th><th>{$t('sys.mount_point')}</th></tr></thead>
		<tbody>{#each d.filesystems as f (f.mount)}<tr><td>{f.device}</td><td>{$fmt.bytes(f.size)}</td><td>{$fmt.bytes(f.used)}</td><td>{$fmt.bytes(f.avail)}</td><td>{pct(f)}%</td><td>{f.mount}</td></tr>{/each}</tbody>
	</table></div></section>
{:else}<p class="muted">{$t('common.loading')}</p>{/if}

<style>
	section { max-width: 804px; margin-bottom: 20px; border: 1px solid var(--border); background: var(--card); }
	h2 { margin: 0; padding: 5px 6px; font-size: 13px; font-weight: 600; background: var(--card-2); border-bottom: 1px solid var(--border); }
	section > div { padding: 6px; } p { margin: 4px 0; overflow-wrap: anywhere; }
	dl { margin: 10px 0 0; } dd { margin-inline-start: 32px; } dd dl { margin: 0; } dd dd { margin-bottom: 10px; }
	table { border-collapse: collapse; font-size: 12px; } th { text-align: start; font-weight: 600; } th, td { padding: 2px 18px 2px 0; } .num td, .num thead th { text-align: end; }
	small { color: var(--muted); }
</style>
