<script>
	// Under a list: rows per page and the page buttons.
	import { t } from '$lib/i18n/index.js';
	let { tbl, sizes = [10, 20, 50, 100, 500] } = $props();
	const id = 'ps-' + Math.random().toString(36).slice(2, 7);
	let n = $derived(Math.min(tbl.pageNo, tbl.pages));
</script>

<nav class="pk" aria-label={$t('common.pagination')}>
	<label for={id}>{$t('common.page_size')}</label><select {id} value={tbl.size} onchange={(e) => tbl.setSize(Number(e.currentTarget.value))}>{#each sizes as s}<option value={s}>{s}</option>{/each}</select>
	<span class="b"><button type="button" disabled={n <= 1} onclick={() => tbl.go(1)} aria-label={$t('common.first_page')}>&lt;&lt;</button><button type="button" disabled={n <= 1} onclick={() => tbl.go(n - 1)} aria-label={$t('common.prev_page')}>&lt;</button>{#if tbl.pages > 1}<i>{n} / {tbl.pages}</i>{/if}<button type="button" disabled={n >= tbl.pages} onclick={() => tbl.go(n + 1)} aria-label={$t('common.next_page')}>&gt;</button><button type="button" disabled={n >= tbl.pages} onclick={() => tbl.go(tbl.pages)} aria-label={$t('common.last_page')}>&gt;&gt;</button></span>
</nav>

<style>
	.pk { display: flex; justify-content: flex-end; align-items: center; gap: 4px; margin: 24px 0; font-size: 14px; }
	select { width: 66px; height: 34px; }
	.b { display: flex; }
	button, i { height: 34px; min-width: 33px; padding: 0 12px; display: grid; place-items: center; background: var(--card); border: 1px solid var(--border); margin-left: -1px; font: inherit; font-size: 13px; color: var(--link); cursor: pointer; }
	button:disabled { color: var(--muted); cursor: default; }
	.b > :first-child { border-radius: 4px 0 0 4px; }
	.b > :last-child { border-radius: 0 4px 4px 0; }
</style>
