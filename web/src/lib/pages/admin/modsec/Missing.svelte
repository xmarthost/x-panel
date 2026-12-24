<script>
	import { t } from '$lib/i18n/index.js';
	import { u } from '$lib/nav.js';
	let { d } = $props();
</script>

<div class="alert info"><p><b>{$t('msec.info')}</b> {$t(d.reason === 'nginx' ? 'msec.nginx' : 'msec.missing')} {#if d.reason !== 'nginx'}<a href={u('/distro-packages')}>{$t('tools.distro_packages')}</a>{/if}</p></div>
