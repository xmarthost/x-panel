<script>
	// Ordered accept/reject/drop rules per port; the first rule that fits decides.
	import { HousePlug, ArrowUp, ArrowDown } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let d = $state(null), example = $state(false), busy = $state(false);
	const blank = () => ({ port: '', ip: '', proto: 'tcp', action: 'reject' });
	let n = $state(blank());
	const load = () => { d = null; api.get('/admin/host-access').then((r) => (d = r)).catch(showErr); };
	load();
	async function put(rules, msg = 'common.saved') {
		busy = true;
		try { d = await api.put('/admin/host-access', { rules }); ok(msg); return true; } catch (e) { showErr(e); } finally { busy = false; }
	}
	async function add(e) { e.preventDefault(); if (await put([...d.rules, { ...n, port: Number(n.port) }])) n = blank(); }
	const del = (i) => ask('hac.sure') && put(d.rules.filter((_, k) => k !== i));
	function move(i, by) { const l = [...d.rules]; [l[i], l[i + by]] = [l[i + by], l[i]]; put(l); }
	const EX = [['22', '192.0.2.10', 'accept'], ['22', '198.51.100.0/24', 'accept'], ['22', 'ALL', 'reject']];
</script>

<PageHead title={$t('tools.host_access')} icon={HousePlug} />
<p>{$t('hac.intro')}</p>
<button class="btn" aria-expanded={example} onclick={() => (example = !example)}>{$t('hac.example')}</button>
{#if example}<table class="lt ex"><thead><tr><th><b>{$t('hac.port')}</b></th><th><b>{$t('hac.ip')}</b></th><th><b>{$t('hac.proto')}</b></th><th><b>{$t('hac.action')}</b></th></tr></thead><tbody>
	{#each EX as x}<tr><td>{x[0]}</td><td>{x[1]}</td><td>TCP</td><td>{$t('hac.a_' + x[2])}</td></tr>{/each}</tbody></table><p>{$t('hac.example_text')}</p>{/if}
<div class="alert info"><p><b>{$t('sys.note')}</b> {$t('hac.order')}</p></div>
{#if d && !d.available}<div class="callout">{$t('sys.sw_unavailable')}</div>{/if}
<h2>{$t('hac.add')}</h2>
<form onsubmit={add}>
	<table class="lt"><thead><tr><th><b>{$t('hac.port')}</b></th><th><b>{$t('hac.ip')}</b></th><th><b>{$t('hac.proto')}</b></th><th><b>{$t('hac.action')}</b></th></tr></thead><tbody><tr>
		<td><input class="p" type="number" min="1" max="65535" required bind:value={n.port} placeholder="1234" aria-label={$t('hac.port')} /></td>
		<td><input class="i" required maxlength="49" bind:value={n.ip} placeholder="192.0.2.123" aria-label={$t('hac.ip')} /></td>
		<td><select bind:value={n.proto} aria-label={$t('hac.proto')}><option value="tcp">TCP</option><option value="udp">UDP</option></select></td>
		<td><select bind:value={n.action} aria-label={$t('hac.action')}>{#each ['reject', 'drop', 'accept'] as a}<option value={a}>{$t('hac.a_' + a)}</option>{/each}</select></td>
	</tr></tbody></table>
	<button class="btn good" disabled={busy || !d?.available} aria-busy={busy}>{$t('hac.add')}</button>
</form>
<h2>{$t('hac.current')}</h2>
<table class="lt"><thead><tr>{#each ['handle', 'port', 'ip', 'proto', 'action', 'delete'] as k}<th><b>{$t('hac.' + k)}</b></th>{/each}</tr></thead><tbody>
	{#if !d}<tr><td colspan="6">{$t('common.loading')}</td></tr>{:else}{#each d.rules as r, i}<tr>
		<td class="h">{i + 1} <button class="iconbtn" disabled={busy || !i} aria-label={$t('hac.up')} onclick={() => move(i, -1)}><ArrowUp size={14} /></button><button class="iconbtn" disabled={busy || i === d.rules.length - 1} aria-label={$t('hac.down')} onclick={() => move(i, 1)}><ArrowDown size={14} /></button></td>
		<td>{r.port}</td><td>{r.ip}</td><td>{r.proto.toUpperCase()}</td><td>{$t('hac.a_' + r.action)}</td><td><button class="linkbtn" disabled={busy} onclick={() => del(i)}>{$t('common.delete')}</button></td></tr>
	{:else}<tr><td colspan="6">{$t('hac.none')}</td></tr>{/each}{/if}</tbody></table>
<p class="r"><button class="btn" onclick={load}>{$t('hac.reload')}</button></p>

<style>
	h2 { font-size: 17px; font-weight: 400; margin: 20px 0 8px; } .alert { margin-top: 16px; } .alert p { margin: 0; } .ex { margin-top: 12px; }
	form .p { width: 46px; min-width: 70px; } form .i { width: 170px; } form select { width: auto; } input, select { min-height: 0; height: 24px; padding: 1px 6px; } select { padding-right: 24px; } .h { white-space: nowrap; }
	form button { margin-top: 14px; } .good { background: #5cb85c; border-color: #5cb85c; color: #fff; } .r { margin-top: 16px; }
</style>
