<script>
	// One of the three lists of the account: certificates, private keys or signing requests, and the forms that add to it.
	import { Pencil, Trash2, CirclePlus, CircleArrowLeft } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t, fmt, locale } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import { countries } from '$lib/countries.js';
	import PemInput from '$lib/components/PemInput.svelte';
	let { kind, store, reload, install } = $props();
	const blank = () => ({ key: '', names: '', city: '', state: '', country: '', company: '', division: '', email: '', description: '' });
	let cur = $state(null), note = $state(''), busy = $state(''), text = $state(''), tnote = $state(''), type = $state(''), gnote = $state(''), f = $state(blank());
	const list = $derived(store?.[kind] ?? []);
	const kt = (k) => { const s = $t('ssl.kt.' + k); return s === 'ssl.kt.' + k ? k : s; };
	const label = (x) => x.description || x.names?.[0] || x.id.slice(0, 12);
	async function open(x) { try { cur = await api.get(`/user/ssl/store/${kind}/${x.id}`); cur.row = x; note = cur.description ?? ''; } catch (e) { showErr(e); } }
	async function saveNote(e) { e.preventDefault(); busy = 'note'; try { await api.put(`/user/ssl/store/${kind}/${cur.id}`, { description: note }); ok('common.saved'); reload(); } catch (e2) { showErr(e2); } busy = ''; }
	async function drop(x) { if (!ask(kind === 'keys' ? 'ssl.del_key_q' : 'ssl.del_q', { name: label(x) })) return; try { await api.del(`/user/ssl/store/${kind}/${x.id}`); ok('ssl.deleted'); cur = null; reload(); } catch (e) { showErr(e); } }
	async function send(what, url, body, done) { busy = what; try { const r = await api.post(url, body); ok('ssl.added_' + kind); done(); await reload(); if (kind === 'csrs' || what === 'new') open({ id: r.id }); } catch (e) { showErr(e); } busy = ''; }
	const add = (e) => { e.preventDefault(); send('text', '/user/ssl/' + kind, { text, description: tnote }, () => { text = ''; tnote = ''; }); };
	const newKey = (e) => { e.preventDefault(); send('new', '/user/ssl/keys', { type: type || store.key_type, description: gnote }, () => (gnote = '')); };
	function make(e) { e.preventDefault(); const b = { ...f, names: f.names.split(/[\s,]+/).filter(Boolean) }; send('gen', '/user/ssl/' + kind, kind === 'certs' ? { generate: b } : b, () => (f = blank())); }
	const dl = (s, name) => { const a = document.createElement('a'); a.href = URL.createObjectURL(new Blob([s], { type: 'application/x-pem-file' })); a.download = name; a.click(); setTimeout(() => URL.revokeObjectURL(a.href), 5000); };
</script>

