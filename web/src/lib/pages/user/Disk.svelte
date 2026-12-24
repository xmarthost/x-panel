<script>
	// Disk Usage: what each folder holds, compared with the largest, and a tree to look into.
	import { PieChart, ChevronRight, ChevronDown, Folder } from '@lucide/svelte';
	import { u } from '$lib/nav.js';
	import { api } from '$lib/api.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	const MB = 1048576;
	let d = $state(null), by = $state('name'), kids = $state({});
	api.get('/user/disk').then((r) => (d = r)).catch(showErr);
	const sum = (l, k = 'bytes') => l.reduce((a, e) => a + e[k], 0);
	const ents = $derived(d?.usage.entries ?? []);
	const dirs = $derived(ents.filter((e) => e.dir));
	const dbs = $derived(Object.values(d?.databases ?? {}).reduce((a, b) => a + b, 0));
	const rows = $derived(d ? [
		{ n: $t('dsk.home_files'), b: sum(ents.filter((e) => !e.dir)) }, { n: $t('dsk.hidden'), b: sum(dirs.filter((e) => e.path.startsWith('.'))) },
		...dirs.filter((e) => !e.path.startsWith('.')).sort((a, b) => a.path.localeCompare(b.path)).map((e) => ({ n: e.path + '/', b: e.bytes, to: e.path === 'mail' ? '/email/disk' : '/files?path=' + encodeURIComponent(e.path), mail: e.path === 'mail' })),
		{ n: $t('groups.databases'), b: dbs, to: '/databases' }] : []);
	const max = $derived(Math.max(1, ...rows.map((r) => r.b)));
	const two = (b) => $fmt.num(Math.round((b / MB) * 100) / 100);
	const order = (l) => [...l].filter((e) => e.dir).sort((a, b) => (by === 'name' ? a.path.localeCompare(b.path) : b.size - a.size));
	async function toggle(p) {
		if (kids[p]) { const { [p]: _, ...rest } = kids; kids = rest; return; }
		try { kids = { ...kids, [p]: (await api.get('/user/disk?path=' + encodeURIComponent(p))).usage.entries ?? [] }; } catch (e) { showErr(e); }
	}
	const total = $derived(sum(ents, 'size'));
</script>

{#snippet tree(l, base, depth)}{#each order(l) as e (e.path)}{@const p = base + e.path}
	<tr><td style="padding-left:{8 + depth * 22}px">{#if e.sub}<button class="ex" aria-expanded={!!kids[p]} aria-label={p} onclick={() => toggle(p)}>{#if kids[p]}<ChevronDown size={14} />{:else}<ChevronRight size={14} />{/if}</button>{:else}<i class="ex"></i>{/if}<Folder size={15} color="#e5ab4a" fill="#e5ab4a" /> <a href={u('/files?path=' + encodeURIComponent(p))}>{e.path}</a></td><td class="n">{two(e.size)}</td><td class="n">{$fmt.num(e.size)}</td></tr>
	{#if kids[p]}{@render tree(kids[p], p + '/', depth + 1)}{/if}{/each}{/snippet}

<PageHead title={$t('tools.disk_usage')} icon={PieChart} />
<div class="cl">
	<p>{$t('dsk.lead')} <a href={u('/files')}>{$t('tools.file_manager')}</a> · <a href={u('/databases')}>{$t('tools.mysql_databases')}</a></p>
	{#if !d}<p role="status">{$t('common.loading')}</p>{:else}
		<table class="ct top"><thead><tr><th>{$t('disk.location')}</th><th class="s">{$t('dsk.size_mb')}</th><th class="b">{$t('tools.disk_usage')}</th></tr></thead>
			<tbody>{#each rows as r}<tr><td>{#if r.to}<a href={u(r.to)}>{r.n}</a>{:else}{r.n}{/if}</td><td>{two(r.b)} MB</td><td><div class="br" role="img" aria-label="{Math.round((r.b / max) * 100)}%"><i style="width:{(r.b / max) * 100}%"></i></div>{#if r.mail}<small>{$t('dsk.mail_note')}</small>{/if}</td></tr>{/each}</tbody></table>
		<p class="tot"><b>{$t('dsk.total', { mb: two(d.usage.total_bytes + dbs) })}</b>{#if d.quota_bytes}<br />{$t('disk.of_quota', { q: $fmt.bytes(d.quota_bytes) })}{/if}<br />{$t('stats.inodes')}: {$fmt.num(d.usage.inodes)}</p>
		<p>{$t('dsk.recent')}</p><p>{$t('dsk.table')}</p>
		<p class="so">{$t('dsk.sort')} <label><input type="radio" name="so" value="name" bind:group={by} /> {$t('common.name')}</label> <label><input type="radio" name="so" value="size" bind:group={by} /> {$t('tools.disk_usage')}</label></p>
		<div class="tw"><table class="ct"><thead><tr><th rowspan="2">{$t('dsk.directory')}</th><th colspan="2" class="c">{$t('dsk.contained')}</th></tr><tr><th class="n">MB</th><th class="n">{$t('dsk.bytes')}</th></tr></thead>
			<tbody><tr><td><i class="ex"></i><Folder size={15} color="#e5ab4a" fill="#e5ab4a" /> <a href={u('/files')}>/</a></td><td class="n">{two(total)}</td><td class="n">{$fmt.num(total)}</td></tr>{@render tree(ents, '', 1)}</tbody></table></div>
	{/if}
</div>

<style>
	.top { max-width: 694px; } .s { width: 45px; min-width: 62px; } .b { width: 116px; } .top td { background: none !important; vertical-align: middle; padding: 10px 4px; } .br { height: 16px; background: #eee; border-radius: 3px; width: 104px; } .br i { display: block; height: 100%; background: var(--primary); border-radius: 3px; min-width: 2px; } .top small { color: var(--muted); }
	:global(:root[data-theme='dark']) .br { background: var(--card-2); } .tot { max-width: 694px; text-align: right; margin-top: 12px !important; }
	.n { text-align: right !important; width: 16%; } .c { text-align: center !important; } .ex { display: inline-grid; place-items: center; width: 20px; height: 18px; background: none; border: 0; padding: 0; color: inherit; cursor: pointer; vertical-align: -4px; } i.ex { cursor: default; } td :global(svg) { vertical-align: -3px; } .so label { margin-left: 10px; }
</style>
