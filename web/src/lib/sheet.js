// Reads a table from a CSV or an Excel (.xlsx) file in the browser.
export function parseCSV(text) {
	text = text.replace(/^\uFEFF/, '');
	const head = text.slice(0, text.search(/\r?\n|$/));
	const sep = [',', ';', '\t'].sort((a, b) => head.split(b).length - head.split(a).length)[0];
	const rows = [];
	let row = [], cell = '', quoted = false;
	for (let i = 0; i < text.length; i++) {
		const c = text[i];
		if (quoted) {
			if (c !== '"') cell += c;
			else if (text[i + 1] === '"') { cell += '"'; i++; } else quoted = false;
		} else if (c === '"' && !cell) quoted = true;
		else if (c === sep) { row.push(cell); cell = ''; }
		else if (c === '\n') { row.push(cell); rows.push(row); row = []; cell = ''; }
		else if (c !== '\r') cell += c;
	}
	if (cell || row.length) { row.push(cell); rows.push(row); }
	return clean(rows);
}

const clean = (rows) => rows.map((r) => Array.from(r, (c) => String(c ?? '').trim())).filter((r) => r.some(Boolean));
const LIMIT = 20 * 1024 * 1024;

async function inflate(bytes) {
	const rd = new Blob([bytes]).stream().pipeThrough(new DecompressionStream('deflate-raw')).getReader();
	const parts = [];
	for (let n = 0; ;) {
		const { done, value } = await rd.read();
		if (done) return new Uint8Array(await new Blob(parts).arrayBuffer());
		if ((n += value.length) > LIMIT) { rd.cancel(); throw new Error('too large'); }
		parts.push(value);
	}
}

export async function parseXLSX(buf) {
	const v = new DataView(buf), dec = new TextDecoder();
	let end = buf.byteLength - 22;
	while (end >= 0 && v.getUint32(end, true) !== 0x06054b50) end--;
	if (end < 0) throw new Error('not a zip file');
	const files = {};
	for (let i = 0, p = v.getUint32(end + 16, true); i < v.getUint16(end + 10, true); i++) {
		const n = v.getUint16(p + 28, true);
		files[dec.decode(new Uint8Array(buf, p + 46, n))] = { method: v.getUint16(p + 10, true), size: v.getUint32(p + 20, true), at: v.getUint32(p + 42, true) };
		p += 46 + n + v.getUint16(p + 30, true) + v.getUint16(p + 32, true);
	}
	const xml = async (name) => {
		const f = files[name];
		if (!f) return null;
		const data = new Uint8Array(buf, f.at + 30 + v.getUint16(f.at + 26, true) + v.getUint16(f.at + 28, true), f.size);
		return new DOMParser().parseFromString(dec.decode(f.method ? await inflate(data) : data), 'application/xml');
	};
	const texts = (n) => [...n.getElementsByTagName('t')].filter((x) => x.parentNode.nodeName !== 'rPh').map((x) => x.textContent).join('');
	const shared = [...((await xml('xl/sharedStrings.xml'))?.getElementsByTagName('si') ?? [])].map(texts);
	const first = Object.keys(files).filter((n) => /^xl\/worksheets\/[^/]+\.xml$/.test(n)).sort((a, b) => a.localeCompare(b, 'en', { numeric: true }))[0];
	if (!first) throw new Error('no sheet');
	const rows = [];
	for (const r of (await xml(first)).getElementsByTagName('row')) {
		const row = [];
		for (const c of r.getElementsByTagName('c')) {
			let col = 0;
			for (const ch of (c.getAttribute('r') ?? '').replace(/\d/g, '')) col = col * 26 + ch.charCodeAt(0) - 64;
			if (col > 1000) continue;
			const val = c.getElementsByTagName('v')[0]?.textContent ?? '', type = c.getAttribute('t');
			row[col ? col - 1 : row.length] = type === 's' ? shared[Number(val)] : type === 'inlineStr' ? texts(c) : val;
		}
		rows.push(row);
	}
	return clean(rows);
}

export async function readTable(file) {
	if (file.size > LIMIT) throw new Error('too large');
	return /\.xlsx$/i.test(file.name) ? parseXLSX(await file.arrayBuffer()) : parseCSV(await file.text());
}
