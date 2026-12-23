<script>
	// Choose one account (or several) by domain or user name.
	import { t } from '$lib/i18n/index.js';
	let { accounts, value = $bindable(''), values = $bindable([]), multi = false, note = null } = $props();
	let q = $state('');
	let by = $state('domain');
	let shown = $derived(accounts.filter((a) => !q || (by === 'domain' ? a.primary_domain : a.username).toLowerCase().includes(q.trim().toLowerCase())));
	let allOn = $derived(shown.length > 0 && shown.every((a) => values.includes(a.id)));
	function toggleAll() { values = allOn ? values.filter((v) => !shown.some((a) => a.id === v)) : [...new Set([...values, ...shown.map((a) => a.id)])]; }
</script>

<div class="card pick">
	<div class="card-head"><h2>{$t(multi ? 'pick.many' : 'pick.one')}</h2></div>
	<div class="card-body">
		<div class="row by">
			<span>{$t('pick.by')}</span>
			<label><input type="radio" bind:group={by} value="domain" /> {$t('acc.domain')}</label>
			<label><input type="radio" bind:group={by} value="username" /> {$t('acc.username')}</label>
			<input type="search" bind:value={q} placeholder={$t('common.search')} aria-label={$t('common.search')} />
		</div>
		<div class="tw list"><table class="table small">
			<thead><tr><th class="c">{#if multi}<input type="checkbox" checked={allOn} onchange={toggleAll} aria-label={$t('common.all')} />{/if}</th><th>{$t('acc.domain')}</th><th>{$t('acc.username')}</th>{#if note}<th>{note.label}</th>{/if}</tr></thead>
			<tbody>{#each shown as a (a.id)}<tr>
				<td class="c">{#if multi}<input type="checkbox" bind:group={values} value={a.id} aria-label={a.username} />{:else}<input type="radio" bind:group={value} value={String(a.id)} aria-label={a.username} />{/if}</td>
				<td>{a.primary_domain || '—'}</td><td>{a.username}</td>{#if note}<td>{note.of(a)}</td>{/if}
			</tr>{:else}<tr><td colspan="4" class="empty">{$t('sys.none')}</td></tr>{/each}</tbody>
		</table></div>
	</div>
</div>

<style>
	.by { flex-wrap: wrap; gap: 14px; margin-bottom: 12px; }
	.by input[type='search'] { max-width: 280px; }
	.list { max-height: 380px; overflow-y: auto; border: 1px solid var(--border); border-radius: var(--radius); }
	.c { width: 36px; }
</style>
