<script>
	// Start and end of a report, in the time zone of the browser. onrun(from, to) gets seconds.
	import { t } from '$lib/i18n/index.js';
	let { title, days = 1, busy = false, note = '', onrun } = $props();
	const local = (d) => new Date(d - d.getTimezoneOffset() * 60000).toISOString().slice(0, 16);
	// svelte-ignore state_referenced_locally
	let a = $state(local(new Date(Date.now() - days * 86400000))), b = $state(local(new Date(Date.now() + 60000)));
	const run = (e) => { e?.preventDefault(); onrun(Math.floor(new Date(a) / 1000), Math.floor(new Date(b) / 1000)); };
</script>

<form class="tr" onsubmit={run}><h2>{title}</h2>
	<div class="in"><label>{$t('mad.start')}<input type="datetime-local" required bind:value={a} /></label><label>{$t('mad.end')}<input type="datetime-local" required min={a} bind:value={b} /></label></div>
	<div class="ft"><i>{note}</i><button class="btn primary" disabled={busy} aria-busy={busy}>{$t('mad.run')}</button></div></form>

<style>
	.tr { max-width: 560px; border: 1px solid var(--border); background: var(--card-2); padding: 0 6px 6px; margin: 0 0 24px; } h2 { font-size: 15px; margin: 0; padding: 8px 4px; }
	.in { display: grid; grid-template-columns: 1fr 1fr; gap: 24px; background: var(--card); padding: 18px 24px; } label { font-weight: 700; font-size: 13px; margin: 0; } input { margin-top: 5px; }
	.ft { display: flex; justify-content: space-between; align-items: center; gap: 12px; padding: 8px 2px 2px; font-size: 13px; }
	@media (max-width: 560px) { .in { grid-template-columns: minmax(0, 1fr); } }
</style>
