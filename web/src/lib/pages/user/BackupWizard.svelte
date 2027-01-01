<script>
	// Backup Wizard: back up or restore, what, and the download or upload.
	import { Archive, CircleArrowLeft } from '@lucide/svelte';
	import { api } from '$lib/api.js';
	import { t } from '$lib/i18n/index.js';
	import { showErr } from '$lib/util.js';
	import PageHead from '$lib/components/PageHead.svelte';
	import FullBackup from '$lib/components/FullBackup.svelte';
	import PartBackup from '$lib/components/PartBackup.svelte';
	let step = $state(1), back = $state(true), what = $state('');
	let dbs = $state([]), domains = $state([]);
	api.get('/user/databases').then((r) => (dbs = r.databases.map((d) => d.name))).catch(showErr);
	api.get('/user/domains').then((l) => (domains = l.filter((d) => d.kind !== 'sub').map((d) => d.name))).catch(showErr);
	const names = $derived(['bkw.s1', step > 1 && !back ? 'bkw.s2r' : 'bkw.s2', step > 1 && !back ? 'bkw.s3r' : 'bkw.s3']);
	const ITEMS = ['home', 'database', 'forwarders', 'filters'];
	function pick(b) { back = b; step = 2; }
	function go(w) { what = w; step = 3; }
</script>

<PageHead title={$t('tools.backup_wizard')} icon={Archive} />
<div class="cl">
	<h2 class="first">{$t('bkw.steps')}</h2>
	<ol class="steps">{#each names as n, i}<li class:now={step === i + 1} aria-current={step === i + 1 ? 'step' : undefined}><span>{i + 1}</span>{#if i + 1 < step}<button class="linkbtn" onclick={() => (step = i + 1)}>{$t(n)}</button>{:else}<b>{$t(n)}</b>{/if}</li>{/each}</ol>
	{#if step === 1}
		<div class="two">{#each [true, false] as b}<div><h3>{$t(b ? 'bkw.backup' : 'backup.restore')}</h3><p>{$t(b ? 'bkw.backup_text' : 'bkw.restore_text')}</p><p class="l">{$t(b ? 'bkw.has' : 'bkw.may')}</p><ul>{#each ITEMS as x}<li>{$t('bkw.i_' + x)}</li>{/each}</ul><button class="btn primary sh" onclick={() => pick(b)}>{$t(b ? 'bkw.backup' : 'backup.restore')}</button></div>{/each}</div>
	{:else if step === 2 && back}
		<div class="two"><div><h2 class="first">{$t('bkp.full')}</h2><p>{$t('bkp.full_text')}</p><button class="btn primary sh" onclick={() => go('full')}>{$t('bkp.full')}</button><p class="nt">{$t('bkw.full_note')}</p></div>
			<div><h2 class="first">{$t('bkw.partial')}</h2><p>{$t('bkw.partial_text')}</p><button class="btn sh" onclick={() => go('home')}>{$t('bkp.home')}</button> <button class="btn sh" onclick={() => go('database')}>{$t('bkp.head_database')}</button> <button class="btn sh" onclick={() => go('mail')}>{$t('bkw.mail')}</button></div></div>
	{:else if step === 2}
		<h2 class="first">{$t('bkw.s2r')}</h2><p>{$t('bkw.type_text')}</p>
		{#each ITEMS as x}<button class="btn sh" onclick={() => go(x)}>{$t(x === 'home' ? 'bkp.home' : 'bkw.b_' + x)}</button>{' '}{/each}
	{:else if what === 'full'}<FullBackup />
	{:else if back}{#each what === 'mail' ? ['forwarders', 'filters'] : [what] as k}<div class="part"><PartBackup kind={k} names={k === 'database' ? dbs : domains} /></div>{/each}
	{:else}<PartBackup kind={what} restore />{/if}
	{#if step > 1}<p class="back"><button class="linkbtn" onclick={() => step--}><CircleArrowLeft size={15} /> {$t('common.go_back')}</button></p>{/if}
</div>

<style>
	.steps { list-style: none; display: grid; grid-template-columns: repeat(3, 1fr); margin: 0 0 22px; padding: 0; border: solid #444; border-width: 2px 0; }
	.steps li { position: relative; display: grid; place-items: center; min-height: 64px; background: #e4e4e4; border-left: 2px solid #aaa; font-size: 17px; } .steps li:first-child { border-left: 0; }
	.steps b { font-weight: 400; } .steps .now { background: var(--card); } .steps .now b { font-weight: 700; }
	.steps span { position: absolute; left: 8px; width: 46px; height: 46px; border-radius: 50%; border: 5px solid #c6c6c6; color: #c6c6c6; display: grid; place-items: center; font-size: 31px; }
	:global(:root[data-theme='dark']) .steps li:not(.now) { background: var(--card-2); }
	.two { display: grid; grid-template-columns: 1fr 1fr; gap: 30px; } .two h3 { font-size: 17px; margin: 0 0 10px; } .two .l { margin-bottom: 6px; } .two ul { margin: 0 0 8px; padding-left: 42px; } .nt { margin-top: 12px !important; } .part { max-width: 553px; }
	@media (max-width: 760px) { .two { grid-template-columns: minmax(0, 1fr); } .steps span { display: none; } }
</style>
