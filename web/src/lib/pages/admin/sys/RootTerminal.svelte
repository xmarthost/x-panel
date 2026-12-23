<script>
	import { Terminal } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { sessionBase } from '$lib/nav.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import TermView from '$lib/components/TermView.svelte';
	let pw = $state('');
	let id = $state('');
	let busy = $state(false);
	async function open(e) {
		e.preventDefault();
		busy = true;
		try { id = (await api.post('/admin/terminal', { password: pw, cols: 120, rows: 32 })).id; } catch (err) { showErr(err); }
		pw = ''; busy = false;
	}
</script>

<PageHead title={$t('tools.root_terminal')} desc={$t('sys.term_desc')} icon={Terminal} />
{#if id}
	<TermView url={sessionBase() + '/api/v1/admin/terminal/ws?id=' + id} onclose={() => (id = '')} />
{:else}
	<form class="card" onsubmit={open}><div class="card-body" style="max-width:420px">
		<div class="alert warn">{$t('sys.term_warn')}</div>
		<label class="field"><span>{$t('sys.root_password')}</span><input type="password" bind:value={pw} autocomplete="current-password" required /></label>
		<button class="btn primary" disabled={busy}>{$t('sys.term_open')}</button>
	</div></form>
{/if}
