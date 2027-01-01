<script>
	// Mailbox Conversion in three steps: format, accounts, review. The work is a background job.
	import { Inbox } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { waitJob } from '$lib/jobs.js';
	import { t } from '$lib/i18n/index.js';
	import { norm } from '$lib/search.js';
	import { showErr } from '$lib/util.js';
	import { TableState } from '$lib/table.svelte.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import ListBar from '$lib/components/ListBar.svelte';
	import SortTh from '$lib/components/SortTh.svelte';
	let all = $state(null), step = $state(0), format = $state(''), on = $state([]), q = $state(''), keep = $state(false), busy = $state(false), res = $state(null), gone = false;
	$effect(() => () => (gone = true));
	const load = () => api.get('/admin/mailbox-conversion').then((r) => (all = r.accounts.map((a) => ({ ...a, format: a.mdbox ? (a.maildir ? 'mixed' : 'mdbox') : 'maildir' })))).catch(showErr);
	load();
	const steps = ['format', 'accounts', 'review'], formats = ['mdbox', 'maildir'];
	const uses = (f) => (all ?? []).filter((a) => a.format === f || a[f] > 0).length;
	const tbl = new TableState(() => (all ?? []).filter((a) => !q || norm(a.username + ' ' + a.domain).includes(norm(q))), { key: 'username', dir: 1, size: 10 });
	let every = $derived(tbl.page.length > 0 && tbl.page.every((a) => on.includes(a.id)));
	function tick(v) { const ids = tbl.page.map((a) => a.id); on = v ? [...new Set([...on, ...ids])] : on.filter((i) => !ids.includes(i)); }
	let ready = $derived(step === 0 ? !!format : on.length > 0);
	async function run() {
		busy = true; res = null;
		try {
			const j = await waitJob((await api.post('/admin/mailbox-conversion', { users: on, format, delete_old: !keep })).job_id, { alive: () => !gone });
			if (j?.status === 'succeeded') res = j.result.boxes; else if (j) showErr({ code: 'action_failed', message: j.error });
			await load();
		} catch (e) { showErr(e); }
		busy = false;
	}
	function again() { step = 0; format = ''; on = []; res = null; keep = false; }
</script>

<PageHead title={$t('tools.mailbox_conversion')} icon={Inbox} />
<div class="callout info">{$t('mcv.text')}</div>
<section class="wz">
	<ol>{#each steps as s, i}<li class:done={i <= step} aria-current={i === step ? 'step' : undefined}>{$t('mcv.' + s)}</li>{/each}</ol>
	<div class="in">
		{#if step === 0}
			<div class="two">{#each formats as f}
				<label class="op"><span class="h"><input type="radio" bind:group={format} value={f} /> {$t('mcv.to', { format: f })}</span>
					<ul><li>{#if all}{$t(uses(f) ? 'mcv.uses' : 'mcv.uses_none', { n: uses(f) })}{:else}{$t('common.loading')}{/if}</li>{#each [1, 2, 3] as n}<li>{$t('mcv.' + f + n)}</li>{/each}</ul></label>{/each}</div>
		{:else if step === 1}
			<ListBar {tbl} bind:search={q} label={$t('common.search')} />
			<table class="lt"><thead><tr><th class="c"><input type="checkbox" checked={every} onchange={(e) => tick(e.currentTarget.checked)} aria-label={$t('fn.select_all')} /></th><SortTh {tbl} key="username" label={$t('acc.username')} /><SortTh {tbl} key="domain" label={$t('acc.domain')} /><SortTh {tbl} key="format" label={$t('mcv.current')} /></tr></thead><tbody>
				{#each tbl.page as a (a.id)}<tr><td class="c"><input type="checkbox" bind:group={on} value={a.id} aria-label={a.username} /></td><td>{a.username}</td><td>{a.domain}</td><td>{a.format === 'mixed' ? $t('mcv.mixed', { a: a.maildir, b: a.mdbox }) : a.format}</td></tr>
				{:else}<tr><td colspan="4" class="empty">{$t(all ? 'sys.none' : 'common.loading')}</td></tr>{/each}</tbody></table>
		{:else if res}
			{@const bad = res.filter((b) => b.error).length}
			<div class="callout" class:good={!bad} role="status">{$t(bad ? 'mcv.failed' : res.length ? 'mcv.ok' : 'mcv.nobox', { n: res.length - bad, bad })}</div>
			{#if res.length}<table class="lt"><thead><tr><th><b>{$t('mad.account')}</b></th><th><b>{$t('mcv.mailbox')}</b></th><th><b>{$t('mcv.result')}</b></th></tr></thead><tbody>
				{#each res as b (b.email)}<tr class:warn={b.error}><td>{b.account}</td><td>{b.email}</td><td>{b.error || $t('mcv.s_' + b.state, { format })}</td></tr>{/each}</tbody></table>{/if}
		{:else}
			<h2>{$t(on.length === 1 ? 'mcv.sel_one' : 'mcv.sel', { n: on.length, format })}</h2>
			<label class="k"><input type="checkbox" bind:checked={keep} disabled={busy} /> {$t('mcv.keep')}</label><p class="muted kh">{$t('mcv.keep_hint')}</p>
			{#if busy}<p role="status">{$t('mcv.busy')}</p>{/if}
		{/if}
	</div>
	<div class="ft">
		{#if step && !res}<button class="btn primary" disabled={busy} onclick={() => step--}>← {$t('mcv.prev')}</button>{/if}
		{#if res}<button class="btn primary" onclick={again}>{$t('mcv.again')}</button>
		{:else if step < 2}<button class="btn primary r" disabled={!ready} onclick={() => step++}>{$t('mcv.next')} →</button>
		{:else}<button class="btn primary r" disabled={busy} aria-busy={busy} onclick={run}>{$t('mcv.go')}</button>{/if}
	</div>
</section>

<style>
	.wz { border: 1px solid var(--border); background: var(--card); margin-top: 24px; }
	ol { display: flex; flex-wrap: wrap; gap: 20px; margin: 0; padding: 12px 20px 0; list-style: none; background: var(--card-2); border-bottom: 1px solid var(--border); }
	ol li { padding: 4px 4px 12px; margin-bottom: 12px; font-size: 13.5px; color: var(--muted); border-bottom: 2px solid transparent; } ol li.done { color: var(--text); border-bottom-color: var(--link); } ol li[aria-current] { font-weight: 700; border-bottom-style: dashed; }
	.in { padding: 24px 12px; } .two { display: grid; grid-template-columns: repeat(auto-fit, minmax(300px, 1fr)); gap: 34px; padding: 0 12px; }
	.op { border: 1px solid var(--border); border-radius: 2px; cursor: pointer; } .op .h { display: block; padding: 9px 12px; font-size: 14px; font-weight: 700; background: var(--card-2); border-bottom: 1px solid var(--border); } .op ul { margin: 18px 0; padding-left: 42px; font-size: 13px; line-height: 1.6; }
	h2 { font-size: 16px; font-weight: 400; margin: 14px 0 16px; } .k { font-size: 13.5px; } .kh { margin: 4px 0 0 20px; max-width: 420px; font-size: 12.5px; } .c { width: 40px; text-align: center; }
	.ft { display: flex; padding: 12px; background: var(--card-2); border-top: 1px solid var(--border); } .r { margin-left: auto; }
</style>
