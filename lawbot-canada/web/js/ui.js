// Shared interface parts: rows, summaries, citations, the side panel, filing, notes and editing.
import { $, $$, html, raw, set, make, esc, num, plural, day, debounce, KINDS, TOPICS, statusWord, statusClass, url, secRef, inSchedule, md, copy, calm } from './lib.js';
import { icon } from './icons.js';
import { get, put, post, del, forget } from './api.js';

export const ic = (name, size = 20) => raw(icon(name, size));

/* ---------- The person's own data ---------- */

export const me = { folders: [], stars: [], notes: [], recent: [], entries: [], settings: {}, filed: {} };
export async function loadMe() {
  const d = await get('me', null, { fresh: true });
  Object.assign(me, { folders: [], stars: [], notes: [], recent: [], entries: [], settings: {}, filed: {} }, d);
  return me;
}
export const isStarred = (t) => me.stars.some((s) => s.target === t);
export const noteFor = (t) => me.notes.find((n) => n.target === t);
export const setting = (key, fallback) => (me.settings[key] === undefined || me.settings[key] === null ? fallback : me.settings[key]);
export async function saveSetting(key, value) {
  const was = me.settings[key];
  if (value === null) delete me.settings[key]; else me.settings[key] = value;
  try { await put('setting', { key, value }); } catch (e) { if (was === undefined) delete me.settings[key]; else me.settings[key] = was; throw e; }
  if (!key.startsWith('reader.')) tell();
}
/* Two windows can be open at once. Each tells the others when something was saved, so none works from an old copy. */
const line = window.BroadcastChannel ? new BroadcastChannel('lawbot') : null;
const tell = () => line?.postMessage('saved');
const heard = debounce(async () => {
  try { await loadMe(); } catch { return; }
  drop(); document.dispatchEvent(new CustomEvent('elsewhere')); document.dispatchEvent(new CustomEvent('mine'));
  $$('[data-star]').forEach((b) => { const on = isStarred(b.dataset.star); b.classList.toggle('on', on); b.setAttribute('aria-pressed', on); });
}, 60);
if (line) line.onmessage = heard;
document.addEventListener('synced', heard); // the phone version fetched changes made on another device
/** Anything cached from the server that carries stars, notes or edits is dropped after a change. */
const drop = () => { for (const p of ['doc?', 'docs?', 'guide?', 'questions?', 'ask?', 'dashboard']) forget(p); };
const stale = () => { drop(); tell(); };

/** Where a saved item lives in the app. */
export function targetUrl(target) {
  const m = /^(\w+):(.*)$/s.exec(target || '');
  if (!m) return '#/';
  if (m[1] === 'q') {
    if (m[2].startsWith('my-')) return '#/mine/entries';
    const t = { auto: 'automotive', ins: 'insurance', biz: 'business', bus: 'business' }[m[2].split('-')[0]];
    return url.topic(t || 'automotive', 'questions', m[2]);
  }
  if (m[1] === 'g') { const [t, c] = m[2].split('/'); return url.topic(t, c ? 'rundown' : '', c); }
  const [id, sec] = target.split('#');
  return url.doc(id, sec);
}

/* ---------- Notices ---------- */

export function toast(message, { undo, label = 'Undo', ms = 5200 } = {}) {
  const box = $('#toasts');
  if (!undo) [...box.children].filter((x) => !$('button', x) && x.textContent === String(message)).forEach((x) => x.remove());
  const el = make(html`<div class="toast"><span>${message}</span>${undo && html`<button type="button">${label}</button>`}</div>`);
  const gone = () => { el.classList.add('out'); setTimeout(() => el.remove(), 320); };
  if (undo) $('button', el).onclick = async () => { gone(); try { await undo(); } catch (e) { oops(e); } };
  while (box.children.length > 2) box.firstElementChild.remove();
  box.append(el);
  setTimeout(gone, ms);
  return gone;
}
export const oops = (e) => { if (e?.name !== 'AbortError') toast(e?.message || 'Something went wrong. Please try again.'); };

/* ---------- Small pieces ---------- */

export const kindOf = (k) => { const x = KINDS[k] || KINDS.act; return html`<span class="kind">${ic(x.icon, 16)}${x.one}</span>`; };
export const topicTags = (list) => (list || []).map((t) => TOPICS[t] && html`<span class="tag ${t}">${TOPICS[t].title}</span>`);
export const statusTag = (d) => d.status && d.status !== 'in_force' && d.status !== 'passed'
  ? html`<span class="${statusClass(d.status)}">${statusWord(d.status)}${d.statusNote && d.kind === 'bill' ? `: ${d.statusNote}` : ''}</span>` : '';
export const starButton = (target) => { const on = isStarred(target); return html`<button type="button" class="icb star ${on ? 'on' : ''}" data-act="star" data-star="${target}" aria-pressed="${on ? 'true' : 'false'}" aria-label="Star" title="Star">${ic('star')}</button>`; };
export const fileButton = () => html`<button type="button" class="icb" data-act="file" aria-haspopup="menu" aria-label="File it" title="File it">${ic('folderPlus')}</button>`;

/** Links to the law open beside the page. Links to official pages open in the browser. */
export function cites(list, cls = '') {
  if (!list?.length) return '';
  return html`<div class="cites ${cls}">${list.map((c) => c.url
    ? html`<a class="cite web" href="${c.url}" target="_blank" rel="noopener" title="${c.checked ? 'Official page, read ' + day(c.checked) : 'Official page'}">${ic('external', 15)}<span>${c.label}</span></a>`
    : html`<a class="cite" href="${url.doc(c.doc, c.section)}" data-peek="${c.doc}" data-sec="${c.section || ''}">${ic('act', 15)}<span>${c.label}</span></a>`)}</div>`;
}

