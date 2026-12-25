// Reading one law: contents on the left, the official text, and the summary beside it.
import { $, $$, html, raw, set, make, num, plural, day, debounce, KINDS, TOPICS, statusWord, url, secRef, inSchedule, copy, calm, esc } from '../lib.js';
import { get, put } from '../api.js';
import { ic, me, setting, saveSetting, kindOf, statusTag, topicTags, starButton, fileButton, summaryView, noteBox, noteFor, lawHtml, markPart, highlight, clearHighlight, copySection, named, popMenu, toast, oops, empty, skeleton, isStarred, peekOpen } from '../ui.js';
import { quietly, visit } from '../app.js';

const SIZE = 40;
const measured = new Map(); // document id -> heights of the pieces already seen, so going back lands on the same line

const refList = (list, none) => list?.length ? html`<ul class="refs">${list.map((r) => html`<li><a href="${url.doc(r.id)}">${ic(KINDS[r.kind]?.icon || 'act', 17)}<span><b>${r.title}</b><small>${r.citation}${r.note ? `, ${r.note}` : ''}</small></span></a>${statusTag(r)}</li>`)}</ul>` : html`<p class="legal">${none}</p>`;

/* ---------- Contents ---------- */

function tocTree(toc) {
  const root = { kids: [], level: 0 }, stack = [root];
  for (const t of toc) {
    if (t.kind === 'heading') {
      const node = { t, kids: [], level: t.level || 1 };
      while (stack.length > 1 && stack.at(-1).level >= node.level) stack.pop();
      stack.at(-1).kids.push(node); stack.push(node);
    } else {
      if (t.kind === 'schedule') stack.length = 1;
      if (t.label || t.title) stack.at(-1).kids.push({ t });
    }
  }
  return root.kids;
}
const tocLink = (t, id) => html`<a href="${url.row(id, t)}" data-go="${t.ord}" class="${t.flag || ''}">${t.kind === 'section' ? html`<span class="n">${t.label}</span>` : ''}<span>${t.kind === 'heading' ? [t.label, t.title].filter(Boolean).join(' ') : t.title || (t.kind === 'section' ? '' : t.label)}${t.kind === 'schedule' && t.title && t.label ? html`<small>${t.label}</small>` : ''}</span></a>`;
const tocNode = (n, id, open) => n.kids
  ? n.kids.length ? html`<details data-ord="${n.t.ord}" ${raw(open ? 'open' : '')}><summary>${ic('chevron', 16)}${tocLink(n.t, id)}</summary><div>${n.kids.map((k) => tocNode(k, id, open))}</div></details>` : html`<div class="lone">${tocLink(n.t, id)}</div>`
  : tocLink(n.t, id);

/* ---------- Rows of text ---------- */

/** "[Repealed, 2017, c. 33, s. 228]" as part of a sentence. */
const sentence = (s) => { const x = String(s || '').trim().replace(/^\[(.*)\]$/, '$1'); return x && !/[.!?]$/.test(x) ? x + '.' : x; };
function rowHtml(r, d) {
  const id = d.doc.id;
  if (r.kind === 'heading') return html`<h2 class="hd l${r.level || 1}" id="${r.anchor}" data-ord="${r.ord}">${r.label && html`<span>${r.label}</span> `}${r.title}</h2>`;
  const target = `${id}#${secRef(r)}`, name = named(r, inSchedule(d.toc, r));
  return html`<article class="sec k-${r.kind} ${r.kind === 'section' ? 'section' : ''} ${r.flag || ''} ${(r.label || '').length > 5 ? 'long' : (r.label || '').length > 4 ? 'mid' : ''}" id="${r.anchor}" data-ord="${r.ord}" data-target="${target}" data-title="${name}" data-sub="${d.doc.title}">
    <header>${r.kind === 'section' ? html`<h3>${r.title || html`<span class="sr">Section ${r.label}</span>`}</h3>` : html`<h3 class="big">${r.label && html`<span>${r.label}</span>`}${r.title || (r.label ? '' : { preamble: 'Preamble' }[r.kind] || '')}</h3>`}
      ${r.flag === 'not_in_force' && html`<span class="tagline stat-wait">Not yet in force</span>`}
      <div class="tools">${isStarred(target) || r.kind !== 'enacts' ? html`${starButton(target)}${fileButton()}<button type="button" class="icb" data-act="note" aria-label="Add a note" title="Add a note">${ic('note', 18)}</button><button type="button" class="icb" data-copy="${r.ord}" aria-label="Copy with its source" title="Copy with its source">${ic('copy', 18)}</button>` : ''}</div></header>
    <div class="law">${r.kind === 'section' && html`<a class="no" href="${url.row(id, r)}" data-go="${r.ord}" title="Link to this section">${r.label}</a>`}<div class="tx">${lawHtml(r.html, id)}</div></div>
    ${r.history && html`<p class="hist">${r.history}</p>`}${noteBox(noteFor(target))}</article>`;
}

