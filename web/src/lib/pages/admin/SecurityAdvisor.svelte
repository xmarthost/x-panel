<script>
	import { ShieldCheck, ShieldAlert, TriangleAlert, Info, CircleCheck } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { u } from '$lib/nav.js';
	import { showErr } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let items = $state(null), busy = $state(false);
	const KINDS = [['important', ShieldAlert], ['advice', TriangleAlert], ['info', Info], ['ok', CircleCheck]];
	async function scan() {
		busy = true; items = null;
		try { items = (await api.get('/admin/security-advisor')).items; } catch (e) { showErr(e); }
		busy = false;
	}
	scan();
</script>

<PageHead title={$t('tools.security_advisor')} icon={ShieldCheck} />
<button class="btn primary" disabled={busy} aria-busy={busy} onclick={scan}>{$t('adv.again')}</button>
{#if busy}<p class="muted">{$t('adv.scanning')}</p>{/if}
{#each KINDS as [k, Icon]}{@const l = (items ?? []).filter((x) => x.level === k)}
	{#if l.length}<section class="k {k}"><h2>{$t('adv.l_' + k)} ({l.length})</h2>
		{#each l as x (x.id)}<article><Icon size={22} /><div><b>{x.vars?.unknown ? $t('adv.unknown', { what: $t('adv.' + x.id + '_name') }) : $t('adv.' + x.id + (x.good ? '_good' : '_bad'), x.vars ?? {})}</b>
			{#if !x.good && !x.vars?.unknown}<p>{$t('adv.' + x.id + '_help')} {#if x.to}<a href={u(x.to)}>{$t('adv.open')}</a>{/if}</p>{/if}</div></article>{/each}
	</section>{/if}
{/each}

<style>
	.k { --c: #3c8a40; margin-top: 24px; } .important { --c: #c43c35; } .advice { --c: #c98a00; } .info { --c: #2a78b3; }
	h2 { font-size: 17px; font-weight: 400; margin: 0 0 8px; } article { display: flex; gap: 12px; padding: 12px 14px; border: 1px solid var(--border); border-left: 4px solid var(--c); background: var(--card); margin-bottom: 6px; font-size: 14px; }
	article :global(svg) { color: var(--c); flex: none; } p { margin: 4px 0 0; }
</style>
