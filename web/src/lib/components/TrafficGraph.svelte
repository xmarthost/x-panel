<script>
	// Stacked columns: web and FTP traffic over time, with the values as a table.
	import { t, locale } from '$lib/i18n/index.js';
	let { points, unit, label } = $props();
	const W = 900, H = 240, L = 70, B = 28, T = 12;
	const SERIES = ['http', 'ftp'];
	let hot = $state(-1);
	const size = (b) => { const s = ['B', 'KB', 'MB', 'GB', 'TB']; let i = 0; while (b >= 1024 && i < 4) { b /= 1024; i++; } return (i && b < 100 ? b.toFixed(b < 10 ? 2 : 1).replace(/\.?0+$/, '') : Math.round(b)) + ' ' + s[i]; };
	const FMT = { day: { hour: '2-digit', minute: '2-digit' }, week: { weekday: 'short', day: 'numeric' }, year: { month: 'short', year: '2-digit' } };
	const when = (p) => new Date(p.time * 1000).toLocaleString($locale, { timeZone: 'UTC', hour12: false, ...FMT[unit] });
	const top = $derived.by(() => {
		const m = Math.max(...points.map((p) => p.http + p.ftp), 1), base = 1024 ** Math.floor(Math.log(m) / Math.log(1024)), v = m / base;
		return ([1, 2, 5, 10, 20, 50, 100, 200, 500, 1000, 1024].find((x) => x >= v) ?? 1024) * base;
	});
	const step = $derived((W - L) / points.length), bw = $derived(Math.min(step * 0.7, 46));
	const h = (v) => (v / top) * (H - B - T);
	const names = { http: 'HTTP', ftp: 'FTP' };
	// rounded at the data end only
	const bar = (x, y, w, ht, r) => { r = Math.min(r, ht, w / 2); return `M${x},${y + ht}V${y + r}q0,${-r} ${r},${-r}h${w - 2 * r}q${r},0 ${r},${r}V${y + ht}z`; };
</script>

<div class="g">
	<div class="lg">{#each SERIES as s}<span><i class={s}></i>{names[s]}</span>{/each}</div>
	<div class="box">
		<svg viewBox="0 0 {W} {H}" role="img" aria-label={label}>
			{#each [0, 0.5, 1] as q}<line x1={L} x2={W} y1={H - B - h(top * q)} y2={H - B - h(top * q)} class="gr" /><text x={L - 8} y={H - B - h(top * q) + 4} text-anchor="end">{size(top * q)}</text>{/each}
			{#each points as p, i}
				{@const x = L + i * step + (step - bw) / 2}
				{@const a = p.http ? Math.max(h(p.http), 1.5) : 0}
				{@const b = p.ftp ? Math.max(h(p.ftp), 1.5) : 0}
				{#if a}<path class="http" d={bar(x, H - B - a, bw, a, b ? 0 : 4)} />{/if}
				{#if b}<path class="ftp" d={bar(x, H - B - a - b - (a ? 2 : 0), bw, b, 4)} />{/if}
				{#if points.length <= 12 || i % 3 === 0}<text x={L + i * step + step / 2} y={H - 8} text-anchor="middle">{when(p)}</text>{/if}
				<rect x={L + i * step} y="0" width={step} height={H} class="hit" class:on={hot === i} role="presentation" onpointerenter={() => (hot = i)} onpointerleave={() => (hot = -1)} />
			{/each}
		</svg>
		{#if hot >= 0}{@const p = points[hot]}<div class="tip" style="left:{((L + (hot + 0.5) * step) / W) * 100}%" class:r={hot > points.length / 2}><b>{when(p)}</b>{#each SERIES as s}<span><i class={s}></i>{names[s]} <em>{size(p[s])}</em></span>{/each}</div>{/if}
	</div>
	<details><summary>{$t('met.as_table')}</summary><table class="ct"><thead><tr><th>{$t('met.time')}</th><th>HTTP</th><th>FTP</th></tr></thead><tbody>{#each points.filter((p) => p.http || p.ftp) as p}<tr><td>{when(p)}</td><td>{size(p.http)}</td><td>{size(p.ftp)}</td></tr>{/each}</tbody></table></details>
</div>

<style>
	.g { --http: #257de0; --ftp: #f47230; background: var(--card); border: 1px solid var(--border); padding: 14px 16px; }
	:global(:root[data-theme='dark']) .g { --http: #338ced; --ftp: #e76624; }
	.lg { display: flex; gap: 18px; margin-bottom: 6px; font-size: 13px; } .lg span { display: flex; align-items: center; gap: 6px; }
	i { width: 10px; height: 10px; border-radius: 2px; display: inline-block; } i.http { background: var(--http); } i.ftp { background: var(--ftp); }
	.box { position: relative; } svg { width: 100%; height: auto; display: block; }
	path.http { fill: var(--http); } path.ftp { fill: var(--ftp); } .gr { stroke: var(--border); } text { font-size: 12px; fill: var(--text-2); }
	.hit { fill: transparent; } .hit.on { fill: rgb(128 128 128 / .1); }
	.tip { position: absolute; top: 8px; margin-left: 24px; background: var(--card); border: 1px solid var(--border); box-shadow: 0 2px 8px rgb(0 0 0 / .2); padding: 8px 12px; display: grid; gap: 4px; font-size: 13px; pointer-events: none; white-space: nowrap; }
	.tip.r { transform: translateX(-100%); margin-left: -24px; } .tip span { display: flex; align-items: center; gap: 6px; } .tip em { margin-left: auto; padding-left: 14px; font-style: normal; font-weight: 600; }
	summary { color: var(--link); cursor: pointer; margin-top: 10px; font-size: 13px; }
</style>
