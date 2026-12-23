<script>
	// The file of a page could not be fetched: no connection, or the panel is being updated.
	import { t } from '$lib/i18n/index.js';
	import { pageTitle } from '$lib/stores.js';
	$effect(() => { pageTitle.set($t('common.load_failed')); return () => pageTitle.set(''); });
</script>

<div class="card empty">
	<h1>{$t('common.load_failed')}</h1>
	<p>{$t('common.load_failed_text')}</p>
	<button class="btn primary" onclick={() => location.reload()}>{$t('common.reload')}</button>
</div>
