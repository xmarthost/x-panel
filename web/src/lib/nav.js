// The panel address carries a security token of the session: /xpsess0123456789/accounts.
// Pages and links use plain paths ("/accounts"); u() adds the token, bare() removes it.
import { writable } from 'svelte/store';
import { goto as kitGoto } from '$app/navigation';

const RE = /^\/xpsess\d{10}(?=\/|$)/;

let base = typeof location === 'undefined' ? '' : (location.pathname.match(RE)?.[0] ?? '');
/** The token part of the address of this session, or ''. */
export function sessionBase() {
	return base;
}
/** Set after signing in: the login page's own address has no token. */
export function setSessionBase(b) {
	base = b || '';
}
/** Path without the token. */
export function bare(p) {
	return p.replace(RE, '') || '/';
}
/** Address of a panel path in this session. Anything that is not a panel path is returned unchanged. */
export function u(p) {
	if (typeof p !== 'string' || !p.startsWith('/') || p.startsWith('//')) return p;
	return base + bare(p);
}
export function goto(p, opts) {
	return kitGoto(u(p), opts);
}
/** Open the page asked for before signing in. */
export function enter(next) {
	const to = typeof next === 'string' && next.startsWith('/') && !next.startsWith('//') ? bare(next) : '/';
	return kitGoto(base + to, { replaceState: true });
}
/** Why the login page is open: 'logged_out', 'session_over' or ''. */
export const loginNotice = writable('');
/** Leave the session: the login page has no token. */
export function toLogin(next, why = '') {
	base = '';
	if (why) loginNotice.set(why);
	return kitGoto('/login' + (next && next !== '/' ? '?next=' + encodeURIComponent(next) : ''), { replaceState: true });
}
