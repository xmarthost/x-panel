import { api } from './api.js';
import { get } from 'svelte/store';
import { meta } from './stores.js';
import { showErr } from './util.js';
import { u } from './nav.js';

/**
 * Attributes of the element that opens a tool: a real link (Ctrl+click and the
 * middle button open it in a new tab) or a button for a tool that is an action.
 * Use with <svelte:element this={toolTag(t)} {...toolProps(t)}>.
 */
export const toolTag = (tool) => (tool.href || tool.to ? 'a' : 'button');
export function toolProps(tool) {
	if (toolTag(tool) === 'button') return { type: 'button', onclick: () => openTool(tool) };
	const p = { href: tool.href || tool.full || u(tool.to) };
	return tool.href || tool.tab ? { ...p, target: '_blank', rel: 'noopener' } : p;
}

/** Open a tool: navigate, open a link, or run an action. */
export async function openTool(tool) {
	if (tool.href) return window.open(tool.href, '_blank', 'noopener');
	if (tool.tab) return window.open(u(tool.to), '_blank', 'noopener');
	if (tool.full) return location.assign(tool.full);
	if (tool.to) return location.assign(u(tool.to));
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
