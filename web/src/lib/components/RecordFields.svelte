<script>
	// The value of one DNS record, one labelled line for each part.
	import { t } from '$lib/i18n/index.js';
	let { type, rec = $bindable(), bad = false, id = 'rf' } = $props();
	const HOLD = { A: '203.0.113.11', AAAA: '2001:db8::11', CNAME: 'example.com', NS: 'ns1.example.com' };
	const PARTS = {
		MX: [['priority', 'n'], ['host', 'h']], SRV: [['priority', 'n'], ['weight', 'n'], ['port', 'n'], ['host', 't']],
		CAA: [['flag', 'n'], ['tag', 's'], ['value', 'v']], SVCB: [['priority', 'n'], ['host', 't'], ['params', 'p']], HTTPS: [['priority', 'n'], ['host', 't'], ['params', 'p']], DMARC: [['policy', 's'], ['mail', 'm']]
	};
	const LABEL = { priority: 'dns.priority', weight: 'dns.weight', port: 'dns.port', flag: 'dns.flag', tag: 'dns.tag', value: 'dns.caa_value', params: 'zed.params', policy: 'zed.policy', mail: 'zed.report_to' };
	const TAGS = { tag: ['issue', 'issuewild', 'iodef'], policy: ['none', 'quarantine', 'reject'] };
	const label = (k, kind) => (k === 'host' ? (kind === 'h' ? 'zed.destination' : 'dns.target') : LABEL[k]);
</script>

{#if PARTS[type]}<div class="p">{#each PARTS[type] as [k, kind] (k)}<label for="{id}-{k}">{$t(label(k, kind))}</label>
	{#if kind === 's'}<select id="{id}-{k}" bind:value={rec[k]}>{#each TAGS[k] as x}<option value={x}>{k === 'policy' ? $t('zed.p_' + x) : x}</option>{/each}</select>
	{:else}<input id="{id}-{k}" bind:value={rec[k]} inputmode={kind === 'n' ? 'numeric' : undefined} placeholder={kind === 'n' ? $t('zed.integer') : kind === 'h' || kind === 't' ? $t('zed.fqdn') : kind === 'm' ? 'dmarc@example.com' : ''} autocapitalize="off" spellcheck="false" aria-invalid={bad ? 'true' : undefined} />{/if}{/each}</div>
{:else if type === 'TXT'}<textarea bind:value={rec.value} rows="3" maxlength="4000" aria-label={$t('dns.record')} aria-invalid={bad ? 'true' : undefined} spellcheck="false"></textarea>
{:else}<input bind:value={rec.value} placeholder={HOLD[type]} aria-label={$t('dns.record')} autocapitalize="off" spellcheck="false" aria-invalid={bad ? 'true' : undefined} />{/if}

<style>
	.p { display: grid; grid-template-columns: max-content 1fr; gap: 6px 14px; align-items: center; } .p label { font-weight: 600; } input, select, textarea { width: 100%; } input, select { height: 34px; }
</style>
