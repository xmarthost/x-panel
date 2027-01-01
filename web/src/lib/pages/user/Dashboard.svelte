<script>
	import NewsBox from '$lib/components/NewsBox.svelte';
	import { u } from '$lib/nav.js';
	import { ChevronUp, ChevronDown, ChevronRight, ExternalLink, AlertTriangle, ShieldCheck } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { visibleGroups } from '$lib/tools.js';
	import { session, pageTitle, applyTheme } from '$lib/stores.js';
	import { toolTag, toolProps } from '$lib/actions.js';
	import { isUnlimited } from '$lib/limits.js';
	import { showErr } from '$lib/util.js';
	import ToolIcon from '$lib/components/ToolIcon.svelte';
	import SoftApps from '$lib/components/SoftApps.svelte';

	$effect(() => { pageTitle.set($t('dash.tools')); return () => pageTitle.set(''); });
	// R2-SYS-16: tools of features this server does not run (mail, DNS, FTP) are not shown
	let userGroups = $derived(visibleGroups('user', $session?.user?.role, $session?.features));

	let sum = $state(null);
	let theme = $state($session?.user?.theme || 'light');
	let collapsed = $state(JSON.parse(localStorage.getItem('xp_collapsed') || '[]'));
	api.get('/user/summary').then((s) => (sum = s)).catch(showErr);

	function toggle(id) {
		collapsed = collapsed.includes(id) ? collapsed.filter((x) => x !== id) : [...collapsed, id];
		localStorage.setItem('xp_collapsed', JSON.stringify(collapsed));
	}
	async function setTheme() {
		try { await api.put('/account/preferences', { theme }); applyTheme(theme); } catch (e) { showErr(e); }
	}
	const bytesKeys = ['disk', 'db_disk', 'pg_disk', 'bandwidth', 'lve_pmem', 'lve_io'];
	const show = (s, v) => (bytesKeys.includes(s.key) ? $fmt.bytes(v) + (s.key === 'lve_io' ? '/s' : '') : $fmt.num(v));
	const pct = (s) => (isUnlimited(s.limit) || !s.limit ? 0 : Math.min(100, (s.used / s.limit) * 100));
</script>

