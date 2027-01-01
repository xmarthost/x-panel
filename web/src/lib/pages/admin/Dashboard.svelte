<script>
	import { u } from '$lib/nav.js';
	import { X, ChevronDown, ChevronUp, Star, Check, Plus, RotateCcw } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { session, pageTitle } from '$lib/stores.js';
	import { visibleGroups } from '$lib/tools.js';
	import { toolTag, toolProps } from '$lib/actions.js';
	import { ok } from '$lib/util.js';
	const copy = (x) => navigator.clipboard?.writeText(x).then(() => ok('common.copied')).catch(() => {});
	import NewsBox from '$lib/components/NewsBox.svelte';
	import ToolIcon from '$lib/components/ToolIcon.svelte';

	let sum = $state(null);
	let hideSteps = $state(localStorage.getItem('xp_hide_steps') === '1');
	let open = $state(JSON.parse(localStorage.getItem('xp_home_open') || '["plugins_group"]'));
	api.get('/admin/summary').then((s) => (sum = s)).catch(() => {});
	$effect(() => { pageTitle.set($t('adash.title')); return () => pageTitle.set(''); });
	// Favorites are stored on the server (PUT /account/preferences {favorites}, returned by
	// GET /auth/me). A browser that still has the pre-0.2 localStorage list migrates it once.
	// default favorites per role (R2-UX-01): never an administrator-only tool for a reseller
	const ADMIN_FAVS = ['list_accounts', 'process_manager', 'create_account', 'dns_zone_manager', 'root_terminal', 'mail_queue'];
	const RESELLER_FAVS = ['create_account', 'list_accounts', 'packages', 'add_package'];
	let DEFAULT_FAVS = $derived($session?.user?.role === 'admin' ? ADMIN_FAVS : RESELLER_FAVS);
	const FAV_KEY = 'xp_admin_favs';
	const MAX_FAVS = 24;
	function legacyFavs() { try { const v = JSON.parse(localStorage.getItem(FAV_KEY) || 'null'); return Array.isArray(v) ? v : null; } catch { return null; } }
	function initialFavs() {
		const server = $session?.favorites;
		if (Array.isArray(server)) return server;
		const legacy = legacyFavs();
		if (legacy) { persistFavs(legacy.slice(0, MAX_FAVS)); return legacy.slice(0, MAX_FAVS); }
		return DEFAULT_FAVS;
	}
	async function persistFavs(ids) {
		try {
			await api.put('/account/preferences', { favorites: ids });
			localStorage.removeItem(FAV_KEY);
			session.update((s) => (s ? { ...s, favorites: ids } : s));
		} catch { /* keep the local list; retried on the next change */ }
	}
	let favIds = $state(initialFavs());
	let editFavs = $state(false);
	let addPick = $state('');
	let isAdmin = $derived($session?.user?.role === 'admin');
	let groups = $derived(visibleGroups('admin', $session?.user?.role, $session?.features));
	let available = $derived(groups.flatMap((g) => g.tools.map((x) => ({ ...x, group: g.id }))).filter((x, i, a) => a.findIndex((y) => y.id === x.id) === i));
	let favs = $derived(favIds.map((id) => available.find((x) => x.id === id)).filter(Boolean));
	let addable = $derived(available.filter((x) => !favIds.includes(x.id)));
	function saveFavs(ids) { favIds = ids.slice(0, MAX_FAVS); persistFavs(favIds); }
	function toggleFav(id) { saveFavs(favIds.includes(id) ? favIds.filter((x) => x !== id) : [...favIds, id]); }
	function moveFav(id, d) { const i = favIds.indexOf(id), j = i + d; if (j < 0 || j >= favIds.length) return; const a = [...favIds]; [a[i], a[j]] = [a[j], a[i]]; saveFavs(a); }

	function toggle(id) { open = open.includes(id) ? open.filter((x) => x !== id) : [...open, id]; localStorage.setItem('xp_home_open', JSON.stringify(open)); }
	const STEPS = [['contact', '/settings#contact', 'basic_setup'], ['nameservers', '/settings#nameservers', 'basic_setup'], ['device', '/settings#basic', 'basic_setup'], ['cluster', '/dns-cluster', 'dns_cluster']];
	const desc = (id) => ($t('tooldesc.' + id) !== 'tooldesc.' + id ? $t('tooldesc.' + id) : '');
</script>

<h1 class="sr-only">{$t('adash.title')}</h1>

