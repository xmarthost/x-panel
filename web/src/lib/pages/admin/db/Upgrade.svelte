<script>
	// Upgrade Database Version: choose a release, read what can go wrong, watch the work.
	import { onDestroy } from 'svelte';
	import { Database, TriangleAlert, CircleCheck, CircleX } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	const END = { 'mariadb-10.11': '2028-02-16', 'mariadb-11.4': '2029-05-29', 'mariadb-11.8': '2028-06-04', 'mysql-8.0': '2026-04-30', 'mysql-8.4': '2032-04-30' };
	const W = ['copy', 'back', 'down', 'apps'];
	let d = $state(null), step = $state(1), to = $state(''), read = $state([]), dump = $state(true), busy = $state(false), started = $state(false), timer, box = $state();
	const nice = (id) => id.replace('mariadb-', 'MariaDB ').replace('mysql-', 'MySQL ');
	async function load(first) {
		try { d = await api.get('/admin/db-upgrade'); } catch (e) { if (first) showErr(e); }
		if (d?.running) { step = 4; started = true; clearTimeout(timer); timer = setTimeout(load, 2500); } else if (started && d) step = 5;
	}
	load(true); onDestroy(() => clearTimeout(timer));
	$effect(() => { d?.log; if (box) box.scrollTop = box.scrollHeight; });
	async function go() { busy = true; try { await api.post('/admin/db-upgrade', { to, dump }); started = true; step = 4; timer = setTimeout(load, 1500); } catch (e) { showErr(e); } busy = false; }
</script>

<PageHead title={$t('tools.db_upgrade')} desc={$t('dbs.up_step', { n: step })} icon={Database} />
{#if d}
{#if step === 1}
	<p>{$t('dbs.up_desc')}</p><div class="alert warn"><TriangleAlert size={18} /><div>{$t('dbs.up_warn')}</div></div>
	<h2>{$t('dbs.up_current')}</h2><p>{d.engine} {d.version}</p>
	<h2>{$t('dbs.up_select')}</h2>
	<table class="ct"><thead><tr><th>{$t('dbs.up_version')}</th><th>{$t('dbs.up_eol')}</th></tr></thead><tbody>
		<tr><td><label><input type="radio" name="to" value="" bind:group={to} /> {d.current ? nice(d.current) : d.version} <span class="badge green">{$t('dbs.up_installed')}</span></label></td><td>{END[d.current] ?? "—"}</td></tr>
		{#each d.choices as c}<tr><td><label><input type="radio" name="to" value={c} bind:group={to} /> {nice(c)}</label></td><td>{END[c]}</td></tr>{/each}</tbody></table>
	{#if !d.choices.length}<p>{$t('dbs.up_newest')}</p>{/if}
	<button class="btn primary" disabled={!to} onclick={() => { step = 2; read = []; }}>{$t('dbs.up_next')}</button>
{:else if step === 2}
	<h2>{$t('dbs.up_read', { v: nice(to) })}</h2>
	{#each W as w}<label class="ck"><input type="checkbox" value={w} bind:group={read} /> <span>{$t('dbs.up_w_' + w)}</span></label>{/each}
	<button class="btn" onclick={() => (step = 1)}>{$t('dbs.up_prev')}</button> <button class="btn primary" disabled={read.length < W.length} onclick={() => (step = 3)}>{$t('dbs.up_next')}</button>
{:else if step === 3}
	<h2>{$t('dbs.up_confirm', { from: nice(d.current), to: nice(to) })}</h2>
	<label class="ck"><input type="checkbox" bind:checked={dump} /> <span>{$t('dbs.up_dump', { size: $fmt.bytes(d.dump_bytes), free: $fmt.bytes(d.free_bytes) })}</span></label>
	<button class="btn" onclick={() => (step = 2)}>{$t('dbs.up_prev')}</button> <button class="btn primary" disabled={busy} onclick={go}>{$t('dbs.up_go')}</button>
{:else}
	{#if step === 4}<p role="status" aria-busy="true">{$t('dbs.up_running')}</p>
	{:else}<div class="alert {d.result === 'ok' ? 'ok' : 'error'}" role="status">{#if d.result === 'ok'}<CircleCheck size={18} />{:else}<CircleX size={18} />{/if}<div>{$t(d.result === 'ok' ? 'dbs.up_ok' : 'dbs.up_failed', { v: d.engine + ' ' + d.version })}</div></div>{/if}
	<pre class="log" bind:this={box}>{d.log}</pre>
{/if}
{:else}<p class="muted">{$t('common.loading')}</p>{/if}

<style>h2 { font-size: 18px; font-weight: 400; margin: 22px 0 8px; } .ct { max-width: 760px; margin-bottom: 20px; } .ck { display: flex; gap: 8px; margin: 0 0 14px; max-width: 860px; } .ck input { margin-top: 3px; flex: none; } .log { max-height: 480px; overflow: auto; background: #1e1e1e; color: #ddd; padding: 12px; border-radius: 4px; font-size: 12.5px; white-space: pre-wrap; overflow-wrap: anywhere; }</style>
