// The sites of the account with their settings per folder, and which site shows a folder of the home.
import { api } from '$lib/api.js';
export async function loadSites() {
	const [x, d] = await Promise.all([api.get('/user/web/extras'), api.get('/user/domains')]);
	const root = Object.fromEntries(d.map((v) => [v.name, (v.docroot ?? '').replace(/^\/+|\/+$/g, '')]));
	return (x.domains ?? []).filter((v) => root[v.domain] !== undefined).map((v) => ({ ...v, root: root[v.domain] }));
}
// every site that shows folder p, with the folder's address there
export const showing = (sites, p) => (sites ?? []).filter((s) => p === s.root || p.startsWith(s.root + '/')).map((s) => ({ s, url: '/' + (p === s.root ? '' : p.slice(s.root.length + 1) + '/') }));
export const ruleOf = (sites, p, key) => { for (const { s, url } of showing(sites, p)) { const r = (s[key] ?? []).find((x) => x.path === url); if (r) return r; } return null; };
export const replaced = (sites, r) => sites.map((x) => (x.id === r.id ? { ...r, root: x.root } : x));
// the folder that the File Manager asks for: ?dir=public_html/x, once
export function dirAsked(sites) {
	const dir = new URLSearchParams(location.search).get('dir');
	if (!dir || !showing(sites, dir).length) return null;
	history.replaceState(history.state, '', location.pathname);
	return dir;
}
