<script>
	// xPanel wordmark: an "x" made of two facing chevrons, then "Panel" (Inter Bold outlines).
	// Same drawing as docs/assets/logo.svg.
	// The server administration panel has its own: the same mark as a capital, then "HM".
	// In the hosting panel and webmail the administrator may show another picture.
	import { meta } from '$lib/stores.js';
	import { brandOf } from '$lib/brand.js';
	let { size = 30, word = true, light = true, admin = false } = $props();
	const own = $derived($meta && $meta.realm !== 'admin' ? ($meta.brand?.[!word ? 'favicon' : light ? 'logo' : 'logo_light'] ?? '') : '');
</script>

{#if own}
	<img class="own" src={own} alt={brandOf($meta.realm)} style:height={size + 'px'} style:max-width={word ? '190px' : size + 'px'} />
{:else if word && admin}
	<svg class="logo" class:light viewBox="0 0 144 64" height={size} width={(size * 144) / 64} role="img" aria-label="XHM">
		<path d="M7 14.7L20 31L7 47.3" stroke="#2F7BFF" fill="none" stroke-width="9.4" stroke-linecap="round" stroke-linejoin="round" />
		<path d="M41.5 14.7L28.5 31L41.5 47.3" stroke="#14B8A6" fill="none" stroke-width="9.4" stroke-linecap="round" stroke-linejoin="round" />
		<path class="word" d="M54.8 10H63.4V27.2H79.4V10H88V52H79.4V34.4H63.4V52H54.8ZM96.5 10H107.1L118.2 37.2L129.3 10H139.9V52H131.6V24.7L121.1 51.6H115.3L104.8 24.5V52H96.5Z" />
	</svg>
{:else if word}
	<svg class="logo" class:light viewBox="0 0 202 64" height={size} width={(size * 202) / 64} role="img" aria-label="xPanel">
		<path d="M5.50 25.19L17.10 36.24L5.50 47.30" stroke="#2F7BFF" fill="none" stroke-width="9.4" stroke-linecap="round" stroke-linejoin="round" />
		<path d="M40.10 25.19L28.50 36.24L40.10 47.30" stroke="#14B8A6" fill="none" stroke-width="9.4" stroke-linecap="round" stroke-linejoin="round" />
		<path class="word" d="M52.8 52V10H69.18Q73.96 10 77.32 11.82Q80.67 13.64 82.44 16.84Q84.2 20.04 84.2 24.18Q84.2 28.34 82.41 31.52Q80.63 34.69 77.22 36.49Q73.82 38.28 68.98 38.28H58.45V31.34H67.62Q70.24 31.34 71.95 30.42Q73.66 29.51 74.49 27.9Q75.33 26.28 75.33 24.18Q75.33 22.05 74.49 20.46Q73.66 18.87 71.94 17.98Q70.23 17.1 67.59 17.1H61.41V52ZM98.31 52.61Q95.31 52.61 92.93 51.55Q90.56 50.49 89.19 48.4Q87.83 46.3 87.83 43.19Q87.83 40.54 88.8 38.78Q89.76 37.01 91.44 35.93Q93.11 34.85 95.25 34.29Q97.38 33.72 99.71 33.5Q102.44 33.23 104.12 32.99Q105.8 32.74 106.58 32.23Q107.36 31.71 107.36 30.69V30.55Q107.36 29.2 106.79 28.27Q106.22 27.33 105.12 26.84Q104.02 26.34 102.41 26.34Q100.8 26.34 99.58 26.83Q98.37 27.32 97.6 28.15Q96.83 28.97 96.49 29.99L88.74 28.7Q89.54 25.95 91.43 24.03Q93.32 22.11 96.12 21.1Q98.93 20.09 102.44 20.09Q104.98 20.09 107.37 20.69Q109.77 21.29 111.67 22.57Q113.58 23.85 114.7 25.88Q115.82 27.91 115.82 30.78V52H107.8V47.62H107.52Q106.76 49.09 105.49 50.21Q104.22 51.34 102.44 51.97Q100.66 52.61 98.31 52.61ZM100.69 46.68Q102.69 46.68 104.2 45.89Q105.71 45.09 106.57 43.74Q107.42 42.39 107.42 40.73V37.32Q107.04 37.58 106.28 37.81Q105.53 38.04 104.6 38.22Q103.67 38.4 102.77 38.53Q101.87 38.66 101.16 38.76Q99.61 38.97 98.42 39.48Q97.24 39.98 96.59 40.82Q95.93 41.67 95.93 42.94Q95.93 44.16 96.55 45Q97.17 45.83 98.24 46.26Q99.31 46.68 100.69 46.68ZM130.97 33.75V52H122.52V20.49H130.5L130.64 28.35H130.13Q131.37 24.41 133.9 22.25Q136.42 20.09 140.42 20.09Q143.69 20.09 146.13 21.52Q148.56 22.94 149.91 25.6Q151.25 28.26 151.25 31.96V52H142.8V33.43Q142.8 30.49 141.29 28.82Q139.77 27.15 137.1 27.15Q135.31 27.15 133.93 27.94Q132.54 28.72 131.76 30.19Q130.97 31.66 130.97 33.75ZM172.21 52.62Q167.39 52.62 163.89 50.64Q160.4 48.66 158.53 45.03Q156.65 41.39 156.65 36.41Q156.65 31.54 158.51 27.87Q160.38 24.2 163.78 22.15Q167.19 20.09 171.79 20.09Q174.88 20.09 177.56 21.08Q180.24 22.06 182.27 24.04Q184.29 26.03 185.43 29.03Q186.57 32.03 186.57 36.08V38.45H160.12V33.13H182.45L178.5 34.56Q178.5 32.09 177.75 30.28Q176.99 28.46 175.52 27.46Q174.04 26.46 171.85 26.46Q169.66 26.46 168.13 27.47Q166.6 28.49 165.81 30.23Q165.01 31.97 165.01 34.18V37.93Q165.01 40.66 165.92 42.52Q166.84 44.38 168.5 45.31Q170.16 46.25 172.35 46.25Q173.83 46.25 175.04 45.83Q176.25 45.41 177.12 44.58Q177.99 43.75 178.45 42.54L186.09 43.96Q185.33 46.57 183.44 48.52Q181.56 50.46 178.72 51.54Q175.88 52.62 172.21 52.62ZM200.3 10V52H191.85V10Z" />
	</svg>
{:else}
	<svg class="logo" viewBox="0 0 64 64" height={size} width={size} role="img" aria-label="xPanel">
		<rect width="64" height="64" rx="14" fill="#1B2333" />
		<path d="M13 17L25.5 32L13 47" stroke="#2F7BFF" fill="none" stroke-width="10" stroke-linecap="round" stroke-linejoin="round" />
		<path d="M51 17L38.5 32L51 47" stroke="#14B8A6" fill="none" stroke-width="10" stroke-linecap="round" stroke-linejoin="round" />
	</svg>
{/if}

<style>
	.own { display: block; object-fit: contain; object-position: left center; }
	.logo { display: block; flex: none; max-width: 100%; }
	.word { fill: var(--text); }
	.light .word { fill: #fff; }
</style>
