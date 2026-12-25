import { writable, get } from 'svelte/store';
import { api, setCSRF } from './api.js';
import { setLocale, resolveLang, useLocales } from './i18n/index.js';
import { applyServerLimits } from './validate.js';
import { noteMeta } from './limits.js';
import { setCompany } from './brand.js';

export const meta = writable(null); // /meta
export const session = writable(null); // /auth/me
export const toasts = writable([]);
export const paletteOpen = writable(false);
export const pageTitle = writable(''); // current page heading, for document.title (R2-UX-24)

let tid = 0;
export function toast(message, kind = 'ok', ms = 4200) {
	const id = ++tid;
	toasts.update((l) => [...l, { id, message, kind }]);
	setTimeout(() => toasts.update((l) => l.filter((x) => x.id !== id)), ms);
}

export function applyTheme(theme) {
	const t = theme === 'system' ? (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light') : theme || 'light';
	document.documentElement.dataset.theme = t;
	localStorage.setItem('xp_theme', theme || 'light');
}

/** The administrator's name, colours and icon; the administration keeps its own look. */
function applyBrand(m) {
	const b = m.realm === 'admin' ? {} : (m.brand ?? {});
	setCompany(b.company);
	let css = '';
	if (b.primary) css += `:root:not([data-theme='dark']){--primary:${b.primary};--link:${b.primary};--link-hover:color-mix(in srgb,${b.primary} 75%,#000)}`;
	if (b.sidebar) css += `:root{--sidebar:${b.sidebar};--sidebar-2:color-mix(in srgb,${b.sidebar} 88%,#fff);--sidebar-active:color-mix(in srgb,${b.sidebar} 80%,#fff)}`;
	let el = document.getElementById('xp-brand');
	if (css && !el) { el = document.createElement('style'); el.id = 'xp-brand'; document.head.append(el); }
	if (el) el.textContent = css;
	if (b.favicon) document.querySelector('link[rel=icon]')?.setAttribute('href', b.favicon);
}

export async function loadMeta() {
	const m = await api.get('/meta');
	meta.set(m);
	applyServerLimits(m.limits);
	noteMeta(m);
	applyBrand(m);
	if (!localStorage.getItem('xp_theme')) document.documentElement.dataset.theme = m.theme === 'system' ? (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light') : (m.theme ?? 'light');
	useLocales(m.locales);
	await setLocale(localStorage.getItem('xp_lang') || m.default_lang, false);
	return m;
}

export async function loadSession() {
	try {
		const me = await api.get('/auth/me', { noRedirect: true });
		setCSRF(me.csrf);
		session.set(me);
		const m = get(meta);
		await setLocale(resolveLang(me.user.lang, localStorage.getItem('xp_lang'), me.default_lang, m?.default_lang), false);
		applyTheme(me.user.theme);
		return me;
	} catch {
		session.set(null);
		return null;
	}
}

export async function logout() {
	let url = '';
	try { url = (await api.post('/auth/logout'))?.url ?? ''; } catch {}
	session.set(null);
	setCSRF('');
	return url; // where the administrator wants people to land, or ''
}

/** The mailbox of a webmail session (GET /webmail). */
export const webbox = writable(null);
export async function loadWebbox() { const b = await api.get('/webmail'); webbox.set(b); return b; }
/** Opens the mailbox in a webmail program; without an id in the default one. */
export async function openInbox(app = '') { location.href = (await api.post('/webmail/inbox', { app })).url; }
