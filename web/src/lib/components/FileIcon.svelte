<script>
	// Icons of the File Manager list.
	// kind: folder | mail | ftp | web | text | code | image | archive | file; link adds the chain.
	import Fa from './Fa.svelte';
	let { kind = 'file', link = false } = $props();
	const NAME = { folder: 'folder', mail: 'envelope', ftp: 'exchange', web: 'globe', text: 'file-text', code: 'file-code', image: 'file-image', archive: 'file-archive' };
	const COLOR = { folder: '#eeae4a', mail: '#226aab', ftp: '#23ad88', web: '#0395e5' };
</script>

<span style="color:{COLOR[kind] ?? '#7d6498'}"><Fa name={NAME[kind] ?? 'file'} size={20} />{#if link}<b><Fa name="link" /></b>{/if}</span>

<style>
	span { position: relative; display: flex; width: 20px; height: 20px; }
	b { position: absolute; left: 10px; top: 9px; display: flex; color: var(--text); transform: rotate(90deg); }
</style>
