<script>
	// A blue on/off switch; the change is only made by onchange.
	let { on = false, label = '', disabled = false, onchange } = $props();
</script>

<button type="button" class="sw" class:on role="switch" aria-checked={on} aria-label={label} {disabled} onclick={() => onchange?.(!on)}><i></i></button>

<style>
	.sw { width: 46px; height: 24px; border-radius: 12px; border: 0; padding: 2px; background: #a9a9a9; cursor: pointer; flex: none; transition: background .15s; }
	.sw i { display: block; width: 20px; height: 20px; border-radius: 50%; background: #fff; transition: transform .15s; }
	.sw.on { background: #0d76bd; } .sw.on i { transform: translateX(22px); }
	.sw:disabled { opacity: .5; cursor: default; }
</style>
