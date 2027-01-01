<script>
	// The webmail page: open the inbox, set up a device, and the tools of this mailbox.
	import { CircleArrowLeft } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { u } from '$lib/nav.js';
	import { showErr, ok } from '$lib/util.js';
	import { webmailGroups } from '$lib/tools.js';
	import ToolIcon from '$lib/components/ToolIcon.svelte';
	import { openInbox, webbox } from '$lib/stores.js';
	let f = $state({ device: 'apple', to: '', email: true, calendar: true, contacts: true });
	let busy = $state(false), opening = $state(false);
	let picked = $state('');
	let apps = $derived($webbox?.apps ?? []); // the first one is the default
	let app = $derived(apps.find((a) => a.id === picked) ?? apps[0]);
	let system = $derived($webbox && !$webbox.id);
	async function go() { opening = true; try { await openInbox(app?.id); } catch (e) { showErr(e); opening = false; } }
	async function setOpen(e) {
		const on = e.currentTarget.checked;
		try { await api.put('/webmail/settings', { open_inbox: on }); webbox.update((b) => ({ ...b, open_inbox: on })); ok('common.saved'); } catch (err) { showErr(err); }
	}
	async function send(e) {
		e.preventDefault(); busy = true;
		try { await api.post('/user/email/device/0', f); ok('dev.sent', { to: f.to }); f.to = ''; } catch (err) { showErr(err); }
		busy = false;
	}
</script>

{#snippet logo(a)}<span class="logo">{#if a.icon}<img src={a.icon} alt={a.id === 'roundcube' ? '' : a.name} />{/if}{#if a.id === 'roundcube' || !a.icon}<span class="rc">{a.id === 'roundcube' ? 'roundcube' : a.name}</span>{/if}</span>{/snippet}

<div class="top">
	<section>
		<h2>{$t('wm.open_title')}</h2>
		<div class="open">
			<button class="pic" onclick={go} aria-label={$t('wm.open')}>{#if app}{@render logo(app)}{/if}{#if app?.id === 'roundcube'}<small>{$t('wm.rc_text')}</small>{/if}</button>
			{#if apps.length > 1}<div class="pk" role="group" aria-label={$t('wm.choose')}>{#each apps as a, i (a.id)}<button class:on={a.id === app.id} aria-pressed={a.id === app.id} onclick={() => (picked = a.id)}>{@render logo(a)}<small>{i === 0 ? $t('wm.default') : a.name}</small></button>{/each}</div>{/if}
			<div class="bar"><button class="btn primary sh" disabled={opening} onclick={go}>{$t('wm.open')}</button>
				{#if $webbox && !system}<label><input type="checkbox" checked={$webbox.open_inbox} onchange={setOpen} /> <b>{$t('wm.auto_open')}</b></label>{/if}</div>
		</div>
	</section>
	<section>
		<h2>{$t('wm.device_title')}</h2>
		<form onsubmit={send}>
			<label for="wd"><b>{$t('wm.device')}</b></label>
			<select id="wd" bind:value={f.device}><option value="apple">Apple (iPhone, iPad)</option><option value="android">Android</option><option value="other">{$t('wm.not_sure')}</option></select>
			<label for="wt"><b>{$t('wm.to')}</b></label>
			<input id="wt" type="email" bind:value={f.to} maxlength="254" placeholder={$t('wm.to_ph')} />
			<fieldset><legend>{$t('wm.what')}</legend>
				<label><input type="checkbox" bind:checked={f.email} /> {$t('wm.email')}</label><label><input type="checkbox" bind:checked={f.calendar} /> {$t('wm.calendar')}</label><label><input type="checkbox" bind:checked={f.contacts} /> {$t('wm.contacts')}</label></fieldset>
			<button class="btn" disabled={busy || !f.to || !(f.email || f.calendar || f.contacts)}>{$t('dev.send')}</button>
			<p><a href={u('/client')}>{$t('wm.configure_auto')}</a></p>
		</form>
	</section>
	<aside><h3>{$t('wm.info')}</h3><dl><dt>{$t('wm.address')}</dt><dd>{$webbox?.email}</dd></dl></aside>
</div>
{#each webmailGroups as g}
	{@const tools = g.tools.filter((x) => !system || x.system)}
	{#if tools.length}<h2>{$t('wm.g_' + g.id)}</h2>
	<ul>{#each tools as x}<li><ToolIcon icon={x.icon} id={x.glyph ?? x.id} size={40} /><div><a href={u(x.to)}>{$t('tools.' + x.id)}</a><p>{$t('wm.d_' + x.id)}</p></div></li>{/each}</ul>{/if}
{/each}

<style>
	h2 { font-size: 24px; font-weight: 400; margin: 12px 0 10px; }
	.top { display: grid; grid-template-columns: 449px 400px 325px; gap: 54px; margin-bottom: 40px; }
	.open { border: 1px solid #ddd; background: var(--card); } .pic { display: grid; place-content: center; gap: 4px; width: 100%; height: 188px; border: 0; background: #fff; color: #37474f; cursor: pointer; } .logo { display: inline-flex; align-items: center; justify-content: center; gap: .24em; font-size: 50px; } .logo img { height: 1.5em; max-width: 6.6em; } .rc { color: #37474f; font-weight: 600; letter-spacing: -.02em; }
	.pk { display: flex; border-top: 1px solid #ddd; background: #fff; } .pk button { flex: 1; display: grid; justify-items: center; gap: 2px; padding: 9px 6px 7px; border: 0; border-bottom: 3px solid transparent; background: none; color: #555; cursor: pointer; } .pk button + button { border-left: 1px solid #ddd; } .pk button:hover { background: #f5f7fa; } .pk .on { border-bottom-color: #179bd7; } .pk .logo { font-size: 17px; } .pic small { font-size: 14px; }
	.bar { display: flex; align-items: center; gap: 13px; background: var(--card-2); padding: 11px 15px 14px; } .bar label { display: flex; gap: 6px; }
	form { display: grid; justify-items: start; } form > label { margin-bottom: 8px; } select, input[type='email'] { width: 100%; height: 34px; margin-bottom: 22px; } fieldset { border: 0; padding: 0; margin: 0 0 10px; display: flex; gap: 11px; } legend { font-weight: 600; margin-bottom: 9px; padding: 0; } fieldset label { display: flex; gap: 4px; align-items: center; } form p { margin: 24px 0 0; }
	aside { border: 1px solid #ddd; border-radius: 4px; background: var(--card); align-self: start; padding: 16px 0 4px; } aside h3 { font-size: 14px; font-weight: 600; margin: 0 22px 14px; } dl { margin: 0 24px 10px; } dt { font-weight: 600; color: var(--muted); font-size: 13px; } dd { margin: 4px 0; overflow-wrap: anywhere; }
	ul { list-style: none; padding: 0; margin: 14px 0 26px; display: grid; grid-template-columns: repeat(3, 375px); gap: 26px 0; } li { display: flex; gap: 14px; padding: 0 48px 0 18px; } li a { font-size: 18px; } li p { font-size: 13px; margin: 5px 0 0; }
	@media (max-width: 1240px) { .top { grid-template-columns: 1fr 1fr; gap: 24px; } ul { grid-template-columns: 1fr 1fr; } } @media (max-width: 760px) { .top, ul { grid-template-columns: minmax(0, 1fr); } }
</style>