{#snippet label(tool)}
	<ToolIcon icon={tool.icon} id={tool.id} size={44} /><span>{$t('tools.' + tool.id)}</span>
{/snippet}

<h1 class="title">{$t('dash.tools')}</h1>
<NewsBox />
<div class="layout">
	<div class="groups">
		{#each userGroups as g}
			{@const open = !collapsed.includes(g.id)}
			<section class="box">
				<button class="gh" aria-expanded={open} onclick={() => toggle(g.id)}>
					<ToolIcon icon={g.icon} id={'g:' + g.id} size={35} />
					<h2>{$t('groups.' + g.id)}</h2>
					{#if open}<ChevronUp size={18} />{:else}<ChevronDown size={18} />{/if}
				</button>
				{#if open && g.id === 'soft_div'}
					<SoftApps tools={g.tools} />
				{:else if open}
					<div class="tools">
						{#each g.tools as tool}
							<svelte:element this={toolTag(tool)} {...toolProps(tool)} class="tool">{@render label(tool)}</svelte:element>
						{/each}
					</div>
				{/if}
			</section>
		{/each}
	</div>
	<aside class="side">
		<section class="box info">
			<h2>{$t('dash.general_info')}</h2>
			{#if sum}
				<div class="it"><b>{$t('dash.current_user')}</b><span class="usr">{sum.username} ({sum.primary_domain})</span></div>
				<div class="it"><b>{$t('dash.primary_domain')}</b><a href="http://{sum.primary_domain}/" target="_blank" rel="noopener noreferrer">{sum.primary_domain} <ExternalLink size={12} /></a></div>
				<div class="it"><b>{$t('dash.ssl_cert')}</b>
					{#if sum.ssl_status === 'active'}
						<span class="ssl ok"><ShieldCheck size={15} /> {$t('dash.ssl_ok')} <a href={u('/ssl')}>{$t('dash.ssl_view')}</a></span>
					{:else}
						<span class="ssl"><AlertTriangle size={15} /> {$t('dash.ssl_none')} <a href={u('/ssl')}>{$t('dash.ssl_add')}</a></span>
						<span class="risk">{$t('dash.ssl_risk')}</span>
						<small>{$t('dash.ssl_risk_text')}</small>
					{/if}
				</div>
				<div class="it"><b>{$t('dash.shared_ip')}</b><span>{sum.shared_ip}</span></div>
				<div class="it"><b>{$t('dash.home_dir')}</b><span>{sum.home}</span></div>
				<div class="it"><b>{$t('dash.last_login')}</b><span>{sum.last_login_ip || '—'}</span></div>
				<div class="it"><b><label for="th">{$t('prefs.theme')}</label></b>
					<select id="th" bind:value={theme} onchange={setTheme}>{#each ['light', 'dark', 'system'] as x}<option value={x}>{$t('prefs.theme_' + x)}</option>{/each}</select></div>
				<a class="it srv" href={u('/server-info')}>{$t('dash.server_info')} <ChevronRight size={17} /></a>
			{:else}
				<p class="it muted" aria-busy="true">{$t('common.loading')}</p>
			{/if}
		</section>
		<section class="box info">
			<h2>{$t('dash.statistics')}</h2>
			{#each sum?.stats ?? [] as s (s.key)}
				{@const p = pct(s)}
				<div class="it"><b>{$t('stats.' + s.key)}</b>
					<span>{show(s, s.used)} / {isUnlimited(s.limit) ? '∞' : show(s, s.limit)}{#if s.limit > 0 && !isUnlimited(s.limit)} &nbsp;({$fmt.num(Math.round(p * 100) / 100)}%){/if}</span>
					{#if p}<div class="bar" class:warn={p >= 80 && p < 95} class:crit={p >= 95} role="progressbar" aria-label={$t('stats.' + s.key)} aria-valuemin="0" aria-valuemax="100" aria-valuenow={Math.round(p)}><i style="width:{p}%"></i></div>{/if}
				</div>
			{/each}
		</section>
	</aside>
</div>

<style>
	.title { margin-bottom: 28px; }
	.layout { display: grid; grid-template-columns: minmax(0, 1fr) 278px; gap: 14px; align-items: start; }
	.groups { display: flex; flex-direction: column; gap: 15px; }
	.groups { --icon: #111; }
	:global([data-theme='dark']) .groups { --icon: var(--text); --strip: var(--card-2); }
	.box { background: var(--card); box-shadow: 0 1px 4px rgba(0, 0, 0, 0.12); }
	.gh { display: flex; align-items: center; gap: 9px; width: 100%; height: 63px; padding: 0 17px 0 14px; background: none; border: 0; border-bottom: 1px solid var(--border); color: var(--text); font: inherit; cursor: pointer; text-align: left; }
	.gh h2 { flex: 1; margin: 0; font-size: 14px; font-weight: 400; }
	.gh > :global(svg:last-child) { color: var(--muted); }
	.gh[aria-expanded='false'] { border-bottom: 0; }
	.tools { display: grid; grid-template-columns: repeat(3, minmax(0, 250px)); padding: 10px 17px; }
	.tool { display: flex; align-items: center; gap: 11px; padding: 0 10px 0 1px; min-height: 58px; background: none; border: 0; color: var(--link); font: inherit; font-size: 14px; line-height: 18px; text-align: left; cursor: pointer; }
	.tool > :global(:first-child) { flex: none; }
	.tool:hover span { text-decoration: underline; }
	.side { display: flex; flex-direction: column; gap: 14px; }
	.info h2 { font-size: 14px; font-weight: 700; margin: 0; padding: 22px 23px 8px; }
	.it { display: flex; flex-direction: column; gap: 6px; padding: 10px 24px 11px; border-bottom: 1px solid var(--border); font-size: 14px; line-height: 20px; overflow-wrap: anywhere; }
	.it:last-child { border-bottom: 0; }
	.it b { font-size: 12px; line-height: 16px; font-weight: 600; color: var(--text-2); }
	.it small { font-size: 12px; line-height: 17px; }
	.usr, .it select { background: var(--card-2); border: 1px solid var(--border); border-radius: 3px; padding: 5px 8px; font-size: 14px; }
	.ssl { display: flex; flex-wrap: wrap; align-items: center; gap: 5px; }
	.ssl :global(svg) { color: #d8a200; } .ssl.ok :global(svg) { color: var(--green); }
	.ssl a { margin-left: auto; }
	.risk { background: #fcf8d9; color: #333; text-align: center; padding: 2px 6px; }
	.srv { flex-direction: row; align-items: center; justify-content: space-between; padding: 16px 24px; }
	.bar { height: 6px; background: var(--border); border-radius: 3px; overflow: hidden; }
	.bar i { display: block; height: 100%; background: var(--green); }
	.bar.warn i { background: var(--amber); } .bar.crit i { background: var(--red); }
	@media (max-width: 1180px) { .tools { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
	@media (max-width: 980px) { .layout { grid-template-columns: minmax(0, 1fr); } }
	@media (max-width: 560px) { .tools { grid-template-columns: minmax(0, 1fr); } }
</style>