/** The importer's links carry data only; give them real addresses so they work from the keyboard. */
export const lawHtml = (s, doc) => raw(String(s || '')
  .replace(/<a class="x" data-doc="([^"]*)"(?: data-sec="([^"]*)")?/g, (m, d, s2) => `${m} href="${esc(url.doc(d.replace(/&amp;/g, '&'), s2 ? s2.replace(/&amp;/g, '&') : ''))}"`)
  .replace(/<a class="xi" data-sec="([^"]*)"/g, (m, s2) => `${m} href="${esc(url.doc(doc, s2.replace(/&amp;/g, '&')))}"`));

const SOURCE = {
  written: ['Plain-language summary', 'Written from the text of the law. Check the wording before you rely on it.'],
  official: ['Parliament’s own summary', 'Printed with the Act when it was passed. It is not part of the law itself.'],
  auto: ['Automatic outline', 'Put together by the app from the text. No person wrote it.'],
};

/** What the Summary button shows. `d` is an /api/doc answer. */
export function summaryView(d, { compact = false } = {}) {
  const s = d.summary || { source: 'auto', plain: '' }, id = d.doc.id, e = d.user?.edits || {};
  const [name, hint] = SOURCE[s.source] || SOURCE.auto;
  const points = (e['summary.points'] ?? (s.points || []).join('\n')).split('\n').map((x) => x.trim()).filter(Boolean);
  return html`<div class="smy" data-target="${id}" data-title="${d.doc.title}" data-sub="${d.doc.citation}">
    <div class="src" title="${hint}">${ic('summary', 17)}<span>${name}</span></div>
    ${editable({ target: id, field: 'summary.plain', original: s.plain, value: e['summary.plain'], label: 'summary', as: 'prose' })}
    ${(s.who || e['summary.who']) && editable({ target: id, field: 'summary.who', original: s.who, value: e['summary.who'], label: 'who it affects', as: 'who' })}
    ${points.length > 0 && editable({ target: id, field: 'summary.points', original: (s.points || []).join('\n'), value: e['summary.points'], label: 'key points, one per line', as: 'points' })}
    ${s.jumps?.length > 0 && html`<div class="jumps">${s.jumps.map((j) => html`<a class="chip" href="${url.doc(id, j.section)}" data-jump="${j.section}" title="${j.title || ''}">${j.label}</a>`)}</div>`}
    ${compact && html`<div class="acts more-acts"><a class="btn small main" href="${url.doc(id)}">Open the full text</a><button type="button" class="btn small" data-act="note">${ic('note', 17)}Note</button></div>`}
  </div>`;
}

/* ---------- Editing in place ---------- */

const drawn = {
  prose: (v) => v.split(/\n{2,}/).map((p) => html`<p>${p}</p>`),
  who: (v) => html`<p class="who"><b>Who it affects:</b> ${v}</p>`,
  points: (v) => html`<ul class="pts">${v.split('\n').map((x) => x.trim()).filter(Boolean).map((x) => html`<li>${x.replace(/\((ss?\.|c\.) /g, '($1\u00a0')}</li>`)}</ul>`,
  md: (v) => html`<div class="md">${md(v)}</div>`,
  lead: (v) => html`<p class="lead2">${v}</p>`,
  answer: (v) => html`<p class="ans">${v}</p>`,
};
const originals = new Map(), userText = new Map(), drafts = new Map();
/** A piece of text the person can rewrite. The original is always kept and can be brought back. */
export function editable({ target, field, original = '', value, label, as = 'prose' }) {
  const key = `${target}|${field}`, mine = value !== undefined && value !== null && value !== original;
  originals.set(key, { original: original || '', as, label, target, field });
  if (mine) userText.set(key, value); else userText.delete(key);
  return html`<div class="ed" data-ed="${key}">${drawn[as](mine ? value : original || '')}
    <div class="ed-bar">${mine && html`<span class="yours">${ic('edit', 15)}Edited by you</span>`}
      <button type="button" class="ed-btn" data-act="edit" title="Edit the ${label}">${ic('edit', 15)}${mine ? 'Edit again' : 'Edit'}</button>
      ${mine && html`<button type="button" class="btn small quiet" data-act="restore">${ic('undo', 16)}Restore the original</button>`}</div></div>`;
}
const textOf = (box) => userText.get(box.dataset.ed) ?? originals.get(box.dataset.ed).original;

function redraw(box, value) {
  const next = make(editable({ ...originals.get(box.dataset.ed), value }));
  box.replaceWith(next);
  return next;
}
function startEdit(box) {
  const o = originals.get(box.dataset.ed), before = [...box.childNodes], key = box.dataset.ed, was = textOf(box), text = drafts.get(key) ?? was;
  const form = make(html`<form class="ed-form"><label class="f"><span>Edit the ${o.label}</span><textarea class="in" rows="5">${text}</textarea></label>
    <div class="acts"><button class="btn small main">Save</button><button type="button" class="btn small" data-x>Cancel</button><small>Only your copy changes. The official text stays as it is.</small></div></form>`);
  box.replaceChildren(form);
  const area = $('textarea', form); area.focus({ preventScroll: true }); area.setSelectionRange(area.value.length, area.value.length);
  area.oninput = () => { if (area.value === was) drafts.delete(key); else drafts.set(key, area.value); };
  const back = () => {
    const typed = area.value; drafts.delete(key);
    box.replaceChildren(...before); $('[data-act="edit"]', box)?.focus({ preventScroll: true });
    if (typed.trim() !== was.trim()) toast('Closed without saving.', { label: 'Bring it back', ms: 9000, undo: () => { const now = box.isConnected ? box : $(`[data-ed="${CSS.escape(key)}"]`); if (now && !$('form', now)) { drafts.set(key, typed); startEdit(now); } } });
  };
  $('[data-x]', form).onclick = back;
  form.onkeydown = (e) => { if (e.key === 'Escape') { e.stopPropagation(); back(); } if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) form.requestSubmit(); };
  form.onsubmit = async (e) => {
    e.preventDefault();
    const v = area.value.trim();
    try {
      if (!v || v === o.original.trim()) { await del('edit', { target: o.target, field: o.field }).catch((err) => { if (err.status !== 404) throw err; }); drafts.delete(key); stale(); $('[data-act="edit"]', redraw(box))?.focus({ preventScroll: true }); toast('Back to the original text.'); return; }
      await put('edit', { target: o.target, field: o.field, value: v }); drafts.delete(key); stale();
      $('[data-act="edit"]', redraw(box, v))?.focus({ preventScroll: true });
      toast('Saved. Your version is shown from now on.');
    } catch (err) { oops(err); }
  };
}
/** Boxes with words typed but not saved. The words are kept until the box is opened again. */
export const unsaved = (root = document) => $$('.ed-form', root).filter((f) => drafts.has(f.closest('.ed')?.dataset.ed));
async function restore(box) {
  const o = originals.get(box.dataset.ed), mine = textOf(box);
  try {
    await del('edit', { target: o.target, field: o.field }); stale();
    const now = redraw(box);
    toast('Original text restored.', { undo: async () => { await put('edit', { target: o.target, field: o.field, value: mine }); stale(); redraw(now, mine); } });
  } catch (e) { oops(e); }
}

