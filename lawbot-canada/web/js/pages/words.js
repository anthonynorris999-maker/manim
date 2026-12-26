// The dictionary: every word the federal law defines, with the section that defines it.
import { $, html, raw, set, make, plural, debounce, url } from '../lib.js';
import { get } from '../api.js';
import { ic, empty, skeleton, oops, highlight, clearHighlight } from '../ui.js';
import { quietly } from '../app.js';

const PER = 60;
const kept = new Map(); // word -> definitions already loaded, so Back returns to the same place
export default async function words(route) {
  let q = route.params.get('q') || '', page1 = kept.get(route.params.get('q') || '') || await get('terms', { q, page: 1, per: PER });
  const row = (group) => html`<li class="term"><h2>${group[0].term}</h2><ul>${group.map((t) => html`<li><p>${t.text}</p><a class="cite" href="${url.doc(t.doc.id, t.label)}" data-peek="${t.doc.id}" data-sec="${t.label}">${ic('act', 15)}<span>${t.doc.title}${t.label ? `, s. ${t.label}` : ''}</span></a></li>`)}</ul></li>`;
  const groups = (items) => { const out = []; for (const t of items) { const l = out.at(-1); if (l && l[0].term.toLowerCase() === t.term.toLowerCase()) l.push(t); else out.push([t]); } return out; };
  const draw = (r) => r.items.length ? groups(r.items).map(row) : empty('words', `No definition of “${q}”`, 'The law may use the word without defining it. Try the full search.', html`<a class="btn" href="${url.search(q)}">Search every law</a>`);
  const line = (r) => html`<b>${plural(r.total, 'definition')}</b>${q ? html` for “${q}”` : ''}`;
  return {
    title: 'Dictionary', cls: 'p-words',
    top: html`<h1>Dictionary</h1><p class="lead">Every word that federal law defines, in its own words. The same word can mean different things in different laws.</p>
      <form class="find" role="search" id="w-form">${ic('search', 22)}<input type="search" value="${q}" placeholder="Look up a word, like “vehicle” or “insurer”" aria-label="Look up a word"></form>`,
    body: html`<p class="count" id="w-n" aria-live="polite">${line(page1)}</p><ul class="terms" id="w-l">${draw(page1)}</ul><div class="tail" id="w-t" ${raw(page1.total > page1.items.length ? '' : 'hidden')}>${skeleton(3)}</div>`,
    change: async (r) => (r.params.get('q') || '') === q,
    mount({ top, page, signal }) {
      const input = $('input', top), list = $('#w-l', page), tail = $('#w-t', page); let at = Math.ceil(page1.items.length / PER) || 1, total = page1.total, items = page1.items, busy = false, turn = 0;
      if (q) highlight(list, q);
      const more = async () => {
        if (busy || at * PER >= total) return; busy = true; const mine = turn;
        try { const r = await get('terms', { q, page: at + 1, per: PER }); if (mine !== turn || signal.aborted) return; at++; items = [...items, ...r.items]; kept.set(q, { items, total }); if (kept.size > 12) kept.delete(kept.keys().next().value); const next = groups(r.items).map((g) => make(row(g))); list.append(...next); if (q) next.forEach((n) => highlight(n, q)); tail.hidden = at * PER >= total; } catch (e) { oops(e); } finally { busy = false; }
      };
      const eye = new IntersectionObserver((e) => e[0].isIntersecting && more(), { rootMargin: '900px' }); eye.observe(tail); signal.addEventListener('abort', () => eye.disconnect());
      const again = debounce(async () => {
        const mine = ++turn; q = input.value.trim(); quietly('#/words' + (q ? '?q=' + encodeURIComponent(q) : ''));
        try { const r = await get('terms', { q, page: 1, per: PER }); if (mine !== turn || signal.aborted) return; at = 1; total = r.total; items = r.items; clearHighlight(); set(list, draw(r)); set($('#w-n', page), line(r)); tail.hidden = total <= PER; if (q) highlight(list, q); if (scrollY > 200) scrollTo(0, 0); } catch (e) { oops(e); }
      }, 130);
      input.addEventListener('input', again, { signal }); $('#w-form', top).addEventListener('submit', (e) => e.preventDefault(), { signal });
    },
  };
}
