<script>
	import { ChartLine } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import TimeRange from '$lib/components/TimeRange.svelte';
	let d = $state(null), busy = $state(false);
	async function run(from, to) {
		busy = true;
		try { d = await api.get(`/admin/mail-stats?from=${from}&to=${to}`); } catch (e) { showErr(e); }
		busy = false;
	}
	run(Math.floor(Date.now() / 1000) - 4 * 86400, Math.floor(Date.now() / 1000) + 60);
	const r = $derived(d?.report);
	const pc = (n) => (r.received.messages ? ((n * 100) / r.received.messages).toFixed(1) + '%' : '—');
	const at = (x) => new Date(x * 1000).toLocaleString();
	const step = (i) => { const s = d.steps[i]; return s === undefined ? $t('mad.over', { h: 24 }) : s < 3600 ? $t('mad.under_m', { n: s / 60 }) : $t('mad.under_h', { n: s / 3600 }); };
	const S = ['total', 'transport', 'hour_in', 'hour_out', 'queue', 'queue_remote', 'relayed', 'reasons', 'hosts_n', 'hosts_b', 'senders_n', 'senders_b', 'out_hosts_n', 'out_hosts_b', 'local_n', 'local_b', 'rejected_ips', 'errors'];
	const jump = (e, id) => { e.preventDefault(); document.getElementById(id)?.scrollIntoView(); };
</script>

{#snippet head(k)}<h3 id="ms-{k}">{$t('mad.s_' + k)} (<a href="#ms-top" onclick={(e) => jump(e, 'ms-top')}>{$t('mad.top')}</a>)</h3>{/snippet}
{#snippet counts(l, bytes = true)}{#if l.length}<table class="rp"><thead><tr><th>{$t('mad.messages')}</th>{#if bytes}<th>{$t('mad.volume')}</th>{/if}<th class="l"></th></tr></thead><tbody>
	{#each l as x}<tr><td>{x.n}</td>{#if bytes}<td>{$fmt.bytes(x.bytes)}</td>{/if}<td class="l">{x.name}</td></tr>{/each}</tbody></table>{:else}<p class="muted">{$t('mad.none')}</p>{/if}{/snippet}
{#snippet hours(l)}{@const m = Math.max(1, ...l)}<table class="rp hr"><tbody>{#each l as n, h}<tr><td>{String(h).padStart(2, '0')}–{String((h + 1) % 24).padStart(2, '0')}</td><td>{n}</td><td class="l"><span class="bar" style="width:{(n / m) * 340}px"></span></td></tr>{/each}</tbody></table>{/snippet}
{#snippet times(l)}{@const all = l.reduce((a, b) => a + b, 0)}<table class="rp"><thead><tr><th class="l">{$t('mad.time')}</th><th>{$t('mad.messages')}</th><th>%</th><th>{$t('mad.cumulative')}</th></tr></thead><tbody>
	{#each l as n, i}{#if n}<tr><td class="l">{step(i)}</td><td>{n}</td><td>{((n * 100) / all).toFixed(1)}%</td><td>{((l.slice(0, i + 1).reduce((a, b) => a + b, 0) * 100) / all).toFixed(1)}%</td></tr>{/if}{:else}{/each}</tbody></table>{#if !all}<p class="muted">{$t('mad.none')}</p>{/if}{/snippet}

<PageHead title={$t('tools.mail_stats')} icon={ChartLine} />
<TimeRange title={$t('tools.mail_stats')} days={4} {busy} note={$t('mad.kept')} onrun={run} />
{#if r}
	<h2 id="ms-top">{r.lines ? $t('mad.from_to', { a: at(r.first), b: at(r.last) }) : $t('mad.empty')}</h2>
	{#if r.cut}<div class="callout">{$t('mad.cut')}</div>{/if}
	{#if r.lines}
	<ul>{#each S as k}<li><a href="#ms-{k}" onclick={(e) => jump(e, 'ms-' + k)}>{$t('mad.s_' + k)}</a></li>{/each}</ul><hr />
	{@render head('total')}
	<table class="rp"><thead><tr><th class="l"></th>{#each ['volume', 'messages', 'addresses', 'hosts', 'delayed', 'failed_any'] as k}<th colspan={k === 'delayed' || k === 'failed_any' ? 2 : 1}>{$t('mad.' + k)}</th>{/each}</tr></thead><tbody>
		<tr><td class="l">{$t('mad.received')}</td><td>{$fmt.bytes(r.received.bytes)}</td><td>{r.received.messages}</td><td></td><td>{r.received.hosts}</td><td>{r.delayed}</td><td>{pc(r.delayed)}</td><td>{r.failed}</td><td>{pc(r.failed)}</td></tr>
		<tr><td class="l">{$t('mad.delivered')}</td><td>{$fmt.bytes(r.delivered.bytes)}</td><td>{r.delivered.messages}</td><td>{r.delivered.addresses}</td><td>{r.delivered.hosts}</td></tr>
		<tr><td class="l">{$t('mad.rejects')}</td><td></td><td>{r.rejected.messages}</td><td></td><td>{r.rejected.hosts}</td></tr></tbody></table><hr />
	{@render head('transport')}{@render counts(r.transports)}<hr />
	{@render head('hour_in')}{@render hours(r.hour_in)}<hr />
	{@render head('hour_out')}{@render hours(r.hour_out)}<hr />
	{@render head('queue')}{@render times(r.queue)}<hr />
	{@render head('queue_remote')}{@render times(r.queue_remote)}<hr />
	{@render head('relayed')}{#if r.relayed.length}<table class="rp"><thead><tr><th>{$t('mad.messages')}</th><th class="l">{$t('mad.r_from')}</th><th class="l">{$t('mad.r_to')}</th></tr></thead><tbody>{#each r.relayed as x}<tr><td>{x.n}</td><td class="l">{x.host}<br />{x.from || '<>'}</td><td class="l">{x.to}</td></tr>{/each}</tbody></table>{:else}<p class="muted">{$t('mad.none')}</p>{/if}<hr />
	{@render head('reasons')}{@render counts(r.reasons, false)}<hr />
	{#each ['hosts', 'senders', 'out_hosts', 'local'] as k}{@render head(k + '_n')}{@render counts(r[k].by_count)}<hr />{@render head(k + '_b')}{@render counts(r[k].by_bytes)}<hr />{/each}
	{@render head('rejected_ips')}{@render counts(r.rejected_ips, false)}<hr />
	{@render head('errors')}{@render counts(r.errors, false)}
	{/if}
{:else}<p class="muted">{$t('common.loading')}</p>{/if}

<style>
	h2 { font-size: 18px; } h3 { font-size: 13px; margin: 14px 0 8px; scroll-margin-top: 110px; } ul { font-size: 13.5px; line-height: 1.4; } hr { border: 0; border-top: 1px solid var(--border); }
	.rp { border-collapse: collapse; font-size: 13px; width: auto; } .rp th, .rp td { border: 1px solid var(--border); padding: 3px 8px; text-align: right; } .rp .l { text-align: left; overflow-wrap: anywhere; } .hr td { border: 0; padding: 1px 8px; }
	.bar { display: inline-block; height: 9px; background: #2a78b3; border-radius: 0 3px 3px 0; }
</style>
