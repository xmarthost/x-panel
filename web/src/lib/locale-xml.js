// A language as a file: our own XML, or XLIFF 1.2 for translation programs.
const esc = (s) => String(s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');

export function toXML(meta, phrases) {
	const rows = Object.keys(phrases).sort().map((k) => `\t<phrase key="${esc(k)}">${esc(phrases[k])}</phrase>`);
	return `<?xml version="1.0" encoding="UTF-8"?>\n<locale code="${esc(meta.code)}" name="${esc(meta.name)}" base="${esc(meta.base)}" direction="${esc(meta.dir)}">\n${rows.join('\n')}\n</locale>\n`;
}

export function toXLIFF(meta, phrases, english) {
	const rows = Object.keys(phrases).sort().map((k) => `\t\t\t<trans-unit id="${esc(k)}"><source>${esc(english[k] ?? '')}</source><target>${esc(phrases[k])}</target></trans-unit>`);
	return `<?xml version="1.0" encoding="UTF-8"?>\n<xliff version="1.2" xmlns="urn:oasis:names:tc:xliff:document:1.2">\n\t<file original="xpanel" source-language="en" target-language="${esc(meta.code)}" datatype="plaintext">\n\t\t<body>\n${rows.join('\n')}\n\t\t</body>\n\t</file>\n</xliff>\n`;
}

/** {code, phrases} of a file written by one of the two above; null when it is neither. */
export function fromXML(text) {
	const doc = new DOMParser().parseFromString(text, 'application/xml');
	const root = doc.documentElement;
	if (doc.getElementsByTagName('parsererror').length || !root) return null;
	const phrases = {};
	if (root.localName === 'locale') {
		for (const p of root.children) if (p.localName === 'phrase') phrases[p.getAttribute('key') ?? ''] = p.textContent;
		return { code: root.getAttribute('code') ?? '', phrases };
	}
	if (root.localName !== 'xliff') return null;
	for (const x of root.getElementsByTagNameNS('*', 'trans-unit')) {
		const target = x.getElementsByTagNameNS('*', 'target')[0];
		if (target?.textContent) phrases[x.getAttribute('id') ?? ''] = target.textContent;
	}
	return { code: root.getElementsByTagNameNS('*', 'file')[0]?.getAttribute('target-language') ?? '', phrases };
}

const marks = (s) => [...String(s).matchAll(/\{(\w+)\}/g)].map((m) => m[1]).sort().join();
/** Texts carry marks such as {n}, which the panel fills in; a changed text needs the same ones. */
export const sameMarks = (a, b) => marks(a) === marks(b);
