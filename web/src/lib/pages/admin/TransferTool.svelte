<script>
	// First step of the Transfer Tool: reach the other server and scan it.
	import { ArrowRightLeft, Trash2 } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { goto, u } from '$lib/nav.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, errText, ask } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import Modal from '$lib/components/Modal.svelte';
	let s = $state({ host: '', port: 22, user: '', auth: 'password', secret: '', allow_private: false });
	let login = $state('root'), esc = $state('su'), root = $state(''), keep = $state(false), adv = $state(false), busy = $state(false), fail = $state('');
	let o = $state({ compressed: true, low_priority: false, transfers: 4, restores: 2, restricted: false });
	let servers = $state([]), linked = $state(0);
	const load = () => api.get('/admin/xfer/servers').then((r) => { servers = r.servers; if (!servers.some((x) => x.id === linked)) linked = 0; }).catch(showErr);
	load();
	async function scan(e) {
		e.preventDefault(); busy = true; fail = '';
		const own = !linked && login === 'user';
		const server = linked ? { server_id: linked } : { ...s, host: s.host.trim(), port: Number(s.port), user: own ? s.user.trim() : 'root' };
		try {
			const r = await api.post('/admin/xfer/sessions', { server, escalate: own ? esc : '', root_password: own ? root : '', link: !linked && !own && keep, options: o });
			s.secret = root = '';
			goto('/transfer-selection?session=' + r.id);
		} catch (err) { fail = errText(err); }
		busy = false;
	}
	async function unlink(x) {
		if (!(await ask('xfer.unlink_confirm', { host: x.host }))) return;
		try { await api.del('/admin/xfer/servers/' + x.id); load(); } catch (err) { showErr(err); }
	}
</script>