/* ---------- The page ---------- */

export default async function law(route) {
  const id = route.parts[0] || '', d = await get('doc', { id }, { fresh: true }), doc = d.doc, toc = d.toc || [];
  const total = toc.length ? toc.at(-1).ord + 1 : 0, chunks = Math.ceil(total / SIZE), extra = doc.extra || {};
  const isBill = doc.kind === 'bill', regs = d.regs || [], changed = (d.recent || []).length + (d.amendedBy || []).length;
  const tabs = [total && ['text', 'Text'], regs.length && ['regs', 'Regulations', regs.length], (changed || doc.kind === 'act' || (d.amends || []).length) && ['changes', doc.kind === 'enacted' ? 'What it changed' : 'Changes'], ['about', 'Details']].filter(Boolean);
  const wantTab = (r) => tabs.some(([k]) => k === r.params.get('tab')) ? r.params.get('tab') : tabs[0][0];
  let tab = wantTab(route);
  const sheets = () => innerWidth <= 1000; // on a narrow window the summary slides over the text instead of sitting beside it
  let sumOpen = !sheets() && setting('reader.summary', innerWidth > 1280);

  const chain = [d.bill && ['bill', d.bill, 'Bill'], ...(d.enactedBy || []).map((x) => ['passed', x, 'As passed']), ...(isBill || doc.kind === 'enacted' ? (d.enacts || []).map((x) => ['act', x, x.kind === 'enacted' ? 'As passed' : 'Law today']) : [])].filter(Boolean);
  const stateTag = doc.status === 'in_force' ? html`<span class="live">${ic('check', 16)}In force</span>` : doc.status === 'passed' ? '' : statusTag(doc);

  const top = html`<div class="crumb"><button type="button" class="icb" data-act="back" aria-label="Back" title="Back">${ic('back')}</button>${kindOf(doc.kind)}${doc.citation && html`<span>${doc.citation}</span>`}${stateTag}${topicTags((d.topics || []).filter((t) => t.tier === 'core').map((t) => t.topic))}</div>
    <h1 class="${doc.title.length > 110 ? 'xlong' : doc.title.length > 60 ? 'long' : ''}">${doc.title}</h1>
    ${((a) => a.length > 0 && html`<p class="aka">Also called ${a.join(', ')}</p>`)((doc.aka || []).filter((x) => x.toLowerCase() !== doc.title.toLowerCase()))}
    ${doc.longTitle && doc.longTitle !== doc.title && doc.longTitle.length < 420 && html`<p class="lead">${doc.longTitle}</p>`}
    ${chain.length > 0 && html`<p class="chain">${chain.map(([i, x, w]) => html`<a href="${url.doc(x.id)}">${ic(i, 17)}<span>${i === 'bill' ? '' : `${w}: `}${i === 'act' ? x.title : x.citation || x.title}</span></a>`)}</p>`}`;

  const bar = html`<div class="lawbar" data-target="${id}" data-title="${doc.title}" data-sub="${doc.citation}">
      <div class="tabs" role="tablist" aria-label="Parts of this page">${tabs.map(([k, t, n]) => html`<button type="button" role="tab" id="tab-${k}" data-tab="${k}" aria-selected="${k === tab ? 'true' : 'false'}">${t}${n && html`<span class="n">${num(n)}</span>`}</button>`)}</div>
      <p class="here" aria-hidden="true"></p>
      <div class="acts"><button type="button" class="btn small" id="toc-btn" aria-controls="toc" aria-expanded="false" ${total ? '' : raw('hidden')}>${ic('list', 18)}Contents</button>
        <button type="button" class="btn small" id="sum-btn" aria-pressed="${sumOpen ? 'true' : 'false'}" aria-controls="sum">${ic('summary', 18)}Summary</button>
        ${starButton(id)}${fileButton()}<button type="button" class="icb" data-act="note" aria-label="Add a note" title="Add a note">${ic('note')}</button><button type="button" class="icb" id="cite-btn" aria-label="Copy the citation" title="Copy the citation">${ic('copy')}</button><button type="button" class="icb hide-s" id="print-btn" aria-haspopup="menu" aria-label="Print" title="Print">${ic('print')}</button></div></div>`;

  const banner = doc.status === 'repealed' ? html`<p class="banner out">${ic('alert', 20)}<span><b>This law has been repealed.</b> ${sentence(doc.statusNote)} It is kept here for reference.</span></p>`
    : doc.status === 'not_in_force' ? html`<p class="banner wait">${ic('clock', 20)}<span><b>Not yet in force.</b> ${/^not (yet )?in force\.?$/i.test(doc.statusNote || '') || !doc.statusNote ? 'It has been passed, but it does not apply yet.' : sentence(doc.statusNote)}</span></p>` : '';

  const revised = /^R\.S\.C\.,? 1985/.test(doc.citation || '');
  const facts = [['Full title', doc.longTitle], ['Citation', doc.citation], ['Status', [statusWord(doc.status), doc.statusNote].filter(Boolean).join(': ')], ['First passed', doc.kind === 'act' ? day(doc.enactedOn) || (revised ? 'Before 1985. This Act was rewritten in the 1985 revision of all federal law.' : doc.year) : ''], ['Passed', doc.kind === 'enacted' ? day(doc.enactedOn) : ''], ['Registered', doc.kind === 'reg' ? day(doc.enactedOn) : ''], ['Introduced', isBill ? day(extra.introducedOn) : ''], ['Became law', isBill ? [day(doc.enactedOn), extra.chapter].filter(Boolean).join(', ') : ''],
    ['Last changed', day(doc.lastAmended)], ['Text current to', day(doc.currentTo)], ['Bill', doc.billNumber && !isBill ? doc.billNumber : ''], ['Parliament', doc.parliament ? `${doc.parliament}, session ${doc.session}` : ''], ['Type', doc.billType], ['Sponsor', doc.sponsor], ['Minister responsible', doc.minister], ['Length', doc.words ? `${num(doc.words)} words in ${plural(doc.sections, 'section')}` : '']].filter(([, v]) => v);
  const stages = extra.stages || extra.Stages || [];
  const about = html`<div class="about">
    ${(d.topics || []).length > 0 && html`<ul class="why">${d.topics.map((t) => html`<li><a href="${url.topic(t.topic, 'law')}"><span class="tag ${t.topic}">${TOPICS[t.topic]?.title}</span></a><p>${t.why}</p></li>`)}</ul>`}
    <dl class="facts">${facts.map(([k, v]) => html`<div><dt>${k}</dt><dd>${v}</dd></div>`)}</dl>
    ${stages.length > 0 && html`<h3>Steps in Parliament</h3><ol class="stages">${stages.map((s) => html`<li class="${s.state && s.state !== 'Completed' ? 'open' : ''}"><time>${day(s.date || s.Date) || (s.state && s.state !== 'Completed' && doc.status !== 'law' ? s.state : 'No date recorded')}</time><span>${s.name || s.Name}${s.chamber || s.Chamber ? html`<small>${s.chamber || s.Chamber}</small>` : ''}</span></li>`)}</ol>`}
    ${doc.officialSummary && html`<h3>Parliament’s own summary</h3><div class="md official">${raw(doc.officialSummary)}</div>`}
    ${(d.enabling || []).length > 0 && html`<h3>Made under</h3>${refList(d.enabling)}`}
    ${doc.sourceUrl && html`<p class="src-l"><a class="btn" href="${doc.sourceUrl}" target="_blank" rel="noopener">${ic('external', 18)}Official page</a>${isBill && extra.textUrl && html`<a class="btn" href="${extra.textUrl}" target="_blank" rel="noopener">${ic('external', 18)}Read the bill</a>`}<small>${isBill ? 'These open Parliament’s site in your browser, so they need the internet.' : 'Opens in your browser. The official version always wins over this copy.'}</small></p>`}</div>`;
  const changes = html`<div class="changes">
    ${(d.amends || []).length > 0 && html`<h3>Laws this Act changed</h3>${refList(d.amends)}`}
    ${(d.recent || []).length > 0 && html`<h3>Recent changes</h3><ol class="feed">${d.recent.map((r) => html`<li>${r.doc ? raw(`<a href="${esc(url.doc(r.doc.id))}">`) : raw('<div>')}<time datetime="${r.date}">${day(r.date, true)}</time><span><b>${r.doc ? r.doc.title : r.citation}</b>${r.doc && html`<small>${r.citation}</small>`}</span>${raw(r.doc ? '</a>' : '</div>')}</li>`)}</ol>`}
    ${(d.amendedBy || []).length > 0 && html`<h3>Changed by these Acts</h3>${refList(d.amendedBy)}`}
    ${doc.kind === 'act' && html`<h3>Every change, section by section</h3><p class="legal">From the official Table of Public Statutes, back to the 1985 revision.</p><div id="hist">${skeleton(3)}</div>`}</div>`;

  const body = html`${bar}${banner}<div class="reader ${sumOpen ? 'with-sum' : ''}" data-tab="${tab}">
    <nav class="toc" id="toc" aria-label="Contents"><div class="toc-h"><div class="find slim">${ic('search', 18)}<input type="search" placeholder="Find in this law" aria-label="Find in this law"></div><button type="button" class="icb only-s" data-x="toc" aria-label="Close">${ic('close')}</button></div><div class="toc-b" id="toc-b">${tocTree(toc).map((n) => tocNode(n, id, toc.length < 60))}</div><div class="toc-r" id="toc-r" hidden></div></nav>
    <div class="col"><div class="panel" data-panel="text" role="tabpanel">${total ? html`<div class="text">${Array.from({ length: chunks }, (_, i) => html`<div class="chunk" data-i="${i}"></div>`)}<p class="end-l">${ic('check', 18)}End of the text${doc.currentTo ? `, current to ${day(doc.currentTo)}` : ''}.</p></div>` : ''}</div>
      ${regs.length > 0 && html`<div class="panel" data-panel="regs" role="tabpanel">${regs.length > 12 && html`<div class="find slim reg-f">${ic('filter', 18)}<input type="search" placeholder="Filter these regulations" aria-label="Filter these regulations"></div>`}${refList(regs)}</div>`}
      <div class="panel" data-panel="changes" role="tabpanel">${changes}</div><div class="panel" data-panel="about" role="tabpanel">${about}</div></div>
    <aside class="sum" id="sum" aria-label="Summary"><div class="sum-h only-s"><b>Summary</b><button type="button" class="icb" data-x="sum" aria-label="Close">${ic('close')}</button></div>${summaryView(d)}
      ${doc.officialSummary && d.summary?.source !== 'official' && html`<details class="off"><summary>${ic('chevron', 16)}Parliament’s own summary</summary><div class="md official">${raw(doc.officialSummary)}</div></details>`}</aside></div>`;

  let api = null;
  const view = {
    title: doc.title, nav: 'library', cls: 'p-law', top, body, keepScroll: false,
    world: ((c) => (c.length === 1 ? c[0].topic : ''))((d.topics || []).filter((t) => t.tier === 'core')),
    long: total > 200,
    change: async (r, how) => { if (r.parts[0] !== id || !api) return false; api.show(wantTab(r), r.parts[1], how, r.params.get('hl')); return true; },
    // Coming back in the same window, the heights are known and the exact line is restored. Otherwise go to the section.
    mount({ page, signal, back }) { const same = back !== undefined && measured.has(id); api = run(page, signal); if ((route.parts[1] || route.params.get('hl')) && !(same && total)) queueMicrotask(() => api.show(tab, route.parts[1], {}, route.params.get('hl'))); },
  };
  put('seen', { target: id, title: doc.title, sub: doc.citation }).then(() => { me.recent = [{ target: id, title: doc.title, sub: doc.citation, at: new Date().toISOString() }, ...me.recent.filter((x) => x.target !== id)].slice(0, 60); }).catch(() => {});
  return view;

  function run(page, signal) {
    const reader = $('.reader', page), boxes = $$('.chunk', page), done = [], here = $('.here', page), tocB = $('#toc-b', page);
    const byLabel = new Map(), first = (kind) => toc.forEach((t) => { if (t.label && t.kind === kind && !byLabel.has(t.label)) byLabel.set(t.label, t); });
    toc.forEach((t) => { byLabel.set('#' + t.anchor, t); if (t.kind === 'section' && secRef(t) === t.label) byLabel.set(t.label, t); }); ['section', 'schedule', 'heading'].forEach(first);
    const heights = measured.get(id) || measured.set(id, []).get(id), guess = Math.min(1100, (doc.words / Math.max(total, 1)) / 12 * 29 + 74) * SIZE;
    boxes.forEach((b, i) => { b.style.minHeight = (heights[i] || guess) + 'px'; });
    let hl = '', active = -1, jumping = 0;

    const fill = (i) => done[i] ||= get('sections', { doc: id, from: i * SIZE, n: SIZE }).then((r) => {
      if (signal.aborted) return;
      const b = boxes[i]; set(b, r.items.map((x) => rowHtml(x, d))); b.classList.add('on'); b.style.minHeight = ''; heights[i] = b.offsetHeight; b.rows = r.items;
      if (hl) highlight(b, hl);
    }).catch((e) => { done[i] = null; if (!signal.aborted) { missing.add(i); oops(e); } });
    const missing = new Set();
    document.addEventListener('answering', () => { const list = [...missing]; missing.clear(); list.forEach((i) => near.observe(boxes[i])); }, { signal });
    const near = new IntersectionObserver((es) => es.forEach((e) => { if (e.isIntersecting) { fill(Number(e.target.dataset.i)); near.unobserve(e.target); } }), { rootMargin: '1500px 0px' });
    boxes.forEach((b) => near.observe(b));
    const resize = new ResizeObserver((es) => es.forEach((e) => { if (e.target.classList.contains('on')) heights[e.target.dataset.i] = e.target.offsetHeight; }));
    boxes.forEach((b) => resize.observe(b));

    async function jump(ref, { smooth = true, flash = true } = {}) {
      let t = typeof ref === 'number' ? toc.find((x) => x.ord === ref) : byLabel.get(ref) || byLabel.get('#' + ref) || byLabel.get(String(ref).split('(')[0]);
      if (!t) { try { const r = await get('resolve', { doc: id, section: ref }); t = toc.find((x) => x.ord === r.ord) || { ord: r.ord, anchor: r.anchor }; } catch { toast(`Section ${ref} was not found in this law.`); return; } }
      const i = Math.floor(t.ord / SIZE), turn = ++jumping;
      await Promise.all([fill(i), t.ord % SIZE < 6 && i ? fill(i - 1) : null, t.ord % SIZE > SIZE - 6 && i + 1 < chunks ? fill(i + 1) : null]);
      if (turn !== jumping || signal.aborted) return;
      const el = document.getElementById(t.anchor); if (!el) return;
      $$('.pv.at', page).forEach((x) => x.classList.remove('at'));
      const spot = (typeof ref === 'string' && markPart(el, ref)) || el, y = spot.getBoundingClientRect().top + scrollY - ($('.lawbar', page).offsetHeight + (spot === el ? 26 : 92));
      scrollTo({ top: y, behavior: smooth && !calm() && Math.abs(y - scrollY) < innerHeight * 2.5 ? 'smooth' : 'instant' });
      if (flash) { el.classList.remove('flash'); void el.offsetWidth; el.classList.add('flash'); }
      setTimeout(track, 60);
    }

    // Which section is under the top of the page?
    const remember = debounce((t) => { if (signal.aborted) return; quietly(url.row(id, t)); const at = { ...setting('reader.at', {}) }; delete at[id]; at[id] = secRef(t); saveSetting('reader.at', Object.fromEntries(Object.entries(at).slice(-60))).catch(() => {}); }, 500);
    // When the column changes width (the summary opens, the window is resized, the text gets bigger) the line being read stays put.
    let pin = null, wide = 0;
    const holdPlace = () => { if (!pin?.el.isConnected || scrollY < 40 || tab !== 'text') return; const by = pin.el.getBoundingClientRect().top - pin.y; if (Math.abs(by) > 1) scrollBy({ top: by, behavior: 'instant' }); };
    if (total) { const col = new ResizeObserver(([e]) => { const now = Math.round(e.contentRect.width); if (wide && now && now !== wide) holdPlace(); wide = now; }); col.observe($('.text', page)); signal.addEventListener('abort', () => col.disconnect()); }
    document.addEventListener('look', () => holdPlace(), { signal });
    let queued = false, tries = 0;
    function track() {
      queued = false; if (tab !== 'text' || !total || signal.aborted) return;
      const col = $('.text', page).getBoundingClientRect(); if (wide && Math.round(col.width) !== wide) { wide = Math.round(col.width); holdPlace(); requestAnimationFrame(track); return; }
      const under = document.elementFromPoint(col.left + 60, 150), el = under?.closest('.sec, .hd'), fine = under?.closest('.pv, .ct, .df, tr, .law p, .hd, .sec');
      if (fine) pin = { el: fine, y: fine.getBoundingClientRect().top };
      if (!el) { if (tries++ < 8) setTimeout(track, 220); return; } // the page is still being turned
      tries = 0;
      const ord = Number(el.dataset.ord); if (ord === active) return; active = ord;
      const t = toc.find((x) => x.ord === ord); if (!t) return;
      here.textContent = scrollY > 260 ? `${t.kind === 'section' ? 'Section ' + t.label : t.label}${t.title ? (t.label ? ': ' : '') + t.title : ''}` : '';
      if (scrollY > 200) remember(t);
      const a = $(`a[data-go="${ord}"]`, tocB); $('a.now', tocB)?.classList.remove('now');
      if (a) {
        a.classList.add('now');
        for (let x = a.closest('details'); x; x = x.parentElement.closest('details')) x.open = true;
        const top = a.offsetTop, h = tocB.clientHeight; if (top < tocB.scrollTop + 30 || top > tocB.scrollTop + h - 60) tocB.scrollTo({ top: top - h / 3, behavior: calm() ? 'auto' : 'smooth' });
      }
    }
    addEventListener('scroll', () => { $('.lawbar', page).classList.toggle('stuck', scrollY > 150); if (!queued) { queued = true; requestAnimationFrame(track); } }, { signal, passive: true });

    /* Tabs, contents and summary */
    async function show(next, ref, how = {}, words) {
      if (next !== tab) {
        tab = next; reader.dataset.tab = tab;
        $$('.tabs [data-tab]', page).forEach((b) => b.setAttribute('aria-selected', b.dataset.tab === tab));
        const p = $(`[data-panel="${tab}"]`, page); if (!calm()) p.animate([{ opacity: 0, transform: 'translateY(10px)' }, { opacity: 1, transform: 'none' }], { duration: 380, easing: 'cubic-bezier(.22,1,.36,1)' });
        if (!ref && scrollY > 200) scrollTo(0, Math.max(0, $('.lawbar', page).offsetTop + $('.sheet').offsetTop - 0));
      }
      if (tab === 'changes') history1();
      if (words !== undefined && words !== null && words !== hl) { hl = words; clearHighlight(); $$('.chunk.on', page).forEach((b) => highlight(b, hl)); }
      if (how.back && how.top !== undefined) { scrollTo(0, how.top); return; }
      if (ref && tab === 'text') await jump(ref, { smooth: !how.first });
    }
    let hist = false;
    async function history1() {
      if (hist || doc.kind !== 'act') return; hist = true;
      try { const r = await get('history', { doc: id }); set($('#hist', page), r.items.length ? html`<div class="scroll"><table class="t hist-t"><thead><tr><th>Section</th><th>Changed by</th></tr></thead><tbody>${r.items.map((x) => html`<tr><td>${byLabel.get(x.label)?.kind === 'section' ? html`<a href="${url.doc(id, x.label)}">${x.label}</a>` : x.label}</td><td>${x.note}</td></tr>`)}</tbody></table></div>` : html`<p class="legal">The table lists no changes to this Act.</p>`); }
      catch (e) { hist = false; set($('#hist', page), html`<p class="legal">${e.message}</p>`); }
    }
    if (tab === 'changes') history1();

    const setSum = (on) => {
      sumOpen = on; reader.classList.toggle('with-sum', on); $('#sum-btn', page).setAttribute('aria-pressed', on);
      if (!sheets()) return saveSetting('reader.summary', on).catch(() => {});
      if (on) { setToc(false); $('#sum [data-x]', page).focus({ preventScroll: true }); } else if ($('#sum', page).contains(document.activeElement) || document.activeElement === document.body) $('#sum-btn', page).focus({ preventScroll: true });
    };
    const drawer = () => reader.classList.contains('with-toc'), setToc = (on) => {
      if (on === drawer()) return;
      reader.classList.toggle('with-toc', on); $('#toc-btn', page).setAttribute('aria-expanded', on);
      if (on) { if (sheets()) setSum(false); $('.toc [data-x]', page).focus({ preventScroll: true }); } else if ($('#toc', page).contains(document.activeElement) || document.activeElement === document.body) $('#toc-btn', page).focus({ preventScroll: true });
    };
    // Escape, or a press on the text behind, closes whatever has slid over it.
    document.addEventListener('keydown', (e) => {
      if (e.key !== 'Escape' || e.defaultPrevented || peekOpen() || $('dialog[open], .pop:popover-open')) return;
      if (drawer()) setToc(false); else if (sheets() && sumOpen && !$('#sum .ed-form', page)) setSum(false);
    }, { signal });
    document.addEventListener('pointerdown', (e) => {
      if (e.target.closest('.lawbar, .peek, .pop, dialog, .toasts')) return;
      if (drawer() && !e.target.closest('#toc')) setToc(false);
      if (sheets() && sumOpen && !e.target.closest('#sum') && !$('#sum .ed-form', page)) setSum(false);
    }, { signal });
    // Made narrower, the window does not hide the text behind the summary. Made wider, the summary comes back.
    matchMedia('(max-width: 1000px)').addEventListener('change', (e) => { const on = !e.matches && setting('reader.summary', innerWidth > 1280); if (on !== sumOpen && !$('#sum .ed-form', page)) setSum(on); }, { signal });
    page.addEventListener('click', async (e) => {
      const t = e.target.closest('[data-tab]'); if (t && t.tagName === 'BUTTON') { quietly(`${url.doc(id)}${t.dataset.tab === tabs[0][0] ? '' : '?tab=' + t.dataset.tab}`); return show(t.dataset.tab); }
      if (e.target.closest('#sum-btn')) return setSum(!sumOpen);
      if (e.target.closest('#toc-btn')) return setToc(!drawer());
      const x = e.target.closest('[data-x]'); if (x) return x.dataset.x === 'toc' ? setToc(false) : setSum(false);
      if (e.target.closest('#print-btn')) return printMenu();
      if (e.target.closest('#cite-btn')) { const ok = await copy([doc.title, doc.citation].filter(Boolean).join(', ')); return toast(ok ? 'Citation copied.' : 'Copying is blocked in this browser.'); }
      const c = e.target.closest('[data-copy]'); if (c) { const o = Number(c.dataset.copy); return copySection(d, boxes[Math.floor(o / SIZE)].rows.find((r) => r.ord === o)); }
      if (e.metaKey || e.ctrlKey || e.shiftKey) return;
      const go = e.target.closest('[data-go]');
      if (go) { e.preventDefault(); if (go.closest('summary')) go.closest('details').open = true; setToc(false); if (tab !== 'text') show('text'); visit(go.getAttribute('href')); return jump(Number(go.dataset.go), { flash: true }); }
      const j = e.target.closest('[data-jump]'), xi = e.target.closest('a.xi');
      if (j || xi) { e.preventDefault(); const s = (j || xi).dataset.jump || xi.dataset.sec; if (tab !== 'text') show('text'); visit(url.doc(id, s)); if (sheets()) setSum(false); return jump(s); }
    }, { signal });
    $('.tabs', page).addEventListener('keydown', (e) => { if (!/^Arrow(Left|Right)$/.test(e.key)) return; const b = $$('.tabs button', page), i = b.indexOf(document.activeElement); const n = b[(i + (e.key === 'ArrowRight' ? 1 : b.length - 1)) % b.length]; n.focus(); n.click(); }, { signal });
    document.addEventListener('note', (e) => { const el = $(`.sec[data-target="${CSS.escape(e.detail.target)}"]`, page), n = noteFor(e.detail.target); if (el && n) el.append(make(noteBox(n))); }, { signal });
    $('.reg-f input', page)?.addEventListener('input', (e) => { const w = e.target.value.toLowerCase().trim(); $$('[data-panel="regs"] .refs li', page).forEach((li) => { li.hidden = w && !li.textContent.toLowerCase().includes(w); }); }, { signal });

    /* Find in this law */
    const find = $('.toc input', page), out = $('#toc-r', page); let stop;
    find.addEventListener('input', debounce(async () => {
      const q = find.value.trim(); stop?.abort(); clearHighlight(); hl = q;
      if (q.length < 2) { out.hidden = true; tocB.hidden = false; return; }
      stop = new AbortController();
      const exact = /^\d[\d.]*[a-z]?(\([^)]*\))*$/i.test(q) && byLabel.get(q.split('(')[0]);
      try {
        const r = await get('search', { q, doc: id, per: 60 }, { signal: stop.signal });
        set(out, html`<p class="n-h">${exact ? 'Section ' + q : r.total ? plural(r.total, 'place') : 'Nothing found'}</p>${exact && html`<a href="${url.doc(id, q)}" data-jump="${q}"><b>${exact.title || 'Go to section ' + q}</b></a>`}${r.items.map((h) => html`<a href="${url.row(id, h)}" data-go="${h.ord}"><b>${[inSchedule(toc, h), h.kind === 'section' ? h.label : ''].filter(Boolean).join(', ')} ${h.title || (h.kind === 'section' ? '' : h.label)}</b><span>${raw(h.snippet)}</span></a>`)}`);
        out.hidden = false; tocB.hidden = true; $$('.chunk.on', page).forEach((b) => highlight(b, q));
      } catch (e) { oops(e); }
    }, 180), { signal });
    find.addEventListener('keydown', (e) => { if (e.key === 'Enter') { e.preventDefault(); $('a', out)?.click(); } if (e.key === 'Escape' && find.value) { e.preventDefault(); find.value = ''; find.dispatchEvent(new Event('input')); } }, { signal });
    signal.addEventListener('abort', () => { near.disconnect(); resize.disconnect(); });

    /* Printing. The text is only fetched as it is read, so the whole law has to be brought in first. */
    async function printOut(what) {
      const root = document.documentElement, clear = () => { delete root.dataset.print; $('.print-me', page)?.classList.remove('print-me'); };
      if (what === 'section') $(`.sec[data-ord="${active}"]`, page)?.classList.add('print-me');
      if (what === 'all' && done.filter(Boolean).length < chunks) {
        const gone = toast('Getting every page ready to print. A long law takes a moment.', { ms: 120000 });
        try { let i = 0; await Promise.all(Array.from({ length: 6 }, async () => { while (i < chunks) await fill(i++); })); } finally { gone(); }
        if (signal.aborted) return;
        if (missing.size) return toast('Some of the text did not load, so nothing was printed. Please try again.');
        await new Promise((r) => requestAnimationFrame(() => setTimeout(r, 350)));
      }
      root.dataset.print = what; addEventListener('afterprint', clear, { once: true }); print();
    }
    function printMenu() {
      const s = toc.find((t) => t.ord === active), text = tab === 'text' && total, pages = Math.max(1, Math.ceil((doc.words || 0) / 320));
      const it = (k, name, more) => html`<button type="button" class="it" data-w="${k}"><span>${name}<small>${more}</small></span></button>`;
      const box = popMenu($('#print-btn', page), html`<h4>What to print</h4>${it('summary', 'The summary', 'In plain language, with your changes')}
        ${text && s && s.kind !== 'heading' && it('section', 'The section on screen', named(s, inSchedule(toc, s)))}
        ${text ? it('all', 'The whole law', `About ${plural(pages, 'page')}`) : it('tab', `This page: ${tabs.find(([k]) => k === tab)[1]}`, 'What the tab shows now')}`);
      $('.it', box).focus();
      box.addEventListener('click', (e) => { const b = e.target.closest('[data-w]'); if (b) { box.hidePopover(); printOut(b.dataset.w); } });
    }
    addEventListener('keydown', (e) => { if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'p' && $('#print-btn', page).checkVisibility() && !$('dialog[open]')) { e.preventDefault(); printMenu(); } }, { signal });
    requestAnimationFrame(track);
    return { show, jump };
  }
}
export { empty };
