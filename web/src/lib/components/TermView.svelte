<script>
	// Terminal screen (xterm.js) on a panel WebSocket: JSON messages to the server, bytes back.
	import { onMount, onDestroy } from 'svelte';
	import '@xterm/xterm/css/xterm.css';
	let { url, onclose = () => {} } = $props();
	let el;
	let ws, term, ro, opened = false;
	onMount(async () => {
		const [{ Terminal }, { FitAddon }] = await Promise.all([import('@xterm/xterm'), import('@xterm/addon-fit')]);
		term = new Terminal({ cursorBlink: true, fontSize: 14, fontFamily: 'ui-monospace, SFMono-Regular, Menlo, Consolas, monospace', scrollback: 5000, theme: { background: '#0b0f14', foreground: '#d7e0ea' } });
		const fit = new FitAddon();
		term.loadAddon(fit);
		// the page may still be laid out: a shell that starts two columns wide keeps its first lines that way
		for (let i = 0; i < 50 && el && el.clientWidth < 200; i++) await new Promise((r) => setTimeout(r, 40));
		if (!el) return;
		term.open(el);
		const fits = () => { const d = fit.proposeDimensions(); return !!d && d.cols >= 20 && d.rows >= 4; };
		if (fits()) fit.fit();
		const proto = location.protocol === 'https:' ? 'wss:' : 'ws:';
		ws = new WebSocket(`${proto}//${location.host}${url}`);
		ws.binaryType = 'arraybuffer';
		const send = (m) => ws.readyState === 1 && ws.send(JSON.stringify(m));
		const size = () => { if (!fits()) return; fit.fit(); send({ t: 'r', c: term.cols, r: term.rows }); };
		ws.onopen = () => { opened = true; size(); term.focus(); };
		ws.onmessage = (m) => term.write(typeof m.data === 'string' ? m.data : new Uint8Array(m.data));
		ws.onclose = () => onclose(opened);
		term.onData((d) => { for (let i = 0; i < d.length; i += 2000) send({ t: 'i', d: d.slice(i, i + 2000) }); });
		ro = new ResizeObserver(size);
		ro.observe(el);
	});
	onDestroy(() => { ro?.disconnect(); ws?.close(); term?.dispose(); });
</script>

<div class="tv" bind:this={el}></div>

<style>
	.tv { background: #0b0f14; height: calc(100vh - 300px); min-height: 20rem; max-height: 46rem; padding: 8px; border-radius: var(--radius); overflow: hidden; }
</style>
