// Start-up, navigation between pages, the command palette and the live link to the app.
import { $, $$, html, raw, set, make, TOPICS, calm } from './lib.js';
import { get, forget, AWAY } from './api.js';
import { phone } from './host.js';
import { ic, me, loadMe, wireShared, closePeek, peekOpen, suggest, toast, oops, clearHighlight, setting, unsaved } from './ui.js';

const PAGES = {
  '': () => import('./pages/home.js'), law: () => import('./pages/law.js'), library: () => import('./pages/library.js'), search: () => import('./pages/search.js'),
  automotive: () => import('./pages/topic.js'), insurance: () => import('./pages/topic.js'), business: () => import('./pages/topic.js'),
  timeline: () => import('./pages/timeline.js'), provinces: () => import('./pages/provinces.js'), words: () => import('./pages/words.js'),
  mine: () => import('./pages/mine.js'), settings: () => import('./pages/settings.js'), setup: () => import('./pages/setup.js'),
};
const NAV = [
  ['', 'Home', 'home'], ['automotive', 'Automotive', 'car'], ['insurance', 'Insurance', 'umbrella'], ['business', 'Business', 'store'], null,
  ['library', 'All laws', 'library', '?kind=act'], ['timeline', 'Timeline', 'history'], ['provinces', 'Provinces', 'map'], ['words', 'Dictionary', 'words'], null,
  ['mine', 'My files', 'folder'],
];

export const app = { status: null };

/* ---------- Navigation ---------- */

let page = null, leave = null, turn = 0, steps = Number(history.state?.k || 0);
const places = new Map();
history.scrollRestoration = 'manual';
// The place on each page survives a reload of the window.
try { for (const [k, v] of JSON.parse(sessionStorage.getItem('lawbot-places') || '[]')) places.set(k, v); } catch { /* first visit */ }
addEventListener('pagehide', () => { if (page) places.set(page.key, scrollY); try { sessionStorage.setItem('lawbot-places', JSON.stringify([...places].slice(-80))); } catch { /* private window */ } });

