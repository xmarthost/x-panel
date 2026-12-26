<script>
	// A function of the user panel, used by the administrator for one account: /for/<tool>?account=<id>.
	// The page itself is the one the account sees; its requests go to /admin/as/<id> (api.js actFor).
	import { onDestroy } from 'svelte';
	import { page } from '$app/state';
	import { actFor } from '$lib/api.js';
	import { goto, bare } from '$lib/nav.js';
	import { match } from '$lib/router.js';
	import { allAccounts } from '$lib/accounts.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import AccountPicker from '$lib/components/AccountPicker.svelte';
	import DomainFn from './DomainFn.svelte';
	import NotFound from '$lib/pages/NotFound.svelte';
	let { params } = $props();
	// tool -> [page, title, fixed parameters]
	const TOOLS = {
		zone: [() => import('../user/ZoneEditor.svelte'), 'tools.dns_zone_manager'],
		dnsx: [() => import('../user/DnsTools.svelte'), 'tools.dns_tools'],
		routing: [() => import('../user/EmailRouting.svelte'), 'tools.email_routing_config'],
		redirects: [() => import('../user/Redirects.svelte'), 'tools.domain_forwarding'],
		park: [() => import('../user/Domains.svelte'), 'tools.park_domain', { new: '1' }],
		domains: [() => import('../user/Domains.svelte'), 'groups.domains'],
		ssl: [() => import('../user/SSL.svelte'), 'tools.ssl_hosts'],
		databases: [() => import('../user/Databases.svelte'), 'tools.manage_databases'],
		access: [() => import('../user/RawAccess.svelte'), 'tools.raw_apache_log'],
		nginx: [() => import('../user/RawAccess.svelte'), 'tools.raw_nginx_log'],
		files: [() => import('../user/FileManager.svelte'), 'tools.file_manager'],
		disk: [() => import('../user/Disk.svelte'), 'tools.disk_usage'],
		ini: [() => import('../user/PHPIni.svelte'), 'tools.php_ini_editor'],
		track: [() => import('../user/TrackDelivery.svelte'), 'tools.mail_reports'],
		filerestore: [() => import('../user/FileRestore.svelte'), 'tools.file_restoration']
	};
	const LINKS = [['/dns/:domain', 'zone'], ['/dns', null, '/dns-zones'], ['/dnsx', 'dnsx'], ['/ssl', 'ssl'], ['/files', 'files'], ['/disk', 'disk'], ['/domains', 'domains'], ['/redirects', 'redirects']];
	let tool = $derived(TOOLS[params.tool]);
	let sp = $derived(page.url.searchParams);
	let id = $derived(sp.get('account') ?? '');
	let accounts = $state([]);
	let sel = $state('');
	let Comp = $state.raw(null);
	let acc = $derived(accounts.find((a) => String(a.id) === id));
	onDestroy(() => actFor(0));
	allAccounts().then((a) => (accounts = a.filter((x) => x.system_user))).catch(showErr);
	$effect(() => {
		if (!tool || !id) return;
		tool[0]().then((m) => { actFor(id); Comp = m.default; }).catch(showErr);
	});
	function open(e) { e.preventDefault(); goto('/for/' + params.tool + '?' + new URLSearchParams({ account: sel, ...(tool[2] ?? {}) })); }
	// links inside the page lead to the same function for this account
	function links(e) {
		const a = e.target.closest?.('a[href]');
		if (!a || a.target || a.origin !== location.origin || e.ctrlKey || e.metaKey) return;
		const p = bare(a.pathname);
		for (const [pat, to, fixed] of LINKS) {
			const m = match(pat, p);
			if (!m) continue;
			e.preventDefault(); e.stopPropagation();
			const q = new URLSearchParams(a.search);
			q.set('account', id);
			for (const k in m) q.set(k, m[k]);
			goto(fixed ?? '/for/' + to + '?' + q);
			return;
		}
	}
</script>

{#if !tool}<NotFound />
{:else if id}
	{#if acc}<p class="who small muted">{$t('pick.working_for', { user: acc.username, domain: acc.primary_domain })} · <a href={'?' + new URLSearchParams(tool[2] ?? {})} onclick={(e) => { e.preventDefault(); goto('/for/' + params.tool); }}>{$t('pick.other')}</a></p>{/if}
	<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
	<div onclickcapture={links}>{#if Comp}<Comp params={{ domain: sp.get('domain') ?? '', ...(tool[3] ?? {}) }} />{/if}</div>
{:else}
	<PageHead title={$t(tool[1])} />
	{#if params.tool === 'park' || params.tool === 'routing'}{#key params.tool}<DomainFn fn={params.tool} />{/key}
	{:else}<form onsubmit={open}>
		<AccountPicker {accounts} bind:value={sel} />
		<button class="btn primary" style="margin-top:14px" disabled={!sel}>{$t('pick.go')}</button>
	</form>{/if}
{/if}

<style>.who { margin: 0 0 8px; }</style>
