<script>
	// Email Disk Usage: every folder of one mailbox, and a way to clear it.
	import { PieChart, Search, Trash2, Wrench } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, ok, ask, qs } from '$lib/util.js';
	import { TableState } from '$lib/table.svelte.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import SortTh from '$lib/components/SortTh.svelte';

	let names = $state([]), sys = $state(''), who = $state(''), folders = $state(null), search = $state('');
	let open = $state(''), what = $state('older'), days = $state(365), mb = $state(5), busy = $state(false);
	const NAMES = ['INBOX', 'Junk', 'Sent', 'Drafts', 'Trash', 'Archive'];
	const label = (n) => (NAMES.includes(n) ? $t('edu.f_' + n.toLowerCase()) : n);
	const tbl = new TableState(() => (folders ?? []).filter((f) => label(f.name).toLowerCase().includes(search.trim().toLowerCase())), { key: 'bytes', dir: -1, size: 100, get: { name: (f) => label(f.name) } });

	async function load() { folders = null; open = ''; try { folders = (await api.get('/user/email/folders?email=' + encodeURIComponent(who))).folders; } catch (e) { folders = []; showErr(e); } }
	(async () => {
		try {
			const l = await api.get('/user/email/accounts');
			sys = l.system?.name ?? ''; names = l.accounts.map((a) => a.email);
			who = names.includes(qs('email')) ? qs('email') : sys || names[0] || '';
			if (who) await load(); else folders = [];
		} catch (e) { folders = []; showErr(e); }
	})();
	async function clean(f) {
		if (!ask('edu.clean_q', { folder: label(f.name) })) return;
		busy = true;
		try {
			const r = await api.post('/user/email/folders/clean', { email: who, folder: f.name, what, value: what === 'older' ? Number(days) : what === 'larger' ? Number(mb) : 0 });
			ok('edu.cleaned', { n: r.messages, size: $fmt.bytes(r.bytes) }); await load();
		} catch (e) { showErr(e); }
		busy = false;
	}
</script>

<PageHead title={$t('tools.email_disk_usage')} icon={PieChart} />
<div class="cl">
	<p>{$t('edu.lead')}</p>
	<label for="ac"><b>{$t('edu.account')}</b></label>
	<select id="ac" class="w" bind:value={who} onchange={load}>{#if sys}<option value={sys}>{sys} ({$t('edu.system')})</option>{/if}{#each names as n}<option>{n}</option>{/each}</select>
	<div class="ig sr"><input type="search" bind:value={search} placeholder={$t('common.search')} aria-label={$t('common.search')} /><span class="at"><Search size={13} /></span></div>
	<div class="tw"><table class="ct">
		<thead><tr><SortTh {tbl} key="name" label={$t('edu.mailbox')} /><SortTh {tbl} key="messages" label={$t('edu.messages')} /><SortTh {tbl} key="bytes" label={$t('edu.usage')} /><th>{$t('common.actions')}</th></tr></thead>
		<tbody>{#each tbl.page as f (f.name)}
			<tr><td>{label(f.name)}</td><td>{f.messages}</td><td>{$fmt.bytes(f.bytes)}</td><td>{#if f.messages}<button class="linkbtn" aria-expanded={open === f.name} onclick={() => (open = open === f.name ? '' : f.name)}><Wrench size={13} /> {$t('mls.manage')}</button>{/if}</td></tr>
			{#if open === f.name}<tr><td colspan="4"><form class="cln" onsubmit={(e) => { e.preventDefault(); clean(f); }}><b>{$t('edu.delete')}</b>
				<label><input type="radio" name="w" value="older" bind:group={what} /> {$t('edu.older')} <input type="number" min="1" max="36500" required={what === 'older'} bind:value={days} aria-label={$t('edu.days')} /> {$t('edu.days')}</label>
				<label><input type="radio" name="w" value="larger" bind:group={what} /> {$t('edu.larger')} <input type="number" min="1" max="10240" required={what === 'larger'} bind:value={mb} aria-label="MB" /> MB</label>
				<label><input type="radio" name="w" value="seen" bind:group={what} /> {$t('edu.seen')}</label>
				<label><input type="radio" name="w" value="all" bind:group={what} /> {$t('edu.all')}</label>
				<div><button class="btn primary sh" aria-busy={busy} disabled={busy}><Trash2 size={13} /> {$t('edu.delete_now')}</button> <button type="button" class="btn sh" onclick={() => (open = '')}>{$t('common.cancel')}</button></div></form></td></tr>{/if}
		{:else}<tr><td colspan="4" class="none">{$t(folders ? 'edu.none' : 'common.loading')}</td></tr>{/each}</tbody>
	</table></div>
</div>

<style>
	.sr { width: 359px; max-width: 100%; margin: 14px 0; } .sr .at { padding: 0 13px; }
	.cln { display: grid; gap: 9px; padding: 6px 4px 10px; } .cln input[type='number'] { width: 90px; height: 30px; }
</style>
