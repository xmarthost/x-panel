<script>
	// A text box for a key or certificate that can also read a file.
	import { t } from '$lib/i18n/index.js';
	import { showErr } from '$lib/util.js';
	let { id, value = $bindable(''), label, help = '', accept = '.pem,.crt,.cer,.key,.txt', required = false, rows = 7 } = $props();
	async function read(e) { const f = e.currentTarget.files?.[0]; if (!f) return; if (f.size > 131072) { showErr({ code: 'too_long', field: 'text', max: 131072 }); return; } value = await f.text(); e.target.value = ''; }
</script>

<label for={id}><b>{label}</b></label>
<textarea {id} class="pem" {rows} {required} spellcheck="false" bind:value></textarea>
{#if help}<small class="hp">{help}</small>{/if}
<label class="fl"><b>{$t('ssl.or_file')}</b> <input type="file" {accept} onchange={read} /></label>

<style>
	.pem { display: block; width: 553px; max-width: 100%; font: 12px/16px monospace; } .hp { display: block; max-width: 553px; margin: 5px 0 0; color: var(--muted); } .fl { display: block; margin: 8px 0 20px !important; }
	.fl input { width: auto; border: 0; background: none; }
</style>
