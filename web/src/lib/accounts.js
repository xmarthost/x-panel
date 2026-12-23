import { api } from './api.js';
/** Every account the signed-in administrator or reseller sees. */
export async function allAccounts() {
	let all = [], r;
	do { r = await api.page('/admin/accounts?limit=1000&offset=' + all.length); all = all.concat(r.data ?? []); } while (r.data?.length && all.length < (r.total ?? 0));
	return all;
}
/** Every domain of those accounts; q: extra query, e.g. "kind=sub". */
export async function allDomains(q = '') {
	let all = [], r;
	do { r = await api.page('/admin/domains?' + (q ? q + '&' : '') + 'limit=1000&offset=' + all.length); all = all.concat(r.data ?? []); } while (r.data?.length && all.length < (r.total ?? 0));
	return all;
}
