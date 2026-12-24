<script>
	// ON | OFF as a square switch; the change is only made by onchange.
	import { t } from '$lib/i18n/index.js';
	let { on = false, label = '', disabled = false, small = false, onchange } = $props();
</script>

<button type="button" class="oo" class:on class:small role="switch" aria-checked={on} aria-label={label} {disabled} onclick={() => onchange?.(!on)}><span>{on ? $t('common.on_caps') : ''}</span><span>{on ? '' : $t('common.off_caps')}</span></button>

<style>
	.oo { display: inline-flex; width: 80px; height: 26px; padding: 0; border: 1px solid #333; border-radius: 4px; overflow: hidden; background: var(--card); font: inherit; font-size: 12px; color: var(--text); cursor: pointer; flex: none; }
	.oo span { flex: 1; display: grid; place-items: center; } .oo:not(.on) span:last-child { background: #e4e4e4; color: #333; } .oo.on span:first-child { background: #1f5fc4; color: #fff; }
	.small { width: 62px; height: 20px; font-size: 11px; } .oo:disabled { opacity: .6; cursor: default; }
</style>
