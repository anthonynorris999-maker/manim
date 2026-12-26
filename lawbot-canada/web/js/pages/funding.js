// Business, Grants and funding: government programs that give, lend or save a business money.
import { $, $$, html, set, num, plural, day, debounce } from '../lib.js';
import { get } from '../api.js';
import { ic, setting, saveSetting, empty, oops } from '../ui.js';

const PLACES = { ab: 'Alberta', bc: 'British Columbia', mb: 'Manitoba', nb: 'New Brunswick', nl: 'Newfoundland and Labrador', ns: 'Nova Scotia', nt: 'Northwest Territories', nu: 'Nunavut', on: 'Ontario', pe: 'Prince Edward Island', qc: 'Quebec', sk: 'Saskatchewan', yt: 'Yukon' };
const KINDS = { grant: 'Grants and funding', loan: 'Loans', tax: 'Tax credits', wage: 'Hiring help', advice: 'Advice and services', other: 'Investment and other' };
const FOR = { black: 'Black-owned', indigenous: 'Indigenous-owned', women: 'Women-owned', youth: 'Young owners', newcomer: 'Newcomers', disability: 'Owners with disabilities', veteran: 'Veterans', lgbtq: '2SLGBTQI+ owners', language: 'Minority-language owners' };
const STEP = 30;
const fold = (s) => s.toLowerCase().normalize('NFD').replace(/[\u0300-\u036f]/g, '');

const card = (p) => html`<li class="fund"><h3><a href="${p.url}" target="_blank" rel="noopener">${p.name}${ic('external', 15)}</a></h3>
  <p class="fund-m">${[p.org, p.where?.length ? p.where.map((c) => PLACES[c]).join(', ') : p.national ? 'All of Canada' : 'Place not stated'].filter(Boolean).join(' · ')}</p>
  <p>${p.what}</p>${p.amount && html`<p><b>${p.amount}</b></p>`}
  <p class="fund-t">${(p.kinds || []).map((k) => html`<span class="tag">${KINDS[k]}</span>`)}${(p.for || []).map((k) => html`<span class="tag business">${FOR[k]}</span>`)}</p>
  ${p.nolink && html`<p class="legal">The list gives no page for this one. The link opens the government’s finder.</p>`}${p.checked && html`<p class="legal">Checked ${day(p.checked)}</p>`}</li>`;

/** Fills the tab. Returns a function that applies the group an address asks for, such as "black". */
export async function funding(el, signal) {
  const d = await get('programs'), all = d.programs || [];
  if (!all.length) { set(el, empty('store', 'The program list is not loaded', 'Update the app data in Settings.')); return null; }
  for (const p of all) p._t = fold([p.name, p.org, p.what, p.amount, ...(p.for || []).map((k) => FOR[k])].join(' '));
  const has = (key, k) => all.some((p) => p[key]?.includes(k));
  let kind = '', who = '', place = setting('province', ''), shown = STEP;
  if (!PLACES[place]) place = '';
  const chips = (name, o, key, any) => html`<div class="chips" role="group" aria-label="${name}"><button type="button" class="chip" data-f="${key}" data-v="" aria-pressed="true">${any}</button>${Object.entries(o).filter(([k]) => has(key, k)).map(([k, t]) => html`<button type="button" class="chip" data-f="${key}" data-v="${k}" aria-pressed="false">${t}</button>`)}</div>`;
  set(el, html`<div class="fund-top"><p class="lead2">${d.intro}</p>
      <div class="fund-f"><div class="find slim">${ic('search', 18)}<input type="search" id="f-q" placeholder="Search programs" aria-label="Search programs"></div>
        <label class="fund-p">Where <select class="in" id="f-p"><option value="">Anywhere</option>${Object.entries(PLACES).map(([c, n]) => html`<option value="${c}">${n}</option>`)}</select></label></div>
      ${chips('Type of help', KINDS, 'kinds', 'Every type')}${chips('Who it is for', FOR, 'for', 'Any owner')}</div>
    <p class="fund-n" id="f-n" role="status"></p><ul class="funds" id="f-l"></ul><button type="button" class="btn" id="f-m" hidden>Show more</button>
    <p class="legal">${d.about} <a href="${d.finder}" target="_blank" rel="noopener">Open the government’s own finder</a></p>`);
  $('#f-p', el).value = place;

  const draw = () => {
    const w = fold($('#f-q', el).value.trim()).split(/\s+/).filter(Boolean);
    const hit = all.filter((p) => (!kind || p.kinds?.includes(kind)) && (!who || p.for?.includes(who)) && (!place || !p.where?.length || p.where.includes(place)) && w.every((x) => p._t.includes(x)));
    set($('#f-n', el), html`<b>${plural(hit.length, 'program')}</b>${place && html` for ${PLACES[place]}, counting those not tied to one province`}`);
    set($('#f-l', el), hit.length ? hit.slice(0, shown).map(card) : html`<li class="empty"><h2>No program matches</h2><p>Try fewer filters or a different word.</p></li>`);
    const m = $('#f-m', el); m.hidden = hit.length <= shown; m.textContent = `Show more (${num(hit.length - shown)} left)`;
  };
  const press = (key, v) => { if (key === 'kinds') kind = v; else who = v; $$(`[data-f="${key}"]`, el).forEach((b) => b.setAttribute('aria-pressed', b.dataset.v === v)); };
  el.addEventListener('click', (e) => {
    const c = e.target.closest('[data-f]'); if (c) { press(c.dataset.f, c.dataset.v); shown = STEP; return draw(); }
    if (e.target.closest('#f-m')) { const n = shown; shown += STEP; draw(); $$('.fund a', el)[n]?.focus({ preventScroll: true }); }
  }, { signal });
  el.addEventListener('input', debounce((e) => { if (e.target.id === 'f-q') { shown = STEP; draw(); } }, 90), { signal });
  el.addEventListener('change', (e) => { if (e.target.id !== 'f-p') return; place = e.target.value; shown = STEP; if (place) saveSetting('province', place).catch(oops); draw(); }, { signal });
  draw();
  return (item) => { if (!FOR[item]) return; press('for', item); shown = STEP; draw(); };
}
