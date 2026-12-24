// xPanel i18n.
// Every JSON file in ./locales is a language; its "_meta" block names it.
// To add a language: copy en.json to xx.json, translate the values, rebuild.
// Lookup order: active language -> English -> the key itself.
import { derived, writable, get } from 'svelte/store';

import english from './locales/en.json';

// English is always there, because it fills every gap; another language is fetched when it is used.
const files = import.meta.glob(['./locales/*.json', '!./locales/en.json'], { import: 'default' });

/** @type {Record<string, Record<string, any>>} */
const dicts = { en: english };
const SHIPPED = ['en', ...Object.keys(files).map((p) => p.match(/([a-zA-Z-]+)\.json$/)[1])];
async function loadShipped(code) {
	if (dicts[code] || !SHIPPED.includes(code)) return;
	try { dicts[code] = await files['./locales/' + code + '.json'](); } catch { /* English stays */ }
}

export const FALLBACK = 'en';

/**
 * What the administrator added or changed (Locales): info[code] = {base, dir, numbers, changed, own, off},
 * own[code] = {'a.b': text} for the texts that differ from the shipped language `base`.
 */
const info = {};
const own = {};

/** Languages people may choose, sorted with English first. Filled again by useLocales(). */
export const languages = SHIPPED.map((code) => ({ code, name: code, dir: 'ltr' }));

function lookup(dict, key) {
	let cur = dict;
	for (const part of key.split('.')) {
		if (cur == null || typeof cur !== 'object') return undefined;
		cur = cur[part];
	}
	return typeof cur === 'string' ? cur : undefined;
}

const baseOf = (lang) => info[lang]?.base ?? lang;
const tagOf = (lang) => { const l = info[lang]?.numbers || lang; return l === 'tr' ? 'tr-TR' : l; };
const phrase = (lang, key) => own[lang]?.[key] ?? lookup(dicts[baseOf(lang)], key);
const known = (c) => SHIPPED.includes(c) || !!info[c];

/** The languages of this server (GET /meta). */
export function useLocales(list) {
	for (const k of Object.keys(info)) delete info[k];
	for (const l of list ?? []) info[l.code] = l;
	if (list?.length) languages.splice(0, languages.length, ...list.filter((l) => !l.off).map((l) => ({ code: l.code, name: l.name, dir: l.dir })));
}
/** Every text of a language: key -> text; `shipped` leaves the changes out. */
export function allPhrases(lang, shipped = false) {
	const out = {};
	const walk = (o, p) => { for (const [k, v] of Object.entries(o)) if (typeof v === 'object') { if (p || k !== '_meta') walk(v, p + k + '.'); } else out[p + k] = v; };
	walk(dicts[FALLBACK], ''); walk(dicts[baseOf(lang)] ?? {}, '');
	return shipped ? out : { ...out, ...own[lang] };
}
/** Fetches the changed texts of a language once (`again`: once more). */
export async function loadPhrases(lang, again = false) {
	await loadShipped(baseOf(lang));
	if (own[lang] && !again) return own[lang];
	if (!again && !info[lang]?.changed) return (own[lang] = {});
	try { const r = await fetch('/api/v1/locales/' + encodeURIComponent(lang)); own[lang] = r.ok ? await r.json() : {}; } catch { own[lang] = {}; }
	return own[lang];
}
export const changedPhrases = (lang) => own[lang] ?? {};

export function resolveLang(...candidates) {
	for (const c of candidates) {
		if (!c) continue;
		if (known(c)) return c;
		const base = c.split('-')[0];
		if (SHIPPED.includes(base)) return base;
	}
	return FALLBACK;
}

const stored = typeof localStorage !== 'undefined' ? localStorage.getItem('xp_lang') : null;
export const locale = writable(resolveLang(stored, FALLBACK));

locale.subscribe((l) => {
	if (typeof document !== 'undefined') {
		document.documentElement.lang = l;
		document.documentElement.dir = info[l]?.dir ?? dicts[l]?._meta?.dir ?? 'ltr';
	}
});

function show(l) {
	if (l === get(locale)) locale.set(''); // the same language with other texts: components have to look again
	locale.set(l);
}

