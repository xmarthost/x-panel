<script>
	// A box with a heading; kind '' grey, 'info' light blue, 'main' blue.
	let { title, kind = '', children } = $props();
</script>

<section class="panel {kind}"><h2>{title}</h2><div>{@render children()}</div></section>

<style>
	.panel { background: var(--card); border: 1px solid #ddd; border-radius: 4px; margin-bottom: 20px; }
	h2 { margin: 0; padding: 12px 15px; font-size: 14px; line-height: 18px; font-weight: 400; background: #f5f5f5; border-bottom: 1px solid #ddd; border-radius: 3px 3px 0 0; }
	.panel > div { padding: 15px; }
	.info { border-color: #bce8f1; } .info h2 { background: #d9edf7; border-color: #bce8f1; color: #2b6078; }
	.main { border-color: #428bca; } .main h2 { background: #428bca; border-color: #428bca; color: #fff; }
	:global(:root[data-theme='dark']) .panel { border-color: var(--border); }
	:global(:root[data-theme='dark']) :is(.panel h2, .info h2) { background: var(--border); border-color: var(--border); color: inherit; }
</style>
