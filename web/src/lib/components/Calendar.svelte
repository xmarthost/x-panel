<script>
	// A month; only the days in `days` (YYYY-MM-DD, local time) can be chosen.
	import { ChevronLeft, ChevronRight } from '@lucide/svelte';
	import { t } from '$lib/i18n/index.js';
	let { days = [], value = $bindable(''), onmonth = null } = $props();
	const iso = (d) => d.getFullYear() + '-' + String(d.getMonth() + 1).padStart(2, '0') + '-' + String(d.getDate()).padStart(2, '0');
	let first = $state.raw(new Date(new Date().getFullYear(), new Date().getMonth(), 1));
	const lang = document.documentElement.lang || 'en';
	const names = Array.from({ length: 7 }, (_, i) => new Date(2023, 0, 1 + i).toLocaleDateString(lang, { weekday: 'short' }).slice(0, 2));
	const cells = $derived(Array.from({ length: 42 }, (_, i) => new Date(first.getFullYear(), first.getMonth(), 1 - first.getDay() + i)));
	function go(n) { first = new Date(first.getFullYear(), first.getMonth() + n, 1); onmonth?.(first); }
</script>

<div class="cal">
	<div class="h"><button type="button" onclick={() => go(-1)} aria-label={$t('bka.prev_month')}><ChevronLeft size={14} /></button><b aria-live="polite">{first.toLocaleDateString(lang, { month: 'long', year: 'numeric' })}</b><button type="button" onclick={() => go(1)} aria-label={$t('bka.next_month')}><ChevronRight size={14} /></button></div>
	<div class="g">{#each names as n}<b>{n}</b>{/each}{#each cells as d (iso(d))}<button type="button" class:out={d.getMonth() !== first.getMonth()} aria-pressed={value === iso(d)} aria-label={d.toLocaleDateString(lang)} disabled={!days.includes(iso(d))} onclick={() => (value = iso(d))}>{d.getDate()}</button>{/each}</div>
</div>

<style>
	.cal { width: 205px; background: var(--card-2); border: 1px solid var(--border-strong); padding: 5px; font-size: 12px; }
	.h { display: flex; justify-content: space-between; align-items: center; margin-bottom: 6px; } .h button { display: grid; place-items: center; width: 22px; height: 18px; padding: 0; background: var(--card); border: 1px solid var(--border-strong); border-radius: 3px; color: var(--text); cursor: pointer; }
	.g { display: grid; grid-template-columns: repeat(7, 1fr); text-align: center; } .g b { padding: 4px 0; }
	.g button { height: 25px; padding: 0; border: 1px solid var(--border); margin: 0 -1px -1px 0; background: var(--card); font: inherit; font-weight: 700; color: var(--link); cursor: pointer; }
	.g button:disabled { font-weight: 400; color: var(--muted); opacity: .6; cursor: default; } .g .out { background: var(--border); }
	.g button:not(:disabled):hover { background: var(--card-2); } .g button[aria-pressed='true'] { background: var(--primary); color: #fff; opacity: 1; }
</style>
