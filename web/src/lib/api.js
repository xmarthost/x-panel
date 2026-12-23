// Small fetch wrapper: JSON in/out, CSRF header, typed errors.
import { sessionBase, bare } from './nav.js';
let csrf = '';
// An administrator using a function of one account (pages/admin/For.svelte): the user panel's
// requests of that page go to the account's own functions.
let acting = 0;
export function actFor(id) { acting = Number(id) || 0; }
export function apiPath(p) { return sessionBase() + '/api/v1' + (acting && p.startsWith('/user/') ? '/admin/as/' + acting : '') + p; }
export function setCSRF(token) { csrf = token || ''; }
// asks the user to confirm who they are; resolves true when the request may be repeated (Reauth.svelte)
let reauth = null;
export function setReauthHandler(fn) { reauth = fn; }

export class ApiError extends Error {
	constructor(status, code, message, data) {
		super(message || code);
		this.status = status;
		this.code = code;
		this.data = data || null; // full error body (e.g. step for /user/db-wizard)
	}
}

async function request(method, path, body, opts = {}) {
	const headers = {};
	if (body !== undefined && !(body instanceof FormData)) headers['Content-Type'] = 'application/json';
	if (method !== 'GET' && csrf) headers['X-CSRF-Token'] = csrf;
	let res;
	try {
		res = await fetch(apiPath(path), {
			method,
			headers,
			credentials: 'same-origin',
			body: body === undefined ? undefined : body instanceof FormData ? body : JSON.stringify(body)
		});
	} catch {
		throw new ApiError(0, 'network_error');
	}
	let data = null;
	const ct = res.headers.get('content-type') || '';
	if (ct.includes('application/json')) { try { data = await res.json(); } catch { data = null; } }
	if (!res.ok) {
		if (res.status === 401 && !opts.noRedirect && typeof window !== 'undefined' && !bare(location.pathname).startsWith('/login')) {
			window.dispatchEvent(new CustomEvent('xp:unauthenticated'));
		}
		if (res.status === 403 && data?.error === 'reauth_required' && reauth && !opts.noReauth && (await reauth())) return request(method, path, body, { ...opts, noReauth: true });
		throw new ApiError(res.status, data?.error ?? 'http_' + res.status, data?.message, data);
	}
	if (opts.withTotal) {
		const h = res.headers.get('X-Total-Count');
		return { data, total: h === null ? null : Number(h) };
	}
	return data;
}

export const api = {
	get: (p, o) => request('GET', p, undefined, o),
	/** GET a list with ?limit=&offset=; total is X-Total-Count (null when the server does not page). */
	page: (p, o) => request('GET', p, undefined, { ...o, withTotal: true }),
	post: (p, b = {}, o) => request('POST', p, b, o),
	put: (p, b = {}, o) => request('PUT', p, b, o),
	del: (p, o) => request('DELETE', p, undefined, o)
};
