<script>
	// Above a list: search at the left, page buttons and the settings menu (rows per page, reload) at the right.
	import { Search, Settings, ChevronDown } from '@lucide/svelte';
	import { t } from '$lib/i18n/index.js';
	// tbl: TableState, or anything with pageNo, pages, from, to, total, size, go(), setSize()
	let { tbl, search = $bindable(''), onsearch = null, onreload = null, sizes = [10, 20, 50, 100], label = '', children, left, right } = $props();
	let open = $state(false);
	let n = $derived(Math.min(tbl.pageNo, tbl.pages));
</script>

<svelte:window onclick={() => (open = false)} onkeydown={(e) => e.key === 'Escape' && (open = false)} />
<div class="lb">
	<div class="l"><form class="ig s" role="search" onsubmit={(e) => { e.preventDefault(); onsearch?.(); }}><input type="search" bind:value={search} placeholder={$t('common.search')} aria-label={label || $t('common.search')} /><button aria-label={$t('common.search')}><Search size={15} /></button></form>{@render children?.()}{#if left}<div class="b">{@render left()}</div>{/if}</div>
	<div class="r">
		<nav aria-label={$t('common.pagination')}>
			<button type="button" disabled={n <= 1} onclick={() => tbl.go(1)} aria-label={$t('common.first_page')}>&lt;&lt;</button><button type="button" disabled={n <= 1} onclick={() => tbl.go(n - 1)} aria-label={$t('common.prev_page')}>&lt;</button><label class="p"><span>{$t('common.page_of', { n, total: tbl.pages })} <ChevronDown size={11} /></span><select value={n} onchange={(e) => tbl.go(Number(e.currentTarget.value))} aria-label={$t('common.pagination')}>{#each Array.from({ length: tbl.pages }, (_, i) => i + 1) as i}<option value={i}>{i}</option>{/each}</select></label><button type="button" disabled={n >= tbl.pages} onclick={() => tbl.go(n + 1)} aria-label={$t('common.next_page')}>&gt;</button><button type="button" disabled={n >= tbl.pages} onclick={() => tbl.go(tbl.pages)} aria-label={$t('common.last_page')}>&gt;&gt;</button>
		</nav>
		<div class="c">{$t('common.range', { from: tbl.from, to: tbl.to, total: tbl.total })}</div>
		<div class="g">{@render right?.()}<button type="button" class="gear" aria-haspopup="true" aria-expanded={open} aria-label={$t('common.list_settings')} onclick={(e) => { e.stopPropagation(); open = !open; }}><Settings size={14} /><ChevronDown size={11} /></button>
			{#if open}<div class="m" role="group" aria-label={$t('common.list_settings')}>
				<b>{$t('common.per_page')}</b>
				{#each sizes as s}<button type="button" aria-pressed={tbl.size === s} onclick={() => tbl.setSize(s)}>{s}</button>{/each}
				{#if onreload}<button type="button" class="w" onclick={onreload}>{$t('common.refresh')}</button>{/if}
			</div>{/if}
		</div>
	</div>
</div>

<style>
	.lb { display: flex; justify-content: space-between; align-items: flex-start; gap: 16px; margin-bottom: 10px; flex-wrap: wrap; }
	.s { width: 463px; max-width: 100%; }
	.r { display: grid; justify-items: end; gap: 5px; margin-left: auto; }
	nav { display: flex; }
	nav button, .p { min-height: 34px; padding: 0 12px; background: var(--card); border: 1px solid var(--border); margin-left: -1px; font: inherit; font-size: 13.5px; color: var(--link); cursor: pointer; }
	nav button:disabled { color: var(--muted); cursor: default; }
	nav > :first-child { border-radius: 4px 0 0 4px; }
	nav > :last-child { border-radius: 0 4px 4px 0; }
	.p { position: relative; display: inline-flex; align-items: center; color: var(--muted); }
	.p select { position: absolute; inset: 0; opacity: 0; cursor: pointer; }
	.p:focus-within { outline: 2px solid var(--primary); }
	.c { font-size: 12.5px; }
	.l { max-width: 100%; }
	.b { display: flex; align-items: center; margin-top: 14px; }
	.g { position: relative; margin-top: 4px; display: flex; gap: 5px; }
	.gear { display: inline-flex; align-items: center; gap: 2px; height: 30px; padding: 0 9px; background: #eee; border: 1px solid #ccc; border-radius: 3px; color: var(--text); cursor: pointer; }
	:global(:root[data-theme='dark']) .gear { background: var(--card-2); border-color: var(--border-strong); }
	.m { position: absolute; right: 0; top: 34px; z-index: 10; min-width: 190px; padding: 10px; background: var(--card); border: 1px solid var(--border-strong); border-radius: 4px; box-shadow: var(--shadow-lg); display: flex; flex-wrap: wrap; gap: 6px; font-size: 13px; }
	.m b { width: 100%; }
	.m button { padding: 4px 9px; border: 1px solid var(--border-strong); border-radius: 3px; background: var(--card); font: inherit; color: var(--text); cursor: pointer; }
	.m button[aria-pressed='true'] { background: var(--primary); color: #fff; }
	.m .w { width: 100%; }
</style>
