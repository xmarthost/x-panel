<script>
	// The change log of the panel: headings and lists of CHANGELOG.md, as plain text.
	import { ScrollText } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let d = $state(null), open = $state('');
	const clean = (s) => s.replace(/\*\*|`/g, '').replace(/\[([^\]]+)\]\([^)]*\)/g, '$1');
	const releases = $derived.by(() => {
		const out = [];
		for (const line of (d?.text ?? '').split('\n')) {
			let m;
			if ((m = line.match(/^## (.+)/))) out.push({ title: clean(m[1]), rows: [] });
			else if (!out.length || !line.trim()) continue;
			else if ((m = line.match(/^###+ (.+)/))) out.at(-1).rows.push({ k: 'h', v: clean(m[1]) });
			else if ((m = line.match(/^\s*[-*] (.+)/))) out.at(-1).rows.push({ k: 'li', v: clean(m[1]) });
			else { const last = out.at(-1).rows.at(-1); if (last && last.k !== 'h') last.v += ' ' + clean(line.trim()); else out.at(-1).rows.push({ k: 'p', v: clean(line.trim()) }); }
		}
		return out;
	});
	api.get('/admin/changelog').then((r) => { d = r; open = releases[0]?.title ?? ''; }).catch(showErr);
</script>

<PageHead title={$t('tools.changelog')} icon={ScrollText} />
{#if d}<p>{$t('pgrp.installed')} <b>{d.version}</b></p>
{#each releases as r (r.title)}<details open={r.title === open}><summary>{r.title}</summary>
	{#each r.rows as x}{#if x.k === 'h'}<h3>{x.v}</h3>{:else}<p class={x.k}>{x.v}</p>{/if}{/each}</details>{/each}
{:else}<p class="muted">{$t('common.loading')}</p>{/if}

<style>details { background: var(--card); border: 1px solid var(--border); border-radius: 4px; margin-bottom: 10px; padding: 12px 16px; max-width: 1000px; } summary { cursor: pointer; font-weight: 600; font-size: 15px; } h3 { margin: 16px 0 6px; font-size: 14px; } p { font-size: 13.5px; line-height: 1.5; margin: 6px 0; } .li { display: list-item; margin-left: 20px; }</style>
