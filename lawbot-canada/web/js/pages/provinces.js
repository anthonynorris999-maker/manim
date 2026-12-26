// Provinces and territories: pick a place on the map, or compare them all.
import { $, $$, html, raw, set, TOPICS, day, calm, url } from '../lib.js';
import { get } from '../api.js';
import { ic, cites, setting, saveSetting, empty, oops } from '../ui.js';
import { quietly } from '../app.js';

const SPOT = { yt: [1, 1], nt: [2, 1], nu: [3, 1], bc: [1, 2], ab: [2, 2], sk: [3, 2], mb: [4, 2], on: [5, 2], qc: [6, 2], nl: [8, 2], nb: [7, 3], pe: [8, 3], ns: [8, 4] };
const SYSTEM = { public: 'Public insurer', private: 'Private insurers', mixed: 'Public and private' };
const money = (s) => /\$[\d,]+(?:\.\d+)?(?:\s?million)?/.exec(s || '')?.[0] || '';
const percent = (s) => { const list = [...String(s || '').split(/[;(]/)[0].matchAll(/(\d+(?:\.\d+)?)\s?%/g)].map((m) => Number(m[1])); return list.length ? `${Number(list.reduce((a, b) => a + b, 0).toFixed(3))}%` : ''; };
const FACTS = {
  system: ['Car insurance', (p) => ({ public: 'Public', private: 'Private', mixed: 'Mixed' })[p.auto?.system] || 'Not found'],
  liability: ['Minimum liability', (p) => money(p.auto?.minimum?.liability) || 'Not found'],
  wage: ['Minimum wage', (p) => money(p.business?.minimumWage?.value) || 'Not found'],
  tax: ['Sales tax', (p) => percent(p.business?.salesTax) || 'Not found'],
};
const link = (o) => !o?.name ? '' : o.url ? html`<a href="${o.url}" target="_blank" rel="noopener">${o.name}</a>` : o.name;

export default async function provinces(route) {
  const list = await get('provinces'), by = Object.fromEntries((list || []).map((p) => [p.code, p]));
  let code = by[route.parts[0]] ? route.parts[0] : by[setting('province')] ? setting('province') : '', fact = setting('province.fact', 'system'), topic = '';
  if (!FACTS[fact]) fact = 'system';
  const tiles = () => Object.entries(SPOT).filter(([c]) => by[c]).map(([c, [x, y]]) => html`<button type="button" class="tile ${by[c].auto?.system || ''}" data-c="${c}" style="grid-area:${y}/${x}" aria-pressed="${c === code ? 'true' : 'false'}" aria-label="${by[c].name}: ${FACTS[fact][0]}, ${FACTS[fact][1](by[c])}"><b>${c.toUpperCase()}</b><span>${FACTS[fact][1](by[c])}</span></button>`);
  const notes = (n) => n?.length > 0 && html`<ul class="pts pro">${n.map((x) => html`<li><span>${x.text}</span>${cites(x.cites, 'sub')}</li>`)}</ul>`;
  const facts = (rows) => html`<dl class="facts">${rows.filter(([, v]) => v && String(v) !== '').map(([k, v]) => html`<div><dt>${k}</dt><dd>${v}</dd></div>`)}</dl>`;
  const place = (p) => { const a = p.auto || {}, m = a.minimum || {}, i = p.insurance || {}, b = p.business || {}; return html`<article class="pl" id="pl"><header><h2>${p.name}</h2>${p.lawSite?.url && html`<a class="btn small" href="${p.lawSite.url}" target="_blank" rel="noopener">${ic('external', 16)}${p.lawSite.name}</a>`}</header><p class="lead2">${p.snapshot}</p>
    <section class="automotive"><h3><i class="dot automotive"></i>Automotive</h3>${facts([['Who insures cars', [...new Set([SYSTEM[a.system], a.insurer].filter(Boolean))].join(': ')], ['Minimum liability', m.liability], ['Injury benefits', m.benefits], ['Also included', m.other], ['Fault and suing', a.fault], ['Driving without insurance', a.uninsured], ['Used-vehicle inspection', a.inspection], ['Dealers are licensed by', link(a.dealers)], ['Insurance regulator', link(a.regulator)]])}${notes(a.notes)}${cites(a.cites)}</section>
    <section class="insurance"><h3><i class="dot insurance"></i>Insurance</h3>${facts([['Main law', i.act], ['Regulator', link(i.regulator)], ['Time limit to sue an insurer', i.limitation]])}${notes(i.notes)}${cites(i.cites)}</section>
    <section class="business"><h3><i class="dot business"></i>Business</h3>${facts([['Register a business at', link(b.registry)], ['Employment law', b.employmentAct], ['Minimum wage', [b.minimumWage?.value, b.minimumWage?.effective && `from ${/^\d{4}/.test(b.minimumWage.effective) ? day(b.minimumWage.effective) : b.minimumWage.effective}`].filter(Boolean).join(', ')], ['Sales tax', b.salesTax], ['Consumer law', b.consumerAct], ['Workers’ compensation', link(b.workersComp)], ['Basic time limit to sue', b.limitation]])}${notes(b.notes)}${cites(b.cites)}</section>
    <section class="stat"><div class="h-line"><h3>The laws themselves</h3><div class="chips">${[['', 'All'], ...Object.entries(TOPICS).map(([k, t]) => [k, t.title])].map(([k, t]) => html`<button type="button" class="chip" data-st="${k}" aria-pressed="${k === topic ? 'true' : 'false'}">${t}</button>`)}</div></div>
      <ul class="refs">${(p.statutes || []).map((s) => html`<li data-t="${s.topic}"><a href="${s.url}" target="_blank" rel="noopener">${ic('external', 17)}<span><b>${s.title}</b><small>${s.citation}</small><em>${s.what}</em></span></a><span class="tag ${s.topic}">${TOPICS[s.topic]?.title}</span></li>`)}</ul></section></article>`; };
  const compare = html`<section class="cmp"><h2>Compare them all</h2><div class="scroll"><table class="t"><thead><tr><th>Place</th><th>Car insurance</th><th>Minimum liability</th><th>Minimum wage</th><th>Sales tax</th><th>Basic time limit to sue</th></tr></thead><tbody>${Object.keys(SPOT).filter((c) => by[c]).sort((a, b) => by[a].name.localeCompare(by[b].name)).map((c) => { const p = by[c]; return html`<tr><td><a href="#/provinces/${c}"><b>${p.name}</b></a></td><td>${p.auto?.insurer || SYSTEM[p.auto?.system]}</td><td>${p.auto?.minimum?.liability || 'Not found'}</td><td>${p.business?.minimumWage?.value || 'Not found'}</td><td>${p.business?.salesTax || 'Not found'}</td><td>${p.business?.limitation || 'Not found'}</td></tr>`; })}</tbody></table></div></section>`;

  return {
    title: code ? by[code].name : 'Provinces', cls: 'p-prov',
    top: html`<h1>Provinces and territories</h1><p class="lead">Car insurance, wages, consumer law and most day-to-day business rules are set by each province. Pick a place to see its rules.</p>`,
    body: !list?.length ? empty('map', 'Provincial law is not loaded', 'Update the app data in Settings.') : html`<div class="map-w"><div class="chips" role="group" aria-label="Show on the map">${Object.entries(FACTS).map(([k, [t]]) => html`<button type="button" class="chip" data-fact="${k}" aria-pressed="${k === fact ? 'true' : 'false'}">${t}</button>`)}</div>
        <div class="tiles" id="tiles">${tiles()}</div><p class="legend"><span class="k public">Public insurer</span><span class="k mixed">Public and private</span><span class="k private">Private insurers</span></p></div>
      <div id="place">${code ? place(by[code]) : ''}</div>${compare}`,
    change: async (r) => { if (r.parts[0] && by[r.parts[0]]) choose(r.parts[0], true); return true; },
    mount({ page, signal }) {
      choose = (c, scroll) => {
        code = c; saveSetting('province', c).catch(oops); quietly('#/provinces/' + c); document.title = `${by[c].name} · LawBot Canada`; topic = '';
        $$('.tile', page).forEach((t) => t.setAttribute('aria-pressed', t.dataset.c === c)); set($('#place', page), place(by[c]));
        const el = $('#pl', page); if (!calm()) el.animate([{ opacity: 0, transform: 'translateY(16px)' }, { opacity: 1, transform: 'none' }], { duration: 480, easing: 'cubic-bezier(.22,1,.36,1)' });
        if (scroll) el.scrollIntoView({ block: 'start', behavior: calm() ? 'instant' : 'smooth' });
      };
      page.addEventListener('click', (e) => {
        const c = e.target.closest('[data-c]'); if (c) return choose(c.dataset.c, innerWidth < 900);
        const f = e.target.closest('[data-fact]'); if (f) { fact = f.dataset.fact; saveSetting('province.fact', fact).catch(oops); $$('[data-fact]', page).forEach((b) => b.setAttribute('aria-pressed', b === f)); return set($('#tiles', page), tiles()); }
        const s = e.target.closest('[data-st]'); if (s) { topic = s.dataset.st; $$('[data-st]', page).forEach((b) => b.setAttribute('aria-pressed', b === s)); $$('.stat .refs li', page).forEach((li) => { li.hidden = topic && li.dataset.t !== topic; }); }
      }, { signal });
    },
  };
}
let choose = () => {};
export { raw, url };