<PageHead title={$t('tools.transfer_tool')} icon={ArrowRightLeft} />
<p>{$t('xfer.tool_text')} <a href={u('/transfer-send')}>{$t('xfer.send_title')}</a></p>
<form onsubmit={scan}>
	<h2>{$t('xfer.remote_info')}</h2>
	{#each servers as x (x.id)}<div class="srv"><label class="k"><input type="radio" bind:group={linked} value={x.id} /> <span>{x.host}<small>{x.user}, {$t('xfer.remote_port')} {x.port} · {$t('xfer.linked_since', { date: $fmt.date(x.created_at) })}</small></span></label><button type="button" class="iconbtn" aria-label={$t('xfer.unlink', { host: x.host })} title={$t('xfer.unlink', { host: x.host })} onclick={() => unlink(x)}><Trash2 size={14} /></button></div>{/each}
	{#if servers.length}<label class="k"><input type="radio" bind:group={linked} value={0} /> {$t('xfer.new_server')}</label>{/if}
	{#if !linked}
	<label class="f">{$t('xfer.remote_addr')}<input required bind:value={s.host} autocomplete="off" spellcheck="false" /></label>
	<label class="f">{$t('xfer.remote_port')}<input class="s" type="number" min="1" max="65535" required bind:value={s.port} /></label>
	<h2>{$t('xfer.auth')}</h2>
	<b>{$t('xfer.login')}</b>
	<label class="k"><input type="radio" bind:group={login} value="root" /> {$t('xfer.login_root')}</label>
	<label class="k"><input type="radio" bind:group={login} value="user" /> {$t('xfer.login_user')}</label>
	{#if login === 'user'}<label class="f">{$t('xfer.user')}<input required bind:value={s.user} autocomplete="off" spellcheck="false" /></label>{/if}
	<b>{$t('xfer.auth_method')}</b>
	<label class="k"><input type="radio" bind:group={s.auth} value="password" /> {$t('xfer.auth_password')}</label>
	<label class="k"><input type="radio" bind:group={s.auth} value="key" /> {$t('xfer.auth_key')}</label>
	{#if s.auth === 'key'}<label class="f">{$t('xfer.secret_key')}<textarea rows="6" required bind:value={s.secret} autocomplete="off" spellcheck="false"></textarea></label>
	{:else}<label class="f">{$t(login === 'root' ? 'xfer.root_password' : 'xfer.secret_password')}<input type="password" required bind:value={s.secret} autocomplete="new-password" /></label>{/if}
	{#if login === 'user'}
		<b>{$t('xfer.esc')}</b>
		<label class="k"><input type="radio" bind:group={esc} value="su" /> su</label>
		<label class="k"><input type="radio" bind:group={esc} value="sudo" /> sudo</label>
		{#if esc === 'su' || s.auth === 'key'}<label class="f">{$t(esc === 'su' ? 'xfer.root_password' : 'xfer.sudo_password')}<input type="password" required={esc === 'su'} bind:value={root} autocomplete="new-password" /></label>{/if}
	{:else}<label class="k"><input type="checkbox" bind:checked={keep} /> <span>{$t('xfer.link')}<small>{$t('xfer.link_h')}</small></span></label>{/if}
	{/if}
	<h2>{$t('xfer.security')}</h2>
	<label class="k"><input type="checkbox" bind:checked={o.restricted} /> {$t('xfer.restricted')}</label>
	<div class="callout note"><p><b>{$t('xfer.note')}:</b> {$t('xfer.restricted_h')}</p></div>
	<h2>{$t('xfer.advanced')} <button type="button" class="btn sm" aria-expanded={adv} onclick={() => (adv = !adv)}>{$t(adv ? 'xfer.hide' : 'xfer.show')}</button></h2>
	{#if adv}
				<label class="k"><input type="checkbox" bind:checked={o.compressed} /> <span>{$t('xfer.compressed')}<small>{$t('xfer.compressed_h')}</small></span></label>
		<label class="k"><input type="checkbox" bind:checked={o.low_priority} /> <span>{$t('xfer.low')}<small>{$t('xfer.low_h')}</small></span></label>
		<label class="f">{$t('xfer.transfers')}<input class="s" type="number" min="1" max="16" required bind:value={o.transfers} /></label>
		<label class="f">{$t('xfer.restores')}<input class="s" type="number" min="1" max="8" required bind:value={o.restores} /></label>
		{#if !linked}<label class="k"><input type="checkbox" bind:checked={s.allow_private} /> {$t('xfer.allow_private')}</label>{/if}
	{/if}
	{#if fail}<div class="alert error" role="alert">{fail}</div>{/if}
	<p><button class="btn primary" disabled={busy} aria-busy={busy}>{$t('xfer.scan')}</button></p>
</form>
<Modal open={busy} title={$t('xfer.creating')} canClose={() => false} width={600}><div class="stripe" role="progressbar" aria-label={$t('xfer.creating')}></div><p>{$t('xfer.creating_h')}</p></Modal>

<style>
	h2 { font-size: 17px; font-weight: 400; margin: 26px 0 14px; padding-bottom: 6px; border-bottom: 1px solid var(--border); }
	.f { display: grid; gap: 6px; max-width: 557px; margin-bottom: 16px; font-weight: 600; font-size: 13px; } .s { width: 166px; } p, b { font-size: 13.5px; }
	.k { display: flex; gap: 8px; align-items: center; margin: 7px 0 10px; font-size: 13.5px; } .k small { display: block; color: var(--text-2); font-size: 12.5px; } .srv { display: flex; align-items: center; gap: 10px; }
	.note p { margin: 0; } .note { border: 1px solid #f0c040; padding: 11px 14px; max-width: 900px; font-size: 13.5px; }
	.stripe { height: 20px; border-radius: 4px; background: linear-gradient(45deg, rgba(255, 255, 255, 0.18) 25%, transparent 25% 50%, rgba(255, 255, 255, 0.18) 50% 75%, transparent 75%) 0 0 / 40px 40px var(--primary); animation: run 1.6s linear infinite; }
	@keyframes run { from { background-position: 40px 0; } } @media (prefers-reduced-motion: reduce) { .stripe { animation: none; } }
</style>
