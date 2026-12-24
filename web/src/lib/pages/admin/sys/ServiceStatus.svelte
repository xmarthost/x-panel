<script>
	// Service Status: is every service up, and how full are processor, memory and disks.
	import { onDestroy } from 'svelte';
	import { Cpu, CircleCheck, CircleX, TriangleAlert } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { session } from '$lib/stores.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let d = $state(null), s = $state(null), disks = $state(null);
	async function load() { try { [d, s, disks] = await Promise.all([api.get('/admin/services'), api.get('/admin/server'), api.get('/admin/disks')]); } catch (e) { showErr(e); } }
	load(); const timer = setInterval(() => { if (!document.hidden) load(); }, 60000); onDestroy(() => clearInterval(timer));
	const pct = (a, b) => (b ? Math.round((a / b) * 1000) / 10 : 0);
	const level = (p, warn = 80, bad = 92) => (p >= bad ? 'bad' : p >= warn ? 'mid' : 'good');
	const most = $derived($session?.ui?.load_threshold || s?.sys.cpus || 1); // critical from here on (Tweak Settings)
	const sys = $derived(s && [[$t('sst.load'), `${s.sys.load[0].toFixed(2)} (${$t('sst.cpus', { n: s.sys.cpus })})`, level((s.sys.load[0] / most) * 100, 50, 100)], [$t('sst.memory'), `${pct(s.sys.mem_used, s.sys.mem_total)}% (${$fmt.bytes(s.sys.mem_used)} / ${$fmt.bytes(s.sys.mem_total)})`, level(pct(s.sys.mem_used, s.sys.mem_total))], [$t('sst.swap'), s.sys.swap_total ? `${pct(s.sys.swap_used, s.sys.swap_total)}% (${$fmt.bytes(s.sys.swap_used)} / ${$fmt.bytes(s.sys.swap_total)})` : $t('sst.no_swap'), level(pct(s.sys.swap_used, s.sys.swap_total))]]);
</script>

{#snippet lamp(x)}<span class="lamp {x}" role="img" aria-label={$t('sst.l_' + x)} title={$t('sst.l_' + x)}>{#if x === 'good'}<CircleCheck size={18} />{:else if x === 'mid'}<TriangleAlert size={18} />{:else}<CircleX size={18} />{/if}</span>{/snippet}

<PageHead title={$t('tools.service_status')} icon={Cpu} />
{#if d && s && disks}
	<h2>{$t('sst.services')}</h2>
	<table class="ct"><thead><tr><th>{$t('sst.service')}</th><th>{$t('sst.details')}</th><th>{$t('sst.status')}</th></tr></thead><tbody>{#each d as x (x.unit)}<tr><td>{x.name}</td><td>{x.active === 'active' ? $t('sst.up') : x.enabled === 'disabled' ? $t('sst.disabled') : $t('sst.down')}{#if x.memory_bytes}{' · ' + $fmt.bytes(x.memory_bytes)}{/if}</td><td>{@render lamp(x.active === 'active' ? 'good' : x.enabled === 'disabled' ? 'mid' : 'bad')}</td></tr>{/each}</tbody></table>
	<h2>{$t('sst.system')}</h2>
	<table class="ct"><thead><tr><th>{$t('sst.item')}</th><th>{$t('sst.details')}</th><th>{$t('sst.status')}</th></tr></thead><tbody>{#each sys as [n, v, l]}<tr><td>{n}</td><td>{v}</td><td>{@render lamp(l)}</td></tr>{/each}</tbody></table>
	<h2>{$t('sst.disks')}</h2>
	<table class="ct"><thead><tr><th>{$t('sst.disk')}</th><th>{$t('sst.details')}</th><th>{$t('sst.status')}</th></tr></thead><tbody>{#each disks.filesystems as f (f.mount)}{@const p = pct(f.used, f.size)}<tr><td>{f.device} ({f.mount})</td><td>{p}% ({$fmt.bytes(f.used)} / {$fmt.bytes(f.size)})</td><td>{@render lamp(level(p))}</td></tr>{/each}</tbody></table>
{:else}<p class="muted">{$t('common.loading')}</p>{/if}

<style>h2 { font-size: 18px; font-weight: 400; margin: 26px 0 8px; } h2:first-of-type { margin-top: 6px; } .ct { max-width: 980px; } th:nth-child(1) { width: 40%; } th:nth-child(3) { width: 90px; } .good { color: var(--green); } .mid { color: var(--amber); } .bad { color: var(--red); }</style>
