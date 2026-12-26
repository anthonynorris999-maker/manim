// Two chart forms, both readable as a table and both with a tooltip on every mark.
import { $, html, raw, num } from './lib.js';
import { ic, tip } from './ui.js';

const niceTop = (v) => { const p = 10 ** Math.floor(Math.log10(Math.max(v, 1))); return [1, 1.5, 2, 2.5, 3, 4, 5, 6, 8, 10].map((x) => x * p).find((x) => x >= v); };
const head = (title, sub) => html`<header><div><h3>${title}</h3><p>${sub}</p></div><button type="button" class="icb" data-table aria-pressed="false" aria-label="Show as a table" title="Show as a table">${ic('table')}</button></header>`;
const table = (cols, rows) => html`<div class="scroll" data-rows hidden><table class="t"><thead><tr>${cols.map((c) => html`<th>${c}</th>`)}</tr></thead><tbody>${rows.map((r) => html`<tr>${r.map((c) => html`<td>${c}</td>`)}</tr>`)}</tbody></table></div>`;

/** Columns over time. items: [{label, value, href, tip}] ; every = how often a label is printed. */
export function columns({ title, sub, items, unit, every = 5, first = 'Year' }) {
  const top = niceTop(Math.max(...items.map((i) => i.value), 1));
  return html`<section class="chart" data-chart>${head(title, sub)}
    <div data-plot><div class="plot"><div class="grid" aria-hidden="true">${[1, .5].map((k) => html`<span style="bottom:${k * 100}%">${num(top * k)}</span>`)}</div>
      <div class="cols">${items.map((d, i) => html`<a href="${d.href || '#'}" ${raw(d.href ? '' : 'role="img" data-dead')} aria-label="${d.label}: ${num(d.value)} ${unit}" data-tip="${d.tip || d.label}" data-val="${num(d.value)} ${unit}" style="--i:${i};--v:${(d.value / top) * 100}"><i></i></a>`)}</div></div>
      <div class="xax" aria-hidden="true">${items.map((d, i) => html`<span>${i % every === 0 ? d.label : ''}</span>`)}</div></div>
    ${table([first, unit[0].toUpperCase() + unit.slice(1)], items.map((d) => [d.tip || d.label, num(d.value)]))}</section>`;
}

/** Ranked bars with the name and value written out. items: [{label, value, show, href}] */
export function bars({ title, sub, items, cols = ['Law', 'Size'] }) {
  const top = Math.max(...items.map((i) => i.value), 1);
  return html`<section class="chart" data-chart>${head(title, sub)}
    <div class="hbar" data-plot>${items.map((d, i) => html`<a href="${d.href}"><b>${d.label}</b><span>${d.show || num(d.value)}</span><i style="--i:${i};--v:${(d.value / top) * 100}"></i></a>`)}</div>
    ${table(cols, items.map((d) => [d.label, d.show || num(d.value)]))}</section>`;
}

export function wireCharts(root, signal) {
  root.addEventListener('click', (e) => {
    const b = e.target.closest('[data-table]'); if (e.target.closest('[data-dead]')) e.preventDefault(); if (!b) return;
    const c = b.closest('[data-chart]'), on = b.getAttribute('aria-pressed') !== 'true';
    b.setAttribute('aria-pressed', on); $('[data-rows]', c).hidden = !on; $('[data-plot]', c).hidden = on;
  }, { signal });
  const show = (e) => { const a = e.target.closest?.('[data-tip]'); if (a) tip(a.querySelector('i'), html`<b>${a.dataset.val}</b> &nbsp;${a.dataset.tip}`); else tip(null); };
  root.addEventListener('pointerover', show, { signal }); root.addEventListener('focusin', show, { signal });
  root.addEventListener('pointerleave', () => tip(null), { signal }); root.addEventListener('focusout', () => tip(null), { signal });
  signal.addEventListener('abort', () => tip(null)); addEventListener('scroll', () => tip(null), { signal, passive: true });
}
