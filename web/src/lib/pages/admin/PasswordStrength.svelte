<script>
	import { KeyRound } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok } from '$lib/util.js';
	import ClusterCopy from '$lib/components/ClusterCopy.svelte';
	import PageHead from '$lib/components/PageHead.svelte';
	let d = $state(null), busy = $state(false);
	const take = (r) => { d = { def: r.default, rows: r.order.map((k) => ({ k, own: r.kinds[k] != null, n: r.kinds[k] ?? 0 })) }; };
	api.get('/admin/password-strength').then(take).catch(showErr);
	async function save(e) {
		e.preventDefault(); busy = true;
		try { take(await api.put('/admin/password-strength', { default: d.def, kinds: Object.fromEntries(d.rows.map((r) => [r.k, r.own ? r.n : null])) })); ok('common.saved'); } catch (err) { showErr(err); }
		busy = false;
	}
</script>

<PageHead title={$t('tools.password_strength')} icon={KeyRound} />
{#if d}<form onsubmit={save}>
	<div class="def"><div><label for="ps-d"><b>{$t('spol.default')}</b></label> <input type="range" min="0" max="100" step="5" bind:value={d.def} aria-label={$t('spol.default')} /> <input id="ps-d" class="n" type="number" min="0" max="100" required bind:value={d.def} /></div>
		<p>{$t('spol.default_help')}</p></div>
	<div class="rows">{#each d.rows as r (r.k)}<div role="group" aria-label={$t('spol.k_' + r.k)}>
		<span>{$t('spol.k_' + r.k)}</span>
		<label><input type="radio" name={r.k} checked={!r.own} onchange={() => (r.own = false)} /> {$t('spol.use_default')}</label>
		<input type="radio" name={r.k} checked={r.own} onchange={() => (r.own = true)} aria-label={$t('spol.own')} />
		<input type="range" min="0" max="100" step="5" bind:value={r.n} oninput={() => (r.own = true)} aria-label={$t('spol.own')} />
		<input class="n" type="number" min="0" max="100" required bind:value={r.n} oninput={() => (r.own = true)} aria-label={$t('spol.own')} />
	</div>{/each}</div>
	<p class="b"><button class="btn primary" disabled={busy} aria-busy={busy}>{$t('common.save')}</button></p>
</form><ClusterCopy group="strength" />{:else}<p class="muted">{$t('common.loading')}</p>{/if}

<style>
	form { max-width: 632px; margin: 32px 0 0 28px; font-size: 13px; }
	.def { background: var(--card-2, #eee); padding: 8px 5px; margin-bottom: 18px; } .def > div { display: flex; align-items: center; gap: 14px; } .def p { margin: 10px 0 4px; }
	.rows > div { display: grid; grid-template-columns: 280px 76px 16px 164px 48px; align-items: center; gap: 0 6px; padding: 0 5px; min-height: 23px; }
	.rows > div:nth-child(even) { background: var(--card-2, #eee); }
	label { margin: 0; font-weight: 400; } input { width: auto; min-height: 0; margin: 0; } input[type='range'] { width: 164px; padding: 0; border: 0; background: none; } .n { width: 48px; height: 20px; padding: 0 4px; border-radius: 0; }
	.b { text-align: center; margin-top: 30px; } .b button { min-width: 90px; }
	@media (max-width: 760px) { form { margin-left: 0; } .rows > div { grid-template-columns: 1fr 1fr; padding: 8px 5px; } .rows span { grid-column: 1 / -1; } .def > div { flex-wrap: wrap; } }
</style>
