<script>
	// The parts of the web server configuration.
	import { Settings2 } from '@lucide/svelte';
	import { u } from '$lib/nav.js';
	import { t } from '$lib/i18n/index.js';
	import PageHead from '$lib/components/PageHead.svelte';
	const L = ['web', 'web_index', 'includes', 'web_ips', 'web_memory', 'web_logs'];
</script>

<PageHead title={$t('tools.apache_config')} icon={Settings2} />
<p>{$t('svx.apache_text')}</p>
<dl>{#each L as x}<dt><a href={u('/service-config/' + x)}>{$t('svx.t_' + x)}</a></dt><dd>{$t('svx.d_' + x)}</dd>{/each}</dl>

<style>dl { max-width: 90ch; } dt { font-size: 16px; margin-top: 18px; } dd { margin: 4px 0 0; }</style>
