<script>
	// Encryption: the account's GnuPG keys; create, import, view and delete.
	import { KeySquare, Trash2, Eye, CircleArrowLeft } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import PasswordPair from '$lib/components/PasswordPair.svelte';

	let data = $state(null), view = $state('main'), busy = $state(false), armored = $state(''), shown = $state(null);
	const blank = () => ({ name: '', email: '', comment: '', pw: '', exp: 'in', n: 1, unit: 'y', size: 'rsa4096' });
	let g = $state(blank());
	const keys = $derived(data?.keys ?? []);
	async function run(fn, done) { busy = true; try { await fn(); done && ok(done); } catch (e) { showErr(e); } busy = false; }
	run(async () => { data = await api.get('/user/gpg'); });
	const generate = (e) => { e.preventDefault(); run(async () => { data = await api.post('/user/gpg/generate', { name: g.name, email: g.email, comment: g.comment, algo: g.size, expire: g.exp === 'no' ? '0' : g.n + g.unit, passphrase: g.pw }); g = blank(); }, 'v11.gpg_generated'); };
	const add = (e) => { e.preventDefault(); run(async () => { data = await api.post('/user/gpg/import', { armored }); armored = ''; view = 'main'; }, 'v11.gpg_imported'); };
	const show = (k) => run(async () => { shown = { k, text: (await api.get('/user/gpg/' + k.fingerprint + '/export')).armored }; view = 'show'; scrollTo(0, 0); });
	const del = (k) => ask('v11.gpg_delete_confirm', { id: k.key_id }) && run(async () => { data = await api.del('/user/gpg/' + k.fingerprint); }, 'common.deleted');
</script>

{#snippet list(l, title, empty)}<h2>{$t(title)}</h2>
	<div class="tw"><table class="ct"><thead><tr><th>{$t('enc.who')}</th><th>{$t('v11.key_id')}</th><th>{$t('enc.size')}</th><th>{$t('v11.created')}</th><th>{$t('v11.expires')}</th><th>{$t('common.actions')}</th></tr></thead>
		<tbody>{#each l as k (k.fingerprint)}<tr><td>{k.uids.join(', ')}</td><td>{k.key_id}</td><td>{k.algo}{k.bits ? ' ' + k.bits : ''}</td><td>{k.created ? $fmt.date(k.created) : ''}</td><td>{k.expires ? $fmt.date(k.expires) : $t('v11.never')}</td>
			<td><button class="linkbtn" onclick={() => show(k)}><Eye size={13} /> {$t('enc.view')}</button> &nbsp; <button class="linkbtn" onclick={() => del(k)}><Trash2 size={13} /> {$t('common.delete')}</button></td></tr>
		{:else}<tr><td colspan="6" class="none">{$t(data ? empty : 'common.loading')}</td></tr>{/each}</tbody></table></div>{/snippet}
{#snippet back()}<p class="ret"><button type="button" class="linkbtn e" onclick={() => (view = 'main')}><CircleArrowLeft size={14} /> {$t('dlv.back')}</button></p>{/snippet}

<PageHead title={$t('tools.encryption')} icon={KeySquare} />
<div class="cl">
{#if view === 'main'}
	<p>{$t('enc.lead')}</p>
	{#if data?.status === 'not_installed'}<p class="badge amber" role="status">{$t('v11.not_installed')} {data.reason}</p>{/if}
	<form onsubmit={generate}>
		<h2 class="first">{$t('enc.create')}</h2>
		<label for="gn"><b>{$t('enc.name')}</b></label><input id="gn" class="w gap" bind:value={g.name} required minlength="5" maxlength="80" />
		<label for="ge"><b>{$t('enc.email')}</b></label><input id="ge" class="w gap" type="email" bind:value={g.email} required maxlength="254" />
		<label for="gc"><b>{$t('enc.comment')}</b></label><input id="gc" class="w gap" bind:value={g.comment} maxlength="80" />
		<PasswordPair bind:value={g.pw} id="gp" />
		<fieldset><legend>{$t('enc.expires')}</legend>
			<div class="r"><input type="radio" name="ex" value="in" bind:group={g.exp} aria-label={$t('enc.expires_in')} /> <input class="n" type="number" min="1" max="9999" required={g.exp === 'in'} bind:value={g.n} aria-label={$t('enc.expires_in')} />
				<select bind:value={g.unit} aria-label={$t('enc.unit')}>{#each ['d', 'w', 'm', 'y'] as x}<option value={x}>{$t('enc.u_' + x)}</option>{/each}</select></div>
			<label class="r"><input type="radio" name="ex" value="no" bind:group={g.exp} /> {$t('enc.no_expiry')}</label></fieldset>
		<label for="gs"><b>{$t('enc.size')}</b></label><select id="gs" class="w" bind:value={g.size}>{#each ['2048', '3072', '4096'] as n}<option value={'rsa' + n}>{n}</option>{/each}</select>
		<p class="muted">{$t('enc.slow')}</p>
		<button class="btn primary sh" aria-busy={busy} disabled={busy}>{$t('enc.generate')}</button>
	</form>
	<h2>{$t('enc.import')}</h2><p>{$t('enc.import_text')}</p><p><button class="linkbtn" onclick={() => { view = 'import'; scrollTo(0, 0); }}>{$t('enc.import_link')}</button></p>
	{@render list(keys, 'enc.public', 'enc.public_none')}
	{@render list(keys.filter((k) => k.secret), 'enc.private', 'enc.private_none')}
{:else if view === 'import'}
	<h2 class="first">{$t('enc.import_link')}</h2><p>{$t('enc.paste')}</p>
	<form onsubmit={add}><textarea class="k" rows="14" required spellcheck="false" bind:value={armored} aria-label={$t('enc.paste')} placeholder="-----BEGIN PGP PUBLIC KEY BLOCK-----"></textarea><button class="btn primary sh" aria-busy={busy} disabled={busy}>{$t('enc.import_do')}</button></form>
	{@render back()}
{:else}
	<h2 class="first">{shown.k.uids[0] ?? shown.k.key_id}</h2><p>{shown.k.fingerprint}</p>
	<textarea class="k" rows="22" readonly aria-label={$t('enc.public')}>{shown.text}</textarea>
	{@render back()}
{/if}
</div>

<style>
	fieldset { border: 0; padding: 0; margin: 14px 0 20px; } legend { font-weight: 600; padding: 0; margin-bottom: 8px; } .r { display: flex; gap: 8px; align-items: center; margin-bottom: 8px; } .n { width: 80px; } .r select { width: 120px; }
	.k { display: block; width: 700px; max-width: 100%; font-family: monospace; font-size: 12px; margin-bottom: 16px; } .e { display: inline-flex; gap: 5px; align-items: center; } .ret { margin: 40px 0 0; }
</style>
