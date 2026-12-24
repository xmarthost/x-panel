<script>
	import { Gauge } from '@lucide/svelte';
	import { t } from '$lib/i18n/index.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import UsagePanel from '$lib/components/UsagePanel.svelte';
</script>

<PageHead title={$t('iso.user_title')} icon={Gauge} />
<p>{$t('iso.user_desc')}</p>
<div class="sec"><UsagePanel src="/user/usage" /></div>
