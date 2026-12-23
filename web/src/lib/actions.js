import { api } from './api.js';
import { get } from 'svelte/store';
import { meta } from './stores.js';
import { showErr } from './util.js';
import { goto, u } from './nav.js';

/** Open a tool: navigate, open a link, or run an action. */
export async function openTool(tool) {
	if (tool.href) return window.open(tool.href, '_blank', 'noopener');
	if (tool.tab) return window.open(u(tool.to), '_blank', 'noopener');
	if (tool.to) return goto(tool.to);
	try {
		if (tool.action === 'webmail') {
			// opened before the request, or the browser takes it for a pop-up
			const w = window.open('', '_blank');
			try {
				const r = await api.post('/user/webmail', { email: tool.email ?? '' });
				const shift = Math.max(0, Number(location.port || 443) - (get(meta)?.ports?.user ?? 2083)); // a forwarded port
				const to = `${location.protocol}//${location.hostname}:${r.port + shift}${r.path}`;
				if (w) { w.opener = null; w.location.replace(to); } else location.href = to;
			} catch (e) { w?.close(); throw e; }
		} else if (tool.action === 'phpmyadmin') {
			const r = await api.post('/user/phpmyadmin');
			window.open(r.url, '_blank', 'noopener');
		}
	} catch (e) {
		showErr(e);
	}
}
