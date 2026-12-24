<script>
	// View Relayers and View Sent Summary: the same log, two tables.
	import { Mail } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr } from '$lib/util.js';
	import { norm } from '$lib/search.js';
	import { TableState } from '$lib/table.svelte.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import TimeRange from '$lib/components/TimeRange.svelte';
	import SortTh from '$lib/components/SortTh.svelte';
	import Pager from '$lib/components/Pager.svelte';
	let { params } = $props();
	const relay = $derived(params.view === 'relayers');
	let rows = $state(null), busy = $state(false), q = $state('');
	const COLS = $derived(relay ? ['account', 'domain', 'out_ok', 'out_bytes'] : ['domain', 'account', 'ok', 'deferred', 'failed', 'bad', 'messages', 'bytes']);
	const list = $derived((rows ?? []).filter((r) => (!relay || r.out_ok) && norm(r.account + ' ' + r.domain).includes(norm(q))));
	// svelte-ignore state_referenced_locally
	const tbl = new TableState(() => list, { key: relay ? 'out_ok' : 'bad', dir: -1, size: 50 });
	async function run(from, to) {
		busy = true;
		try { rows = (await api.get(`/admin/mail-stats?from=${from}&to=${to}`)).sent.map((r) => ({ ...r, bad: r.deferred + r.failed })); } catch (e) { showErr(e); }
		busy = false;
	}
	const cell = (r, k) => (k.endsWith('bytes') ? $fmt.bytes(r[k]) : r[k]);
</script>

<PageHead title={$t(relay ? 'tools.mail_relayers' : 'tools.mail_sent')} icon={Mail} />
<p>{$t(relay ? 'mad.relay_text' : 'mad.sent_text')}</p>
<TimeRange title={$t(relay ? 'tools.mail_relayers' : 'tools.mail_sent')} {busy} note={$t('mad.kept')} onrun={run} />
{#if rows}<p class="n">{$t('mad.matches', { n: list.length })}</p>
	<input class="q" type="search" bind:value={q} placeholder={$t('common.search')} aria-label={$t('common.search')} />
	<table class="lt"><thead><tr>{#each COLS as k (k)}<SortTh {tbl} key={k} label={$t('mad.c_' + k)} />{/each}</tr></thead><tbody>
		{#each tbl.page as r}<tr>{#each COLS as k}<td class:num={k !== 'account' && k !== 'domain'}>{cell(r, k)}</td>{/each}</tr>{:else}<tr><td colspan={COLS.length} class="empty">{$t('mad.none')}</td></tr>{/each}</tbody></table>
	<Pager {tbl} />{/if}
<style>p { font-size: 14px; } .n { font-size: 13px; } .q { width: 240px; margin-bottom: 10px; } .num { text-align: right; } .lt { max-width: 980px; } td { white-space: nowrap; }</style>
