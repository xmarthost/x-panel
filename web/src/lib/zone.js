// Reading and changing single records. The API works on record sets (all values of one name and type),
// so a change always starts from the zone as it is now.
import { api } from './api.js';

const base = (zone) => '/user/dns/' + zone;
const key = (r) => r.name + '|' + r.type;
export const loadZone = (zone) => api.get(base(zone));

/** changes: [{ from: record | null, to: record | null }], record = { name, type, ttl, content } */
export async function changeZone(zone, changes) {
	const now = (await loadZone(zone)).records ?? [];
	const before = Map.groupBy ? Map.groupBy(now, key) : now.reduce((m, r) => m.set(key(r), [...(m.get(key(r)) ?? []), r]), new Map());
	const sets = new Map(), of = (r) => { const k = key(r); if (!sets.has(k)) sets.set(k, { name: r.name, type: r.type, list: [...(before.get(k) ?? [])] }); return sets.get(k); };
	for (const { from, to } of changes) {
		let at = -1;
		if (from) {
			const s = of(from); at = s.list.findIndex((r) => r.content === from.content);
			if (at < 0) throw { code: 'dns_changed', status: 409 };
			s.list.splice(at, 1);
			if (!to || key(to) !== key(from)) at = -1;
		}
		if (to) { const s = of(to); s.list.splice(at < 0 ? s.list.length : at, 0, to); s.ttl = to.ttl; }
	}
	const put = (s, list) => list.length ? api.put(base(zone) + '/rrset', { name: s.name + '.', type: s.type, ttl: Number(s.ttl ?? list[0].ttl), records: list.map((r) => r.content) }) : api.del(`${base(zone)}/rrset/${encodeURIComponent(s.name)}/${s.type}`);
	const done = [];
	try {
		// first what goes away: a CNAME has to leave before an A record of the same name can come
		for (const s of [...sets.values()].sort((a, b) => !!a.list.length - !!b.list.length)) {
			if (!s.list.length && !before.has(key(s))) continue;
			await put(s, s.list); done.push(s);
		}
	} catch (e) {
		for (const s of done.reverse()) await put({ ...s, ttl: undefined }, before.get(key(s)) ?? []).catch(() => {});
		throw e;
	}
}
