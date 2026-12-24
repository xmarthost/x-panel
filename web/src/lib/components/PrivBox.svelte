<script>
	// Every privilege, by group, with a check box for the whole group.
	import { TriangleAlert } from '@lucide/svelte';
	import { t } from '$lib/i18n/index.js';
	let { all, value = $bindable([]) } = $props();
	const DARE = { all: 'all', 'edit-account': 'edit', 'limit-bandwidth': 'over', quota: 'over', 'demo-setup': 'demo', 'rearrange-accts': 'any', clustering: 'any', 'create-dns': 'any', 'kill-dns': 'any', restart: 'any' };
	let groups = $derived.by(() => {
		const m = new Map();
		for (const p of all) m.set(p.group, [...(m.get(p.group) ?? []), p]);
		return [...m];
	});
	const has = (ps) => ps.every((p) => value.includes(p.code));
	const setGroup = (ps, on) => (value = on ? [...new Set([...value, ...ps.map((p) => p.code)])] : value.filter((c) => !ps.some((p) => p.code === c)));
</script>

<div class="box">
	{#each groups as [g, ps]}
		<fieldset><legend><label class="ck i"><input type="checkbox" checked={has(ps)} indeterminate={!has(ps) && ps.some((p) => value.includes(p.code))} onchange={(e) => setGroup(ps, e.currentTarget.checked)} /> <b>{$t('priv.g_' + g)}</b></label><span class="lv {ps[0].level}">{$t('priv.l_' + ps[0].level)}</span></legend>
			{#if g === 'initial'}<p class="dare soft"><TriangleAlert size={14} /> {$t('priv.w_initial')}</p>{/if}
			{#each ps as p}<label class="ck it"><input type="checkbox" bind:group={value} value={p.code} /> <span>{$t('priv.' + p.code)} <code>{p.code}</code>{#if DARE[p.code]}<br /><span class="dare"><TriangleAlert size={14} /> {$t('priv.w_' + DARE[p.code])}</span>{/if}</span></label>{/each}
		</fieldset>
	{/each}
</div>

<style>
	.ck { display: flex; gap: 8px; align-items: flex-start; margin: 0 0 9px; font-size: 14px; }
	.ck.i { display: inline-flex; margin: 0; }
	.ck input { margin-top: 2px; }
	.box { background: var(--card); border: 1px solid #ddd; border-radius: 4px; padding: 15px; max-width: 670px; margin-bottom: 16px; }
	:global(:root[data-theme='dark']) .box { border-color: var(--border); }
	fieldset { border: 0; padding: 0; margin: 0 0 18px; }
	legend { display: flex; width: 100%; justify-content: space-between; align-items: center; padding: 0 0 6px; margin-bottom: 8px; border-bottom: 1px solid var(--border); font-size: 14px; }
	.it { margin-left: 22px; }
	.it code { font-size: 12px; color: var(--muted); }
	.lv { font-size: 12px; font-weight: 600; padding: 2px 8px; border-radius: 3px; color: #fff; background: #6b6b6b; }
	.lv.standard { background: #3c763d; } .lv.package { background: #1f6f93; } .lv.global { background: #8a5a00; } .lv.super { background: #a94442; } .lv.root { background: #7a1f1d; }
	.dare { display: inline-flex; gap: 5px; align-items: center; font-size: 13px; color: var(--red-text); }
	.dare.soft { color: var(--amber-text); margin: 0 0 8px; }
</style>