{#if cur}
	<h2 class="first">{$t('ssl.one_' + kind)}</h2>
	<form onsubmit={saveNote}><label for="nt"><b>{$t('common.description')}</b></label><input id="nt" class="w" bind:value={note} maxlength="255" /> <button class="btn primary sh" disabled={!!busy} aria-busy={busy === 'note'}>{$t('ssl.save_note')}</button></form>
	{#if cur.cert}<dl><dt>{$t('ssl.names')}</dt><dd>{cur.cert.names.join(', ')}</dd><dt>{$t('ssl.issuer')}</dt><dd>{cur.cert.self_signed ? $t('ssl.self') : cur.cert.issuer}</dd><dt>{$t('ssl.key_type')}</dt><dd>{kt(cur.cert.key_type)}</dd><dt>{$t('ssl.expires')}</dt><dd>{$fmt.dateISO(cur.cert.not_after)}</dd></dl>{:else if cur.subject !== undefined}<dl><dt>{$t('ssl.names')}</dt><dd>{(cur.names ?? []).join(', ')}</dd><dt>{$t('ssl.subject')}</dt><dd>{cur.subject}</dd></dl>{/if}
	{#if kind === 'keys'}<div class="callout">{$t('ssl.key_secret')}</div>{/if}
	<label for="tx"><b>{$t('ssl.encoded')}</b></label><textarea id="tx" class="pem" rows="14" readonly onfocus={(e) => e.currentTarget.select()}>{cur.text}</textarea>
	<p><button class="btn" onclick={() => dl(cur.text, cur.id.slice(0, 12) + { keys: '.key', certs: '.crt', csrs: '.csr' }[kind])}>{$t('common.download')}</button></p>
	<p class="back"><button class="linkbtn" onclick={() => (cur = null)}><CircleArrowLeft size={15} /> {$t('common.go_back')}</button></p>
{:else}
	<h2 class="first">{$t('ssl.h_' + kind)}</h2><p>{$t('ssl.intro_' + kind)}</p>
	<h2>{$t('ssl.on_server_' + kind)}</h2>
	<div class="tw"><table class="ct mid"><thead><tr>{#if kind === 'certs'}<th>{$t('ssl.names')}</th><th>{$t('ssl.issuer')}</th><th>{$t('ssl.expires_utc')}</th><th>{$t('ssl.key_type')}</th><th>{$t('common.description')}</th>{:else if kind === 'keys'}<th>{$t('common.description')}</th><th>ID</th><th>{$t('ssl.key_type')}</th>{:else}<th>{$t('ssl.names')}</th><th>{$t('ssl.created_utc')}</th><th>{$t('common.description')}</th>{/if}<th>{$t('common.actions')}</th></tr></thead>
		<tbody>{#each list as x (x.id)}<tr>
			{#if kind === 'certs'}<td>{#each x.names as n}<div>{n}</div>{/each}</td><td>{x.self_signed ? '– ' + $t('ssl.self') + ' –' : x.issuer}</td><td>{$fmt.dateISO(x.not_after)}</td><td>{kt(x.key_type)}</td><td>{x.description}</td>
			{:else if kind === 'keys'}<td>{x.description}</td><td class="mono">{x.id}</td><td>{kt(x.key_type)}</td>
			{:else}<td>{#each x.names as n}<div>{n}</div>{/each}</td><td>{$fmt.dateISO(new Date(x.created * 1000).toISOString())}</td><td>{x.description}</td>{/if}
			<td class="ac"><button class="linkbtn" onclick={() => open(x)}><Pencil size={13} /> {$t('common.edit')}</button><button class="linkbtn" onclick={() => drop(x)}><Trash2 size={13} /> {$t('common.delete')}</button>{#if kind === 'certs'}<button class="linkbtn" onclick={() => install({ cert: x })}><CirclePlus size={13} /> {$t('ssl.install')}</button>{/if}</td></tr>
		{:else}<tr><td colspan="6" class="none">{$t(store ? 'ssl.empty_' + kind : 'common.loading')}</td></tr>{/each}</tbody></table></div>

	{#if kind === 'keys'}<h2>{$t('ssl.new_key')}</h2><p>{$t('ssl.new_key_text')}</p>
		<form onsubmit={newKey}><label for="kt"><b>{$t('ssl.key_type')}</b></label><select id="kt" class="w" bind:value={type}><option value="">{kt(store?.key_type || store?.key_types?.[0] || 'rsa-2048')} ({$t('ssl.default')})</option>{#each (store?.key_types ?? []).filter((k) => k !== (store.key_type || store.key_types[0])) as k}<option value={k}>{kt(k)}</option>{/each}</select>
			<label for="kd"><b>{$t('common.description')}</b></label><textarea id="kd" class="nt" rows="2" maxlength="255" bind:value={gnote}></textarea><small>{$t('ssl.note_help')}</small><button class="btn primary sh" disabled={!!busy} aria-busy={busy === 'new'}>{$t('ssl.generate')}</button></form>{/if}
	{#if kind !== 'csrs'}<h2>{$t('ssl.up_' + kind)}</h2><p>{$t('ssl.up_text_' + kind)}</p>
		<form onsubmit={add}><PemInput id="tx" bind:value={text} required label={$t('ssl.paste_' + kind)} accept={kind === 'keys' ? '.key,.pem,.txt' : '.crt,.cer,.pem,.txt'} />
			<label for="td"><b>{$t('common.description')}</b></label><textarea id="td" class="nt" rows="2" maxlength="255" bind:value={tnote}></textarea><small>{$t('ssl.note_help')}</small><button class="btn primary sh" disabled={!!busy} aria-busy={busy === 'text'}>{$t('common.save')}</button></form>{/if}
	{#if kind !== 'keys'}<h2>{$t('ssl.gen_' + kind)}</h2><p>{$t('ssl.gen_text_' + kind)}</p>
		<form onsubmit={make} class="gn">
			<label for="gk"><b>{$t('ssl.key')} *</b></label><select id="gk" class="w" bind:value={f.key}><option value="">{$t('ssl.make_key', { type: kt(store?.key_type || store?.key_types?.[0] || 'rsa-2048') })}</option>{#each store?.keys ?? [] as k}<option value={k.id}>{label(k)} ({kt(k.key_type)})</option>{/each}</select>
			<label for="gn"><b>{$t('ssl.names')} *</b></label><textarea id="gn" class="nt" rows="3" required bind:value={f.names} spellcheck="false" autocapitalize="off"></textarea><small>{$t('ssl.names_help')}</small>
			<label for="gc"><b>{$t('ssl.city')} *</b></label><input id="gc" class="w" required maxlength="64" bind:value={f.city} /><small>{$t('ssl.no_abbr')}</small>
			<label for="gs"><b>{$t('ssl.state')} *</b></label><input id="gs" class="w" required maxlength="64" bind:value={f.state} /><small>{$t('ssl.no_abbr')}</small>
			<label for="gl"><b>{$t('ssl.country')} *</b></label><select id="gl" class="w" required bind:value={f.country}><option value="">{$t('ssl.pick_country')}</option>{#each countries($locale) as [c, n]}<option value={c}>{c} ({n})</option>{/each}</select>
			<label for="go"><b>{$t('ssl.company')} *</b></label><input id="go" class="w" required maxlength="64" bind:value={f.company} /><small>{$t('ssl.company_help')}</small>
			<label for="gd"><b>{$t('ssl.division')}</b></label><input id="gd" class="w" maxlength="64" bind:value={f.division} /><small>{$t('ssl.division_help')}</small>
			<label for="ge"><b>{$t('common.email')}</b></label><input id="ge" class="w" type="email" bind:value={f.email} /><small>{$t('ssl.email_help')}</small>
			<label for="gx"><b>{$t('common.description')}</b></label><textarea id="gx" class="nt" rows="2" maxlength="255" bind:value={f.description}></textarea><small>{$t('ssl.note_help')}</small>
			<button class="btn primary sh" disabled={!!busy} aria-busy={busy === 'gen'}>{$t('ssl.generate')}</button></form>{/if}
{/if}

<style>
	.mid td { vertical-align: middle; } .ac { white-space: nowrap; } .ac .linkbtn { margin-right: 18px; } .mono { font-family: monospace; font-size: 13px; }
	.nt { display: block; width: 553px; max-width: 100%; } small { display: block; max-width: 553px; margin: 5px 0 16px; color: var(--muted); } form .btn { margin-top: 6px; } .gn input.w { display: block; }
	.pem { display: block; width: 760px; max-width: 100%; font: 12px/16px monospace; margin-bottom: 12px; } dl { display: grid; grid-template-columns: 160px 1fr; gap: 8px; margin: 22px 0; } dt { font-weight: 600; } dd { margin: 0; overflow-wrap: anywhere; }
</style>
