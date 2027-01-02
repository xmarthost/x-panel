<script>
	// Tabs over a page: items [[id, label, count?], ...]
	let { items, value = $bindable(), label = '', onpick } = $props();
</script>

<div class="tb" role="tablist" aria-label={label}>{#each items as [id, text, n] (id)}<button type="button" role="tab" aria-selected={value === id} onclick={() => { value = id; onpick?.(id); }}>{text}{#if n !== undefined}<span class="n">{n}</span>{/if}</button>{/each}</div>

<style>
	.tb { display: flex; flex-wrap: wrap; border-bottom: 1px solid #ddd; margin: 14px 0 18px; }
	button { font: inherit; font-size: 14px; line-height: 18px; padding: 10px 15px; margin-bottom: -1px; border: 1px solid transparent; border-radius: 4px 4px 0 0; background: none; color: var(--link); cursor: pointer; }
	.n { background: #777; color: #fff; font-size: 11px; font-weight: 700; line-height: 1; padding: 3px 7px; border-radius: 10px; margin-left: 6px; }
	button:hover { background: var(--card-2); } button[aria-selected='true'] { background: var(--card); border-color: #ddd #ddd transparent; color: var(--text); cursor: default; }
</style>
