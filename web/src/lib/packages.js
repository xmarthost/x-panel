// The limits of a package in the order of its form: [key, label, smallest value, number shown
// while Unlimited is on, starts unlimited, largest value].
export const LIMITS = [
	['disk_mb', 'pkgf.disk', 1, 10240, true, 1e9], ['bandwidth_mb', 'pkgf.bandwidth', 1, 1048576, true, 1e10], ['max_ftp', 'pkgf.ftp', 0, 0, true, 1e6], ['max_email', 'pkgf.email', 0, 0, true, 1e6],
	['max_lists', 'pkgf.lists', 0, 0, true, 1e6], ['max_team', 'pkgf.team', 0, 7, false, 1000], ['max_db', 'pkgf.db', 0, 0, true, 1e6], ['max_subdomains', 'pkgf.sub', 0, 0, true, 1e6], ['max_aliases', 'pkgf.parked', 0, 0, false, 1e6],
	['max_domains', 'pkgf.addon', 0, 0, false, 1e6], ['mail_quota_mb', 'pkgf.mail_quota', 1, 1024, true, 1e8], ['hourly_mail', 'pkgf.hourly', 1, 200, true, 1e6]
];
export const PROCESS = [['cpu_percent', 'pkgf.cpu', 1, 100, true, 25600], ['memory_mb', 'pkgf.memory', 1, 1024, true, 1e7], ['max_tasks', 'pkgf.tasks', 1, 200, true, 1e6]];
export const KEYS = [...LIMITS, ...PROCESS].map((l) => l[0]);
/** A reseller can leave only these unlimited. */
export const mayBeUnlimited = (admin, key) => admin || key === 'bandwidth_mb' || key === 'mail_quota_mb' || key === 'max_lists' || key === 'max_team' || key === 'hourly_mail';
/** What a new package starts with; preset: the sizes of Tweak Settings (-1 = unlimited). */
export const startLimits = (admin, preset = {}) => Object.fromEntries([...LIMITS, ...PROCESS].map(([k, , , n, unl]) => {
	const p = preset?.[k];
	if (p > 0) return [k, { unl: false, n: p }];
	return [k, { unl: (p === -1 || unl) && mayBeUnlimited(admin, k), n }];
}));
/** Letters, digits, space, dot, dash, underscore; starts with a letter or digit (as the server). */
export const nameProblem = (n) => (n.trim() && (!/^[A-Za-z0-9][A-Za-z0-9 ._-]*$/.test(n.trim()) || n.includes('..')) ? 'val.pkg_name' : null);
