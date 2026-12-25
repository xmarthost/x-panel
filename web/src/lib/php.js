// PHP versions as people see them. On an EasyApache 4 server the name of the
// package follows: "PHP 8.3 (ea-php83)", "PHP 8.3 (alt-php83)".
export const isAlt = (v) => String(v).startsWith('alt-');
export const phpNum = (v) => String(v).replace(/^alt-/, '');
// the package of a version: 8.3 -> ea-php83, alt-8.3 -> alt-php83
export const phpPkg = (v) => (isAlt(v) ? 'alt-php' : 'ea-php') + phpNum(v).replace('.', '');
export function phpLabel(v, versions) {
	const name = versions?.find((x) => x.version === v)?.name || (isAlt(v) ? phpPkg(v) : '');
	return 'PHP ' + phpNum(v) + (name ? ` (${name})` : '');
}
// installed versions, those of CloudLinux first
export const phpInstalled = (versions) => (versions ?? []).filter((x) => x.installed).sort((a, b) => isAlt(b.version) - isAlt(a.version) || phpNum(a.version).localeCompare(phpNum(b.version)));
// no more security updates
export const PHP_EOL = { '5.2': '2011-01-06', 5.3: '2014-08-14', 5.4: '2015-09-03', 5.5: '2016-07-21', 5.6: '2018-12-31', '7.0': '2019-01-10', 7.1: '2019-12-01', 7.2: '2020-11-30', 7.3: '2021-12-06', 7.4: '2022-11-28', '8.0': '2023-11-26', 8.1: '2025-12-31', 8.2: '2026-12-31', 8.3: '2027-12-31', 8.4: '2028-12-31', 8.5: '2029-12-31' };
export const phpOld = (v) => { const d = PHP_EOL[phpNum(v)]; return !!d && new Date(d) < new Date(); };