/* ---------- Rows ---------- */

export function lawRow(d, { why = false, i } = {}) {
  const bits = [kindOf(d.kind), d.citation && d.citation !== d.title && html`<span>${d.citation}</span>`, statusTag(d),
    d.sponsor && html`<span>${d.sponsor}</span>`, d.lastAmended && html`<span>Changed ${day(d.lastAmended, true)}</span>`, topicTags(d.topics)];
  return html`<li class="row" data-target="${d.id}" data-title="${d.title}" data-sub="${d.citation}"${raw(i === undefined ? '' : ` style="--i:${i}"`)}>
    <div class="r"><div><a class="ti" href="${url.doc(d.id)}">${d.title}</a>
      <div class="me">${bits}</div>${(why && d.why) || d.preview ? html`<p class="pv0">${(why && d.why) || d.preview}</p>` : ''}</div>
      <div class="acts"><button type="button" class="btn small" data-act="sum" aria-expanded="false">${ic('summary', 17)}Summary</button>${starButton(d.id)}${fileButton()}</div></div>
    <div class="fold more"><div></div></div></li>`;
}

export function hitRow(h, q) {
  const place = h.label ? (h.kind === 'section' ? `Section ${h.label}` : h.label) : h.kind === 'preamble' ? 'Preamble' : '';
  return html`<li class="hit" data-target="${h.doc.id}${secRef(h) ? '#' + secRef(h) : ''}" data-title="${place || h.doc.title}" data-sub="${h.doc.title}">
    <a class="hit-a" href="${url.row(h.doc.id, h, q)}" data-peek="${h.doc.id}" data-sec="${h.label || ''}" data-ord="${h.ord}" data-q="${q || ''}">
      <span class="hit-t"><b>${h.title || place || h.doc.title}</b>${place && h.title && html`<span>${place}</span>`}</span>
      <span class="hit-s">${raw(h.snippet)}</span>
      <span class="hit-d">${ic(KINDS[h.doc.kind]?.icon || 'act', 15)}${h.doc.title}${h.doc.status === 'repealed' ? html`<span class="stat-out">Repealed</span>` : ''}</span></a></li>`;
}

