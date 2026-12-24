<script>
	// Questions asked at a login from an unknown address, and the list of known addresses. Both panels.
	import { CircleHelp } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { u } from '$lib/nav.js';
	import { session, loadSession } from '$lib/stores.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	let d = $state(null), view = $state(''), items = $state([]), ip = $state(''), busy = $state(false);
	const forced = $derived($session?.must === 'questions');
	const SAMPLES = ['school', 'pet', 'street', 'teacher', 'city', 'book', 'job', 'friend'];
	api.get('/account/questions').then((r) => { d = r; if (forced) edit(); }).catch(showErr);
	function edit() { items = Array.from({ length: d.count }, (_, i) => ({ question: d.questions[i] ?? $t('sq.s_' + SAMPLES[i]), answer: '' })); view = 'questions'; }
	async function save(e) {
		e.preventDefault(); busy = true;
		try { d = await api.put('/account/questions', { items }); ok('sq.saved'); view = ''; await loadSession(); } catch (err) { showErr(err); }
		busy = false;
	}
	async function add(e) {
		e.preventDefault(); busy = true;
		try { d = await api.post('/account/questions/ips', { ip }); ip = ''; } catch (err) { showErr(err); }
		busy = false;
	}
	async function del(x) {
		if (!ask('sq.ip_sure', { ip: x })) return;
		try { d = await api.del('/account/questions/ips?ip=' + encodeURIComponent(x)); } catch (err) { showErr(err); }
	}
</script>

<PageHead title={$t('tools.security_questions')} icon={CircleHelp} />
<div class="sq">
	{#if !d}<p class="muted">{$t('common.loading')}</p>
	{:else if view === 'questions'}
		{#if forced}<div class="callout">{$t('sq.forced')}</div>{/if}
		<p>{$t('sq.edit_text')}</p>
		<form onsubmit={save}>
			<datalist id="sq-l">{#each SAMPLES as s}<option value={$t('sq.s_' + s)}></option>{/each}</datalist>
			{#each items as q, i}
				<label for="q{i}"><b>{$t('sq.question', { n: i + 1 })}</b></label><input id="q{i}" list="sq-l" bind:value={q.question} required maxlength="200" />
				<label for="a{i}">{$t('sq.answer')}</label><input id="a{i}" bind:value={q.answer} required minlength="3" maxlength="200" autocomplete="off" />
			{/each}
			<button class="btn primary" disabled={busy} aria-busy={busy}>{$t('common.save')}</button>
			{#if !forced}<button type="button" class="linkbtn" onclick={() => (view = '')}>{$t('common.back')}</button>{/if}
		</form>
	{:else if view === 'ips'}
		<p>{$t('sq.ips_text', { ip: d.client_ip })}</p>
		<form class="line" onsubmit={add}><label for="sq-ip"><b>{$t('sq.ip')}</b></label><input id="sq-ip" bind:value={ip} required maxlength="49" placeholder="192.0.2.0/24" /><button class="btn primary" disabled={busy}>{$t('common.add')}</button></form>
		<table class="lt"><thead><tr><th><b>{$t('sq.ip')}</b></th><th></th></tr></thead><tbody>
			{#each d.ips as x}<tr><td>{x}</td><td><div class="acts"><button class="linkbtn" onclick={() => del(x)}>{$t('common.delete')}</button></div></td></tr>
			{:else}<tr><td class="empty" colspan="2">{$t('sq.no_ips')}</td></tr>{/each}</tbody></table>
		<p><button class="linkbtn" onclick={() => (view = '')}>{$t('common.back')}</button></p>
	{:else}
		{#if !d.policy}<div class="callout info">{$t('sq.off')}{#if $session?.user?.role === 'admin'}{' '}<a href={u('/security-policies')}>{$t('tools.security_policies')}</a>{/if}</div>{/if}
		<p>{$t('sq.intro')}</p>
		<h4>{$t(d.questions.length ? 'sq.set' : 'sq.setup')}</h4>
		<button class="btn primary" onclick={edit}>{$t('sq.edit')}</button>
		<h4>{$t('sq.manage_ips')}</h4>
		<button class="btn primary" onclick={() => (view = 'ips')}>{$t('sq.ips')}</button>
	{/if}
</div>

<style>
	.sq { padding: 0 16px; } h4 { margin: 24px 0 10px; font-size: 13px; font-weight: 700; }
	form:not(.line) { max-width: 480px; } form:not(.line) label { display: block; margin: 0 0 4px; } form:not(.line) input { margin-bottom: 12px; } form input[id^='a'] { margin-bottom: 26px !important; }
	.line { display: flex; gap: 10px; align-items: center; margin: 16px 0; } .line input { max-width: 260px; } .line label { margin: 0; }
</style>
