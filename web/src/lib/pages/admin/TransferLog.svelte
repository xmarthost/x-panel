<script>
	// Log of the transfer or the restore of one item of a session.
	import { ArrowRightLeft, TriangleAlert, CircleX } from '@lucide/svelte';
	import { onDestroy } from 'svelte';
	import { page } from '$app/state';
	import { api } from '$lib/api.js';
	import { u } from '$lib/nav.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	const q = page.url.searchParams, id = q.get('session') ?? '', item = q.get('item') ?? '', phase = q.get('phase') === 'transfer' ? 'transfer' : 'restore';
	let d = $state(null), lines = $state([]), gone = $state(false), timer, over = false;
	async function load() {
		try {
			for (let more = true; more && !over;) {
				const r = await api.get(`/admin/xfer/sessions/${id}/log?item=${item}&phase=${phase}&after=${lines.at(-1)?.id ?? 0}`);
				if (r.lines.length) lines = [...lines, ...r.lines];
				d = r.item; more = r.lines.length >= 5000;
			}
		} catch (e) { if (e.status === 404) gone = true; else if (!d) showErr(e); return; }
		if (!over && ['running', 'pending'].includes(d[phase])) timer = setTimeout(load, 1500);
	}
	load();
	onDestroy(() => { over = true; clearTimeout(timer); });
	let bad = $derived(lines.filter((l) => l.level === 'warn' || l.level === 'error'));
	// what the other server said is one grey block
	let blocks = $derived.by(() => { const o = []; for (const l of lines) { const r = l.level === 'remote'; if (o.at(-1)?.r !== r) o.push({ r, id: l.id, l: [] }); o.at(-1).l.push(l); } return o; });
</script>

<PageHead title={$t('xfer.session_title')} icon={ArrowRightLeft} />
{#if gone}<div class="callout">{$t('xfer.session_gone')} <a href={u('/transfer')}>{$t('xfer.new_session')}</a></div>
{:else if !d}<p class="muted">{$t('common.loading')}</p>
{:else}
{#each bad as l (l.id)}<div class="bad {l.level}">{#if l.level === 'error'}<CircleX size={15} />{:else}<TriangleAlert size={15} />{/if}<span>{$t(l.level === 'error' ? 'xfer.error' : 'xfer.warning')}: {l.text}</span></div>{/each}
<div class="log" role="log">{#each blocks as b (b.id)}<div class:remote={b.r}>{#each b.l as l (l.id)}<div class={l.level} style:padding-left="{l.indent * 14}px">{l.text}</div>{/each}</div>{:else}{$t('xfer.is_' + d[phase])}{/each}</div>
<p><a class="btn primary" href={u('/transfer-session?session=' + id)}>{$t('xfer.to_summary')}</a></p>
{/if}

<style>
	.bad { display: flex; gap: 8px; align-items: center; font-family: var(--mono, monospace); font-size: 13px; padding: 5px 10px; overflow-wrap: anywhere; } .bad :global(svg) { flex: none; color: #d09000; } .bad.error :global(svg) { color: #c9302c; }
	.log { border: 1px solid var(--border); background: var(--card-2); padding: 12px 14px; margin: 8px 0 16px; font-size: 13px; line-height: 18px; overflow-wrap: anywhere; } .remote { background: #ccc; color: #333; white-space: pre-wrap; } :global(:root[data-theme='dark']) .remote { background: #333a45; color: #ddd; }
	.head { font-weight: 800; font-size: 13.5px; } .ok { font-weight: 700; } .warn { color: #8a6d00; } .error { color: #d40000; font-weight: 700; } :global(:root[data-theme='dark']) .warn { color: #e0b84a; } :global(:root[data-theme='dark']) .error { color: #ff7b72; }
</style>
