// Canadian law from 1867 to today: events, Parliaments, and an honest list of what this computer holds.
import { phone, place } from '../host.js';
import { $, $$, html, raw, set, day, TOPICS, url, calm, num } from '../lib.js';
import { get } from '../api.js';
import { ic, cites, empty } from '../ui.js';
import { quietly, app } from '../app.js';

const KIND = { constitution: ['Constitution', 'act'], bill: ['Bill', 'bill'], act: ['Act', 'passed'], institution: ['Institution', 'building'], court: ['Court', 'gavel'], milestone: ['Milestone', 'sparkle'] };

export default async function timeline(route) {
  const [t, parls] = await Promise.all([get('timeline'), get('parliaments').catch(() => [])]);
  const events = t.events || [], decade = (d) => d.slice(0, 3) + '0', decades = [...new Set(events.map((e) => decade(e.date)))];
  const list = Array.isArray(parls) ? parls : [], bills = app.status?.data?.counts?.bill > 0;
  const start = 1867, end = new Date().getFullYear() + 1, x = (iso) => ((Number(iso.slice(0, 4)) + (Number(iso.slice(5, 7) || 1) - 1) / 12 - start) / (end - start)) * 100;
  const kinds = Object.keys(KIND).filter((k) => events.some((e) => e.kind === k));

  return {
    title: 'Timeline', cls: 'p-time',
    top: html`<h1>Canadian law since 1867</h1><p class="lead">${t.intro || 'The laws, Parliaments and turning points that built today’s rules.'}</p>`,
    body: html`${!events.length ? empty('history', 'The timeline is not loaded', 'Update the app data in Settings.') : ''}
      ${list.length > 0 && html`<section class="parl"><div class="h-line"><h2>Every Parliament</h2><p id="p-now">${list.length} Parliaments. Pick one to jump to its years.</p></div>
        <div class="p-strip" role="group" aria-label="Parliaments">${list.filter((p) => p.opened).map((p) => html`<button type="button" data-p="${p.n}" style="left:${x(p.opened).toFixed(3)}%;width:${Math.max(.3, (p.dissolved ? x(p.dissolved) : 100) - x(p.opened)).toFixed(3)}%" aria-label="Parliament ${p.n}, ${p.opened.slice(0, 4)} to ${p.dissolved ? p.dissolved.slice(0, 4) : 'today'}, ${(p.pm || []).join(' and ')}"></button>`)}</div>
        <div class="p-years" aria-hidden="true">${[1867, 1900, 1925, 1950, 1975, 2000, 2026].map((y) => html`<span style="left:${((y - start) / (end - start)) * 100}%">${y}</span>`)}</div></section>`}
      <div class="tm"><nav class="dec" aria-label="Decades">${decades.map((d) => html`<a href="#/timeline/${d}" data-d="${d}">${d}s</a>`)}</nav>
        <div><div class="chips" role="group" aria-label="Show"><button type="button" class="chip" data-f="" aria-pressed="true">Everything</button>${Object.entries(TOPICS).map(([k, v]) => html`<button type="button" class="chip" data-f="t:${k}" aria-pressed="false"><i class="dot ${k}"></i>${v.title}</button>`)}${kinds.map((k) => html`<button type="button" class="chip" data-f="k:${k}" aria-pressed="false">${KIND[k][0]}</button>`)}</div>
          ${decades.map((d) => html`<section class="dc" id="d-${d}"><h2>${d}s</h2><ol class="time">${events.filter((e) => decade(e.date) === d).map((e) => html`<li data-k="${e.kind}" data-t="${(e.topics || []).join(' ')}" data-date="${e.date}"><time datetime="${e.date}">${day(e.date)}</time><div><h3>${e.title}</h3><p>${e.detail}</p><div class="me">${KIND[e.kind] ? html`<span class="kind">${ic(KIND[e.kind][1], 16)}${KIND[e.kind][0]}</span>` : ''}${(e.topics || []).map((k) => TOPICS[k] && html`<span class="tag ${k}">${TOPICS[k].title}</span>`)}</div>${cites(e.cites)}</div></li>`)}</ol></section>`)}
        </div></div>
      ${t.coverage?.length > 0 && html`<section class="cov"><h2>What ${place} holds, period by period</h2><p class="legal">Older bills exist only as scanned pages. This list says plainly what is here as searchable text and where the rest is kept.</p>
        <div class="scroll"><table class="t"><thead><tr><th>Period</th><th>${phone ? 'In this library' : 'On this computer'}</th><th>Where the originals are</th></tr></thead><tbody>${t.coverage.map((c) => html`<tr><td><b>${c.period}</b></td><td>${c.what}</td><td>${c.where}${cites(c.cites)}</td></tr>`)}</tbody></table></div></section>`}`,
    change: async (r) => { if (r.parts[0]) $('#d-' + CSS.escape(r.parts[0]))?.scrollIntoView({ behavior: calm() ? 'instant' : 'smooth' }); return true; },
    mount({ page, signal }) {
      if (route.parts[0]) requestAnimationFrame(() => $('#d-' + CSS.escape(route.parts[0]))?.scrollIntoView({ behavior: 'instant' }));
      const links = new Map($$('[data-d]', page).map((a) => [a.dataset.d, a]));
      const eye = new IntersectionObserver((es) => es.forEach((e) => { if (e.isIntersecting) { links.forEach((a) => a.classList.remove('now')); const a = links.get(e.target.id.slice(2)); a?.classList.add('now'); a?.scrollIntoView({ block: 'nearest', inline: 'nearest' }); } }), { rootMargin: '-100px 0px -70% 0px' });
      $$('.dc', page).forEach((s) => eye.observe(s)); signal.addEventListener('abort', () => eye.disconnect());
      const go = (el) => el && scrollTo({ top: el.getBoundingClientRect().top + scrollY - 90, behavior: calm() ? 'instant' : 'smooth' });
      page.addEventListener('click', (e) => {
        const d = e.target.closest('[data-d]'); if (d) { e.preventDefault(); quietly(d.getAttribute('href')); return go($('#d-' + d.dataset.d, page)); }
        const f = e.target.closest('[data-f]');
        if (f) { $$('[data-f]', page).forEach((b) => b.setAttribute('aria-pressed', b === f)); const [k, v] = f.dataset.f.split(':'); $$('.dc li', page).forEach((li) => { li.hidden = v && !(k === 't' ? li.dataset.t.split(' ').includes(v) : li.dataset.k === v); }); $$('.dc', page).forEach((s) => { s.hidden = !$('li:not([hidden])', s); }); return; }
        const p = e.target.closest('[data-p]');
        if (p) {
          const it = list.find((q) => q.n === Number(p.dataset.p)); $$('[data-p]', page).forEach((b) => b.classList.toggle('on', b === p));
          set($('#p-now', page), html`<b>Parliament ${it.n}</b>, ${day(it.opened)} to ${it.dissolved ? day(it.dissolved) : 'today'}. ${(it.pm || []).join(', then ')}.${bills && it.n >= 35 ? html` <a href="${url.library({ kind: 'bill', parl: it.n })}">See its bills</a>` : ''}`);
          const li = $$('.dc li:not([hidden])', page).find((q) => q.dataset.date >= it.opened); if (li && !e.detail) return; go(li);
        }
      }, { signal });
    },
  };
}
export { num, raw };
