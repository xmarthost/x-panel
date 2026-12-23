<script>
	// Basic Mode (a table of settings) and Editor Mode (text) for one set of PHP settings.
	//   keys, effective: setting names and the values in force; settings: what is set here; content: the text (null = made from the settings)
	//   save({settings}) or save({content}) stores it. Used by the account's and the administrator's MultiPHP INI Editor.
	import { t } from '$lib/i18n/index.js';
	import { showErr } from '$lib/util.js';
	let { mode = 'basic', keys = [], settings = {}, effective = {}, content = null, cap = 0, save, busy = false } = $props();
	const SWITCH = ['display_errors', 'log_errors', 'zlib.output_compression'];
	const on = (v) => /^(on|1|true|yes)$/i.test(v ?? '');
	const text0 = () => content ?? keys.filter((k) => settings[k]).map((k) => k + ' = ' + settings[k] + '\n').join('');
	// svelte-ignore state_referenced_locally
	let form = $state(Object.fromEntries(keys.map((k) => [k, settings[k] ?? ''])));
	let text = $state(text0());
	let lines = $derived(text.split('\n').length);
	let gutter = $state();
	function flip(k) { form[k] = on(form[k] || effective[k]) ? 'Off' : 'On'; }
	function parse() {
		const out = {};
		for (const [i, raw] of text.split('\n').entries()) {
			const l = raw.trim();
			if (!l || l.startsWith(';')) continue;
			const m = l.match(/^([\w.]+)\s*=\s*"?([^";]*)"?\s*(;.*)?$/);
			if (!m) { showErr({ code: 'php_ini_line', message: String(i + 1) }); return null; }
			out[m[1]] = m[2].trim();
		}
		return out;
	}
	function store(e) {
		e.preventDefault();
		if (mode === 'basic') return save({ settings: { ...form } });
		if (content !== null) return save({ content: text });
		const s = parse();
		if (s) save({ settings: s });
	}
</script>

<form onsubmit={store}>
	{#if mode === 'basic'}
		<div class="tw"><table class="table ini">
			<thead><tr><th>{$t('ini.directive')}</th><th>{$t('ini.information')}</th><th>{$t('ini.setting')}</th></tr></thead>
			<tbody>{#each keys as k}<tr>
				<td><label for={'i-' + k}>{k}</label></td>
				<td class="info">{$t('ini.about_' + k.replace('.', '_'), { mb: cap || '∞' })}</td>
				<td class="set">{#if SWITCH.includes(k)}{@const v = on(form[k] || effective[k])}
					<button type="button" id={'i-' + k} class="sw" class:on={v} role="switch" aria-checked={v} onclick={() => flip(k)}><i></i></button> {$t(v ? 'ini.enabled' : 'ini.disabled')}
				{:else}<input id={'i-' + k} bind:value={form[k]} placeholder={effective[k]} maxlength="64" spellcheck="false" autocapitalize="off" />{/if}</td>
			</tr>{/each}</tbody>
		</table></div>
		<button class="btn primary" style="margin-top:14px" disabled={busy}>{$t('ini.apply')}</button>
	{:else}
		<div class="right" style="margin-bottom:10px"><button class="btn primary" disabled={busy}>{$t('common.save')}</button></div>
		<div class="ed"><div class="gut" bind:this={gutter} aria-hidden="true">{#each { length: lines } as _, i}<div>{i + 1}</div>{/each}</div>
			<textarea bind:value={text} spellcheck="false" aria-label={$t('ini.editor')} onscroll={(e) => (gutter.scrollTop = e.currentTarget.scrollTop)} wrap="off"></textarea></div>
	{/if}
</form>

<style>
	.ini td { vertical-align: middle; }
	.info { color: var(--text-2); }
	.set { width: 230px; white-space: nowrap; }
	.set input { width: 190px; }
	.sw { width: 34px; height: 18px; border: 0; border-radius: 10px; background: var(--border-strong); position: relative; cursor: pointer; vertical-align: middle; margin-right: 6px; padding: 0; }
	.sw i { position: absolute; left: 2px; top: 2px; width: 14px; height: 14px; border-radius: 50%; background: #fff; transition: left 0.12s; }
	.sw.on { background: var(--primary); }
	.sw.on i { left: 18px; }
	.ed { display: flex; border: 1px solid var(--border-strong); height: 460px; background: var(--card); }
	.gut { width: 44px; overflow: hidden; background: var(--card-2); color: var(--muted); text-align: right; padding: 8px 8px 8px 0; font: 13px/20px var(--mono); }
	textarea { flex: 1; border: 0; resize: none; padding: 8px; font: 13px/20px var(--mono); background: none; border-radius: 0; }
</style>
