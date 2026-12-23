import { api } from './api.js';
const wait = (ms) => new Promise((r) => setTimeout(r, ms));
/** Waits for a background job; returns the finished job. A short API restart is ridden out. */
export async function waitJob(id, { every = 1500, alive = () => true } = {}) {
	for (let miss = 0; alive(); ) {
		try {
			const j = await api.get('/jobs/' + id);
			miss = 0;
			if (!['queued', 'running'].includes(j.status)) return j;
		} catch (e) {
			if (e.status && e.status < 500) throw e;
			if (++miss > 40) throw e;
		}
		await wait(every);
	}
	return null;
}
