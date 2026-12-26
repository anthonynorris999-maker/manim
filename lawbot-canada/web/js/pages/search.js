// Search everything at once: answered questions first, then laws by name, then the text itself.
import { $, $$, html, raw, set, make, num, plural, TOPICS, KINDS, url } from '../lib.js';
import { get } from '../api.js';
import { ic, hitRow, questionCard, lawRow, suggest, empty, skeleton, oops, me } from '../ui.js';
import { quietly } from '../app.js';

const PER = 25;
const kept = new Map(); // search -> results already loaded, so Back returns to the same place

export default async function search(route) {
  const f = { q: route.params.get('q') || '', kind: route.params.get('kind') || '', topic: route.params.get('topic') || '', status: route.params.get('status') || '' };
  const ask = async () => { if (!f.q) return null; const [r, a] = await Promise.all([get('search', { ...f, page: 1, per: PER }), get('ask', { q: f.q })]); return { r, a }; };
  const key = () => JSON.stringify(f), had = kept.get(key());
  let got = await ask();
  if (got && had && had.items[0]?.ord === got.r.items[0]?.ord) got = { ...got, r: { ...got.r, items: had.items } };

  const results = () => {
    if (!got) return html`${empty('search', 'Search every law, word for word', 'Try a word like “odometer”, a phrase like “duty of care”, or a section like “Criminal Code 320.14”.')}
      ${me.recent.length > 0 && html`<h2>Opened lately</h2><ul class="feed plain">${me.recent.slice(0, 8).map((r) => html`<li><a href="${url.doc(r.target)}">${ic('clock')}<span><b>${r.title}</b><small>${r.sub}</small></span></a></li>`)}</ul>`}`;
    const { r, a } = got, qs = (a.questions || []).filter((x) => !f.topic || x.topic === f.topic).slice(0, 4), terms = (a.terms || []).slice(0, 3), fk = r.facets?.kind || {}, ft = r.facets?.topic || {};
    return html`<div class="s-grid"><div class="s-main">
        ${(r.corrected || a.corrected) && html`<p class="fixed">Nothing matched “${f.q}”, so these are results for <b>${r.corrected || a.corrected}</b>.</p>`}
        ${r.notice && html`<aside class="prov-n">${ic('map', 20)}<div><b>${r.notice.title}</b><p>${r.notice.text}</p><a href="#/provinces">Open the provinces page for your province's laws</a></div></aside>`}
        ${/\b(grants?|funding|subsid(y|ies)|black[- ]?owned|startup money)\b/i.test(f.q) && html`<aside class="prov-n">${ic('store', 20)}<div><b>Looking for money for a business?</b><p>Government grants, loans and tax credits are programs, so they are listed apart from the law.</p><a href="${url.topic('business', 'funding', /\bblack\b/i.test(f.q) ? 'black' : '')}">Open Grants and funding</a></div></aside>`}
        ${qs.length > 0 && html`<section class="s-q"><h2>Answered questions</h2>${qs.map((q, i) => questionCard(q, { topic: true, open: i === 0 }))}</section>`}
        ${r.titles?.length > 0 && html`<section><h2>Laws with that name</h2><ul class="rows">${r.titles.slice(0, 5).map((d) => lawRow(d))}</ul></section>`}
        <section><h2>In the text of the law</h2><p class="count" aria-live="polite">${r.total ? html`<b>${plural(r.total, 'place')}</b> found in ${r.tookMs < 1000 ? `${(Math.max(1, Math.round(r.tookMs)) / 1000).toFixed(3)} seconds` : `${(r.tookMs / 1000).toFixed(1)} seconds`}` : 'No section has all of those words.'}</p>
          <ul class="hits" id="hits">${r.items.map((h) => hitRow(h, f.q))}</ul>${r.total > r.items.length && r.items.length % PER === 0 ? html`<button type="button" class="btn" id="s-more">Show more</button>` : ''}
          ${!r.total && !qs.length && !r.titles?.length ? empty('search', `Nothing found for “${f.q}”`, 'Check the spelling, or use fewer words.') : ''}</section></div>
      <aside class="s-side"><h3>Narrow it down</h3>
        <div class="fac"><button type="button" data-k="kind" data-v="" aria-pressed="${f.kind ? 'false' : 'true'}">Every kind</button>${Object.keys(KINDS).filter((k) => fk[k]).map((k) => html`<button type="button" data-k="kind" data-v="${k}" aria-pressed="${f.kind === k ? 'true' : 'false'}">${ic(KINDS[k].icon, 17)}${KINDS[k].many}<span class="n">${num(fk[k])}</span></button>`)}</div>
        <div class="fac"><button type="button" data-k="topic" data-v="" aria-pressed="${f.topic ? 'false' : 'true'}">Every subject</button>${Object.entries(TOPICS).filter(([k]) => ft[k]).map(([k, t]) => html`<button type="button" data-k="topic" data-v="${k}" aria-pressed="${f.topic === k ? 'true' : 'false'}"><i class="dot ${k}"></i>${t.title}<span class="n">${num(ft[k])}</span></button>`)}</div>
        <label class="sw-l"><input type="checkbox" id="s-live" ${raw(f.status === 'in_force' ? 'checked' : '')}><span>Only law in force</span></label>
        ${terms.length > 0 && html`<h3>What the word means</h3><dl class="defs">${terms.map((t) => html`<div><dt>${t.term}</dt><dd>${t.text.length > 260 ? t.text.slice(0, 250).replace(/\s\S*$/, '') + '…' : t.text}<div class="cites"><a class="cite" href="${url.doc(t.doc.id, t.label)}" data-peek="${t.doc.id}" data-sec="${t.label}">${ic('act', 15)}<span>${t.doc.title}, s. ${t.label}</span></a></div></dd></div>`)}</dl><a href="#/words?q=${encodeURIComponent(f.q)}">See every meaning</a>`}</aside></div>`;
  };

  return {
    title: f.q ? `“${f.q}”` : 'Search', nav: 'search', cls: 'p-search', world: f.topic || '',
    top: html`<h1 class="sr">Search</h1><form class="find" role="search" id="s-form">${ic('search', 22)}<input type="search" value="${f.q}" placeholder="Search every law, question and word" aria-label="Search every law, question and word"><button class="btn main">Search</button></form>`,
    body: html`<div id="s-out">${results()}</div>`,
    change: async (r) => ['q', 'kind', 'topic', 'status'].every((k) => (r.params.get(k) || '') === f[k]),
    mount({ top, page, signal }) {
      const input = $('input', top), out = $('#s-out', page); let turn = 0, at = Math.ceil((got?.r.items.length || PER) / PER);
      if (!f.q) input.focus();
      suggest(input);
      $('#s-form', top).addEventListener('submit', (e) => { e.preventDefault(); const q = input.value.trim(); if (q) location.hash = url.search(q, f.topic ? { topic: f.topic } : {}); }, { signal });
      const again = async () => { const mine = ++turn; at = 1; quietly(url.search(f.q, Object.fromEntries(Object.entries(f).filter(([k, v]) => k !== 'q' && v)))); out.classList.add('wait'); try { got = await ask(); if (mine === turn) set(out, results()); } catch (e) { oops(e); } finally { out.classList.remove('wait'); } };
      page.addEventListener('click', async (e) => {
        const b = e.target.closest('[data-k]'); if (b) { f[b.dataset.k] = b.dataset.v; return again(); }
        const m = e.target.closest('#s-more'); if (!m) return;
        m.disabled = true;
        try { const r = await get('search', { ...f, page: ++at, per: PER }); got.r = { ...got.r, items: [...got.r.items, ...r.items] }; kept.set(key(), { items: got.r.items }); if (kept.size > 12) kept.delete(kept.keys().next().value); $('#hits', page).append(...r.items.map((h) => make(hitRow(h, f.q)))); if (at * PER >= r.total) m.remove(); else m.disabled = false; } catch (err) { at--; m.disabled = false; oops(err); }
      }, { signal });
      page.addEventListener('change', (e) => { if (e.target.id === 's-live') { f.status = e.target.checked ? 'in_force' : ''; again(); } }, { signal });
    },
  };
}
export { $$, skeleton };
