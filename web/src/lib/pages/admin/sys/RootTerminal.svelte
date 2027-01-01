<script>
	// Terminal of the server: opens with the login of root; the password is asked only when that login is not at hand.
	import { Terminal } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { sessionBase } from '$lib/nav.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr, errText } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import TermView from '$lib/components/TermView.svelte';
	let pw = $state(''), id = $state(''), busy = $state(true), need = $state(false), closed = $state(false), fail = $state('');
	async function open(password = '') {
		busy = true; closed = false; fail = '';
		try { id = (await api.post('/admin/terminal', { password, cols: 120, rows: 32 })).id; need = false; }
		catch (err) { if (err.code === 'root_password_needed') need = true; else if (need) showErr(err); else fail = errText(err); }
		pw = ''; busy = false;
	}
	open();
</script>

<PageHead title={$t('tools.root_terminal')} icon={Terminal} />
<p class="small">{$t('sys.term_desc')}</p>
{#if id}
	<TermView url={sessionBase() + '/api/v1/admin/terminal/ws?id=' + id} onclose={(opened) => { id = ''; closed = opened; fail = opened ? '' : $t('sys.term_noconn'); }} />
{:else if need}
	<form class="cl" onsubmit={(e) => { e.preventDefault(); open(pw); }}><div style="max-width:420px">
		<p>{$t('sys.term_again')}</p>
		<label class="field"><span>{$t('sys.root_password')}</span><input type="password" bind:value={pw} autocomplete="current-password" required /></label>
		<button class="btn primary" disabled={busy}>{$t('sys.term_open')}</button>
	</div></form>
{:else if busy}<p class="muted" aria-busy="true">{$t('sys.term_wait')}</p>
{:else}
	{#if fail}<div class="alert error">{fail}</div>{:else if closed}<p>{$t('sys.term_closed')}</p>{/if}
	<button class="btn primary" onclick={() => open()}>{$t('sys.term_new')}</button>
{/if}
