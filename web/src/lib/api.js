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

// The answers the server sent inside the page (internal/api/pagedata.go): the first requests of
// the page need no round trip. Anything that changes something, and a few seconds, end them.
let sent = null;
if (typeof document !== 'undefined') {
	try { sent = JSON.parse(document.getElementById('xp-data')?.textContent || 'null'); } catch { /* asked as usual */ }
	document.getElementById('xp-data')?.remove();
}
const sentAt = typeof performance === 'undefined' ? 0 : performance.now();

async function request(method, path, body, opts = {}) {
	if (sent && (method !== 'GET' || performance.now() - sentAt > 6000)) sent = null;
	const had = sent?.[apiPath(path).slice((sessionBase() + '/api/v1').length)];
	if (had && (had.s === 200 || opts.noRedirect)) {
		const data = structuredClone(had.d);
		if (had.s !== 200) throw new ApiError(had.s, data?.error ?? 'http_' + had.s, data?.message, data);
		return opts.withTotal ? { data, total: had.t ? Number(had.t) : null } : data;
	}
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

/** Send a form with progress; onxhr gets the request, so that it can be cancelled. */
export function upload(path, form, onprogress, onxhr) {
	return new Promise((resolve, reject) => {
		const x = new XMLHttpRequest();
		x.open('POST', apiPath(path));
		if (csrf) x.setRequestHeader('X-CSRF-Token', csrf);
		x.upload.onprogress = (e) => onprogress?.(e.loaded);
		x.onload = () => {
			let d = null;
			try { d = JSON.parse(x.responseText); } catch { /* not JSON */ }
			if (x.status >= 200 && x.status < 300) return resolve(d);
			if (x.status === 401) window.dispatchEvent(new CustomEvent('xp:unauthenticated'));
			reject(new ApiError(x.status, d?.error ?? 'http_' + x.status, d?.message, d));
		};
		x.onerror = () => reject(new ApiError(0, 'network_error'));
		x.onabort = () => reject(new ApiError(0, 'upload_cancelled'));
		onxhr?.(x);
		x.send(form);
	});
}

export const api = {
	get: (p, o) => request('GET', p, undefined, o),
	/** GET a list with ?limit=&offset=; total is X-Total-Count (null when the server does not page). */
	page: (p, o) => request('GET', p, undefined, { ...o, withTotal: true }),
	post: (p, b = {}, o) => request('POST', p, b, o),
	put: (p, b = {}, o) => request('PUT', p, b, o),
	del: (p, o) => request('DELETE', p, undefined, o)
};
