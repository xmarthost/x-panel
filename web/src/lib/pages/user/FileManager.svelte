<script>
	import { sessionBase, bare, u } from '$lib/nav.js';
	import { Link } from '@lucide/svelte';
	import { api, apiPath } from '$lib/api.js';
	import { t, fmt } from '$lib/i18n/index.js';
	import { showErr, ok, ask } from '$lib/util.js';
	import { session } from '$lib/stores.js';
	import { allTools } from '$lib/tools.js';
	import Modal from '$lib/components/Modal.svelte';
	import UploadPage from './Upload.svelte';
	import Fa from '$lib/components/Fa.svelte';
	import FileIcon from '$lib/components/FileIcon.svelte';
	import Logo from '$lib/components/Logo.svelte';
	import SortTh from '$lib/components/SortTh.svelte';
	import { TableState } from '$lib/table.svelte.js';
	import { page } from '$app/state';
	import { replaceState } from '$app/navigation';
	import { untrack } from 'svelte';
	import { serverLimits, fileNameProblem } from '$lib/validate.js';
	import { customValidity } from '$lib/a11y.js';
	import { pageTitle } from '$lib/stores.js';
	$effect(() => { pageTitle.set($t('tools.file_manager')); return () => pageTitle.set(''); });

	const TRASH = '.trash';
	const standalone = bare(location.pathname) === '/files'; // its own window; on behalf of an account it stays inside the panel
	const prefs = $state({ hidden: false, start: 'public_html', ...JSON.parse(localStorage.getItem('xp_fm') || '{}') });
	let cwd = $state(new URLSearchParams(location.search).get('path') ?? prefs.start);
	let hist = $state([]);
	let hpos = $state(-1);
	let kids = $state({}); // folder tree: path -> names of its folders
	let openDirs = $state(['']);
	let results = $state(null); // {q, scope} while search results are shown
	let q = $state('');
	let scope = $state('all');
	let pathInput = $state('');
	let entries = $state([]);
	let sel = $state([]);
	let loading = $state(false);
	let fetching = $state(false); // the list is empty and says that the folder is being read
	let reading = $state({}); // folder tree: paths that are being read
	let menu = $state(null); // right click: {x, y}
	let dialog = $state(null); // {kind, ...}
	let dlgOpen = $state(false);
	let editor = $state(null);
	let edOpen = $state(false);
	let uploading = $state(false); // on behalf of an account: the upload page inside this one
	let busy = $state(false);
	let cursor = $state(-1); // keyboard cursor row index in the sorted list
	let listEl = $state();
	// Long folders (perf): render the first CHUNK rows, then more as the list scrolls into view
	// (or when the keyboard cursor moves past them), so a 10 000-file folder stays responsive.
	const CHUNK = 300;
	let shownRows = $state(CHUNK);
	let moreEl = $state();
	$effect(() => {
		if (!moreEl || typeof IntersectionObserver === 'undefined') return;
		const io = new IntersectionObserver((es) => { if (es.some((x) => x.isIntersecting)) shownRows += CHUNK; });
		io.observe(moreEl);
		return () => io.disconnect();
	});
	const tbl = new TableState(() => entries, { key: 'name', paged: false, pin: (e) => (e.is_link ? 2 : e.is_dir ? 0 : 1), get: { type: (e) => typeOf(e), size: (e) => e.size, mod: (e) => e.mod_unix, perm: (e) => e.perm } });
	let dirty = $derived(!!editor && editor.content !== editor.original);

	const join = (a, b) => (a ? a + '/' + b : b);
	const pause = (ms) => new Promise((done) => setTimeout(done, ms));
	let turn = 0;
	// quiet: the same folder again after a change, the rows stay while it is read
	async function load(p = cwd, quiet = false) {
		const my = ++turn;
		loading = true;
		fetching = !quiet;
		if (!quiet) { sel = []; cursor = -1; }
		reading[p] = true;
		try {
			// a quick answer would only flicker
			const [r] = await Promise.all([api.post('/user/files', { op: 'list', path: p }), quiet ? null : pause(250)]);
			if (my !== turn) return; // another folder was opened meanwhile
			// R2-UX-35: the panel's own account marker is not a user file
			const all = (r.entries ?? []).filter((e) => !(p === '' && e.name === '.xpanel') && !(p === TRASH && e.name === '.origins.json'));
			entries = prefs.hidden || p === TRASH ? all : all.filter((e) => !e.name.startsWith('.'));
			results = null;
			setKids(p, all);
			for (let x = p; ; x = parentOf(x)) { if (!openDirs.includes(x)) openDirs.push(x); if (!x) break; }
			if (hist[hpos] !== p && !stepping) { hist = [...hist.slice(0, hpos + 1), p]; hpos = hist.length - 1; }
			cwd = p;
			shownRows = CHUNK;
			pathInput = p;
			sel = [];
			cursor = -1;
			if (!quiet && listEl) listEl.scrollTop = 0;
			const url = sessionBase() + '/files?path=' + encodeURIComponent(p);
			if (bare(location.pathname) === '/files' && location.pathname + location.search !== url) { try { replaceState(url, {}); } catch { history.replaceState(history.state, '', url); } lastHref = location.href; }
		} catch (e) { if (my === turn) showErr(e); }
		finally { delete reading[p]; if (my === turn) { loading = false; fetching = false; } }
	}
	const parentOf = (p) => p.split('/').slice(0, -1).join('/');
	let stepping = false;
	function setKids(p, list) {
		for (const e of list) {
			const k = p ? p + '/' + e.name : e.name;
			if (e.no_dirs) kids[k] = [];
			else if (kids[k]?.length === 0) delete kids[k];
		}
		kids[p] = list.filter((e) => e.is_dir && !e.is_link && !(p === '' && e.name === '.xpanel') && (prefs.hidden || !e.name.startsWith('.'))).map((e) => e.name).sort((a, b) => a.localeCompare(b));
	}
	async function fetchKids(p) { reading[p] = true; try { setKids(p, (await api.post('/user/files', { op: 'list', path: p })).entries ?? []); } catch { kids[p] = []; } delete reading[p]; }
	async function loadTops() { await fetchKids(''); for (let x = parentOf(cwd); x; x = parentOf(x)) if (!kids[x]) fetchKids(x); }
	function flip(p) {
		if (openDirs.includes(p)) openDirs = openDirs.filter((x) => x !== p);
		else { openDirs = [...openDirs, p]; if (!kids[p]) fetchKids(p); }
	}
	async function step(d) { if (hist[hpos + d] === undefined) return; stepping = true; hpos += d; await load(hist[hpos]); stepping = false; }
	async function find(ev) {
		ev.preventDefault();
		if (!q.trim()) return load();
		const my = ++turn;
		loading = true; fetching = true; sel = []; cursor = -1;
		try {
			const base = scope === 'web' ? 'public_html' : scope === 'here' ? cwd : '';
			const r = await api.post('/user/files', { op: 'search', path: base, content: q });
			if (my !== turn) return;
			entries = (r.entries ?? []).filter((e) => !e.name.startsWith('.xpanel') && (prefs.hidden || !/(^|\/)\./.test(e.name)));
			results = { q: q.trim(), full: (r.entries ?? []).length >= 500 };
			sel = []; cursor = -1; shownRows = CHUNK;
		} catch (e) { if (my === turn) showErr(e); }
		finally { if (my === turn) { loading = false; fetching = false; } }
	}
	const MIME = { php: 'application/x-httpd-php', html: 'text/html', htm: 'text/html', css: 'text/css', js: 'text/javascript', json: 'application/json', xml: 'application/xml', txt: 'text/plain', log: 'text/plain', md: 'text/markdown', csv: 'text/csv', png: 'image/png', jpg: 'image/jpeg', jpeg: 'image/jpeg', gif: 'image/gif', webp: 'image/webp', svg: 'image/svg+xml', ico: 'image/x-icon', avif: 'image/avif', pdf: 'application/pdf', zip: 'application/zip', gz: 'application/gzip', tgz: 'application/gzip', tar: 'application/x-tar', bz2: 'application/x-bzip2', sql: 'application/sql', mp4: 'video/mp4', mp3: 'audio/mpeg', woff: 'font/woff', woff2: 'font/woff2', ttf: 'font/ttf' };
	const extOf = (e) => (e.name.includes('.') ? e.name.split('.').pop().toLowerCase() : '');
	const HOME_DIRS = { mail: ['mail', 'mail'], public_ftp: ['publicftp', 'ftp'], public_html: ['publichtml', 'web'], www: ['publichtml', 'web'] };
	const typeOf = (e) => (e.is_dir ? (cwd === '' && HOME_DIRS[e.name]?.[0]) || 'httpd/unix-directory' : e.is_link ? 'inode/symlink' : MIME[extOf(e)] ?? 'text/x-generic');
	const isArchive = (e) => /\.(zip|tar|tar\.gz|tgz|tar\.bz2|tbz2)$/i.test(e.name);
	const isImage = (e) => typeOf(e).startsWith('image/');
	let trashView = $derived(cwd === TRASH && !results);
	// search results carry their whole path, folder entries only their name
	const full = (e) => (results ? e.name : join(cwd, e.name));
	const baseName = (e) => e.name.split('/').pop();
	let view = $state(null); // {name, text|url}
	let viewOpen = $state(false);
	$effect(() => { if (!viewOpen && view?.url) { URL.revokeObjectURL(view.url); view = null; } });
	async function show(e) {
		try {
			if (isImage(e)) {
				if (e.size > 20 << 20) return showErr({ code: 'file_too_large' });
				const r = await fetch(apiPath('/user/files/download?path=') + encodeURIComponent(full(e)));
				if (!r.ok) throw { code: 'not_found' };
				view = { name: baseName(e), url: URL.createObjectURL(new Blob([await r.arrayBuffer()], { type: typeOf(e) })) };
			} else view = { name: baseName(e), text: (await api.post('/user/files', { op: 'read', path: full(e) })).content ?? '' };
			viewOpen = true;
		} catch (err) { showErr(err); }
	}
	// visual editor: the page is shown in a sandbox where no script can run
	let html = $state(null);
	let htmlOpen = $state(false);
	let frame = $state();
	async function htmlEdit(e) {
		try { const r = await api.post('/user/files', { op: 'read', path: full(e) }); html = { name: baseName(e), path: full(e), content: r.content ?? '', dirty: false }; htmlOpen = true; } catch (err) { showErr(err); }
	}
	function frameReady() { const d = frame?.contentDocument; if (!d || d.designMode === 'on') return; d.designMode = 'on'; d.addEventListener('input', () => (html.dirty = true)); }
	$effect(() => { if (frame) setTimeout(frameReady, 50); }); // an empty page may be ready before the load event
	function fmtCmd(c, v) { frame.contentDocument.execCommand(c, false, v); html.dirty = true; frame.contentWindow.focus(); }
	function addLink() { const v = window.prompt($t('fm.link_address'), 'https://'); if (v && /^(https?:|mailto:|\/|#)/i.test(v)) fmtCmd('createLink', v); }
	async function saveHtml() {
		const d = frame.contentDocument;
		const doctype = html.content.match(/^\s*<!doctype[^>]*>/i)?.[0].trim();
		const wrapped = /<html[\s>]/i.test(html.content);
		const out = wrapped ? (doctype ? doctype + '\n' : '') + d.documentElement.outerHTML + '\n' : d.body.innerHTML;
		busy = true;
		try { await api.post('/user/files', { op: 'write', path: html.path, content: out }); ok('fm.saved', { name: html.name }); html.dirty = false; load(cwd, true); } catch (err) { showErr(err); }
		busy = false;
	}
	const canCloseHtml = () => !html?.dirty || window.confirm($t('fm.unsaved_confirm', { name: html.name }));
	let setOpen = $state(false);
	function savePrefs() { localStorage.setItem('xp_fm', JSON.stringify(prefs)); setOpen = false; kids = {}; load(); loadTops(); }
	load();
	loadTops();
	// a link to /files?path=… while already on the File Manager (e.g. from the search) opens that folder
	let lastHref = typeof location !== 'undefined' ? location.href : '';
	$effect(() => {
		const href = page.url.href;
		if (href === lastHref) return;
		lastHref = href;
		const want = page.url.searchParams.get('path');
		untrack(() => { if (want !== null && want !== cwd) load(want); });
	});

	let selected = $derived(entries.filter((e) => sel.includes(e.name)));
	let one = $derived(selected.length === 1 ? selected[0] : null);

	const home = (e) => cwd === '' && !results && HOME_DIRS[e.name];
	function icon(e) {
		if (home(e)) return home(e)[1];
		if (e.is_dir) return 'folder';
		const x = extOf(e);
		if (e.name.lastIndexOf('.') > 0) {
			if (['php', 'js', 'css', 'html', 'htm', 'json', 'py', 'sh', 'ts', 'xml', 'yml', 'yaml', 'sql'].includes(x)) return 'code';
			if (['png', 'jpg', 'jpeg', 'gif', 'svg', 'webp', 'ico', 'avif'].includes(x)) return 'image';
			if (['zip', 'gz', 'tgz', 'tar', 'bz2', 'xz', '7z'].includes(x)) return 'archive';
		}
		return typeOf(e).startsWith('text/') ? 'text' : 'file';
	}
	const DAY = 86400000;
	function when(unix) {
		const d = new Date(unix * 1000), days = Math.round((new Date().setHours(0, 0, 0, 0) - new Date(unix * 1000).setHours(0, 0, 0, 0)) / DAY);
		return days === 0 || days === 1 ? $t(days ? 'fm.yesterday' : 'fm.today', { time: d.toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' }) }) : $fmt.date(unix);
	}
	const size = (b) => (b < 1024 ? $t('fm.n_bytes', { n: b ?? 0 }) : $fmt.bytes(b));
	function toggle(name, ev) {
		const idx = tbl.sorted.findIndex((x) => x.name === name);
		if (ev?.shiftKey && cursor >= 0) {
			const [a, b] = [Math.min(cursor, idx), Math.max(cursor, idx)];
			sel = tbl.sorted.slice(a, b + 1).map((x) => x.name);
		} else if (ev?.ctrlKey || ev?.metaKey || ev?.target?.type === 'checkbox') sel = sel.includes(name) ? sel.filter((x) => x !== name) : [...sel, name];
		else sel = [name];
		cursor = idx;
	}
	function open(e) {
		if (e.is_dir) load(full(e));
		else if (isImage(e) || trashView) show(e);
		else if (isArchive(e)) dlg('unzip', { value: '/' + parentOf(full(e)) });
		else edit(e);
	}
	function up() { load(cwd.split('/').slice(0, -1).join('/')); }
	// R2-UX-21: trim pasted spaces; a path that tries to leave the home directory is refused with a note
	let pathNote = $state('');
	function go(ev) {
		ev.preventDefault();
		const raw = pathInput.trim();
		const parts = raw.replace(/^~\/?/, '').split('/').filter((x) => x && x !== '.');
		let depth = 0;
		for (const x of parts) { depth += x === '..' ? -1 : 1; if (depth < 0) break; }
		if (depth < 0 || parts.includes('..')) { pathNote = 'fm.path_outside_home'; pathInput = cwd; return; }
		pathNote = raw !== pathInput ? 'fm.path_trimmed' : '';
		load(parts.join('/'));
	}
	// R2-UX-16: names are one path segment, never . or .., at most 255 bytes; spaces are trimmed
	let nameProblem = $derived(dialog && ['file', 'folder', 'rename', 'zip'].includes(dialog.kind) ? fileNameProblem(dialog.value) : null);
	let nameTrimmed = $derived(dialog && ['file', 'folder', 'rename', 'zip'].includes(dialog.kind) && dialog.value !== dialog.value.trim() && !!dialog.value.trim());

	async function op(body, msgKey) {
		busy = true;
		try { await api.post('/user/files', body); if (msgKey) ok(msgKey); dlgOpen = false; await load(cwd, true); loadTops(); }
		catch (e) { showErr(e); }
		busy = false;
	}
	function dlg(kind, extra = {}) { dialog = { kind, value: '', ...extra }; dlgOpen = true; }
	const clean = (p) => p.replace(/^\/+|\/+$/g, '');
	async function submitDlg(ev) {
		ev.preventDefault();
		const d = dialog;
		if (nameProblem) return;
		if (['file', 'folder', 'rename', 'zip'].includes(d.kind)) d.value = d.value.trim();
		switch (d.kind) {
			case 'file': return op({ op: 'touch', path: join(clean(d.dir), d.value) }, 'fm.created');
			case 'folder': return op({ op: 'mkdir', path: join(clean(d.dir), d.value) }, 'fm.created');
			case 'rename': return op({ op: 'rename', path: full(one), dest: join(parentOf(full(one)), d.value) }, 'fm.renamed');
			case 'move': return op({ op: 'move', paths: selected.map(full), dest: d.value.replace(/^\/+/, '') }, 'fm.moved');
			case 'copy': return op({ op: 'copy', paths: selected.map(full), dest: d.value.replace(/^\/+/, '') }, 'fm.copied');
			case 'zip': return op({ op: 'zip', paths: selected.map(full), dest: join(cwd, d.value.replace(/\.(zip|tar|tar\.gz|tgz)$/i, '') + '.' + d.format) }, 'fm.compressed');
			case 'unzip': return op({ op: 'unzip', path: full(one), dest: d.value.replace(/^\/+/, '') }, 'fm.extracted');
			case 'chmod': return op({ op: 'chmod', paths: selected.map(full), mode: parseInt(d.value, 8) }, 'fm.perms_changed');
			case 'delete': return op({ op: d.forever ? 'delete' : 'trash', paths: selected.map(full) }, d.forever ? 'fm.deleted' : 'fm.trashed');
		}
	}
	function del() {
		if (!selected.length) return;
		if (trashView) { if (ask('fm.confirm_delete', { n: selected.length })) op({ op: 'delete', paths: selected.map(full) }, 'fm.deleted'); return; }
		dlg('delete', { forever: false });
	}
	function openUpload() { if (standalone) window.open(u('/files/upload?dir=' + encodeURIComponent(cwd)), '_blank'); else uploading = true; }
	const restore = () => op({ op: 'restore', paths: selected.map(full) }, 'fm.restored');
	const emptyTrash = () => { if (ask('fm.confirm_empty')) op({ op: 'empty_trash', path: '' }, 'fm.trash_emptied'); };
	async function viewTrash() { try { await api.post('/user/files', { op: 'mkdir', path: TRASH }); } catch {} load(TRASH); }
	async function edit(e) {
		try {
			const r = await api.post('/user/files', { op: 'read', path: full(e) });
			editor = { name: baseName(e), path: full(e), content: r.content ?? '', original: r.content ?? '' };
			edOpen = true;
		} catch (err) { showErr(err); }
	}
	async function saveEdit() {
		busy = true;
		try { await api.post('/user/files', { op: 'write', path: editor.path, content: editor.content }); ok('fm.saved', { name: editor.name }); editor.original = editor.content; load(cwd, true); setTimeout(() => document.querySelector('textarea.code')?.focus(), 0); }
		catch (err) { showErr(err); }
		busy = false;
	}
	// unsaved-changes guard for the editor (close button, Esc, backdrop, leaving the page)
	function canCloseEditor() {
		if (!dirty) return true;
		return window.confirm($t('fm.unsaved_confirm', { name: editor.name }));
	}
	function closeEditor() { if (canCloseEditor()) edOpen = false; }
	function edKey(e) {
		if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's') { e.preventDefault(); if (!busy) saveEdit(); }
	}
	function beforeUnload(e) { if (edOpen && dirty) { e.preventDefault(); e.returnValue = ''; } }
	function download() {
		for (const e of selected.filter((x) => !x.is_dir)) {
			const a = document.createElement('a');
			a.href = apiPath('/user/files/download?path=') + encodeURIComponent(full(e));
			a.download = baseName(e);
			a.click();
		}
	}
	// permissions helpers
	const bits = [['owner', 6], ['group', 3], ['world', 0]];
	function bit(mode, shift, b) { return ((parseInt(mode || '0', 8) >> shift) & b) !== 0; }
	function setBit(shift, b, on) {
		let m = parseInt(dialog.value || '0', 8);
		m = on ? m | (b << shift) : m & ~(b << shift);
		dialog.value = m.toString(8).padStart(3, '0');
	}
	// what can be done with the selection: the bar at the top and the menu of the right mouse button
	let acts = $derived([
		{ id: 'new_file', icon: 'plus', off: trashView || !!results, run: () => dlg('file', { dir: '/' + cwd }), bar: true },
		{ id: 'new_folder', icon: 'plus', off: trashView || !!results, run: () => dlg('folder', { dir: '/' + cwd }), bar: true },
		{ id: 'copy', icon: 'copy', off: !selected.length || trashView, run: () => dlg('copy', { value: '/' + cwd }), at: 4 },
		{ id: 'move', icon: 'move', off: !selected.length || trashView, run: () => dlg('move', { value: '/' + cwd }), at: 3 },
		{ id: 'upload', icon: 'upload', off: trashView || !!results, run: openUpload, bar: true },
		{ id: 'download', icon: 'download', off: !selected.some((e) => !e.is_dir), run: download, at: 0 },
		{ id: 'delete', icon: 'times', off: !selected.length, run: del, at: 7 },
		{ id: 'restore', icon: 'undo', off: !selected.length || !trashView, run: restore, at: 8 },
		null,
		{ id: 'rename', icon: 'file', off: !one || trashView, run: () => dlg('rename', { value: baseName(one) }), at: 5 },
		{ id: 'edit', icon: 'pencil', off: !one || one.is_dir || trashView, run: () => edit(one), at: 2 },
		{ id: 'html_editor', icon: 'edit', off: !one || !/\.html?$/i.test(one.name) || trashView, run: () => htmlEdit(one), at: 11 },
		{ id: 'permissions', icon: 'key', off: !selected.length || trashView, run: () => dlg('chmod', { value: selected[0].perm.toString(8).padStart(3, '0') }), at: 6 },
		{ id: 'view', icon: 'eye', off: !one || one.is_dir, run: () => show(one), at: 1 },
		null,
		{ id: 'extract', icon: 'expand', off: !one || !isArchive(one) || trashView, run: () => dlg('unzip', { value: '/' + parentOf(full(one)) }), at: 9 },
		{ id: 'compress', icon: 'compress', off: !selected.length || trashView || !!results, run: () => dlg('zip', { value: one?.name ?? 'archive', format: 'zip' }), at: 10 }
	]);
	// what the site does with a folder has its own page
	const tools = allTools('user', $session?.user?.role, $session?.features).map((x) => x.id);
	const PAGES = [['directory_privacy', '/web/privacy', 'lock', 'protect'], ['leech_protection', '/web/leech', 'shield', 'leech'], ['directory_indexes', '/web/indexes', 'wrench', 'indexes']];
	let inMenu = $derived([
		...acts.filter((a) => a && !a.bar && !a.off).sort((a, b) => a.at - b.at),
		...(standalone && one?.is_dir && !one.is_link && !trashView ? PAGES.filter((x) => tools.includes(x[0])).map(([, to, icon, id]) => ({ id, icon, run: () => window.open(u(to + '?dir=' + encodeURIComponent(full(one))), '_blank') })) : [])
	]);
	const labelOf = (a) => $t(a.id === 'delete' ? 'common.delete' : 'fm.' + a.id);
	function openMenu(e, i, ev) {
		ev.preventDefault();
		if (!sel.includes(e.name)) sel = [e.name];
		cursor = i;
		menu = { x: Math.min(ev.clientX, innerWidth - 200), y: Math.min(ev.clientY, innerHeight - 34 * 12) };
	}
	// Keyboard shortcuts, active while focus is in the file list (or nowhere in particular):
	// ↑/↓ move, Shift+↑/↓ extend, Space toggle, Enter open, Backspace/Alt+↑ parent folder,
	// Delete delete, F2 rename, Ctrl+A select all, Esc clear selection, Home/End first/last.
	function moveCursor(i, extend) {
		const list = tbl.sorted;
		if (!list.length) return;
		const n = Math.max(0, Math.min(list.length - 1, i));
		if (n >= shownRows) shownRows = n + CHUNK;
		if (extend && cursor >= 0) {
			const name = list[n].name;
			sel = sel.includes(name) ? sel : [...sel, name];
		} else sel = [list[n].name];
		cursor = n;
		listEl?.querySelector(`tr[data-i="${n}"]`)?.scrollIntoView({ block: 'nearest' });
	}
	function keydown(ev) {
		if (ev.key === 'Escape' && menu) { menu = null; return; }
		if (fetching || dlgOpen || edOpen || viewOpen || htmlOpen || document.querySelector('[role=dialog]')) return;
		const tag = (ev.target.tagName || '').toLowerCase();
		if (tag === 'input' || tag === 'textarea' || tag === 'select' || ev.target.isContentEditable) return;
		const inList = listEl?.contains(ev.target);
		const neutral = ev.target === document.body || ev.target.id === 'main-content';
		if (!inList && !neutral) return; // don't hijack keys on toolbar buttons, links, the sidebar…
		const k = ev.key;
		const handled = () => ev.preventDefault();
		if (k === 'ArrowDown') { handled(); moveCursor(cursor + 1, ev.shiftKey); }
		else if (k === 'ArrowUp' && ev.altKey) { handled(); if (cwd) up(); }
		else if (k === 'ArrowUp') { handled(); moveCursor(cursor < 0 ? 0 : cursor - 1, ev.shiftKey); }
		else if (k === 'Home') { handled(); moveCursor(0, ev.shiftKey); }
		else if (k === 'End') { handled(); moveCursor(tbl.sorted.length - 1, ev.shiftKey); }
		else if (k === ' ' && cursor >= 0) { handled(); const n = tbl.sorted[cursor].name; sel = sel.includes(n) ? sel.filter((x) => x !== n) : [...sel, n]; }
		else if ((ev.ctrlKey || ev.metaKey) && k.toLowerCase() === 'a') { handled(); sel = entries.map((x) => x.name); }
		else if (k === 'Escape' && sel.length) { handled(); sel = []; }
		else if (k === 'Delete' && selected.length) { handled(); del(); }
		else if (k === 'F2' && one) { handled(); dlg('rename', { value: baseName(one) }); }
		else if (k === 'Enter' && one) { handled(); open(one); }
		else if (k === 'Backspace' && cwd) { handled(); up(); }
	}
</script>

<svelte:window onclick={() => (menu = null)} onkeydown={keydown} onbeforeunload={beforeUnload} />

{#snippet branch(p, name, depth)}
	{@const isOpen = openDirs.includes(p)}
	{@const list = kids[p]}
	<li role="treeitem" aria-expanded={list?.length === 0 ? undefined : isOpen} aria-selected={cwd === p}>
		<div class="node" class:on={cwd === p && !results} style="padding-left:{depth * 18 + 9}px">
			{#if reading[p]}<span class="twist"><Fa name="spinner" size={12} cls="spin" /></span>{:else if list?.length === 0}<span class="twist"></span>{:else}<button class="twist" onclick={() => flip(p)} aria-label={$t(isOpen ? 'fm.close_folder' : 'fm.open_folder', { name })}><Fa name={isOpen ? 'minus' : 'plus'} size={12} /></button>{/if}
			<button class="fold" onclick={() => load(p)}><i><Fa name={isOpen && list?.length ? 'folder-open' : 'folder'} /></i>{#if p === ''}<Fa name="home" />{/if}<span>{name}</span></button>
		</div>
		{#if isOpen && list?.length}<ul role="group">{#each list as k (k)}{@render branch(p ? p + '/' + k : k, k, depth + 1)}{/each}</ul>{/if}
	</li>
{/snippet}

{#if uploading}<UploadPage dir={cwd} onback={() => { uploading = false; load(); }} />{:else}
<div class="wrap" class:standalone>
<div class="topbar">
	{#if standalone}<a class="brand" href={u('/')} aria-label={$t('nav.home')}><Logo light /></a>{/if}
	<h1>{$t('tools.file_manager')}</h1>
	<span class="grow"></span>
	<form class="find" role="search" onsubmit={find}>
		<label for="fm-q">{$t('fm.search')}</label>
		<select bind:value={scope} aria-label={$t('fm.search_in')}>
			<option value="all">{$t('fm.scope_all')}</option><option value="web">{$t('fm.scope_web')}</option><option value="here">{$t('fm.scope_here')}</option>
		</select>
		<label for="fm-q">{$t('fm.search_for')}</label>
		<input id="fm-q" type="text" bind:value={q} />
		<button class="btn sm primary">{$t('fm.go_search')}</button>
	</form>
	<button class="btn sm" onclick={() => (setOpen = true)}><Fa name="cog" size={12} /> {$t('fm.settings')}</button>
</div>
<div class="fm card">
	<div class="tb" role="toolbar" aria-label={$t('fm.toolbar')}>
		{#each acts as a}{#if a}<button class="tbtn" disabled={a.off} onclick={a.run}><Fa name={a.icon} /> {labelOf(a)}</button>{:else}<span class="sep"></span>{/if}{/each}
	</div>
	<div class="body">
		<nav class="tree" aria-label={$t('fm.folders')}>
			<form class="pathbox" onsubmit={go}>
				<button type="button" onclick={() => load('')} aria-label={$t('fm.home')}><Fa name="home" /></button>
				<input bind:value={pathInput} aria-label={$t('fm.path')} autocapitalize="off" spellcheck="false" />
				<button>{$t('fm.go')}</button>
			</form>
			<button class="collapse" onclick={() => (openDirs = [''])}>{$t('fm.collapse_all')}</button>
			<ul role="tree" aria-label={$t('fm.folders')}>{@render branch('', standalone && $session?.user?.home ? '(' + $session.user.home + ')' : $t('fm.home_dir'), 0)}</ul>
		</nav>
		<div class="list">
			<div class="bar2" role="toolbar" aria-label={$t('fm.navigation')}>
				<button class="tbtn" onclick={() => load('')} disabled={!cwd && !results}><Fa name="home" /> {$t('fm.home')}</button>
				<button class="tbtn" onclick={up} disabled={!cwd}><Fa name="level-up" /> {$t('fm.up')}</button>
				<button class="tbtn" onclick={() => step(-1)} disabled={hpos < 1}><Fa name="left" /> {$t('fm.back')}</button>
				<button class="tbtn" onclick={() => step(1)} disabled={hpos >= hist.length - 1}><Fa name="right" /> {$t('fm.forward')}</button>
				<button class="tbtn" onclick={() => load()}><Fa name="sync" cls={loading ? 'spin' : ''} /> {$t('fm.reload')}</button>
				<button class="tbtn" onclick={() => (sel = entries.map((x) => x.name))}><Fa name="check-square" /> {$t('fm.select_all')}</button>
				<button class="tbtn" onclick={() => (sel = [])} disabled={!sel.length}><Fa name="square" /> {$t('fm.unselect_all')}</button>
				<span class="sep"></span>
				<button class="tbtn" onclick={viewTrash} disabled={trashView}><Fa name="trash" /> {$t('fm.view_trash')}</button>
				<button class="tbtn" onclick={emptyTrash} disabled={!trashView || !entries.length}><Fa name="trash" /> {$t('fm.empty_trash')}</button>
			</div>
			{#if results}<p class="small pathnote" role="status">{$t(results.full ? 'fm.found_many' : 'fm.found', { n: entries.length, q: results.q })} <button class="linkbtn" onclick={() => { q = ''; load(); }}>{$t('fm.clear_search')}</button></p>{/if}
			{#if pathNote}<p class="small pathnote" role="status">{$t(pathNote)}</p>{/if}
			<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
			<div class="tw flist" bind:this={listEl} tabindex="0" role="region" aria-label={$t('fm.file_list_label', { path: '/' + cwd })} aria-describedby="fm-keys"
				onfocus={() => { if (cursor < 0 && tbl.sorted.length && !sel.length) cursor = -1; }}>
			<table class="table" aria-rowcount={entries.length}>
				<thead><tr>
					<th class="ico"></th>
					<SortTh {tbl} key="name" label={$t('fm.name')} /><SortTh {tbl} key="size" label={$t('fm.size')} /><SortTh {tbl} key="mod" label={$t('fm.modified')} /><SortTh {tbl} key="type" label={$t('fm.type')} /><SortTh {tbl} key="perm" label={$t('fm.perms')} />
				</tr></thead>
				<tbody>
					{#if fetching}<tr class="fetch"><td colspan="6"><span role="status"><Fa name="spinner" size={16} cls="spin" /> {$t('fm.fetching')}</span></td></tr>{:else}
					{#each tbl.sorted.slice(0, shownRows) as e, i (e.name)}
						<tr data-i={i} class:sel={sel.includes(e.name)} class:cur={i === cursor} aria-selected={sel.includes(e.name)} onclick={(ev) => toggle(e.name, ev)} oncontextmenu={(ev) => openMenu(e, i, ev)} ondblclick={() => open(e)}>
							<td class="ico"><FileIcon kind={icon(e)} link={e.is_link} /></td>
							<td class="nm">{e.name}</td>
							<td>{size(e.size)}</td>
							<td>{when(e.mod_unix)}</td>
							<td>{typeOf(e)}</td>
							<td>{e.perm.toString(8).padStart(4, '0')}</td>
						</tr>
					{:else}
						<tr><td colspan="6" class="empty">{$t(trashView ? 'fm.trash_empty' : results ? 'common.none' : 'fm.empty')}</td></tr>
					{/each}
					{#if tbl.sorted.length > shownRows}
						<tr class="more"><td colspan="6"><button type="button" class="linkbtn" bind:this={moreEl} onclick={() => (shownRows += CHUNK)}>{$t('fm.show_more', { n: tbl.sorted.length - shownRows })}</button></td></tr>
					{/if}
					{/if}
				</tbody>
			</table>
			</div>
			<div class="sr-only"><span aria-live="polite">{$t('fm.status', { n: entries.length, s: sel.length })}</span> <span id="fm-keys">{$t('fm.shortcuts')}</span></div>
		</div>
	</div>
</div>
</div>
{#if menu && inMenu.length}<div class="ctx" role="menu" style="left:{menu.x}px;top:{menu.y}px">{#each inMenu as a (a.id)}<button role="menuitem" onclick={a.run}><Fa name={a.icon} /> {labelOf(a)}</button>{/each}</div>{/if}
{/if}

<Modal bind:open={dlgOpen} title={dialog ? $t('fm.dlg_' + dialog.kind) : ''}>
	{#if dialog}
		<form id="fmdlg" onsubmit={submitDlg}>
			{#if dialog.kind === 'delete'}
				<p>{$t('fm.trash_question', { n: selected.length })}</p>
				<ul class="names">{#each selected.slice(0, 8) as e}<li class="mono">{e.name}</li>{/each}{#if selected.length > 8}<li>…</li>{/if}</ul>
				<label class="check"><input type="checkbox" bind:checked={dialog.forever} /> {$t('fm.skip_trash')}</label>
			{:else if dialog.kind === 'chmod'}
				<table class="table perms">
					<thead><tr><th><span class="sr-only">{$t('fm.who')}</span></th><th>{$t('fm.read')}</th><th>{$t('fm.write')}</th><th>{$t('fm.execute')}</th></tr></thead>
					<tbody>
						{#each bits as [who, shift]}
							<tr><td>{$t('fm.' + who)}</td>
								{#each [[4, 'read'], [2, 'write'], [1, 'execute']] as [b, what]}<td><input type="checkbox" checked={bit(dialog.value, shift, b)} onchange={(e) => setBit(shift, b, e.currentTarget.checked)} aria-label={$t('fm.perm_label', { who: $t('fm.' + who), what: $t('fm.' + what) })} /></td>{/each}
							</tr>
						{/each}
					</tbody>
				</table>
				<label class="field" style="margin-top:12px"><span>{$t('fm.octal')}</span><input bind:value={dialog.value} pattern="[0-7]{'{3}'}" maxlength="3" required data-err="val.octal" class="mono" style="max-width:100px" /></label>
			{:else}
				<label class="field"><span>{$t('fm.field_' + dialog.kind)}</span><input id="fm-dlg-val" bind:value={dialog.value} required class="mono" autocapitalize="off" spellcheck="false" use:customValidity={nameProblem} aria-invalid={nameProblem ? 'true' : undefined} />
					{#if nameProblem && dialog.value}<small class="field-err">{$t(nameProblem)}</small>{:else if nameTrimmed}<small>{$t('fm.name_trimmed')}</small>{/if}</label>
				{#if dialog.kind === 'file' || dialog.kind === 'folder'}<label class="field"><span>{$t('fm.created_in_' + dialog.kind)}</span><input bind:value={dialog.dir} class="mono" autocapitalize="off" spellcheck="false" /></label>{/if}
				{#if dialog.kind === 'zip'}
					<fieldset class="field"><legend>{$t('fm.archive_type')}</legend>{#each [['zip', 'ZIP'], ['tar', 'TAR'], ['tar.gz', 'TAR.GZ']] as [v, l]}<label class="check"><input type="radio" bind:group={dialog.format} value={v} /> {l}</label>{/each}</fieldset>
				{/if}
				{#if ['move', 'copy', 'unzip'].includes(dialog.kind)}<small class="muted">{$t('fm.dest_help')}</small>{/if}
			{/if}
		</form>
	{/if}
	{#snippet footer()}<button class="btn primary" form="fmdlg" disabled={busy}>{dialog ? $t('fm.do_' + dialog.kind) : ''}</button><button class="btn" onclick={() => (dlgOpen = false)}>{$t('common.cancel')}</button>{/snippet}
</Modal>

<Modal bind:open={edOpen} title={(dirty ? '● ' : '') + (editor?.path ?? '')} width={980} canClose={canCloseEditor} initial="textarea">
	{#if editor}<textarea class="code" bind:value={editor.content} spellcheck="false" aria-label={$t('fm.editing', { name: editor.name })} onkeydown={edKey}></textarea>
		<p class="muted small edhint">{dirty ? $t('fm.unsaved') : $t('fm.no_changes')} · {$t('fm.save_shortcut')}</p>{/if}
	{#snippet footer()}<button class="btn" onclick={closeEditor}>{$t('common.close')}</button><button class="btn primary" onclick={saveEdit} disabled={busy || !dirty}>{$t('fm.save_changes')}</button>{/snippet}
</Modal>

<Modal bind:open={viewOpen} title={view?.name ?? ''} width={980}>
	{#if view?.url}<img class="pic" src={view.url} alt={view.name} />{:else if view}<pre class="code ro">{view.text}</pre>{/if}
	{#snippet footer()}<button class="btn" onclick={() => (viewOpen = false)}>{$t('common.close')}</button>{/snippet}
</Modal>

<Modal bind:open={htmlOpen} title={(html?.dirty ? '● ' : '') + (html?.path ?? '')} width={1100} canClose={canCloseHtml}>
	{#if html}
		<div class="tb" role="toolbar" aria-label={$t('fm.html_editor')}>
			{#each [['bold', 'B'], ['italic', 'I'], ['underline', 'U'], ['insertUnorderedList', '•'], ['insertOrderedList', '1.'], ['justifyLeft', '⇤'], ['justifyCenter', '↔'], ['justifyRight', '⇥'], ['undo', '↶'], ['redo', '↷'], ['removeFormat', '⌫']] as [c, l]}<button type="button" class="tbtn" title={$t('fm.cmd_' + c)} aria-label={$t('fm.cmd_' + c)} onclick={() => fmtCmd(c)}>{l}</button>{/each}
			{#each ['h1', 'h2', 'h3', 'p'] as h}<button type="button" class="tbtn" aria-label={$t('fm.cmd_block', { tag: h.toUpperCase() })} onclick={() => fmtCmd('formatBlock', h)}>{h.toUpperCase()}</button>{/each}
			<button type="button" class="tbtn" onclick={addLink}><Link size={14} /> {$t('fm.cmd_link')}</button>
		</div>
		<iframe bind:this={frame} class="page" title={html.name} sandbox="allow-same-origin" srcdoc={html.content} onload={frameReady}></iframe>
	{/if}
	{#snippet footer()}<button class="btn" onclick={() => { if (canCloseHtml()) htmlOpen = false; }}>{$t('common.close')}</button><button class="btn primary" onclick={saveHtml} disabled={busy || !html?.dirty}>{$t('fm.save_changes')}</button>{/snippet}
</Modal>

<Modal bind:open={setOpen} title={$t('fm.settings')}>
	<fieldset class="field"><legend>{$t('fm.start_folder')}</legend>
		<label class="check"><input type="radio" bind:group={prefs.start} value="" /> {$t('fm.home_dir')}</label>
		<label class="check"><input type="radio" bind:group={prefs.start} value="public_html" /> {$t('fm.start_web')}</label>
	</fieldset>
	<label class="check"><input type="checkbox" bind:checked={prefs.hidden} /> {$t('fm.show_hidden')}</label>
	{#snippet footer()}<button class="btn" onclick={() => (setOpen = false)}>{$t('common.cancel')}</button><button class="btn primary" onclick={savePrefs}>{$t('common.save')}</button>{/snippet}
</Modal>

<style>
	/* sizes: 14 px text, bars of 34 px, rows of 31 px */
	.wrap { font-size: 14px; --line: #ccc; --head: #f2f2f2; --off: #999; }
	:global([data-theme='dark']) .wrap { --line: var(--border-strong); --head: var(--card-2); --off: var(--muted); }
	.standalone { height: 100vh; display: flex; flex-direction: column; }
	.standalone .fm { flex: 1; min-height: 0; border-radius: 0; border: 0; display: flex; flex-direction: column; }
	.standalone .body { flex: 1; min-height: 0; }
	.standalone .tree { overflow: auto; min-height: 0; }
	.standalone .list { min-height: 0; }
	.standalone .flist { flex: 1; min-height: 0; }
	.topbar { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; background: #202654; color: #fff; min-height: 50px; padding: 5px 6px 5px 20px; }
	.topbar h1 { font-size: 18px; font-weight: 400; margin: 0 0 0 4px; color: #fff; }
	.brand { display: inline-flex; }
	.find { display: flex; align-items: center; gap: 4px; margin-right: 8px; }
	.find select, .find input { width: 140px; height: 30px; min-height: 30px; padding: 5px 10px; font-size: 12px; border-radius: 2px; }
	.find input { width: 160px; }
	.topbar .btn { height: 30px; min-height: 30px; padding: 5px 10px; font-size: 12px; border-radius: 2px; gap: 4px; }
	.pathbox { display: flex; height: 34px; }
	.pathbox input { flex: 1; min-width: 0; height: 34px; min-height: 34px; padding: 6px 12px; border-radius: 0; border: 1px solid var(--line); font-size: 14px; }
	.pathbox button { border: 1px solid var(--line); background: var(--card); color: var(--text); font: inherit; padding: 6px 12px; cursor: pointer; border-radius: 0 2px 2px 0; margin-left: -1px; display: grid; place-items: center; }
	.pathbox button:first-child { background: var(--head); margin: 0 -1px 0 0; border-radius: 2px 0 0 2px; }
	.collapse { width: 100%; height: 34px; border: 1px solid var(--line); background: var(--card); color: var(--text); font: inherit; border-radius: 2px; cursor: pointer; margin: 5px 0 10px; flex: none; }
	.collapse:hover, .pathbox button:hover { background: var(--card-2); }
	.tree ul { list-style: none; margin: 0; padding: 0; }
	.node { display: flex; align-items: center; height: 22px; }
	.node.on { font-weight: 700; }
	.twist, .fold { border: 0; background: none; color: var(--text); font: inherit; cursor: pointer; height: 22px; padding: 0; }
	.twist { width: 13px; flex: none; display: grid; place-items: center; }
	span.twist { cursor: default; }
	.fold { display: flex; align-items: center; gap: 3px; min-width: 0; white-space: nowrap; }
	.fold:hover span { text-decoration: underline; }
	.fold i { display: flex; color: #eeae4a; width: 16px; }
	.bar2 { display: flex; flex-wrap: wrap; margin: 5px; border: 1px solid var(--line); }
	.bar2 .tbtn { color: var(--link); }
	.bar2 .tbtn:disabled { color: var(--off); opacity: 1; }
	.sep { width: 1px; align-self: stretch; background: var(--line); }
	.ctx { position: fixed; z-index: 60; width: 190px; padding: 4px 0; background: var(--card); border: 1px solid var(--line); box-shadow: 0 2px 8px rgba(0, 0, 0, 0.25); font-size: 14px; }
	.ctx button { display: flex; align-items: center; gap: 8px; width: 100%; padding: 6px 12px; border: 0; background: none; color: var(--text); font: inherit; text-align: left; cursor: pointer; }
	.ctx button:hover, .ctx button:focus-visible { background: #d7edf9; color: #333; }
	.ctx button :global(svg) { width: 16px; }
	.names { margin: 0 0 12px; padding-left: 18px; font-size: 13px; }
	.check { display: flex; align-items: center; gap: 8px; margin: 4px 0; }
	fieldset.field { border: 0; padding: 0; }
	.pic { max-width: 100%; max-height: 70vh; display: block; margin: 0 auto; }
	pre.ro { max-height: 65vh; overflow: auto; padding: 12px; margin: 0; white-space: pre; min-height: 0; }
	.page { width: 100%; height: 60vh; border: 1px solid var(--border); background: #fff; }
	.fm { overflow: hidden; }
	.tb { display: flex; flex-wrap: wrap; border-bottom: 1px solid #c1c6cb; background: var(--tb-bg, #eaeaea); }
	:global([data-theme='dark']) .tb { --tb-bg: var(--card-2); }
	.tbtn { display: inline-flex; align-items: center; gap: 4px; height: 34px; padding: 0 13px; border: 0; background: none; border-radius: 2px; font: inherit; font-size: 14px; white-space: nowrap; color: var(--text); cursor: pointer; }
	.tbtn:hover:not(:disabled) { text-decoration: underline; }
	.tbtn:disabled { opacity: 0.5; cursor: default; }
	.body { display: grid; grid-template-columns: 330px minmax(0, 1fr); min-height: 520px; }
	.tree { padding: 5px 10px; display: flex; flex-direction: column; background: var(--card); }
	.pathnote { margin: 0 5px 5px; padding: 6px 12px; background: var(--amber-soft); color: var(--amber-text); }
	tr.more td { text-align: center; padding: 10px; }
	@media (max-width: 600px) { .tb { gap: 0; } .tbtn { padding: 6px 7px; } .tbtn :global(svg) { flex: none; } }
	tr.sel td { background: #d7edf9 !important; color: #333 !important; }
	:global([data-theme='dark']) tr.sel td { background: var(--blue-soft) !important; color: var(--text) !important; }
	.flist:focus-visible tr.cur td { outline: 1px dotted var(--primary); outline-offset: -1px; }
	.edhint { margin: 6px 0 0; }
	tbody tr { cursor: default; user-select: none; }
	.flist { margin: 0 5px 5px; border: 1px solid var(--line); overflow: auto; background: var(--card); }
	.flist .table { font: 14px/18px Arial, 'Liberation Sans', sans-serif; table-layout: fixed; min-width: 760px; width: 100%; }
	.flist .table td { padding: 0 5px; height: 31px; color: var(--text); border-bottom: 1px solid #ddd; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	:global([data-theme='dark']) .flist .table td { border-bottom-color: var(--border); }
	.flist .table td.ico { overflow: visible; }
	.flist .table .ico { width: 35px; }
	.flist .table :global(th) { padding: 0 5px; height: 35px; font-size: 14px; font-weight: 400; text-transform: none; letter-spacing: 0; background: var(--head); border-bottom: 1px solid var(--line); position: sticky; top: 0; z-index: 1; }
	.flist .table :global(th button) { color: var(--link) !important; font-weight: 400; }
	.flist .table :global(th:not([aria-sort='descending']) button svg) { display: none; }
	.flist .table :global(th:nth-child(3)), .flist .table :global(th:nth-child(6)) { width: 100px; }
	.flist .table :global(th:nth-child(4)) { width: 200px; }
	.flist .table :global(th:nth-child(5)) { width: 180px; }
	.flist .table tbody tr:nth-child(even) td { background: var(--row2, #f9f9f9); }
	:global([data-theme='dark']) .flist { --row2: var(--card-2); }
	.fetch span { display: flex; align-items: center; gap: 6px; }
	:global(body:has(.wrap.standalone) .modal > .card-head) { background: #2b2f3a; color: #fff; padding: 5px 12px; text-align: center; }
	:global(body:has(.wrap.standalone) .modal > .card-head h2) { color: #fff; font-size: 13.5px; }
	:global(body:has(.wrap.standalone) .modal > .card-head .btn) { color: #fff; }
	.code { width: 100%; min-height: 60vh; font-family: var(--mono); font-size: 13px; line-height: 1.55; tab-size: 4; white-space: pre; background: var(--card-2); }
	.perms td, .perms th { text-align: center; }
	@media (max-width: 760px) { .body { grid-template-columns: minmax(0, 1fr); } .tree { display: none; } }
	.list { min-width: 0; display: flex; flex-direction: column; }
</style>