<NewsBox />
{#if isAdmin && !hideSteps}
	<section class="steps">
		<div class="hd"><h2>{$t('adash.next_steps')}</h2><button class="dis" onclick={() => { hideSteps = true; localStorage.setItem('xp_hide_steps', '1'); }}><X size={16} strokeWidth={3} aria-hidden="true" /><span>{$t('adash.dismiss')}</span></button></div>
		<div class="cards">
			{#each STEPS as [k, to, icon]}
				<a class="tile" href={u(to)}><ToolIcon id={icon} size={48} /><span class="tx"><b>{$t('adash.step_' + k)}</b><span>{$t('adash.step_' + k + '_desc')}</span></span></a>
			{/each}
		</div>
	</section>
{/if}

<div class="top">
	<section>
		<div class="hd"><h2>{$t('adash.favorites')}</h2>
			{#if editFavs}
				<button class="ed" onclick={() => saveFavs(DEFAULT_FAVS)}><RotateCcw size={13} /> {$t('adash.reset_favorites')}</button>
				<button class="btn sm primary" onclick={() => (editFavs = false)}><Check size={14} /> {$t('adash.done')}</button>
			{:else}
				<button class="ed" onclick={() => (editFavs = true)}>{$t('adash.edit_favorites')}</button>
			{/if}
		</div>
		{#if editFavs}
			<form class="row addfav" onsubmit={(e) => { e.preventDefault(); if (addPick) { toggleFav(addPick); addPick = ''; } }}>
				<select bind:value={addPick} aria-label={$t('adash.add_favorite')}>
					<option value="">{$t('adash.choose_tool')}</option>
					{#each addable as x}<option value={x.id}>{$t('tools.' + x.id)} — {$t('groups.' + x.group)}</option>{/each}
				</select>
				<button class="btn" disabled={!addPick}><Plus size={14} /> {$t('adash.add_favorite')}</button>
			</form>
		{/if}
		<div class="cards fv">
			{#each favs as f, i (f.id)}
				<div class="favwrap">
					<svelte:element this={editFavs ? 'span' : toolTag(f)} {...(editFavs ? {} : toolProps(f))} class="tile">
						<ToolIcon icon={f.icon} id={f.id} size={48} />
						<span class="tx"><b>{$t('tools.' + f.id)}</b>{#if desc(f.id)}<span>{desc(f.id)}</span>{/if}</span>
					</svelte:element>
					{#if editFavs}
						<div class="favctl">
							<button class="btn sm ghost" disabled={i === 0} onclick={() => moveFav(f.id, -1)} aria-label={$t('adash.move_up', { name: $t('tools.' + f.id) })}>↑</button>
							<button class="btn sm ghost" disabled={i === favs.length - 1} onclick={() => moveFav(f.id, 1)} aria-label={$t('adash.move_down', { name: $t('tools.' + f.id) })}>↓</button>
							<button class="btn sm ghost danger" onclick={() => toggleFav(f.id)} aria-label={$t('adash.remove_favorite', { name: $t('tools.' + f.id) })}><X size={14} /></button>
						</div>
					{/if}
				</div>
			{:else}
				<p class="muted">{$t('adash.no_favorites')}</p>
			{/each}
		</div>
	</section>
	<aside>
		<div class="hd"><h2>{$t('adash.statistics')}</h2></div>
		<div class="st">
			{#if sum?.server_ip}<b>{$t('adash.ipv4')}</b><p><button class="cp" title={$t('common.copy')} onclick={() => copy(sum.server_ip)}>{sum.server_ip}</button></p>{/if}
			<b>{$t('adash.accounts')}</b>
			<p><a href={u('/accounts')}>{$t('adash.view_accounts', { n: sum?.accounts ?? '…' })}</a></p>
			{#if sum?.wordpress !== undefined}<b>WordPress</b><p>{$t('adash.wp_sites', { n: sum.wordpress })}</p>{/if}
		</div>
	</aside>
</div>

<div class="hd tl"><h2>{$t('adash.tools')}</h2></div>
<div class="acc">
	{#each groups as g}
		{@const isOpen = open.includes(g.id)}
		<section class="grp">
			<button class="ah" aria-expanded={isOpen} onclick={() => toggle(g.id)}>
				<ToolIcon icon={g.icon} id={'g:' + g.id} size={26} /><h3>{$t('groups.' + g.id)}</h3>
				{#if isOpen}<ChevronUp size={18} />{:else}<ChevronDown size={18} />{/if}
			</button>
			{#if isOpen}
				<div class="tools">
					{#each g.tools as tool}
						<div class="toolrow">
							<svelte:element this={toolTag(tool)} {...toolProps(tool)} class="tool"><ToolIcon icon={tool.icon} id={tool.id} size={40} /><span>{$t('tools.' + tool.id)}</span></svelte:element>
							{#if editFavs}<button class="star" class:on={favIds.includes(tool.id)} aria-pressed={favIds.includes(tool.id)} onclick={() => toggleFav(tool.id)}
								aria-label={favIds.includes(tool.id) ? $t('adash.remove_favorite', { name: $t('tools.' + tool.id) }) : $t('adash.add_favorite_named', { name: $t('tools.' + tool.id) })}><Star size={14} /></button>{/if}
						</div>
					{/each}
				</div>
			{/if}
		</section>
	{/each}
</div>

<style>
	.hd { display: flex; align-items: center; gap: 8px; min-height: 35px; margin-bottom: 12px; }
	.hd h2 { flex: 1; margin: 0; font-size: 26px; font-weight: 400; line-height: 28.6px; color: var(--text); }
	.steps { margin: 36px 0 24px; }
	.dis { display: inline-flex; align-items: center; gap: 2px; padding: 6px 12px; border: 0; background: none; color: #003da6; font: inherit; font-size: 16px; cursor: pointer; }
	.dis span { text-decoration: underline; }
	.ed { padding: 4px 36px; border: 1px solid transparent; border-radius: 2px; background: none; color: var(--text); font: inherit; cursor: pointer; }
	.ed:hover { text-decoration: underline; }
	.cards { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 14px; }
	.tile { display: flex; align-items: flex-start; gap: 14px; width: 100%; height: 100%; padding: 14px; border: 0; border-radius: 4px; background: var(--card); box-shadow: 0 3px 10px rgba(10, 37, 64, 0.05); color: var(--text); font: inherit; text-align: left; cursor: pointer; }
	.tile:hover { text-decoration: none; box-shadow: 0 3px 14px rgba(10, 37, 64, 0.16); }
	.tx { display: block; min-width: 0; padding-bottom: 10px; }
	.tx b { display: block; margin-bottom: 10px; font-size: 17.6px; font-weight: 500; line-height: 26.4px; color: var(--tile, #08193e); }
	.tx span { display: block; font-weight: 500; line-height: 24px; color: var(--tile, #08193e); opacity: 0.7; }
	.top { display: grid; grid-template-columns: minmax(0, 1fr) 260px; gap: 14px; align-items: start; }
	.favwrap { position: relative; }
	.favctl { position: absolute; top: 6px; right: 6px; display: flex; gap: 2px; background: var(--card); border-radius: 6px; }
	.addfav { margin-bottom: 10px; flex-wrap: wrap; }
	.addfav select { flex: 1 1 220px; width: auto; }
	.st { padding: 6px 14px 14px; border-radius: 4px; background: var(--card); box-shadow: 0 3px 10px rgba(10, 37, 64, 0.05); }
	.st b { display: block; padding-top: 6px; font-weight: 600; color: var(--tile, #08193e); }
	.st p { margin: 0; padding: 8.4px; line-height: 21px; }
	.cp { padding: 0; border: 0; background: none; color: var(--tile, #08193e); font: inherit; cursor: copy; }
	.tl { margin-top: 24px; min-height: 29px; }
	.acc { display: flex; flex-direction: column; gap: 14px; }
	.grp { border-radius: 4px; background: var(--card); box-shadow: 0 3px 10px rgba(10, 37, 64, 0.05); }
	.ah { display: flex; align-items: center; gap: 12px; width: 100%; min-height: 62px; padding: 15px 20px 15px 18px; border: 0; background: none; color: var(--text); font: inherit; text-align: left; cursor: pointer; }
	.ah h3 { flex: 1; margin: 0; font-size: 16px; font-weight: 600; line-height: 17.6px; }
	.ah :global(> svg:last-child) { color: #6b7a90; }
	.tools { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); padding: 12px 0; border-top: 1px solid #edeff2; }
	.toolrow { display: flex; align-items: center; min-height: 62px; padding: 0 15px 0 19px; }
	.tool { display: flex; align-items: center; gap: 14px; flex: 1; min-width: 0; padding: 0; border: 0; background: none; color: var(--glink, #365aa2); font: inherit; font-size: 15px; text-align: left; text-decoration: none; cursor: pointer; }
	.tool:hover span { text-decoration: underline; }
	.star { background: none; border: 0; padding: 6px; border-radius: 6px; color: var(--muted); cursor: pointer; }
	.star.on { color: var(--amber); }
	.star.on :global(svg) { fill: currentColor; }
	:global([data-theme='dark']) .hd, :global([data-theme='dark']) .tile, :global([data-theme='dark']) .st { --tile: var(--text); }
	:global([data-theme='dark']) .tool { --glink: var(--link); }
	:global([data-theme='dark']) .tools { border-color: var(--border); }
	:global([data-theme='dark']) .dis { color: var(--link); }
	@media (max-width: 1100px) { .top { grid-template-columns: minmax(0, 1fr); } .tools { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
	@media (max-width: 700px) { .tools, .cards { grid-template-columns: minmax(0, 1fr); } .steps { margin-top: 0; } }
</style>
