<script>
	// Cron Jobs: the mail address for the output, a new job, the present jobs with editing in the row.
	import { TriangleAlert, Pencil, Trash2 } from '@lucide/svelte';
	import { u } from '$lib/nav.js';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import { cronFieldProblem, cronCommandProblem, CRON_FIELDS } from '$lib/validate.js';
	import { customValidity } from '$lib/a11y.js';

	const KEYS = Object.keys(CRON_FIELDS);
	const blank = () => ({ minute: '', hour: '', dom: '', month: '', dow: '', command: '' });
	let data = $state(null), email = $state(''), more = $state(false), form = $state(blank()), tried = $state(false), busy = $state(''), common = $state('');
	let edit = $state(null); // { id, ...fields }
	const PRESETS = [
		['once_minute', '* * * * *'], ['every_5', '*/5 * * * *'], ['twice_hour', '0,30 * * * *'], ['hourly', '0 * * * *'], ['twice_daily', '0 0,12 * * *'],
		['daily', '0 0 * * *'], ['weekly', '0 0 * * 0'], ['half_month', '0 0 1,15 * *'], ['monthly', '0 0 1 * *'], ['yearly', '0 0 1 1 *']
	];
	const COMMON = {
		minute: ['*', '*/2', '*/5', '*/10', '*/15', '0,30'], hour: ['*', '*/2', '*/3', '*/4', '*/6', '0,12'], dom: ['*', '*/2', '1,15'],
		month: ['*', '*/2', '*/4', '1,7'], dow: ['*', '1-5', '0,6', '1,3,5', '2,4']
	};
	const lang = document.documentElement.lang || 'en';
	const one = (k, n) => k === 'month' ? new Intl.DateTimeFormat(lang, { month: 'long' }).format(new Date(2024, n - 1, 1))
		: k === 'dow' ? new Intl.DateTimeFormat(lang, { weekday: 'long' }).format(new Date(2024, 8, 1 + n)) // 1 September 2024 is a Sunday
			: k === 'hour' ? new Intl.DateTimeFormat(lang, { hour: 'numeric', minute: '2-digit' }).format(new Date(2024, 0, 1, n))
				: k === 'minute' ? ':' + String(n).padStart(2, '0') : String(n);
	const single = Object.fromEntries(KEYS.map((k) => [k, Array.from({ length: (k === 'dow' ? 6 : CRON_FIELDS[k].max) - CRON_FIELDS[k].min + 1 }, (_, i) => CRON_FIELDS[k].min + i)]));
	const LISTS = Object.fromEntries(KEYS.map((k) => [k, new Set([...COMMON[k], ...single[k].map(String)])]));
	const hint = (k) => CRON_FIELDS[k].min + '–' + CRON_FIELDS[k].max;
	const check = (f) => ({ ...Object.fromEntries(KEYS.map((k) => [k, cronFieldProblem(String(f[k]).trim(), k)])), command: /[\r\n]/.test(f.command.trim()) ? 'cron.multiline' : cronCommandProblem(f.command) });
	const bad = $derived(check(form)), badEdit = $derived(edit ? check(edit) : {});
	const wrong = (p) => Object.values(p).some(Boolean);
	const body = (f) => ({ ...Object.fromEntries(KEYS.map((k) => [k, String(f[k]).trim()])), command: f.command.trim() });
	const home = $derived(data?.home ?? '/home/user');

	async function load() { try { const d = await api.get('/user/cron'); if (!data) email = d.email; data = d; } catch (e) { showErr(e); data ??= { jobs: [], email: '', php: [] }; } }
	load();
	async function run(what, fn, msg) { busy = what; try { await fn(); ok(msg); await load(); return true; } catch (e) { showErr(e); } finally { busy = ''; } }
	function preset(e) { const p = e.currentTarget.value.split(' '); if (p.length === 5) KEYS.forEach((k, i) => (form[k] = p[i])); }
	async function add(e) { e.preventDefault(); tried = true; if (!wrong(bad) && await run('add', () => api.post('/user/cron', body(form)), 'cron.added')) { form = blank(); common = ''; tried = false; } }
	async function save() { if (!wrong(badEdit) && await run('edit', () => api.put('/user/cron/' + edit.id, body(edit)), 'cron.saved')) edit = null; }
	const del = (j) => ask('cron.confirm_delete') && run('del', () => api.del('/user/cron/' + j.id), 'common.deleted');
	const saveEmail = (e) => { e.preventDefault(); run('mail', () => api.put('/user/cron/email', { email }), 'common.saved'); };