export function readHash(hash = location.hash) {
  const [path, qs = ''] = hash.replace(/^#\/?/, '').split('?');
  const parts = path.split('/').filter(Boolean).map((p) => { try { return decodeURIComponent(p); } catch { return p; } });
  return { name: parts[0] || '', parts: parts.slice(1), params: new URLSearchParams(qs) };
}
/** Change the address without redrawing the page (filters, tabs, the section being read). */
export function quietly(hash) { if (hash !== location.hash) history.replaceState(history.state, '', hash); }
/** Move within a page (from one section of a law to another) so that Back returns to the exact line left behind. */
export function visit(hash) { places.set(page.key, scrollY); page.key = ++steps; history.pushState({ k: steps }, '', hash); }

async function go() {
  if (location.hash && !location.hash.startsWith('#/')) return;
  const mine = ++turn, known = history.state?.k, route = readHash();
  if (page) places.set(page.key, scrollY);
  const key = known ?? ++steps; steps = Math.max(steps, key);
  if (known === undefined || known === null) history.replaceState({ k: key }, '');
  // Pages can take a change themselves (a new tab, another section of the same law).
  if (page?.name === route.name && page.view.change && await page.view.change(route, { back: known != null, top: places.get(key) })) { page.key = key; if (peekOpen()) closePeek(); return; }
  if (!PAGES[route.name]) return location.replace('#/');
  const slow = setTimeout(() => $('#load').classList.add('on'), 160);
  try {
    if (app.status && !app.status.ready && !['setup', 'settings', 'mine'].includes(route.name)) { route.name = 'setup'; }
    const mod = await PAGES[route.name]();
    const view = await mod.default(route);
    if (mine !== turn) return;
    if (peekOpen()) closePeek();
    const top = known != null ? places.get(key) : undefined;
    await swap(route, view, top, () => {
      page = { name: route.name, view, key };
      // Rows off the screen only have a guessed height until they are drawn, so draw them before going back to a place.
      const p = $('#page'); if (top) p.classList.add('drawn');
      scrollTo(0, top ?? 0);
      if (top) requestAnimationFrame(() => requestAnimationFrame(() => p.classList.remove('drawn')));
    });
  } catch (e) {
    if (e.name === 'AbortError' || mine !== turn) return;
    if (e.status === 503) { app.status = { ...(app.status || {}), ready: false }; return location.replace('#/setup'); }
    set($('#top'), html`<h1>That page did not open</h1>`);
    // Either the app's own server did not answer, or a file of the page did not arrive.
    const lost = e.status === 0 || /import|fetch|load/i.test(e.message);
    set($('#page'), html`<div class="empty" ${lost ? raw('data-lost') : ''}>${ic('alert', 40)}<h2>${lost ? AWAY : e.status ? e.message : 'Something went wrong on this page.'}</h2><p>Your notes and files are safe.</p><button class="btn main" type="button" id="again">Try again</button></div>`);
    $('#again').onclick = go;
    page = null;
  } finally { clearTimeout(slow); if (mine === turn) $('#load').classList.remove('on'); }
}

async function swap(route, view, top, then) {
  const root = document.documentElement, first = !page;
  if (unsaved().length) toast('You left an edit open. Your words are kept: press Edit there again to go on.', { ms: 9000 });
  const paint = () => {
    leave?.abort(); leave = new AbortController(); clearHighlight();
    root.dataset.world = view.world || (TOPICS[route.name] ? route.name : 'home');
    document.title = view.title ? `${view.title} · LawBot Canada` : 'LawBot Canada';
    set($('#top'), view.top); set($('#page'), view.body);
    $('#page').className = 'wrap page ' + (view.cls || '');
    $$('#side [data-nav]').forEach((a) => { if (a.dataset.nav === (view.nav ?? route.name)) a.setAttribute('aria-current', 'page'); else a.removeAttribute('aria-current'); });
    // On a phone the menu is a strip wider than the screen: bring the current section into view.
    const at = $('#side [aria-current]'); for (let s = at?.parentElement; s && s !== document.body; s = s.parentElement) if (s.scrollWidth > s.clientWidth + 1) { s.scrollTo({ left: at.offsetLeft - (s.clientWidth - at.offsetWidth) / 2, behavior: 'smooth' }); break; }
    view.mount?.({ top: $('#top'), page: $('#page'), signal: leave.signal, back: top });
    then();
  };
  // Into or out of the depths of a very long page the browser can flash an empty frame while it fades, so that change is made at once.
  const deep = document.body.scrollHeight > 60000 || (view.long && (route.parts[1] || top));
  if (first || deep || calm() || !document.startViewTransition || document.hidden) paint();
  else {
    const mineVt = root.dataset.vt = String(turn);
    const t = document.startViewTransition(paint);
    t.ready.catch(() => {}); t.finished.catch(() => {}).finally(() => { if (root.dataset.vt === mineVt) delete root.dataset.vt; });
    await t.updateCallbackDone;
  }
  if (!first) $('#sheet').focus({ preventScroll: true });
}

/* ---------- Sidebar ---------- */

function drawSide() {
  set($('#side'), html`<a class="brand" href="#/"><img src="img/icon.png" alt="" width="34" height="34"><span>LawBot<small>Canada</small></span></a>
    <button type="button" class="go" id="cmd-open">${ic('search')}<span>Search</span><kbd>Ctrl K</kbd></button>
    ${NAV.map((n) => n ? html`<a class="go" href="#/${n[0]}${n[3] || ''}" data-nav="${n[0]}" title="${n[1]}">${ic(n[2])}<span>${n[1]}</span>${TOPICS[n[0]] && html`<i class="dot ${n[0]}"></i>`}</a>` : html`<hr>`)}
    <div class="grow"></div>
    <a class="go" href="#/settings" data-nav="settings" title="Settings">${ic('settings')}<span>Settings</span></a>`);
  $('#cmd-open').onclick = palette;
}

/* ---------- Command palette: Ctrl K ---------- */

const COMMANDS = [...NAV.filter(Boolean).map(([h, t, i]) => ({ t, i, h: '#/' + h })), { t: 'Settings', i: 'settings', h: '#/settings' },
  { t: 'Switch between light and dark', i: 'moon', run: () => look('theme', isDark() ? 'light' : 'dark'), k: 'theme night mode colour color' },
  { t: 'Bigger text', i: 'plus', run: () => step(1), k: 'text size larger zoom' }, { t: 'Smaller text', i: 'words', run: () => step(-1), k: 'text size zoom' }];

export function palette() {
  if ($('#cmd')) return;
  const d = make(html`<dialog class="dlg cmd" id="cmd" aria-label="Search and go anywhere"><div class="find slim">${ic('search')}<input type="search" placeholder="Search laws, questions and words, or go to a page" aria-label="Search and go anywhere"></div><div class="sugg flat" id="cmd-list" role="listbox" tabindex="-1"></div></dialog>`);
  document.body.append(d); d.showModal();
  const input = $('input', d), close = () => d.close();
  d.addEventListener('close', () => setTimeout(() => d.remove(), 260));
  d.addEventListener('click', (e) => { if (e.target === d) close(); const c = e.target.closest('[data-cmd]'); if (c && COMMANDS[c.dataset.cmd].run) { e.preventDefault(); COMMANDS[c.dataset.cmd].run(); close(); } });
  const s = suggest(input, { box: $('#cmd-list', d), onGo: close, extra: (q, item) => {
    const w = q.toLowerCase(), hits = COMMANDS.map((c, i) => ({ ...c, n: i })).filter((c) => !w || (c.t + ' ' + (c.k || '')).toLowerCase().includes(w)).slice(0, w ? 4 : 12);
    const recent = !w && me.recent.slice(0, 5);
    return html`${recent?.length > 0 && html`<h4>Opened lately</h4>${recent.map((r) => item(targetOf(r), 'clock', r.title, r.sub))}`}
      ${hits.length > 0 && html`<h4>Go to</h4>${hits.map((c) => item(c.h || '#/', c.i, c.t, '', `data-cmd="${c.n}"`))}`}`;
  } });
  input.focus(); s.draw();
}
const targetOf = (r) => { const [id, sec] = r.target.split('#'); return /^(act|reg|enacted|bill|prov):/.test(id) ? `#/law/${encodeURIComponent(id)}${sec ? '/' + encodeURIComponent(sec) : ''}` : '#/mine'; };

/* ---------- Look ---------- */

export const isDark = () => { const t = document.documentElement.dataset.theme; return t ? t === 'dark' : matchMedia('(prefers-color-scheme: dark)').matches; };
const SIZES = ['s', 'm', 'l', 'xl'];
const step = (n) => look('size', SIZES[Math.max(0, Math.min(3, SIZES.indexOf(setting('look.size', 'm')) + n))]);
/** Applies and remembers one appearance setting. */
export function look(key, value, save = true) {
  const root = document.documentElement, plain = !value || value === 'auto' || value === 'm' || value === 'serif' || value === 'on';
  const apply = () => { if (plain) delete root.dataset[key]; else root.dataset[key] = value; };
  if (key === 'theme' && save && document.startViewTransition && !calm()) { root.dataset.fade = ''; document.startViewTransition(apply).finished.finally(() => delete root.dataset.fade); } else apply();
  me.settings['look.' + key] = value;
  try { localStorage.setItem('lawbot-look', JSON.stringify(Object.fromEntries(['theme', 'size', 'face', 'motion'].map((k) => [k, root.dataset[k] || (k === key ? value : 'auto')])))); } catch { /* private window */ }
  if (save) import('./api.js').then((a) => a.put('setting', { key: 'look.' + key, value })).catch(oops);
  document.dispatchEvent(new CustomEvent('look'));
}

/* ---------- Live link: keeps the app running and reports updates ---------- */

function live() {
  const es = new EventSource('/api/live');
  let last = '', cut = false;
  es.onerror = () => { cut = true; };
  es.onopen = () => { if (!cut) return; cut = false; if ($('[data-lost]')) go(); else document.dispatchEvent(new CustomEvent('answering')); };
  es.onmessage = async (e) => {
    let job; try { job = JSON.parse(e.data); } catch { return; }
    document.dispatchEvent(new CustomEvent('job', { detail: job }));
    if (job.state === 'done' && last === 'running') {
      forget(); app.status = await get('status', null, { fresh: true }).catch(() => app.status);
      toast('The law on this computer is up to date.');
      if (page) { page = null; go(); }
    }
    if (job.state === 'error' && last === 'running') toast(job.error || 'The update did not finish. Your current copy is unchanged.');
    last = job.state;
  };
}

/* ---------- Start ---------- */

async function start() {
  drawSide(); wireShared();
  $('#skip').onclick = () => $('#sheet').focus();
  addEventListener('hashchange', () => { $$('dialog[open]').forEach((d) => d.close()); go(); }); // Back also closes a box left open; what was typed can be brought back
  addEventListener('keydown', (e) => {
    const typing = /^(INPUT|TEXTAREA|SELECT)$/.test(e.target.tagName) || e.target.isContentEditable;
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') { e.preventDefault(); palette(); }
    else if (e.key === '/' && !typing && !e.ctrlKey && !e.metaKey && !e.altKey) { e.preventDefault(); const f = $('#page .find input, #top .find input'); f ? f.focus() : palette(); }
  });
  try {
    const [s] = await Promise.all([get('status', null, { fresh: true }), loadMe()]);
    app.status = s;
    for (const k of ['theme', 'size', 'face', 'motion']) if (me.settings['look.' + k]) look(k, me.settings['look.' + k], false);
  } catch (e) { oops(e); }
  await go();
  if (me.notice) toast(me.notice, { ms: 15000 });
  if (!phone) live();
  // Fetch the other pages' code while nothing is happening, so the first visit to each one is instant.
  setTimeout(() => Object.values(PAGES).forEach((f) => f().catch(() => {})), 1500);
  addEventListener('beforeunload', (e) => { if (unsaved().length || $$('dialog[open] textarea').some((t) => t.value !== t.defaultValue)) e.preventDefault(); });
}
start();
export { raw };
