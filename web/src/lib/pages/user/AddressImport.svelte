<script>
	// Address Importer: mailboxes or forwarders from a CSV or Excel file.
	import { Import, Check, X, Loader2 } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, errText } from '$lib/util.js';
	import { readTable } from '$lib/sheet.js';
	import { UNLIMITED } from '$lib/limits.js';
	import PageHead from '$lib/components/PageHead.svelte';

	let kind = $state('accounts'), step = $state('file'), file = $state(null), header = $state(true), rows = $state([]), map = $state({}), items = $state([]), domains = $state([]), dom = $state(''), busy = $state(false);
	const FIELDS = $derived(kind === 'accounts' ? ['email', 'password', 'quota'] : ['source', 'target']);
	const body = $derived(header ? rows.slice(1) : rows);
	const cols = $derived(Math.max(0, ...rows.map((r) => r.length)));
	api.get('/user/email/accounts').then((r) => { domains = r.domains; dom = domains[0] ?? ''; }, showErr);
	const WORDS = { email: /mail|address|user|account/i, password: /pass/i, quota: /quota|size|limit/i, source: /source|from|address|mail/i, target: /target|dest|forward|^to$/i };

	async function next(e) {
		e.preventDefault(); busy = true;
		try {
			rows = await readTable(file[0]);
			if (!rows.length) throw 0;
			header = !rows[0].some((c) => c.includes('@'));
			const used = new Set();
			map = Object.fromEntries(FIELDS.map((f, i) => {
				let c = header ? rows[0].findIndex((h, j) => !used.has(j) && WORDS[f].test(h)) : -1;
				if (c < 0) c = i < cols && !used.has(i) ? i : -1;
				used.add(c); return [f, c];
			}));
			step = 'map';
		} catch { showErr({ code: 'import_file_invalid' }); }
		busy = false;
	}
	const cell = (r, f) => (map[f] >= 0 ? (r[map[f]] ?? '').trim() : '');
	const full = (a) => (a && !a.includes('@') ? a + '@' + dom : a).toLowerCase();
	function review(e) {
		e.preventDefault();
		items = body.map((r) => {
			if (kind === 'forwarders') return { a: full(cell(r, 'source')), b: cell(r, 'target'), on: true, st: '' };
			const q = cell(r, 'quota');
			return { a: full(cell(r, 'email')), pw: cell(r, 'password'), q: /^\d+$/.test(q) && Number(q) > 0 ? Number(q) : q ? UNLIMITED : undefined, on: true, st: '' };
		}).filter((x) => x.a);
		step = 'review';
	}
	async function start() {
		busy = true; step = 'run';
		for (const x of items.filter((x) => x.on)) {
			x.st = 'busy';
			const [local, domain] = [x.a.slice(0, x.a.lastIndexOf('@')), x.a.slice(x.a.lastIndexOf('@') + 1)];
			for (let wait = 0; ; wait++) {
				try {
					if (kind === 'accounts') await api.post('/user/email/accounts', { local, domain, password: x.pw, ...(x.q === undefined ? {} : { quota_mb: x.q }) });
					else await api.post('/user/email/forwarders', { source: local, domain, destination: x.b });
					x.st = 'ok'; x.pw = '';
				} catch (e) {
					if (e.status === 429 && wait < 5) { await new Promise((r) => setTimeout(r, 5000)); continue; }
					x.st = 'fail'; x.err = errText(e);
				}
				break;
			}
		}
		busy = false;
	}
	const count = (s) => items.filter((x) => x.st === s).length;
	function again() { step = 'file'; file = null; rows = []; items = []; }
</script>