export function questionCard(q, { open = false, topic = false } = {}) {
  const t = 'q:' + q.id, e = q.user?.edits || {}, note = noteFor(t);
  return html`<article class="qa ${open ? 'open' : ''}" id="q-${q.id}" data-target="${t}" data-title="${q.q}" data-sub="${TOPICS[q.topic]?.title || 'My questions'}">
    <h3><button type="button" class="qa-q" data-act="qa" aria-expanded="${open ? 'true' : 'false'}"><span>${q.q}</span>${topic && topicTags([q.topic])}${ic('chevron')}</button></h3>
    <div class="fold ${open ? 'open' : ''}"><div><div class="qa-b">
      ${q.mine ? html`<div class="md">${md(q.a)}</div>` : editable({ target: t, field: 'a', original: q.a, value: e.a, label: 'answer', as: 'answer' })}
      ${q.more && editable({ target: t, field: 'more', original: q.more, value: e.more, label: 'details', as: 'md' })}
      ${q.where && q.where !== 'Canada' && html`<p class="qa-w">Applies in: ${q.where}</p>`}
      ${cites(q.cites)}
      ${q.link && html`<div class="cites"><a class="cite web" href="${q.link}" target="_blank" rel="noopener">${ic('external', 15)}<span>${q.link.replace(/^https?:\/\//, '')}</span></a></div>`}
      ${noteBox(note)}
      <div class="acts qa-acts">${starButton(t)}${fileButton()}<button type="button" class="icb" data-act="note" aria-label="Add a note" title="Add a note">${ic('note')}</button><button type="button" class="icb" data-act="copyq" aria-label="Copy the answer" title="Copy the answer">${ic('copy')}</button>
        ${q.mine && html`<button type="button" class="btn small quiet" data-act="entry-edit" data-id="${q.entry}">${ic('edit', 16)}Edit</button><button type="button" class="btn small quiet bad" data-act="entry-del" data-id="${q.entry}">${ic('trash', 16)}Delete</button>`}</div>
    </div></div></div></article>`;
}

export const noteBox = (n) => n && n.body ? html`<div class="note" data-note="${n.target}"><b>Your note<button type="button" class="btn small quiet" data-act="note">Edit</button></b>${n.body}</div>` : '';

export const empty = (name, title, text, action = '') => html`<div class="empty">${ic(name, 40)}<h2>${title}</h2><p>${text}</p>${action}</div>`;
export const skeleton = (n = 6) => html`<div class="skels" aria-hidden="true">${Array.from({ length: n }, (_, i) => html`<div class="skel" style="height:${i % 3 === 0 ? 26 : 16}px;width:${[62, 92, 78][i % 3]}%;margin:${i % 3 === 0 ? 26 : 10}px 0 0"></div>`)}</div>`;

/* ---------- Side panel: read a section without leaving the page ---------- */

const peek = { stack: [], from: null };
export const peekOpen = () => $('#peek').classList.contains('open');
export function closePeek() {
  const p = $('#peek'); if (!peekOpen()) return;
  p.classList.remove('open'); p.inert = true; peek.stack = [];
  peek.from?.isConnected && peek.from.focus({ preventScroll: true });
}
export async function openPeek(ref, from) {
  if (!peekOpen()) peek.from = from || document.activeElement;
  peek.stack.push(ref);
  await drawPeek(ref);
}
/** Finds the exact subsection, for example 10(1)(a), inside a rendered section. */
export function markPart(root, section) {
  const parts = [...String(section || '').matchAll(/\(([^)]+)\)/g)].map((m) => `(${m[1]})`);
  let at = root, hit = null;
  for (const p of parts) {
    const next = $$('.pv', at).find((x) => $(':scope > .lb', x)?.textContent.trim() === p);
    if (!next) break; hit = at = next;
  }
  if (hit) hit.classList.add('at');
  return hit;
}
/** What a piece of a law is called in lists: "s. 5: Definitions", "Schedule II, s. 1". */
export const named = (r, sched = '') => [[sched, r.kind === 'section' ? `s. ${r.label}` : r.label].filter(Boolean).join(', '), r.title].filter(Boolean).join(': ') || 'Preamble';
async function drawPeek(ref) {
  const p = $('#peek'), wide = () => { p.classList.add('open'); p.inert = false; };
  const slow = setTimeout(() => { set(p, html`<header><h2>One moment</h2></header><div class="body">${skeleton(7)}</div>`); wide(); }, 140);
  try {
    const d = await get('doc', { id: ref.doc });
    let rows = [], total = 0, ord = ref.ord;
    if (ref.sec || ord !== undefined) {
      if (ord === undefined) ord = (await get('resolve', { doc: ref.doc, section: ref.sec })).ord;
      const r = await get('sections', { doc: ref.doc, from: ord, n: 1 });
      rows = r.items; total = r.total;
    }
    clearTimeout(slow);
    if (peek.stack.at(-1) !== ref) return;
    const row = rows[0], sec = ref.sec || row?.label || '', own = row ? secRef(row) : sec, target = ref.doc + (own ? '#' + own : ''), sched = row ? inSchedule(d.toc, row) : '', full = row && (sched || !ref.sec) ? own : sec;
    const heading = row ? (row.title || (row.kind === 'section' ? `Section ${row.label}` : row.label)) : d.doc.title;
    set(p, html`<header><div><p>${row ? html`${sched && `${sched}, `}${row.kind === 'section' ? `${sched ? 'section' : 'Section'} ${ref.sec && !sched ? sec : row.label}` : row.label || (row.title ? 'Heading' : 'Text')} of the` : KINDS[d.doc.kind]?.one}</p>
        <h2 tabindex="-1">${row ? d.doc.title : heading}</h2></div>
        <div class="acts">${peek.stack.length > 1 && html`<button type="button" class="icb" data-act="peek-back" aria-label="Back" title="Back">${ic('back')}</button>`}<button type="button" class="icb" data-act="peek-close" aria-label="Close" title="Close">${ic('close')}</button></div></header>
      <div class="body" data-target="${target}" data-title="${row ? named(row, sched) : d.doc.title}" data-sub="${row ? d.doc.title : d.doc.citation}">
        ${d.doc.status === 'repealed' && html`<p class="banner out">${ic('alert', 18)}This law has been repealed. ${d.doc.statusNote}</p>`}
        ${row ? html`<article class="sec solo" data-label="${row.label}">${row.title && html`<h3>${row.title}</h3>`}<div class="law">${lawHtml(row.html, ref.doc)}</div>${row.history && html`<p class="hist">${row.history}</p>`}</article>${noteBox(noteFor(target))}` : summaryView(d)}
      </div>
      <footer><a class="btn main" href="${url.doc(ref.doc, full, ref.q)}" data-act="peek-go">Open in the full law</a>
        ${row && html`<button type="button" class="btn" data-act="copylaw">${ic('copy', 18)}Copy</button>`}
        <span class="acts" data-target="${target}" data-title="${row ? named(row, sched) : d.doc.title}" data-sub="${row ? d.doc.title : d.doc.citation}">${starButton(target)}${fileButton()}<button type="button" class="icb" data-act="note" aria-label="Add a note" title="Add a note">${ic('note')}</button></span>
        ${row && html`<span class="acts step"><button type="button" class="icb" data-act="peek-step" data-to="${row.ord - 1}" ${raw(row.ord < 1 ? 'disabled' : '')} aria-label="Previous section" title="Previous section">${ic('back')}</button><button type="button" class="icb" data-act="peek-step" data-to="${row.ord + 1}" ${raw(row.ord + 1 >= total ? 'disabled' : '')} aria-label="Next section" title="Next section">${ic('right')}</button></span>`}</footer>`);
    peek.now = { d, row };
    wide();
    const mark = row && markPart($('.solo', p), sec);
    $('.body', p).scrollTop = 0;
    if (ref.q) highlight($('.body', p), ref.q);
    $('h2', p).focus({ preventScroll: true });
    if (mark) requestAnimationFrame(() => { const b = $('.body', p), y = mark.offsetTop - b.offsetTop - 70; if (y > 90) b.scrollTo({ top: y, behavior: calm() ? 'auto' : 'smooth' }); });
  } catch (e) {
    clearTimeout(slow); peek.stack.pop();
    if (!peek.stack.length) closePeek();
    oops(e);
  }
}

/* ---------- Highlighting search words ---------- */

export function highlight(root, q) {
  if (!window.CSS?.highlights || !q) return 0;
  const words = [...new Set(String(q).toLowerCase().match(/[\p{L}\p{N}]{2,}/gu) || [])].filter((w) => !STOP.has(w)).map((w) => w.length > 5 ? w.replace(/(ies|ing|ed|es|s)$/, '') : w);
  if (!words.length) return 0;
  const re = new RegExp(`(?<![\\p{L}\\p{N}])(?:${words.map((w) => w.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')).join('|')})[\\p{L}]*`, 'giu');
  const ranges = [], walk = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
  while (walk.nextNode() && ranges.length < 2000) for (const m of walk.currentNode.data.matchAll(re)) { const r = new Range(); r.setStart(walk.currentNode, m.index); r.setEnd(walk.currentNode, m.index + m[0].length); ranges.push(r); }
  const h = CSS.highlights.get('found') || new Highlight();
  ranges.forEach((r) => h.add(r)); CSS.highlights.set('found', h);
  return ranges.length;
}
export const clearHighlight = () => window.CSS?.highlights?.delete('found');
const STOP = new Set('a an and are as at be by can do does for from has have how i if in is it may my of on or shall should that the this to was what when where which who will with you your'.split(' '));

/* ---------- Filing, stars and notes ---------- */

export const SWATCH = ['#9c1f3a', '#2a68ad', '#b98900', '#0d6355', '#7a4aa8', '#b4541a', '#5b6c65'];
const info = (el) => { const x = el.closest('[data-target]'); return x && { target: x.dataset.target, title: x.dataset.title, sub: x.dataset.sub || '' }; };

async function toggleStar(btn) {
  const t = info(btn); if (!t) return;
  const on = !isStarred(t.target);
  const paint = (v) => $$(`[data-star="${CSS.escape(t.target)}"]`).forEach((b) => { b.classList.toggle('on', v); b.setAttribute('aria-pressed', v); });
  const local = (v) => { me.stars = me.stars.filter((s) => s.target !== t.target); if (v) me.stars.unshift({ ...t, at: new Date().toISOString() }); paint(v); };
  local(on);
  try { await put('star', { ...t, on }); stale(); toast(on ? 'Starred. Find it under My files.' : 'Star removed.', on ? {} : { undo: () => { local(true); put('star', { ...t, on: true }).catch(oops); } }); document.dispatchEvent(new CustomEvent('mine')); }
  catch (e) { local(!on); oops(e); }
}

let menu;
export function popMenu(anchor, content) {
  menu?.remove();
  menu = make(html`<div class="pop" popover="auto">${content}</div>`);
  document.body.append(menu); menu.showPopover();
  const a = anchor.getBoundingClientRect(), b = menu.getBoundingClientRect(), gap = 6;
  const x = Math.max(8, Math.min(a.right - b.width, innerWidth - b.width - 8));
  const below = a.bottom + gap + b.height < innerHeight - 8;
  menu.style.left = x + 'px'; menu.style.top = (below ? a.bottom + gap : Math.max(8, a.top - gap - b.height)) + 'px';
  anchor.setAttribute('aria-expanded', 'true');
  $('button, input', menu)?.focus({ preventScroll: true });
  const mine = menu;
  menu.addEventListener('toggle', (e) => { if (e.newState === 'closed') { anchor.setAttribute('aria-expanded', 'false'); if (mine.contains(document.activeElement) || document.activeElement === document.body) anchor.focus({ preventScroll: true }); setTimeout(() => mine.remove(), 0); } });
  return menu;
}
export function fileMenu(btn) {
  const t = info(btn); if (!t) return;
  const draw = () => { const mine = me.filed[t.target] || [];
    return html`<h4>File “${t.title.length > 48 ? t.title.slice(0, 46) + '…' : t.title}” in</h4>
      ${me.folders.map((f) => html`<button type="button" class="it" data-f="${f.id}" role="menuitemcheckbox" aria-checked="${mine.includes(f.id) ? 'true' : 'false'}"><span class="sw" style="background:${f.color}"></span><span>${f.name}</span>${mine.includes(f.id) && raw(icon('check', 18).replace('class="ic"', 'class="ic ok"'))}</button>`)}
      ${!me.folders.length && html`<p class="hint">You have no folders yet. Name your first one:</p>`}
      <form class="newf"><input class="in" name="name" placeholder="New folder name" aria-label="New folder name" maxlength="60" autocomplete="off"><button class="btn small main">Add</button></form>`; };
  const box = popMenu(btn, draw());
  if (!me.folders.length) $('input', box).focus();
  const file = async (id) => {
    const list = me.filed[t.target] || [], on = !list.includes(id), f = me.folders.find((x) => x.id === id);
    if (on) await put('file', { folder: id, ...t }); else await del('file', { folder: id, target: t.target });
    me.filed[t.target] = on ? [...list, id] : list.filter((x) => x !== id);
    if (!me.filed[t.target].length) delete me.filed[t.target];
    f.n += on ? 1 : -1; stale(); document.dispatchEvent(new CustomEvent('mine'));
    toast(on ? `Filed in ${f.name}.` : `Taken out of ${f.name}.`);
  };
  box.addEventListener('click', async (e) => { const b = e.target.closest('[data-f]'); if (!b) return; try { await file(Number(b.dataset.f)); set(box, draw()); $(`[data-f="${b.dataset.f}"]`, box)?.focus(); } catch (err) { oops(err); } });
  box.addEventListener('submit', async (e) => {
    e.preventDefault(); const name = e.target.name.value.trim(); if (!name) return;
    try { const f = await post('folder', { name, color: SWATCH[me.folders.length % SWATCH.length] }); me.folders.push({ n: 0, ...f }); await file(f.id); box.hidePopover(); } catch (err) { oops(err); }
  });
}

/** A dialog that resolves with the form's values, or null when it is closed. With `save`, the dialog stays open,
    and the words in it stay safe, until saving has worked. Closed by accident, it can be brought back as it was. */
export function ask(content, { focus, save, typed } = {}) {
  return new Promise((done) => {
    const d = make(html`<dialog class="dlg">${content}</dialog>`), form = $('form', d), values = () => Object.fromEntries(new FormData(form)), first = JSON.stringify(values());
    if (typed) for (const [k, v] of Object.entries(typed)) if (form.elements[k]) form.elements[k].value = v;
    document.body.append(d); d.showModal();
    $(focus || 'input, textarea, .main', d)?.focus();
    let result = null, busy = false, outside = false;
    form.addEventListener('submit', async (e) => {
      e.preventDefault(); if (busy) return;
      const r = Object.assign(values(), { _by: e.submitter?.value || '' });
      if (save) {
        busy = true; $('.wrong', form)?.remove();
        try { await save(r); } catch (err) { $('.end', form).before(make(html`<p class="wrong" role="alert">${ic('alert', 18)}<span>${err.message}</span></p>`)); return; } finally { busy = false; }
      }
      result = r; d.close();
    });
    // A drag that starts in the text and ends outside is somebody selecting words, not closing the window.
    d.addEventListener('pointerdown', (e) => { outside = e.target === d; });
    d.addEventListener('click', (e) => { if ((e.target === d && outside) || e.target.closest('[data-x]')) d.close(); });
    d.addEventListener('close', () => {
      const now = values(); done(result); setTimeout(() => d.remove(), 300);
      if (save && !result && JSON.stringify(now) !== first) toast('Closed without saving.', { label: 'Bring it back', ms: 9000, undo: () => { ask(content, { focus, save, typed: now }); } });
    });
  });
}
export const confirmBox = async (title, text, yes = 'Delete') => Boolean(await ask(html`<form><h2>${title}</h2><p>${text}</p><div class="end"><button type="button" class="btn" data-x>Cancel</button><button class="btn main">${yes}</button></div></form>`));

async function editNote(btn) {
  const t = info(btn); if (!t) return;
  const old = noteFor(t.target)?.body || '';
  await ask(html`<form><div><h2>${old ? 'Edit your note' : 'Add a note'}</h2><p class="legal">${t.title}</p></div>
    <label class="f"><span class="sr">Your note</span><textarea class="in" name="body" rows="6" placeholder="Write anything you want to remember about this.">${old}</textarea></label>
    <div class="end">${old && html`<button class="btn quiet bad" value="delete">Delete the note</button>`}<button type="button" class="btn" data-x>Cancel</button><button class="btn main" value="save">Save the note</button></div></form>`, { focus: 'textarea', save: async (r) => {
    const body = r._by === 'delete' ? '' : r.body.trim();
    if (body === old) return;
    await saveNote(t, body);
    toast(body ? 'Note saved.' : 'Note deleted.', !body ? { undo: () => saveNote(t, old) } : {});
  } });
}
async function saveNote(t, body) {
  await put('note', { ...t, body }); stale();
  me.notes = me.notes.filter((n) => n.target !== t.target);
  if (body) me.notes.unshift({ ...t, body, updated: new Date().toISOString() });
  $$(`[data-note="${CSS.escape(t.target)}"]`).forEach((x) => x.remove());
  document.dispatchEvent(new CustomEvent('note', { detail: { target: t.target } }));
  document.dispatchEvent(new CustomEvent('mine'));
}

/* ---------- The person's own entries ---------- */

export async function entryDialog(entry = {}) {
  const isNew = !entry.id, type = entry.type || 'question';
  let saved = null;
  await ask(html`<form><h2>${isNew ? 'Add your own entry' : 'Edit your entry'}</h2>
    <label class="f">What is it?<select class="in" name="type">${[['question', 'A question and its answer'], ['law', 'A law or rule I found'], ['note', 'A note to myself']].map(([v, t]) => html`<option value="${v}" ${raw(v === type ? 'selected' : '')}>${t}</option>`)}</select></label>
    <label class="f">Section<select class="in" name="topic"><option value="">None</option>${Object.entries(TOPICS).map(([k, t]) => html`<option value="${k}" ${raw(k === entry.topic ? 'selected' : '')}>${t.title}</option>`)}</select></label>
    <label class="f">Title or question<input class="in" name="title" required maxlength="300" value="${entry.title || ''}"></label>
    <label class="f">Text<textarea class="in" name="body" rows="7">${entry.body || ''}</textarea></label>
    <label class="f">Link <small>Optional. Where you found it.</small><input class="in" name="link" type="url" placeholder="https://" value="${entry.link || ''}"></label>
    <div class="end"><button type="button" class="btn" data-x>Cancel</button><button class="btn main">Save the entry</button></div></form>`, { focus: '[name=title]', save: async (r) => {
    const body = { type: r.type, topic: r.topic, title: r.title.trim(), body: r.body.trim(), link: r.link.trim() };
    saved = isNew ? await post('entry', body) : await put('entry', { id: entry.id, ...body });
    me.entries = [saved, ...me.entries.filter((x) => x.id !== saved.id)]; stale(); document.dispatchEvent(new CustomEvent('mine'));
    toast('Entry saved.');
  } });
  return saved;
}
export async function deleteEntry(id) {
  const old = me.entries.find((x) => x.id === id); if (!old) return;
  try {
    await del('entry', { id }); me.entries = me.entries.filter((x) => x.id !== id); stale(); document.dispatchEvent(new CustomEvent('mine'));
    toast('Entry deleted.', { undo: async () => { try { const back = await post('entry', { type: old.type, topic: old.topic, title: old.title, body: old.body, link: old.link }); me.entries.unshift(back); stale(); document.dispatchEvent(new CustomEvent('mine')); } catch (e) { oops(e); } } });
  } catch (e) { oops(e); }
}

/* ---------- Search box suggestions ---------- */

export function suggest(input, { box, extra, onGo } = {}) {
  let at = -1, abort, links = [];
  const list = box || make(html`<div class="sugg" id="sugg-${Math.random().toString(36).slice(2, 7)}" role="listbox" hidden></div>`);
  if (!box) input.closest('.find').append(list);
  Object.entries({ role: 'combobox', 'aria-expanded': 'false', 'aria-autocomplete': 'list', 'aria-controls': list.id, autocomplete: 'off', spellcheck: 'false' }).forEach(([k, v]) => input.setAttribute(k, v));
  const show = (v) => { if (!box) list.hidden = !v; input.setAttribute('aria-expanded', String(Boolean(v))); if (!v) mark(-1); };
  const mark = (i) => { links.forEach((a, j) => { a.classList.toggle('at', j === i); a.setAttribute('aria-selected', j === i); }); at = i; if (i >= 0) { links[i].scrollIntoView({ block: 'nearest' }); input.setAttribute('aria-activedescendant', links[i].id); } else input.removeAttribute('aria-activedescendant'); };
  const item = (href, name, label, small, more = '') => html`<a href="${href}" role="option" tabindex="-1" ${raw(more)}>${ic(name, 18)}<span>${label}</span>${small && html`<small>${small}</small>`}</a>`;
  const draw = async () => {
    const q = input.value.trim(); abort?.abort(); abort = new AbortController();
    const own = extra ? extra(q, item) : '';
    if (q.length < 2) { if (own) { set(list, own); links = $$('a', list); links.forEach((a, i) => { a.id = `${list.id}-${i}`; }); show(true); mark(box ? 0 : -1); } else { set(list, ''); links = []; show(false); } return; }
    try {
      const r = await get('suggest', { q }, { signal: abort.signal });
      set(list, html`${own}
        ${r.docs?.length > 0 && html`<h4>Laws</h4>${r.docs.map((d) => item(url.doc(d.id), KINDS[d.kind]?.icon || 'act', d.title, d.status === 'repealed' ? 'Repealed' : KINDS[d.kind]?.one))}`}
        ${r.questions?.length > 0 && html`<h4>Answered questions</h4>${r.questions.map((x) => item(url.topic(x.topic, 'questions', x.id), 'question', x.q, TOPICS[x.topic]?.title))}`}
        ${r.terms?.length > 0 && html`<h4>Words the law defines</h4>${r.terms.map((x) => item('#/words?q=' + encodeURIComponent(x.term), 'words', x.term, plural(x.count, 'meaning')))}`}
        <h4>Everywhere</h4>${item(url.search(q), 'search', `Search every law for “${q}”`, 'Enter')}`);
      links = $$('a', list); links.forEach((a, i) => { a.id = `${list.id}-${i}`; });
      show(true); mark(box ? 0 : -1);
    } catch (e) { if (e.name !== 'AbortError') oops(e); }
  };
  const quick = debounce(draw, 80);
  input.addEventListener('input', quick);
  input.addEventListener('focus', () => { if (input.value.trim().length > 1 || extra) draw(); });
  input.addEventListener('keydown', (e) => {
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') { if (!links.length) return; e.preventDefault(); const n = links.length; mark(e.key === 'ArrowDown' ? (at + 1) % n : at <= 0 ? n - 1 : at - 1); }
    else if (e.key === 'Enter') { e.preventDefault(); const q = input.value.trim(); const go = at >= 0 && links[at] ? links[at].getAttribute('href') : q ? url.search(q) : null; if (go) { if (!box) show(false); onGo?.(); if (links[at]?.dataset.cmd) links[at].click(); else location.hash = go; } }
    else if (e.key === 'Escape' && !box && !list.hidden) { e.preventDefault(); e.stopPropagation(); abort?.abort(); show(false); }
  });
  list.addEventListener('mousedown', (e) => e.preventDefault());
  list.addEventListener('click', (e) => { if (e.target.closest('a')) { if (!box) show(false); onGo?.(); } });
  if (!box) input.addEventListener('blur', () => setTimeout(() => show(false), 120));
  return { draw };
}

/* ---------- One listener for every shared button ---------- */

async function toggleSummary(btn) {
  const row = btn.closest('[data-target]'), fold = $('.fold', row), open = !fold.classList.contains('open');
  btn.setAttribute('aria-expanded', open); btn.classList.toggle('on', open);
  if (!open) { fold.classList.remove('open'); return; }
  const inner = fold.firstElementChild;
  if (!inner.childElementCount) {
    try { const d = await get('doc', { id: row.dataset.target }); set(inner, html`<div class="sumbox">${summaryView(d, { compact: true })}</div>`); }
    catch (e) { btn.setAttribute('aria-expanded', 'false'); btn.classList.remove('on'); oops(e); return; }
  }
  requestAnimationFrame(() => fold.classList.add('open'));
}
/** Plain text of a rendered section with its source, ready to paste. */
export async function copySection(d, row) {
  const t = document.createElement('div'); t.innerHTML = row.html;
  t.querySelectorAll('.pv').forEach((p) => p.prepend('\n' + '    '.repeat(Math.max(0, Number(/\bl(\d)/.exec(p.className)?.[1] || 1) - 1))));
  t.querySelectorAll('.lb').forEach((x) => x.append(' ')); t.querySelectorAll('p, h4, h5, .df, li, tr').forEach((x) => x.append('\n'));
  const body = t.textContent.replace(/[ \t]+\n/g, '\n').replace(/\n{2,}/g, '\n').trim();
  const s = [inSchedule(d.toc, row), row.kind === 'section' ? `s. ${row.label}` : row.label].filter(Boolean).join(', ');
  const ok = await copy(`${row.title ? row.title + '\n' : ''}${row.kind === 'section' ? row.label + ' ' : ''}${body}\n\nSource: ${[d.doc.title, d.doc.citation, s].filter(Boolean).join(', ')}.${d.doc.currentTo ? ` Current to ${day(d.doc.currentTo)}.` : ''}`);
  toast(ok ? 'Copied with its source.' : 'Copying is blocked in this browser.');
}

export function wireShared() {
  document.addEventListener('click', async (e) => {
    const b = e.target.closest('[data-act]');
    if (b) {
      const a = b.dataset.act;
      if (a === 'star') return toggleStar(b);
      if (a === 'file') return fileMenu(b);
      if (a === 'note') return editNote(b);
      if (a === 'sum') return toggleSummary(b);
      if (a === 'edit') return startEdit(b.closest('.ed'));
      if (a === 'restore') return restore(b.closest('.ed'));
      if (a === 'qa') { const q = b.closest('.qa'), on = !q.classList.contains('open'); q.classList.toggle('open', on); $('.fold', q).classList.toggle('open', on); b.setAttribute('aria-expanded', on); return; }
      if (a === 'copyq') { const q = b.closest('.qa'), c = $$('.cite span', q).map((x) => x.textContent); const ok = await copy(`${$('.qa-q span', q).textContent}\n\n${($('.ans', q) || $('.md', q))?.textContent.trim() || ''}${c.length ? '\n\nSource: ' + c.join('; ') : ''}`); return toast(ok ? 'Answer copied with its sources.' : 'Copying is blocked in this browser.'); }
      if (a === 'entry-new') return entryDialog({ topic: b.dataset.topic, type: b.dataset.type });
      if (a === 'entry-edit') return entryDialog(me.entries.find((x) => x.id === Number(b.dataset.id)));
      if (a === 'entry-del') return deleteEntry(Number(b.dataset.id));
      if (a === 'peek-close') return closePeek();
      if (a === 'peek-back') { peek.stack.pop(); return drawPeek(peek.stack.at(-1)); }
      if (a === 'peek-step') { const now = peek.stack.at(-1), next = { doc: now.doc, ord: Number(b.dataset.to) }; peek.stack[peek.stack.length - 1] = next; return drawPeek(next); }
      if (a === 'peek-go') { peek.from = null; closePeek(); return; }
      if (a === 'copylaw') return copySection(peek.now.d, peek.now.row);
      if (a === 'print') return window.print();
      if (a === 'back') { if (history.state?.k > 1) history.back(); else location.hash = url.library({ kind: /^(act|reg|enacted|bill)/.exec(location.hash.slice(6))?.[0] || 'act' }); return; }
    }
    const plain = e.button === 0 && !e.metaKey && !e.ctrlKey && !e.shiftKey && !e.altKey;
    const p = e.target.closest('[data-peek]');
    if (p && plain) { e.preventDefault(); return openPeek({ doc: p.dataset.peek, sec: p.dataset.sec || undefined, ord: p.dataset.ord ? Number(p.dataset.ord) : undefined, q: p.dataset.q }, p); }
    const x = e.target.closest('a.x');
    if (x && plain) { e.preventDefault(); return openPeek({ doc: x.dataset.doc, sec: x.dataset.sec || undefined }, x); }
    const xi = e.target.closest('.peek a.xi');
    if (xi && plain) { e.preventDefault(); return openPeek({ doc: peek.now.d.doc.id, sec: xi.dataset.sec }, xi); }
  });
  document.addEventListener('keydown', (e) => { if (e.key === 'Escape' && peekOpen() && !$('dialog[open]') && !$('.pop:popover-open')) closePeek(); });
}

/* ---------- Chart tooltip ---------- */
let tipEl;
export function tip(el, text) {
  tipEl ||= document.body.appendChild(make(html`<div class="tip" role="presentation" hidden></div>`));
  if (!el) { tipEl.hidden = true; return; }
  const r = el.getBoundingClientRect(); set(tipEl, text); tipEl.hidden = false;
  const w = tipEl.offsetWidth / 2; tipEl.style.left = Math.min(innerWidth - w - 8, Math.max(w + 8, r.left + r.width / 2)) + 'px'; tipEl.style.top = r.top + 'px';
}
export { num };
