// Every law, A to Z, with filters. The address bar holds the filters so any view can be reopened.
import { $, $$, html, raw, set, make, num, plural, debounce, TOPICS, KINDS, url } from '../lib.js';
import { get } from '../api.js';
import { ic, lawRow, empty, skeleton, oops } from '../ui.js';
import { quietly, app } from '../app.js';

const SORTS = [['title', 'A to Z'], ['newest', 'Newest first'], ['oldest', 'Oldest first'], ['amended', 'Recently changed'], ['longest', 'Longest first']];
const STATUS = [['', 'Any status'], ['in_force', 'In force'], ['not_in_force', 'Not yet in force'], ['repealed', 'Repealed'], ['law', 'Bills that became law'], ['active', 'Bills before Parliament'], ['died,defeated,withdrawn', 'Bills that did not pass']];
const KEYS = ['kind', 'topic', 'status', 'letter', 'q', 'sort', 'from', 'to', 'parl'];
const PER = 60;
const kept = new Map(); // filter string -> rows already loaded, so Back returns to the same place

export default async function library(route) {
  const f = Object.fromEntries(KEYS.map((k) => [k, route.params.get(k) || '']));
  const key = () => String(new URLSearchParams(Object.entries(f).filter(([, v]) => v)));
  const load = (page) => get('docs', { ...f, sort: f.sort || 'title', page, per: PER });
  const had = kept.get(key()), first = had?.first || await load(1), rows = had ? had.rows : [...first.items];
  const state = { page: had?.page || 1, total: first.total, rows, busy: false };
  const counts = app.status?.data?.counts || {};
  const kinds = ['act', 'reg', 'enacted', 'bill', 'prov'].filter((k) => counts[k]);

  const chips = () => html`<div class="chips" role="group" aria-label="Kind"><button type="button" class="chip" data-kind="" aria-pressed="${f.kind ? 'false' : 'true'}">Everything</button>${kinds.map((k) => html`<button type="button" class="chip" data-kind="${k}" aria-pressed="${f.kind === k ? 'true' : 'false'}">${KINDS[k].many} <span class="n">${num(counts[k])}</span></button>`)}</div>`;
  const letters = (l = {}) => (f.sort && f.sort !== 'title') || f.q ? '' : html`<nav class="az" aria-label="Letters"><button type="button" data-l="" aria-pressed="${f.letter ? 'false' : 'true'}">All</button>${'ABCDEFGHIJKLMNOPQRSTUVWXYZ'.split('').map((c) => html`<button type="button" data-l="${c}" aria-pressed="${f.letter === c ? 'true' : 'false'}" ${raw(l[c] ? '' : 'disabled')}>${c}</button>`)}</nav>`;
  const line = () => html`<b>${plural(state.total, 'result')}</b>${f.from || f.to ? html` from ${f.from || 'the start'} to ${f.to || 'today'} <button type="button" class="btn small quiet" data-years>${ic('close', 15)}Any year</button>` : ''}`;
  const none = () => empty('library', 'Nothing matches those filters', 'Try fewer filters, or search the full text instead.', html`<button type="button" class="btn" data-reset>Clear the filters</button>`);

  return {
    title: 'All laws', cls: 'p-lib',
    top: html`<h1>All laws</h1><p class="lead">Every federal Act and regulation, every Act as Parliament passed it since 2001, and the bills behind them.</p>`,
    body: html`<div class="lib-f"><div class="find slim">${ic('filter', 18)}<input type="search" id="lib-q" placeholder="Filter by title, number or common name" aria-label="Filter by title, number or common name" value="${f.q}"></div>
        <select class="in" id="lib-t" aria-label="Section"><option value="">All subjects</option>${Object.entries(TOPICS).map(([k, t]) => html`<option value="${k}" ${raw(f.topic === k ? 'selected' : '')}>${t.title}</option>`)}</select>
        <select class="in" id="lib-s" aria-label="Status">${STATUS.map(([k, t]) => html`<option value="${k}" ${raw(f.status === k ? 'selected' : '')}>${t}</option>`)}</select>
        <select class="in" id="lib-o" aria-label="Order">${SORTS.map(([k, t]) => html`<option value="${k}" ${raw((f.sort || 'title') === k ? 'selected' : '')}>${t}</option>`)}</select></div>
      <div id="lib-c">${chips()}</div><div id="lib-l">${letters(first.letters)}</div>
      <p class="count" id="lib-n" aria-live="polite">${line()}</p>
      <ul class="rows ${had ? '' : 'enter'}" id="lib-r">${rows.map((d, i) => lawRow(d, had ? {} : { i }))}</ul><div id="lib-e">${rows.length ? '' : none()}</div><div class="tail" id="lib-more" ${raw(rows.length < state.total ? '' : 'hidden')}>${skeleton(3)}</div>`,
    change: async (r) => { const same = KEYS.every((k) => (r.params.get(k) || '') === f[k]); return same; },
    mount({ page, signal }) {
      const list = $('#lib-r', page), tail = $('#lib-more', page); let turn = 0;
      const keep = () => { kept.set(key(), { first: { total: state.total, letters: state.letters || first.letters, items: [] }, rows: state.rows, page: state.page }); if (kept.size > 12) kept.delete(kept.keys().next().value); };
      keep();
      const more = async () => {
        if (state.busy || state.rows.length >= state.total) return; state.busy = true; const mine = turn;
        try { const r = await load(state.page + 1); if (mine !== turn || signal.aborted) return; state.page++; state.rows.push(...r.items); list.append(...r.items.map((d) => make(lawRow(d)))); tail.hidden = state.rows.length >= state.total; keep(); }
        catch (e) { oops(e); } finally { state.busy = false; }
        const b = tail.getBoundingClientRect(); if (!tail.hidden && b.top < innerHeight + 900) more();
      };
      const eye = new IntersectionObserver((e) => e[0].isIntersecting && more(), { rootMargin: '900px' }); eye.observe(tail); signal.addEventListener('abort', () => eye.disconnect());
      const again = async () => {
        const mine = ++turn; quietly(url.library(f)); list.classList.add('wait');
        try {
          const r = await load(1); if (mine !== turn || signal.aborted) return;
          Object.assign(state, { page: 1, total: r.total, rows: [...r.items], busy: false, letters: r.letters });
          set($('#lib-c', page), chips()); set($('#lib-l', page), letters(r.letters)); set($('#lib-n', page), line());
          list.classList.remove('enter', 'wait'); void list.offsetWidth; list.classList.add('enter');
          set(list, r.items.map((d, i) => lawRow(d, { i }))); set($('#lib-e', page), r.items.length ? '' : none()); tail.hidden = state.rows.length >= state.total; keep();
        } catch (e) { list.classList.remove('wait'); oops(e); }
      };
      page.addEventListener('click', (e) => {
        const k = e.target.closest('[data-kind]'), l = e.target.closest('[data-l]');
        if (k) { f.kind = k.dataset.kind; f.letter = ''; return again(); }
        if (l) { f.letter = l.dataset.l; return again(); }
        if (e.target.closest('[data-years]')) { f.from = f.to = ''; return again(); }
        if (e.target.closest('[data-reset]')) { KEYS.forEach((x) => { f[x] = ''; }); $('#lib-q', page).value = ''; $$('select', page).forEach((s) => { s.selectedIndex = 0; }); return again(); }
      }, { signal });
      $('#lib-q', page).addEventListener('input', debounce((e) => { f.q = e.target.value.trim(); f.letter = ''; again(); }, 170), { signal });
      for (const [id, k] of [['#lib-t', 'topic'], ['#lib-s', 'status'], ['#lib-o', 'sort']]) $(id, page).addEventListener('change', (e) => { f[k] = e.target.value === 'title' ? '' : e.target.value; f.letter = ''; again(); }, { signal });
    },
  };
}