<PageHead title={$t('tools.address_importer')} icon={Import} />
<div class="cl">
	<p>{$t('imp.lead')}</p>
{#if step === 'file'}
	<form onsubmit={next}>
		<h2 class="first">{$t('imp.step1')}</h2>
		<fieldset><legend>{$t('imp.what')}</legend>{#each ['accounts', 'forwarders'] as k}<label class="r"><input type="radio" name="k" value={k} bind:group={kind} /> {$t('imp.' + k)}</label>{/each}</fieldset>
		<h2>{$t('imp.step2')}</h2><p>{$t('imp.file_text')}</p><p class="muted">{$t(kind === 'accounts' ? 'imp.cols_accounts' : 'imp.cols_forwarders')}</p>
		<input type="file" accept=".csv,.txt,.xlsx" required bind:files={file} aria-label={$t('imp.step2')} />
		<p class="nx"><button class="btn primary sh" aria-busy={busy} disabled={busy || !file?.length}>{$t('imp.next')}</button></p>
	</form>
{:else if step === 'map'}
	<form onsubmit={review}>
		<h2 class="first">{$t('imp.step3')}</h2>
		<label class="r"><input type="checkbox" bind:checked={header} /> {$t('imp.header')}</label>
		{#each FIELDS as f}<label for={'m-' + f}><b>{$t('imp.f_' + f)}</b></label><select id={'m-' + f} class="w" bind:value={map[f]} required>{#if f === 'quota'}<option value={-1}>{$t('imp.f_none')}</option>{/if}{#each { length: cols } as _, i}<option value={i}>{header && rows[0][i] ? rows[0][i] : $t('imp.column', { n: i + 1 })}</option>{/each}</select>{/each}
		<label for="md"><b>{$t('imp.domain')}</b></label><select id="md" class="w" bind:value={dom}>{#each domains as d}<option>{d}</option>{/each}</select>
		<button class="btn primary sh" disabled={!body.length}>{$t('imp.next')}</button> <button type="button" class="btn sh" onclick={again}>{$t('common.back')}</button>
	</form>
{:else}
	<h2 class="first">{$t(step === 'review' ? 'imp.step4' : busy ? 'imp.running' : 'imp.done')}</h2>
	{#if step === 'run'}<p role="status">{$t('imp.result', { ok: count('ok'), fail: count('fail'), total: items.filter((x) => x.on).length })}</p>{/if}
	<div class="tw"><table class="ct"><thead><tr><th class="c"></th><th>{$t(kind === 'accounts' ? 'imp.f_email' : 'imp.f_source')}</th><th>{$t(kind === 'accounts' ? 'imp.f_quota' : 'imp.f_target')}</th><th>{$t('common.status')}</th></tr></thead>
		<tbody>{#each items as x}<tr><td><input type="checkbox" bind:checked={x.on} disabled={step === 'run'} aria-label={x.a} /></td><td>{x.a}</td><td>{kind === 'forwarders' ? x.b : x.q === undefined ? $t('imp.q_default') : x.q === UNLIMITED ? $t('imp.q_unlimited') : x.q}</td>
			<td>{#if x.st === 'ok'}<span class="ok"><Check size={14} /> {$t('imp.created')}</span>{:else if x.st === 'fail'}<span class="bad"><X size={14} /> {x.err}</span>{:else if x.st === 'busy'}<Loader2 size={14} class="spin" />{/if}</td></tr>
		{:else}<tr><td colspan="4" class="none">{$t('imp.empty')}</td></tr>{/each}</tbody></table></div>
	<p class="nx">{#if step === 'review'}<button class="btn primary sh" disabled={!items.some((x) => x.on)} onclick={start}>{$t('imp.start')}</button> <button class="btn sh" onclick={() => (step = 'map')}>{$t('common.back')}</button>{:else if !busy}<button class="btn sh" onclick={again}>{$t('imp.again')}</button>{/if}</p>
{/if}
</div>

<style>
	fieldset { border: 0; padding: 0; margin: 0; } legend { font-weight: 600; padding: 0; margin-bottom: 8px; } .r { display: flex !important; gap: 7px; align-items: center; margin-bottom: 10px !important; } .nx { margin-top: 24px !important; } .c { width: 34px; }
	.ok { color: var(--green); } .bad { color: var(--red); }
</style>
