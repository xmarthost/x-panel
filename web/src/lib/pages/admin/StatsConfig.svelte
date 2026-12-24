<script>
	// Statistics programs: state, who may choose them, and when they run.
	import { ChartLine } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { waitJob } from '$lib/jobs.js';
	import { showErr, ok } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	const NAMES = { awstats: 'Awstats', webalizer: 'Webalizer' };
	let d = $state(null), c = $state(null), late = $state(false), who = $state(0), shown = $state(null), run = $state(0), busy = $state(''), q = $state('');
	const take = (r) => { d = r; c = r.config; };
	const load = () => api.get('/admin/stats-config').then(take).catch(showErr);
	load();
	const when = (n) => (n ? $fmt.date(n) : $t('stc.never'));
	const toggle = (list, v) => (list.includes(v) ? list.filter((x) => x !== v) : [...list, v]);
	async function save(what) {
		busy = what;
		try { take(await api.put('/admin/stats-config', { ...c, hours: Number(c.hours), bandwidth_minutes: Number(c.bandwidth_minutes) })); ok('common.saved'); } catch (e) { showErr(e); }
		busy = '';
	}
	async function process() {
		busy = 'run';
		try { const j = await waitJob((await api.post('/admin/stats-config/run/' + run)).job_id); if (j?.status === 'succeeded') ok('stc.processed'); else showErr({ code: j?.error || 'job_failed' }); await load(); } catch (e) { showErr(e); }
		busy = '';
	}
</script>

{#snippet btn(id)}<button class="btn primary" disabled={!!busy} aria-busy={busy === id}>{$t('common.save')}</button>{/snippet}

<PageHead title={$t('tools.stats_config')} icon={ChartLine} />
{#if d}<div class="c">
	<h2>{$t('stc.summary')}</h2>
	<p>{$t(d.behind ? 'stc.behind' : 'stc.keeping_up', { n: d.behind })}</p>
	<button type="button" class="btn sm" aria-expanded={late} onclick={() => (late = !late)}>{$t('stc.show_behind')}</button>
	{#if late}<table class="lt"><thead><tr><th>{$t('bka.user_col')}</th><th>{$t('acc.domain')}</th><th>{$t('stc.updated')}</th></tr></thead><tbody>
		{#each d.accounts.filter((a) => a.behind) as a (a.id)}<tr><td>{a.username}</td><td>{a.domain}</td><td>{when(a.updated)}</td></tr>{:else}<tr><td colspan="3" class="empty">{$t('stc.none_behind')}</td></tr>{/each}</tbody></table>{/if}

	<h3>{$t('stc.of_user')}</h3>
	<form class="line" onsubmit={(e) => { e.preventDefault(); shown = d.accounts.find((a) => a.id === Number(who)); }}>
		<select bind:value={who} aria-label={$t('stc.of_user')}>{#each d.accounts as a}<option value={a.id}>{a.username} ({a.domain})</option>{/each}</select><button class="btn" disabled={!who}>{$t('stc.go')}</button></form>
	{#if shown}<p>{$t('stc.user_state', { user: shown.username, x: when(shown.updated) })}</p>{/if}
	<h3>{$t('stc.process')}</h3>
	<form class="line" onsubmit={(e) => { e.preventDefault(); process(); }}>
		<select bind:value={run} aria-label={$t('stc.process')}>{#each d.accounts as a}<option value={a.id}>{a.username} ({a.domain})</option>{/each}</select><button class="btn" disabled={!run || !!busy} aria-busy={busy === 'run'}>{$t('stc.go')}</button></form>

	<h2>{$t('stc.generators')}</h2>
	<form onsubmit={(e) => { e.preventDefault(); save('gen'); }}>
		<table class="lt"><thead><tr><th>{$t('stc.generator')}</th><th>{$t('stc.available')}</th><th>{$t('stc.default')}</th></tr></thead><tbody>
			{#each Object.keys(c.available) as p}<tr><td>{NAMES[p]}</td>
				<td><input type="checkbox" bind:checked={c.available[p]} aria-label={NAMES[p] + ' ' + $t('stc.available')} /></td>
				<td><input type="checkbox" bind:checked={c.default[p]} disabled={!c.available[p]} aria-label={NAMES[p] + ' ' + $t('stc.default')} /></td></tr>{/each}</tbody></table>
		{@render btn('gen')}
	</form>

	<h2>{$t('stc.permissions')}</h2>
	<form onsubmit={(e) => { e.preventDefault(); save('perm'); }}>
		<label class="ck"><input type="checkbox" bind:checked={c.all_users} /> {$t('stc.all_users')}</label>
		{#if !c.all_users}<p>{$t('stc.choose_users')}</p><input type="search" bind:value={q} placeholder={$t('common.search')} aria-label={$t('common.search')} />
			<div class="us">{#each d.accounts.filter((a) => (a.username + ' ' + a.domain).toLowerCase().includes(q.toLowerCase())) as a (a.id)}<label class="ck"><input type="checkbox" checked={c.users.includes(a.id)} onchange={() => (c.users = toggle(c.users, a.id))} /> {a.username} ({a.domain})</label>{/each}</div>{/if}
		{@render btn('perm')}
	</form>

	<h2>{$t('stc.schedule')}</h2>
	<form onsubmit={(e) => { e.preventDefault(); save('sched'); }}>
		<label class="line">{$t('stc.every')} <input type="number" min="1" max="720" required bind:value={c.hours} /> {$t('stc.hours')}</label>
		<label class="line">{$t('stc.bw_every')} <input type="number" min="5" max="1440" required bind:value={c.bandwidth_minutes} /> {$t('stc.minutes')}</label>
		<h3>{$t('stc.quiet')}</h3><p>{$t('stc.quiet_h')}</p>
		<div class="hs">{#each Array(24) as _, h}<label class="ck"><input type="checkbox" checked={c.quiet.includes(h)} onchange={() => (c.quiet = toggle(c.quiet, h))} /> {String(h).padStart(2, '0')}:00</label>{/each}</div>
		{@render btn('sched')}
	</form>
</div>{/if}

<style>
	.c { font-size: 13.5px; max-width: 900px; } h2 { font-size: 17px; margin: 28px 0 10px; } h2:first-child { margin-top: 0; } h3 { font-size: 14px; margin: 18px 0 8px; }
	.line { display: flex; gap: 8px; align-items: center; margin-bottom: 10px; } .line select { width: 340px; } .line input { width: 90px; }
	.lt { margin: 10px 0 14px; } .ck { display: flex; gap: 8px; align-items: center; margin-bottom: 6px; }
	.us { max-height: 260px; overflow: auto; border: 1px solid var(--border); padding: 10px; margin: 8px 0 14px; } input[type='search'] { width: 340px; }
	.hs { display: grid; grid-template-columns: repeat(6, 90px); margin-bottom: 12px; }
</style>
