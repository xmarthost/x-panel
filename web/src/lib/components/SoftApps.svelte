<script>
	// The start-page section of Softaculous. It writes this section for other panels as a script
	// (index.live.php?act=top): we read the entries out of its text, nothing of it is run.
	import { ChevronLeft, ChevronRight } from '@lucide/svelte';
	import { t } from '$lib/i18n/index.js';
	let { tools = [] } = $props();

	const base = '/cpsess' + (location.pathname.match(/^\/xpsess(\d+)/)?.[1] ?? '') + '/frontend/jupiter/';
	const KEY = 'xp_softapps';
	// until the answer is there: the applications of the list Softaculous installs
	const first = () => [{ title: $t('dash.soft_scripts'), items: tools.filter((x) => x.kw !== 'soft_div_icons').map((x) => ({ href: x.full, name: $t('tools.' + x.id), img: x.img })) }];
	let rows = $state.raw(read() ?? first());
	let note = $state.raw(null);

	function read() {
		try { const c = JSON.parse(sessionStorage.getItem(KEY)); return c?.length ? c : null; } catch { return null; }
	}
	const own = (s) => (/^softaculous\/[^\s"'<>]*$/.test(s ?? '') && !s.includes('..') ? s : null);
	const picture = (s) => (s?.startsWith('https://images.softaculous.com/') ? s : own(s) && base + s);

	function parse(js) {
		const from = js.indexOf("var soft_html = '");
		const len = from < 0 ? -1 : js.slice(from + 17).search(/(?<!\\)';/);
		if (len < 0) return null;
		const html = js.slice(from + 17, from + 17 + len).replaceAll(`'+"\\n"+'`, '\n').replaceAll("\\'", "'");
		const doc = new DOMParser().parseFromString(html, 'text/html');
		const up = doc.querySelector('a[href*="showupdates"]');
		const out = [...doc.querySelectorAll('.softac_cat, .softac_ins')].map((h) => ({
			title: h.textContent.trim(),
			cats: !!h.nextElementSibling?.querySelector('a i'),
			items: [...(h.nextElementSibling?.querySelectorAll('a[href]') ?? [])].filter((a) => own(a.getAttribute('href')) && a.textContent.trim()).map((a) => ({
				href: a.getAttribute('href'), name: a.textContent.trim(), blank: a.target === '_blank',
				img: picture(a.querySelector('img')?.getAttribute('src')), icon: [...(a.querySelector('i')?.classList ?? [])].find((c) => /^sai-[a-z_]+$/.test(c))
			}))
		})).filter((x) => x.items.length);
		return { out, note: up && own(up.getAttribute('href')) ? { href: up.getAttribute('href'), text: up.textContent.trim() } : null };
	}

	$effect(() => {
		const stop = new AbortController();
		fetch(base + 'softaculous/index.live.php?act=top', { signal: stop.signal })
			.then((r) => (r.ok ? r.text() : ''))
			.then((s) => {
				const p = parse(s);
				if (!p?.out.length) return;
				rows = p.out; note = p.note;
				try { sessionStorage.setItem(KEY, JSON.stringify(p.out)); } catch {}
			}).catch(() => {}); // the list from the start stays
		return () => stop.abort();
	});

	const link = (x) => (x.href?.startsWith('/') ? x.href : base + x.href);

	// The arrows move their row while the pointer is on them; a click or key moves it by a page.
	let timer;
	const lane = (e) => e.currentTarget.parentElement.querySelector('.lane');
	function run(e, by) { const el = lane(e); clearInterval(timer); if (e.pointerType === 'mouse') timer = setInterval(() => (el.scrollLeft += by), 10); }
	const halt = () => clearInterval(timer);
	function page(e, by) { halt(); const el = lane(e); el.scrollBy({ left: by * el.clientWidth * 0.8, behavior: 'smooth' }); }
	$effect(() => halt);
	// a picture that did not arrive is asked for once more
	function again(e) { const i = e.currentTarget; if (i.dataset.again) return; i.dataset.again = '1'; const src = i.src; setTimeout(() => { i.src = ''; i.src = src; }, 2000); }
</script>

<svelte:head><link rel="stylesheet" href={base + 'softaculous/themes/default/css/font-awesome-5.css'} /></svelte:head>

{#if note}<a class="note" href={base + note.href}>{note.text}</a>{/if}
{#each rows as row (row.title)}
	<h3>{row.title}</h3>
	<div class="row" class:cats={row.cats}>
		<button aria-label={$t('dash.scroll_left')} onpointerenter={(e) => run(e, -3)} onpointerleave={halt} onclick={(e) => page(e, -1)}><ChevronLeft size={20} strokeWidth={2.6} /></button>
		<div class="lane">
			{#each row.items as x (x.href)}
				<a href={link(x)} target={x.blank ? '_blank' : undefined} rel={x.blank ? 'noopener' : undefined}>
					{#if row.cats}<i class="fas {x.icon ?? ''}" aria-hidden="true"></i>{:else}<img src={x.img} width="48" height="48" alt="" onerror={again} />{/if}
					<span>{x.name}</span>
				</a>
			{/each}
		</div>
		<button aria-label={$t('dash.scroll_right')} onpointerenter={(e) => run(e, 3)} onpointerleave={halt} onclick={(e) => page(e, 1)}><ChevronRight size={20} strokeWidth={2.6} /></button>
	</div>
{/each}

<style>
	h3 { margin: 0; padding: 5px; background: var(--strip, #eee); color: var(--text); font-size: 14px; line-height: 18px; font-weight: 700; }
	.row { display: flex; }
	.row button { flex: none; width: 15px; padding: 0; background: none; border: 0; color: var(--text); display: grid; place-items: center; cursor: pointer; }
	.row button :global(svg) { flex: none; }
	.lane { flex: 1; min-width: 0; display: flex; overflow-x: auto; scrollbar-width: none; }
	.lane::-webkit-scrollbar { display: none; }
	.lane a { flex: 0 0 100px; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 12px; height: 113px; padding: 0 5px; color: var(--link); font-size: 14px; line-height: 18px; text-align: center; text-decoration: none; }
	.lane a:hover span { text-decoration: underline; }
	.lane a:focus-visible { outline: 2px solid var(--primary); outline-offset: -2px; }
	.lane img { flex: none; object-fit: contain; }
	.cats .lane a { flex-basis: 90px; height: 104px; justify-content: flex-start; padding: 0; gap: 14px; }
	.cats i { height: 50px; padding-top: 10px; font-size: 38px; line-height: 40px; }
	.note { display: block; padding: 7px; background: var(--amber-soft); color: var(--amber-text); text-align: center; }
</style>
