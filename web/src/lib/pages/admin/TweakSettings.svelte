<script>
	// Tweak Settings: every server setting in sections.
	import { SlidersHorizontal } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { loadSession } from '$lib/stores.js';
	import { showErr } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import ClusterCopy from '$lib/components/ClusterCopy.svelte';
	import SettingsForm from '$lib/components/SettingsForm.svelte';
	let items = $state(null);
	api.get('/admin/tweak-settings').then((r) => (items = r.settings)).catch(showErr);
	async function save(values) {
		const r = await api.put('/admin/tweak-settings', { values });
		await loadSession();
		return r.settings;
	}
</script>

<PageHead title={$t('tools.tweak_settings')} icon={SlidersHorizontal} />
{#if items}
	<SettingsForm settings={items} {save} label={$t('tools.tweak_settings')}>
		{#snippet notes()}<div class="notes"><b>{$t('tw.notes')}</b><ul><li>{$t('tw.note_stats')}</li><li>{$t('tw.note_off')}</li></ul></div>{/snippet}
	</SettingsForm>
	<ClusterCopy group="tweaks" />
{:else}<p class="muted">{$t('common.loading')}</p>{/if}

<style>
	.notes { font-size: 13px; margin: 22px 0 0; } .notes ul { margin: 8px 0 0; padding-left: 28px; }
</style>
