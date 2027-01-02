<script>
	// Page size and numbered pages at the right of a list. tbl: TableState.
	import { t } from '$lib/i18n/index.js';
	let { tbl, sizes = [10, 20, 50, 100, 500] } = $props();
	let n = $derived(Math.min(tbl.pageNo, tbl.pages));
	let nums = $derived.by(() => { const a = Math.max(1, Math.min(n - 1, tbl.pages - 3)); return Array.from({ length: Math.min(4, tbl.pages) }, (_, i) => a + i); });
</script>

<div class="pn"><label><b>{$t('xfer.page_size')}</b> <select value={tbl.size} onchange={(e) => tbl.setSize(Number(e.currentTarget.value))}>{#each sizes as s}<option value={s}>{s}</option>{/each}</select></label>
	<nav aria-label={$t('common.pagination')}><button type="button" disabled={n <= 1} onclick={() => tbl.go(1)} aria-label={$t('common.first_page')}>&lt;&lt;</button><button type="button" disabled={n <= 1} onclick={() => tbl.go(n - 1)} aria-label={$t('common.prev_page')}>&lt;</button>{#each nums as i}<button type="button" aria-current={i === n ? 'page' : undefined} onclick={() => tbl.go(i)}>{i}</button>{/each}<button type="button" disabled={n >= tbl.pages} onclick={() => tbl.go(n + 1)} aria-label={$t('common.next_page')}>&gt;</button><button type="button" disabled={n >= tbl.pages} onclick={() => tbl.go(tbl.pages)} aria-label={$t('common.last_page')}>&gt;&gt;</button></nav></div>

<style>
	.pn { display: flex; align-items: center; gap: 4px; margin-left: auto; font-size: 13.5px; } label { display: flex; align-items: center; gap: 6px; } select { width: auto; min-width: 74px; }
	nav { display: flex; } button { min-height: 34px; padding: 0 12px; margin-left: -1px; background: var(--card); border: 1px solid var(--border); font: inherit; color: var(--link); cursor: pointer; }
	button:disabled { color: var(--muted); cursor: default; } button[aria-current] { background: var(--primary); border-color: var(--primary); color: #fff; } nav :first-child { border-radius: 4px 0 0 4px; } nav :last-child { border-radius: 0 4px 4px 0; }
</style>
