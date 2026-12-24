<script>
	import { toasts, session } from '$lib/stores.js';
	import { t } from '$lib/i18n/index.js';
	import { CheckCircle2, AlertTriangle, X } from '@lucide/svelte';
	const dismiss = (id) => toasts.update((l) => l.filter((x) => x.id !== id));
</script>

<div class="toasts {$session?.toast ?? ''}" role="status" aria-live="polite" aria-atomic="false">
	{#each $toasts as m (m.id)}
		<div class="toast card {m.kind}" role={m.kind === 'error' ? 'alert' : undefined}>
			{#if m.kind === 'error' || m.kind === 'warn'}<AlertTriangle size={18} aria-hidden="true" />{:else}<CheckCircle2 size={18} aria-hidden="true" />{/if}
			<span class="grow">{#if m.kind === 'ok'}<b class="sc">{$t('common.success')}</b>{/if}{m.message}</span>
			<button class="x" onclick={() => dismiss(m.id)} aria-label={$t('common.dismiss')}><X size={14} /></button>
		</div>
	{/each}
</div>

<style>
	.toasts { position: fixed; right: 20px; top: 72px; display: flex; flex-direction: column; gap: 8px; z-index: 80; width: 406px; max-width: calc(100vw - 20px); }
	.top-left { right: auto; left: 20px; } .top-center, .bottom-center { right: auto; left: 50%; transform: translateX(-50%); }
	.bottom-left, .bottom-center, .bottom-right { top: auto; bottom: 20px; flex-direction: column-reverse; } .bottom-left { right: auto; left: 20px; }
	.toast { display: flex; gap: 10px; align-items: flex-start; padding: 14px 10px 14px 60px; min-height: 52px; box-shadow: var(--shadow-lg); border: 1px solid var(--green); border-radius: 4px; position: relative; font-size: 14px; }
	.toast::before { content: ''; position: absolute; inset: 0 auto 0 0; width: 46px; background: var(--green); }
	.toast > :global(svg:first-child) { position: absolute; left: 14px; top: 16px; margin: 0 !important; color: #fff !important; }
	.toast.error { border-color: var(--red); }
	.toast.error::before { background: var(--red); }
	.toast.warn { border-color: var(--amber); }
	.toast.warn::before { background: var(--amber); }
	.sc { margin-right: 4px; }
	.x { background: none; border: 0; color: var(--muted); cursor: pointer; padding: 2px; border-radius: 4px; display: inline-flex; }
	.x:hover { color: var(--text); background: var(--card-2); }
	@media (max-width: 600px) { .toasts { left: 10px; right: 10px; width: auto; transform: none; } }
</style>