export function setLocale(code, persist = true) {
	const l = resolveLang(code);
	if (persist && typeof localStorage !== 'undefined') localStorage.setItem('xp_lang', l);
	if (!dicts[baseOf(l)] || (info[l]?.changed && !own[l])) return loadPhrases(l).then(() => show(l));
	show(l);
	return Promise.resolve();
}

function format(str, params) {
	if (!params) return str;
	return str.replace(/\{(\w+)\}/g, (m, k) => (params[k] !== undefined ? String(params[k]) : m));
}

const pluralRules = {};
/** CLDR plural category for n in lang ('one', 'other', …). */
export function pluralCategory(n, lang = get(locale)) {
	const tag = tagOf(lang);
	try { return (pluralRules[tag] ??= new Intl.PluralRules(tag)).select(n); } catch { return n === 1 ? 'one' : 'other'; }
}

/**
 * translate(key, params, lang). Plurals (R2-UX-32): when params.n is a number and the dictionary has
 * key_<category> (key_one, key_other, …), that form is used; otherwise the plain key. Every plural
 * family keeps its plain key as the fallback, so callers never change.
 */
/** Names that come from the server: the titles of plugins, "tools.x:<name>". */
export const names = {};

export function translate(key, params, lang = get(locale)) {
	let s;
	if (params && typeof params.n === 'number') {
		s = phrase(lang, key + '_' + pluralCategory(params.n, lang)) ?? phrase(lang, key + '_other');
		if (s === undefined && lang !== FALLBACK) s = phrase(FALLBACK, key + '_' + pluralCategory(params.n, FALLBACK));
	}
	s ??= phrase(lang, key) ?? phrase(FALLBACK, key) ?? names[key] ?? key;
	return format(s, params);
}

/** tp(key, n, params): explicit plural lookup (same rules as translate with params.n). */
export function tp(key, n, params = {}, lang = get(locale)) {
	return translate(key, { ...params, n }, lang);
}

/** $t('key', {param}) in components */
export const t = derived(locale, (l) => (key, params) => translate(key, params, l));

/**
 * Error code -> message in the active language. Unknown codes get a translated generic
 * message that names the code; the server's raw (English) message is never shown.
 */
export const te = derived(locale, (l) => (code) => {
	const c = code || 'internal_error';
	const s = phrase(l, 'errors.' + c) ?? phrase(FALLBACK, 'errors.' + c);
	if (s) return s;
	if (/^http_\d+$/.test(c)) return translate('errors.http_generic', { status: c.slice(5) }, l);
	if (/^invalid_/.test(c)) return translate('errors.invalid_generic', { code: c }, l);
	return translate('errors.unknown', { code: c }, l);
});

/** Locale-aware number/size/date helpers */
export const fmt = derived(locale, (l) => {
	const tag = tagOf(l);
	return {
		num: (n) => new Intl.NumberFormat(tag).format(n ?? 0),
		bytes: (b) => {
			if (!b) return '0 B';
			const u = ['B', 'KB', 'MB', 'GB', 'TB'];
			let i = 0;
			let v = b;
			while (v >= 1024 && i < u.length - 1) { v /= 1024; i++; }
			return new Intl.NumberFormat(tag, { maximumFractionDigits: v < 10 && i > 0 ? 1 : 0 }).format(v) + ' ' + u[i];
		},
		date: (unix) => (unix ? new Intl.DateTimeFormat(tag, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(unix * 1000)) : '—'),
		dateISO: (iso) => (iso ? new Intl.DateTimeFormat(tag, { dateStyle: 'medium' }).format(new Date(iso)) : '—'),
		duration: (sec) => {
			const d = Math.floor((sec ?? 0) / 86400), h = Math.floor(((sec ?? 0) % 86400) / 3600), m = Math.floor(((sec ?? 0) % 3600) / 60);
			if (d > 0) return translate('units.days_hours', { d, h }, l);
			if (h > 0) return translate('units.hours_minutes', { h, m }, l);
			return translate('units.minutes', { m }, l);
		}
	};
});