</script>

<PageHead title={$t('cron.title')} />
<div class="cl">
	<p>{$t('cron.lead')}</p>
	<div class="alert warn"><TriangleAlert size={16} aria-hidden="true" /><div><b>{$t('cron.warning')}</b> {$t('cron.warning_text')}</div></div>

	<h2 class="s">{$t('cron.email')}</h2>
	<p>{$t('cron.email_text')} {#if more}{$t('cron.email_more')} <code>&gt;/dev/null 2&gt;&amp;1</code> {$t('cron.email_more2')} <code class="ex">/usr/bin/php {home}/public_html/cron.php &gt;/dev/null 2&gt;&amp;1</code>{/if} <button class="linkbtn" aria-expanded={more} onclick={() => (more = !more)}>{$t(more ? 'cron.less' : 'cron.more')} »</button></p>
	<form onsubmit={saveEmail}>
		<b>{$t('cron.current_email')}</b><p class="em">{data?.email || $t('cron.no_email')}</p>
		<label for="ce"><b>{$t('cron.email_label')}</b></label><input id="ce" class="w" type="email" bind:value={email} />
		<div><button class="btn primary" disabled={busy === 'mail'} aria-busy={busy === 'mail'}>{$t('cron.update_email')}</button></div>
	</form>

	<h2 class="s">{$t('cron.add')}</h2>
	<div class="well"><p>{$t('cron.php_text')}</p><b>{$t('cron.php_general')}</b><code class="ex">/usr/bin/php {home}/public_html/path/to/cron/script</code>
		{#if data?.php?.length}<b>{$t('cron.php_domain')}</b>{#each data.php as p}<code class="ex">{p.path} {home}/domain_path/path/to/cron/script</code>{/each}<p class="l">{$t('cron.php_note')} <a href={u('/php')}>{$t('php.title')}</a>.</p>{/if}</div>
	<form onsubmit={add} novalidate>
		<label for="cc"><b>{$t('cron.common')}</b></label>
		<select id="cc" class="w" bind:value={common} onchange={preset}><option value="">{$t('cron.choose')}</option>{#each PRESETS as [k, v]}<option value={v}>{$t('cron.p_' + k)} ({v})</option>{/each}</select>
		{#each KEYS as k}
			<label for="c-{k}"><b>{$t('cron.' + k)}</b></label>
			<div class="ln"><input id="c-{k}" bind:value={form[k]} data-max="40" autocapitalize="off" spellcheck="false" aria-invalid={tried && bad[k] ? 'true' : undefined} use:customValidity={bad[k] ? [bad[k], { range: hint(k) }] : null} />
				<select aria-label="{$t('cron.' + k)}: {$t('cron.common')}" value={LISTS[k].has(form[k]) ? form[k] : ''} onchange={(e) => { if (e.currentTarget.value) form[k] = e.currentTarget.value; }}><option value="">{$t('cron.choose')}</option>
					<optgroup label={$t('cron.common')}>{#each COMMON[k] as v}<option value={v}>{$t(`cron.o_${k}_${v.replace(/[^0-9]+/g, '_').replace(/^_$/, 'all')}`)} ({v})</option>{/each}</optgroup>
					<optgroup label={$t('cron.g_' + k)}>{#each single[k] as n}<option value={String(n)}>{one(k, n)}{k === 'dom' ? '' : ` (${n})`}</option>{/each}</optgroup></select></div>
			{#if tried && bad[k]}<small class="field-err">{$t(bad[k], { range: hint(k) })}</small>{/if}
		{/each}
		<label for="c-cmd"><b>{$t('cron.command')}</b></label><input id="c-cmd" class="w" bind:value={form.command} autocapitalize="off" spellcheck="false" aria-invalid={tried && bad.command ? 'true' : undefined} use:customValidity={bad.command} />
		{#if tried && bad.command}<small class="field-err">{$t(bad.command)}</small>{/if}
		<div class="go"><button class="btn primary" disabled={busy === 'add'} aria-busy={busy === 'add'}>{$t('cron.add')}</button></div>
	</form>

	<h2 class="s">{$t('cron.current')}</h2>
	<div class="tw"><table class="ct"><thead><tr>{#each KEYS as k}<th>{$t('cron.' + k)}</th>{/each}<th>{$t('cron.command')}</th><th>{$t('common.actions')}</th></tr></thead>
		<tbody>{#each data?.jobs ?? [] as j (j.id)}
			{#if edit?.id === j.id}<tr>{#each KEYS as k}<td><input class="sm" bind:value={edit[k]} aria-label={$t('cron.' + k)} aria-invalid={badEdit[k] ? 'true' : undefined} title={badEdit[k] ? $t(badEdit[k], { range: hint(k) }) : undefined} autocapitalize="off" spellcheck="false" /></td>{/each}
				<td><input class="cm" bind:value={edit.command} aria-label={$t('cron.command')} aria-invalid={badEdit.command ? 'true' : undefined} spellcheck="false" />{#if wrong(badEdit)}<small class="field-err">{#each [...KEYS, 'command'].filter((k) => badEdit[k]).slice(0, 1) as k}{$t('cron.' + k)}: {$t(badEdit[k], { range: k === 'command' ? '' : hint(k) })}{/each}</small>{/if}</td>
				<td class="ac"><button class="btn primary sm" disabled={!!busy || wrong(badEdit)} aria-busy={busy === 'edit'} onclick={save}>{$t('cron.edit_line')}</button> <button class="linkbtn" onclick={() => (edit = null)}>{$t('common.cancel')}</button></td></tr>
			{:else}<tr>{#each KEYS as k}<td>{j[k]}</td>{/each}<td class="cmd">{j.command}</td>
				<td class="ac"><button class="linkbtn" onclick={() => (edit = { ...j })} aria-label={$t('cron.edit_named', { cmd: j.command })}><Pencil size={13} /> {$t('common.edit')}</button> &nbsp; <button class="linkbtn" disabled={!!busy} onclick={() => del(j)} aria-label={$t('cron.delete_named', { cmd: j.command })}><Trash2 size={13} /> {$t('common.delete')}</button></td></tr>{/if}
		{:else}<tr><td colspan="7" class="none">{$t(data ? 'cron.none' : 'common.loading')}</td></tr>{/each}</tbody></table></div>
</div>

<style>
	.s { margin-top: 30px; } .em { margin: 4px 0 14px; } .w { margin-bottom: 14px; } form > .w { display: block; }
	.well { background: var(--card-2); border: 1px solid var(--border); border-radius: 4px; padding: 16px 19px; margin-bottom: 20px; } .well p { margin: 0 0 10px; } .well .l { margin: 10px 0 0; } .ex { display: block; margin: 5px 0 12px; overflow-wrap: anywhere; }
	.ln { display: flex; gap: 29px; margin-bottom: 14px; } .ln input { width: 165px; height: 34px; } .ln select { width: 359px; height: 34px; min-width: 0; } form small { display: block; margin: -9px 0 12px; } .go { margin-top: 6px; }
	.sm { width: 62px; height: 30px; padding: 3px 6px; } .cm { width: 100%; height: 30px; } .cmd { overflow-wrap: anywhere; } .ac { white-space: nowrap; }
</style>
