// Automotive, Insurance and Business: the full rundown of one subject.
import { $, $$, html, raw, set, make, num, plural, day, debounce, TOPICS, url, md, calm } from '../lib.js';
import { get } from '../api.js';
import { ic, setting, saveSetting, cites, editable, questionCard, lawRow, starButton, fileButton, noteBox, noteFor, empty, skeleton, oops, toast } from '../ui.js';
import { ART } from '../art.js';
import { quietly } from '../app.js';
import { funding } from './funding.js';

const CLEAR = html`<button type="button" class="btn small quiet" data-clear>Clear the ticks</button>`;
const STATE = { 'in force': 'live', 'passed, not in force': 'wait', proposed: 'idea' };
const fold = (s) => s.toLowerCase().normalize('NFD').replace(/[\u0300-\u036f]/g, '');

export default async function topicPage(route) {
  const topic = route.name, T = TOPICS[topic], g = await get('guide', { topic }, { fresh: true });
  const user = g.user || {}, layer = (t) => user[t]?.edits || {}, root = 'g:' + topic;
  const chapters = g.chapters || [], lists = g.checklists || [], words = g.glossary || [], changes = g.changes || [], docs = (g.docs?.core || 0) + (g.docs?.related || 0);
  const tabs = [['rundown', 'Rundown'], ['questions', 'Questions', g.questions], topic === 'business' && ['funding', 'Grants and funding'], lists.length && ['checklists', 'Checklists', lists.length], (g.penalties?.length || g.deadlines?.length) && ['penalties', 'Penalties and deadlines'],
    changes.length && ['changes', 'What’s changing', changes.length], words.length && ['words', 'Words', words.length], ['law', 'The law', docs]].filter(Boolean);
  const wanted = (r) => tabs.some(([k]) => k === r.parts[0]) ? r.parts[0] : 'rundown';
  let tab = wanted(route), brief = setting('rundown.brief', false);

  const top = html`<div class="t-hero"><div><h1>${T.title}</h1><p class="lead">${g.tagline || T.line}</p>
      <form class="find" role="search" id="t-find">${ic('search', 22)}<input type="search" placeholder="Search ${T.title.toLowerCase()} questions and laws" aria-label="Search ${T.title.toLowerCase()} questions and laws"><button class="btn main">Search</button></form></div>${ART[topic]}</div>`;

  const tools = (t) => html`<div class="tools">${starButton(t)}${fileButton()}<button type="button" class="icb" data-act="note" aria-label="Add a note" title="Add a note">${ic('note', 18)}</button></div>`;
  const chapter = (c) => { const t = `${root}/${c.id}`, e = layer(t); return html`<section class="ch" id="ch-${c.id}" data-target="${t}" data-title="${c.title}" data-sub="${T.title} rundown">
      <header><h2>${c.title}</h2>${tools(t)}</header>
      <p class="lead2">${c.summary}</p>
      <div class="full"><div>${editable({ target: t, field: 'body', original: c.body, value: e.body, label: 'chapter', as: 'md' })}
        ${c.points?.length > 0 && html`<ul class="pts pro">${c.points.map((p) => html`<li><span>${p.text}</span>${cites(p.cites, 'sub')}</li>`)}</ul>`}
        ${c.cites?.length > 0 && html`<div class="more-law"><b>The law behind this chapter</b>${cites(c.cites)}</div>`}</div></div>
      <button type="button" class="btn small quiet ch-more" data-open>${ic('down', 16)}Read this chapter</button>
      ${noteBox(noteFor(t))}</section>`; };
  const rundown = html`<div class="run ${brief ? 'brief' : ''}">
      <nav class="run-n" aria-label="Chapters"><button type="button" class="btn small" id="brief" aria-pressed="${brief ? 'true' : 'false'}">${ic('summary', 18)}Summary</button><ol>${chapters.map((c) => html`<li><a href="${url.topic(topic, 'rundown', c.id)}" data-ch="${c.id}">${c.title}</a></li>`)}${g.regulators?.length > 0 && html`<li><a href="${url.topic(topic, 'rundown', 'who')}" data-ch="who">Who is in charge</a></li>`}</ol></nav>
      <div class="run-b"><div class="over">${editable({ target: root, field: 'overview', original: g.overview, value: layer(root).overview, label: 'overview', as: 'md' })}</div>
        ${g.keyFacts?.length > 0 && html`<ul class="facts-g">${g.keyFacts.map((f) => html`<li><b>${f.value}</b><span>${f.label}</span><small>${f.detail}</small>${cites((f.cites || []).slice(0, 2))}</li>`)}</ul>`}
        ${chapters.map(chapter)}
        ${g.regulators?.length > 0 && html`<section class="ch" id="ch-who"><header><h2>Who is in charge</h2></header><ul class="who-l">${g.regulators.map((r) => html`<li><a href="${r.url}" target="_blank" rel="noopener">${r.name}${ic('external', 15)}</a><p>${r.role}</p></li>`)}</ul></section>`}
        <p class="legal">Researched and checked ${day(g.reviewed)}. Every line shows the law or official page behind it. Rules change, so open the source before you act on it.</p></div></div>`;

  const lineKey = (l) => `${topic}/${l.id}`;
  const listCard = (l) => { const own = setting('checkx.' + lineKey(l), []), done = setting('check.' + lineKey(l), []), items = [...l.items.map((x, i) => ({ ...x, k: 'i' + i })), ...own.map((t) => ({ text: t, k: 'o' + t, own: true }))], n = items.filter((x) => done.includes(x.k)).length;
    return html`<section class="check" id="ck-${l.id}" data-list="${l.id}"><header><div><h2>${l.title}</h2>${l.intro && html`<p>${l.intro}</p>`}</div><p class="prog"><b>${n} of ${items.length}</b> done</p></header>
      <div class="meter" aria-hidden="true"><i style="transform:scaleX(${items.length ? n / items.length : 0})"></i></div>
      <ul>${items.map((x) => html`<li class="${done.includes(x.k) ? 'done' : ''}"><label><input type="checkbox" data-k="${x.k}" ${raw(done.includes(x.k) ? 'checked' : '')}><span>${x.text}</span></label>${x.own ? html`<button type="button" class="icb" data-drop="${x.text}" aria-label="Remove this line" title="Remove this line">${ic('close', 17)}</button>` : cites(x.cites, 'sub')}</li>`)}</ul>
      <form class="addl"><input class="in" name="line" placeholder="Add your own line" aria-label="Add your own line" autocomplete="off" maxlength="300"><button class="btn small">${ic('plus', 17)}Add</button>${n > 0 && CLEAR}<button type="button" class="btn small quiet" data-print>${ic('print', 17)}Print</button></form></section>`; };

  const lawTable = (rows, a, b) => html`<div class="scroll"><table class="t two"><thead><tr><th>${a[0]}</th><th>${b[0]}</th><th>Source</th></tr></thead><tbody>${rows.map((r) => html`<tr><td>${r[a[1]]}</td><td><b>${r[b[1]]}</b></td><td>${cites(r.cites)}</td></tr>`)}</tbody></table></div>`;
  const today = new Date().toLocaleDateString('en-CA'), ahead = changes.filter((c) => c.date > today).sort((a, b) => a.date.localeCompare(b.date)), past = changes.filter((c) => !(c.date > today)).sort((a, b) => b.date.localeCompare(a.date));
  const change = (c) => html`<li class="${STATE[c.status] || ''}"><time datetime="${c.date}">${day(c.date)}</time><div><h3>${c.title}</h3><p class="st">${c.status ? c.status[0].toUpperCase() + c.status.slice(1) : ''}</p><p>${c.detail}</p>${cites(c.cites)}</div></li>`;

  const panels = {
    rundown,
    questions: html`<div class="qs"><div class="q-top"><div class="find slim">${ic('search', 18)}<input type="search" id="q-f" placeholder="Filter these questions" aria-label="Filter these questions"></div><button type="button" class="btn" data-act="entry-new" data-topic="${topic}" data-type="question">${ic('plus', 18)}Add your own</button></div><div class="chips" id="q-g" role="group" aria-label="Groups"></div><div id="q-l">${skeleton(8)}</div></div>`,
    funding: html`<div id="fund">${skeleton(8)}</div>`,
    checklists: html`<div class="checks">${lists.map(listCard)}</div>`,
    penalties: html`<div class="pens">${g.penalties?.length > 0 && html`<section><h2>Penalties</h2><p class="legal">The most a court or regulator can order. Real penalties are often lower.</p>${lawTable(g.penalties, ['What went wrong', 'what'], ['The most it can cost', 'max'])}</section>`}${g.deadlines?.length > 0 && html`<section><h2>Deadlines</h2>${lawTable(g.deadlines, ['What has to be done', 'what'], ['By when', 'when'])}</section>`}</div>`,
    changes: html`<div class="chg">${ahead.length > 0 && html`<h2>Coming up</h2><ol class="time">${ahead.map(change)}</ol>`}${past.length > 0 && html`<h2>Already changed</h2><ol class="time">${past.map(change)}</ol>`}</div>`,
    words: html`<div class="gloss"><div class="find slim">${ic('search', 18)}<input type="search" id="w-f" placeholder="Filter these words" aria-label="Filter these words"></div><dl>${[...words].sort((a, b) => a.term.localeCompare(b.term)).map((w) => html`<div><dt>${w.term}</dt><dd>${w.meaning}${cites(w.cites)}</dd></div>`)}</dl><p class="legal">Looking for another word? The <a href="#/words">dictionary</a> has every term the federal law defines.</p></div>`,
    law: html`<div class="tl"><div class="q-top"><div class="find slim">${ic('filter', 18)}<input type="search" id="l-f" placeholder="Filter these laws" aria-label="Filter these laws"></div></div><div id="l-l">${skeleton(8)}</div></div>`,
  };
  const body = html`<div class="lawbar t-bar"><div class="tabs" role="tablist" aria-label="${T.title}">${tabs.map(([k, t, n]) => html`<button type="button" role="tab" data-tab="${k}" aria-selected="${k === tab ? 'true' : 'false'}">${t}${n > 0 && html`<span class="n">${num(n)}</span>`}</button>`)}</div></div>
    ${tabs.map(([k]) => html`<div class="t-p" data-panel="${k}" role="tabpanel" ${raw(k === tab ? '' : 'hidden')}>${panels[k]}</div>`)}`;

  let show = null;
  return {
    title: T.title, top, body, cls: 'p-topic',
    change: async (r, how) => { if (r.name !== topic || !show) return false; await show(wanted(r), r.parts[1], how); return true; },
    mount({ top: head, page, signal }) {
      const loaded = {};
      const loadQuestions = async () => {
        const r = await get('questions', { topic, per: 500 }, { fresh: true }), groups = r.groups || [], items = r.items || [];
        set($('#q-g', page), groups.length > 1 && html`<button type="button" class="chip" data-g="" aria-pressed="true">All <span class="n">${items.length}</span></button>${groups.map((x) => html`<button type="button" class="chip" data-g="${x.group}" aria-pressed="false">${x.group} <span class="n">${x.n}</span></button>`)}`);
        const names = groups.length ? groups.map((x) => x.group) : [...new Set(items.map((x) => x.group))];
        set($('#q-l', page), html`${names.map((n) => html`<section class="qg" data-qg="${n}"><h2>${n}</h2>${items.filter((x) => x.group === n).map((x) => questionCard(x))}</section>`)}<div class="empty" id="q-none" hidden><h2>No question matches</h2><p>Try a different word, or search all of the law.</p><a class="btn" id="q-all" href="#/search">Search all of the law</a></div>`);
      };
      const loadLaw = async () => {
        const r = await get('docs', { topic, per: 500, sort: 'title' }), by = new Map();
        for (const d of r.items) { const k = d.tier === 'core' ? d.group || 'Main laws' : 'Also useful'; if (!by.has(k)) by.set(k, []); by.get(k).push(d); }
        const also = by.get('Also useful'); by.delete('Also useful'); if (also) by.set('Also useful', also);
        set($('#l-l', page), html`${[...by].map(([k, v]) => html`<section class="lg"><h2>${k} <span class="n">${v.length}</span></h2><ul class="rows">${v.map((d) => lawRow(d, { why: true }))}</ul></section>`)}<p class="legal" id="l-none" hidden>No law in this section matches.</p>`);
      };
      const once = (k, fn) => (loaded[k] ||= fn().catch((e) => { loaded[k] = null; oops(e); }));

      const goChapter = (id, smooth = true) => { const el = $('#ch-' + CSS.escape(id), page); if (!el) return; if (id !== 'who') el.classList.add('open'); el.scrollIntoView({ behavior: smooth && !calm() ? 'smooth' : 'instant' }); };
      show = async (next, item, how = {}) => {
        if (next !== tab) {
          tab = next;
          $$('.t-p', page).forEach((p) => { p.hidden = p.dataset.panel !== tab; });
          $$('.tabs button', page).forEach((b) => { const on = b.dataset.tab === tab; b.setAttribute('aria-selected', on); if (on) b.scrollIntoView({ block: 'nearest', inline: 'center' }); });
          const p = $(`[data-panel="${tab}"]`, page); if (!calm()) p.animate([{ opacity: 0, transform: 'translateY(12px)' }, { opacity: 1, transform: 'none' }], { duration: 420, easing: 'cubic-bezier(.22,1,.36,1)' });
          const y = $('.lawbar', page).getBoundingClientRect().top + scrollY; if (scrollY > y) scrollTo(0, y);
        }
        if (tab === 'questions') await once('q', loadQuestions);
        if (tab === 'law') await once('l', loadLaw);
        if (tab === 'funding') { await once('f', async () => { loaded.fund = await funding($('#fund', page), signal); }); loaded.fund?.(item); }
        if (how.back && how.top !== undefined) return scrollTo(0, how.top);
        if (!item) return;
        if (tab === 'rundown') goChapter(item, !how.first);
        if (tab === 'questions') { const q = $('#q-' + CSS.escape(item), page); if (q) { q.classList.add('open'); $('.fold', q).classList.add('open'); $('.qa-q', q).setAttribute('aria-expanded', 'true'); q.scrollIntoView({ block: 'center', behavior: how.first || calm() ? 'instant' : 'smooth' }); q.classList.add('flash'); } }
        if (tab === 'checklists') $('#ck-' + CSS.escape(item), page)?.scrollIntoView({ behavior: 'smooth' });
      };
      show(tab, route.parts[1], { first: true });

      $('#t-find', head).addEventListener('submit', (e) => { e.preventDefault(); const q = $('input', e.target).value.trim(); if (q) location.hash = url.search(q, { topic }); }, { signal });
      page.addEventListener('click', (e) => {
        const t = e.target.closest('.tabs [data-tab]'); if (t) { quietly(url.topic(topic, t.dataset.tab === 'rundown' ? '' : t.dataset.tab)); return show(t.dataset.tab); }
        if (e.target.closest('#brief')) { brief = !brief; $('.run', page).classList.toggle('brief', brief); $$('.ch.open', page).forEach((c) => c.classList.remove('open')); $('#brief', page).setAttribute('aria-pressed', brief); saveSetting('rundown.brief', brief).catch(oops); return; }
        if (e.target.closest('[data-open]')) return e.target.closest('.ch').classList.toggle('open');
        const ch = e.target.closest('[data-ch]'); if (ch && !e.ctrlKey && !e.metaKey) { e.preventDefault(); quietly(ch.getAttribute('href')); return goChapter(ch.dataset.ch); }
        const c = e.target.closest('[data-g]'); if (c) { $$('[data-g]', page).forEach((x) => x.setAttribute('aria-pressed', x === c)); return filterQ(); }
        const card = e.target.closest('[data-list]');
        if (card) {
          const l = lists.find((x) => x.id === card.dataset.list), key = lineKey(l), again = () => card.replaceWith(make(listCard(l)));
          if (e.target.closest('[data-clear]')) { const was = setting('check.' + key, []); saveSetting('check.' + key, []).catch(oops); again(); return toast('Ticks cleared.', { undo: () => { saveSetting('check.' + key, was).catch(oops); $(`[data-list="${l.id}"]`, page).replaceWith(make(listCard(l))); } }); }
          const drop = e.target.closest('[data-drop]'); if (drop) { saveSetting('checkx.' + key, setting('checkx.' + key, []).filter((x) => x !== drop.dataset.drop)).catch(oops); return again(); }
          if (e.target.closest('[data-print]')) { $$('.check', page).forEach((x) => x.classList.toggle('noprint', x !== card)); print(); $$('.check', page).forEach((x) => x.classList.remove('noprint')); }
        }
      }, { signal });
      page.addEventListener('change', (e) => {
        const k = e.target.dataset.k; if (!k) return; const card = e.target.closest('[data-list]'), l = lists.find((x) => x.id === card.dataset.list), key = 'check.' + lineKey(l), done = setting(key, []);
        const next = e.target.checked ? [...done, k] : done.filter((x) => x !== k); saveSetting(key, next).catch((err) => { oops(err); card.replaceWith(make(listCard(l))); });
        e.target.closest('li').classList.toggle('done', e.target.checked);
        const all = $$('[data-k]', card), n = all.filter((x) => x.checked).length; set($('.prog', card), html`<b>${n} of ${all.length}</b> done`); $('.meter i', card).style.transform = `scaleX(${n / all.length})`;
        const wipe = $('[data-clear]', card); if (n > 0 && !wipe) $('[data-print]', card).before(make(CLEAR)); if (!n) wipe?.remove();
        if (n === all.length) toast(`${l.title}: all done.`);
      }, { signal });
      page.addEventListener('submit', (e) => {
        if (!e.target.classList.contains('addl')) return; e.preventDefault();
        const v = e.target.line.value.trim(), card = e.target.closest('[data-list]'), l = lists.find((x) => x.id === card.dataset.list), key = 'checkx.' + lineKey(l); if (!v) return;
        saveSetting(key, [...new Set([...setting(key, []), v])]).catch(oops); const next = make(listCard(l)); card.replaceWith(next); $('[name=line]', next).focus();
      }, { signal });

      document.addEventListener('elsewhere', () => $$('[data-list]', page).forEach((c) => { if (!c.contains(document.activeElement) || document.activeElement.type === 'checkbox') c.replaceWith(make(listCard(lists.find((x) => x.id === c.dataset.list)))); }), { signal });
      const filterQ = () => {
        const w = fold($('#q-f', page).value.trim()).split(/\s+/).filter(Boolean), g1 = $('[data-g][aria-pressed="true"]', page)?.dataset.g || ''; let n = 0;
        $$('.qg', page).forEach((s) => { let k = 0; $$('.qa', s).forEach((q) => { const t = (q._t ||= fold(q.textContent)), ok = w.every((x) => t.includes(x)); q.hidden = !ok; k += ok; }); const ok = (!g1 || s.dataset.qg === g1) && k > 0; s.hidden = !ok; if (ok) n += k; });
        const none = $('#q-none', page); if (none) { none.hidden = n > 0; $('#q-all', page).href = url.search($('#q-f', page).value.trim()); }
      };
      $('#q-f', page)?.addEventListener('input', debounce(filterQ, 90), { signal });
      const simple = (inp, rows, group, none) => $(inp, page)?.addEventListener('input', debounce((e) => { const w = fold(e.target.value.trim()); let n = 0; $$(rows, page).forEach((r) => { const ok = !w || fold(r.textContent).includes(w); r.hidden = !ok; n += ok; }); if (group) $$(group, page).forEach((s) => { s.hidden = !$$(rows.split(' ').at(-1), s).some((r) => !r.hidden); }); if (none) $(none, page).hidden = n > 0; }, 90), { signal });
      simple('#w-f', '.gloss dl > div'); simple('#l-f', '#l-l .row', '.lg', '#l-none');
      document.addEventListener('note', (e) => { const el = $(`.ch[data-target="${CSS.escape(e.detail.target)}"], .qa[data-target="${CSS.escape(e.detail.target)}"] .qa-b`, page), n = noteFor(e.detail.target); if (el && n) { const box = make(noteBox(n)), acts = $('.qa-acts', el); if (acts) acts.before(box); else el.append(box); } }, { signal });
      document.addEventListener('mine', () => { if (loaded.q && tab === 'questions') { const open = $$('.qa.open', page).map((q) => q.id); loadQuestions().then(() => { open.forEach((i) => { const q = document.getElementById(i); if (q) { q.classList.add('open'); $('.fold', q).classList.add('open'); $('.qa-q', q).setAttribute('aria-expanded', 'true'); } }); filterQ(); }).catch(oops); } }, { signal });

      // Mark the chapter being read
      const marks = new Map($$('[data-ch]', page).map((a) => [a.dataset.ch, a]));
      const seen = new IntersectionObserver((es) => es.forEach((e) => { if (e.isIntersecting) { marks.forEach((a) => a.classList.remove('now')); marks.get(e.target.id.slice(3))?.classList.add('now'); } }), { rootMargin: '-90px 0px -72% 0px' });
      $$('.ch', page).forEach((c) => seen.observe(c)); signal.addEventListener('abort', () => seen.disconnect());
      addEventListener('scroll', () => $('.lawbar', page)?.classList.toggle('stuck', scrollY > 220), { signal, passive: true });
    },
  };
}
export { empty, plural, md };
