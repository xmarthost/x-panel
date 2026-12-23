<script>
	// Icons of the File Manager list: solid shapes on a 20x20 grid, own drawings.
	// kind: folder | mail | ftp | web | text | code | image | archive | file; link adds the chain badge.
	let { kind = 'file', link = false, size = 18 } = $props();
	const DOC = 'M4 1.5h7.5L16 6v11.5a1 1 0 0 1-1 1H4.900a1 1 0 0 1-.9-1z';
	const COLOR = { folder: '#e2ac50', mail: '#2f66a8', ftp: '#35a08a', web: '#4189cf' };
</script>

<svg width={size} height={size} viewBox="0 0 20 20" fill={COLOR[kind] ?? '#76609a'} aria-hidden="true">
	{#if kind === 'folder'}
		<path d="M1 4.500a1.3 1.3 0 0 1 1.3-1.300h5l2 2h8.400A1.3 1.3 0 0 1 19 6.500v9a1.3 1.3 0 0 1-1.3 1.300H2.300A1.3 1.3 0 0 1 1 15.500z" />
	{:else if kind === 'mail'}
		<path d="M1 5.200C1 4.5 1.5 4 2.2 4h15.600c.7 0 1.2.5 1.2 1.200L10 11.600z" /><path d="M1 7l9 6.400L19 7v8a1.2 1.2 0 0 1-1.2 1.200H2.200A1.2 1.2 0 0 1 1 15z" />
	{:else if kind === 'ftp'}
		<path d="M1 6h13V3l5 4-5 4V8H1zM19 14H6v3l-5-4 5-4v3h13z" />
	{:else if kind === 'web'}
		<circle cx="10" cy="10" r="9" /><path d="M1 10h18M10 1v18M10 1C4.5 6 4.5 14 10 19M10 1c5.5 5 5.5 13 0 18M2.6 5.600h14.800M2.6 14.400h14.8" fill="none" stroke="#fff" stroke-width="1" />
	{:else}
		<path d={DOC} /><path d="M11.5 1.500V6H16" fill="#fff" opacity=".55" />
		<g fill="none" stroke="#fff" stroke-width="1.3" stroke-linecap="round" stroke-linejoin="round">
			{#if kind === 'text'}<path d="M6.8 9.200h6.400M6.8 12h6.400M6.8 14.800h4" />
			{:else if kind === 'code'}<path d="M8.3 9.500L6.2 12l2.1 2.500M11.7 9.500l2.1 2.5-2.1 2.5" />
			{:else if kind === 'image'}<path d="M6 15.500l2.6-3.6 1.9 2.2 1.3-1.5 2.2 2.900z" fill="#fff" /><circle cx="8" cy="8.7" r=".7" fill="#fff" />
			{:else if kind === 'archive'}<path d="M8.5 3v1M8.5 6v1M8.5 9v1M7.3 12.500h2.400v3H7.300z" />{/if}
		</g>
	{/if}
	{#if link}
		<rect x="9.5" y="11" width="10.5" height="9" rx="2.5" fill="#fff" /><path d="M14 17.300l-.7.7a1.6 1.6 0 0 1-2.3-2.300l1.3-1.300a1.6 1.6 0 0 1 2.3 0M15.5 13.700l.7-.7a1.6 1.6 0 0 1 2.3 2.300l-1.3 1.300a1.6 1.6 0 0 1-2.3 0" fill="none" stroke="#222" stroke-width="1.4" stroke-linecap="round" />
	{/if}
</svg>
