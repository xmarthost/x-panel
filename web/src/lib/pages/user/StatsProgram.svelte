<script>
	// AWStats, Webalizer and Webalizer FTP: choose a domain, then read the program's own pages.
	import { Search, Info, ArrowLeft } from '@lucide/svelte';
	import { api, apiPath } from '$lib/api.js';
	import { u } from '$lib/nav.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr } from '$lib/util.js';
	import { TableState } from '$lib/table.svelte.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import SortTh from '$lib/components/SortTh.svelte';
	let { params } = $props();
	const prog = $derived(params.program === 'webalizer-ftp' ? 'webalizer' : params.program);
	const ftp = $derived(params.program === 'webalizer-ftp');
	let d = $state(null), dom = $state(''), months = $state([]), month = $state(''), src = $state(''), empty = $state(false), busy = $state(false);
	api.get('/user/stats/programs').then((x) => { d = x; if (ftp && x.installed.includes('webalizer')) open(''); }).catch((e) => { d = { installed: [], domains: [] }; showErr(e); });
	const tbl = new TableState(() => (d?.domains ?? []).filter((x) => x.programs[prog]), { key: 'domain', size: 200 });
	async function open(name) {
		dom = name; src = ''; empty = false; busy = true;
		try {
			if (prog === 'awstats') {
				months = (await api.get('/user/stats/awstats/' + name)).months;
				month = months[0] ?? '';
				if (month) pick(); else empty = true;
			} else {
				const at = ftp ? '/user/stats/webalizer-ftp/index.html' : '/user/stats/webalizer/' + name + '/index.html';
				if ((await fetch(apiPath(at))).ok) src = apiPath(at); else empty = true;
			}
		} catch (e) { empty = true; showErr(e); }
		busy = false;
	}
	const pick = () => (src = apiPath('/user/stats/awstats/' + dom + '/' + month + '/awstats.xpanel.html'));
</script>

<PageHead title={$t('tools.' + params.program.replace('-', '_'))} />
<div class="cl">
	{#if !dom || ftp}<p>{$t('met.' + params.program.replace('-', '_') + '_intro')}</p>{/if}
	{#if d && !d.installed.includes(prog)}
		<div class="note"><span><Info size={18} /></span><div>{$t('met.not_installed')}</div></div>
	{:else if !dom && !ftp}
		<h2>{$t('met.select_domain')}</h2>
		<table class="ct"><thead><tr><SortTh {tbl} key="domain" label={$t('domains.domain')} /><th>{$t('met.linked')}</th><th>{$t('common.actions')}</th></tr></thead>
			<tbody>{#each tbl.page as r (r.domain)}<tr><td>{r.domain}</td><td>{r.linked.join(', ')}</td><td><button class="linkbtn" onclick={() => open(r.domain)}><Search size={14} /> {$t('met.view')}</button></td></tr>
			{:else}<tr><td colspan="3" class="none">{#if d}{$t('met.none_on')} <a href={u('/stats/editor')}>{$t('tools.metrics_editor')}</a>{:else}{$t('common.loading')}{/if}</td></tr>{/each}</tbody></table>
	{:else}
		{#if dom}<div class="hd"><b>{dom}</b>{#if months.length && prog === 'awstats'}<label>{$t('met.month')} <select bind:value={month} onchange={pick}>{#each months as m}<option value={m}>{new Date(m + '-15').toLocaleDateString(undefined, { month: 'long', year: 'numeric' })}</option>{/each}</select></label>{/if}</div>{/if}
		{#if src}<iframe {src} title={(dom || 'FTP') + ' ' + $t('tools.' + params.program.replace('-', '_'))}></iframe>
		{:else if empty}<div class="note"><span><Info size={18} /></span><div>{$t(ftp ? 'met.no_ftp_stats' : 'met.no_stats')}</div></div>
		{:else if busy}<p aria-busy="true">{$t('common.loading')}</p>{/if}
		{#if dom}<p class="gb"><button class="linkbtn" onclick={() => (dom = '')}><ArrowLeft size={14} /> {$t('common.go_back')}</button></p>{/if}
	{/if}
</div>

<style>.hd { display: flex; justify-content: space-between; align-items: center; margin-bottom: 12px; } .hd select { width: auto; height: 34px; } iframe { width: 100%; height: 75vh; min-height: 480px; border: 1px solid var(--border); background: #fff; } .gb { text-align: center; margin-top: 30px !important; } .gb .linkbtn { display: inline-flex; gap: 5px; align-items: center; }</style>
