// The dashboard.
import { phone } from '../host.js';
import { $, $$, html, raw, set, num, compact, plural, day, ago, debounce, TOPICS, KINDS, url } from '../lib.js';
import { get } from '../api.js';
import { ic, me, setting, suggest, targetUrl, topicTags } from '../ui.js';
import { ring } from '../ring.js';
import { columns, bars, wireCharts } from '../charts.js';
import { ART } from '../art.js';
import { app } from '../app.js';

const pick = (list, n) => { const a = [...list], out = []; while (a.length && out.length < n) out.push(a.splice(Math.floor(Math.random() * a.length), 1)[0]); return out; };

export default async function home() {
  const [d, ...sets] = await Promise.all([get('dashboard', null, { fresh: true }), ...Object.keys(TOPICS).map((topic) => get('questions', { topic, per: 60 }).catch(() => ({ items: [] })))]);
  const c = d.counts, acts = c.act || {}, regs = c.reg || {}, ask = sets.flatMap((s) => pick(s.items.filter((q) => q.q.length < 74), 2));
  const held = [[acts.in_force, 'Acts in force', url.library({ kind: 'act', status: 'in_force' })], [regs.in_force, 'regulations in force', url.library({ kind: 'reg', status: 'in_force' })],
    [c.enacted?.total, 'Acts as passed', url.library({ kind: 'enacted' })], [c.bill?.total, 'bills', url.library({ kind: 'bill' })]].filter(([n]) => n);
  const topic = Object.fromEntries((d.topics || []).map((t) => [t.topic, t]));
  const at = setting('reader.at', {}), seen = me.recent.slice(0, 4), changes = (d.recent || []).slice(0, 9), years = d.passedPerYear || [], decades = d.byDecade || [];

  const lists = (await Promise.all(Object.keys(TOPICS).map((t) => get('guide', { topic: t }).then((g) => (g.checklists || []).slice(0, 2).map((x) => ({ ...x, t }))).catch(() => [])))).flat();
  const ready = lists.length > 0 && html`<div class="h-line ready"><h2>Checklists to work through</h2></div><ul class="feed plain">${lists.slice(0, seen.length ? 6 : 3).map((x) => html`<li><a href="${url.topic(x.t)}/checklists"><i class="dot ${x.t}"></i><span><b>${x.title}</b><small>${plural((x.items || []).length, 'step')}</small></span></a></li>`)}</ul>`;

  const older = (acts.in_force || 0) - decades.reduce((n, x) => n + x.n, 0);

  return {
    top: html`<div class="hero"><div class="hero-l">
        <h1>What do you need to know?</h1>
        <p class="lead">Every federal law of Canada, ${phone ? 'in your pocket' : 'on this computer'}. Type a word, or open a section and look around.</p>
        <form class="find" role="search" id="ask">${ic('search', 22)}<input type="search" placeholder="Try “recall”, “lapsed policy” or “GST”" aria-label="Search every law, question and word"><button class="btn main">Search</button></form>
        ${ask.length > 0 && html`<ul class="tries enter">${ask.slice(0, 5).map((q, i) => html`<li style="--i:${i + 4}"><a href="${url.topic(q.topic, 'questions', q.id)}"><i class="dot ${q.topic}"></i>${q.q}</a></li>`)}</ul>`}
      </div>
      ${d.shelf?.length > 0 && html`<div class="ring"><canvas width="10" height="10"></canvas>
        <a class="ring-mid" href="${url.library({ kind: 'act' })}"><b>${num(d.shelf.length)}</b><span>federal Acts in force, A to Z. ${phone ? 'Touch' : 'Point at'} a line to read its name.</span></a></div>`}</div>`,
    body: html`
      <section class="doors" aria-label="Sections">${Object.entries(TOPICS).map(([k, t], i) => html`<a class="door ${k}" href="${url.topic(k)}" style="--i:${i}">${ART[k]}<span class="door-t"><b>${t.title}</b><span>${t.line}</span><small>${topic[k]?.questions ? html`${plural(topic[k].questions, 'answered question')}, ` : ''}${plural(topic[k]?.docs || 0, 'law')}</small></span></a>`)}</section>

      <section class="split">
        <div><div class="h-line"><h2>Recently changed</h2><a href="${url.library({ sort: 'amended' })}">See all</a></div>
          <ol class="feed">${changes.map((r) => html`<li><a href="${url.doc(r.doc.id)}"><time datetime="${r.date}">${day(r.date, true)}</time><span><b>${r.doc.title}</b><small>${r.by ? html`Changed by ${r.by.title}` : html`Changed by ${r.citation}`}</small></span></a></li>`)}</ol>
          ${!changes.length && html`<p class="legal">No recent changes are listed.</p>`}</div>
        <div><div class="h-line"><h2>${seen.length ? 'Pick up where you left off' : 'New to this?'}</h2>${seen.length > 0 && html`<a href="#/mine/recent">See all</a>`}</div>
          ${seen.length ? html`<ul class="feed plain">${seen.map((r) => html`<li><a href="${targetUrl(r.target + (at[r.target] && !r.target.includes('#') ? '#' + at[r.target] : ''))}">${ic(KINDS[r.target.split(':')[0]]?.icon || 'question', 20)}<span><b>${r.title}</b><small>${r.sub}${r.at ? html`, ${ago(r.at)}` : ''}</small></span></a></li>`)}</ul>${ready}`
          : html`<ol class="how"><li><b>Open a section</b><span>Automotive, Insurance and Business each have a full rundown with the exact law behind every line.</span></li><li><b>Press Summary</b><span>Any law gives you a plain-language version beside the official text.</span></li><li><b>Star it or file it</b><span>Keep what matters under My files, with your own notes. You can rewrite any summary.</span></li><li><b>Press Ctrl K</b><span>Jump to any law, question or word from anywhere.</span></li></ol>`}</div>
      </section>

      <section class="split wide-r">
        ${years.length > 0 && columns({ title: 'Acts passed each year', sub: `Acts of Parliament from ${years[0].year} to ${years.at(-1).year}, with the full text of each`, unit: 'Acts', items: years.map((y) => ({ label: y.year, value: y.n, href: url.library({ kind: 'enacted', from: y.year, to: y.year }) })) })}
        ${d.longest?.length > 0 && bars({ title: 'The longest Acts', sub: 'By number of words', cols: ['Act', 'Words'], items: d.longest.slice(0, 6).map((x) => ({ label: x.doc.title, value: x.words, show: num(x.words), href: url.doc(x.doc.id) })) })}
      </section>
      <section class="split wide-l">
        ${d.oldest?.length > 0 && html`<div><div class="h-line"><h2>Oldest still in force</h2></div><ol class="feed">${d.oldest.slice(0, 6).map((x) => html`<li><a href="${url.doc(x.doc.id)}"><time>${x.year}</time><span><b>${x.doc.title}</b><small>${x.doc.citation}</small></span></a></li>`)}</ol></div>`}
        ${decades.length > 0 && columns({ title: 'How old is the law we live under?', sub: `Acts still in force, by the decade they were first passed${older > 0 ? `. ${num(older)} more were rewritten in the 1985 revision and are older than that` : ''}`, unit: 'Acts', first: 'Decade', every: decades.length > 12 ? 3 : 1, items: decades.map((x) => ({ label: `${x.decade}s`, value: x.n, href: url.library({ kind: 'act', status: 'in_force', from: x.decade, to: Number(x.decade) + 9 }) })) })}
      </section>
      ${d.billsLatest?.length > 0 && html`<section><div class="h-line"><h2>Latest in Parliament</h2><a href="${url.library({ kind: 'bill', sort: 'newest' })}">See all bills</a></div>
        <ul class="billets">${d.billsLatest.slice(0, 6).map((b) => html`<li><a href="${url.doc(b.id)}"><b>${b.billNumber}</b><span>${b.title}</span><small>${b.statusNote}</small></a></li>`)}</ul></section>`}
      <footer class="foot"><p>${phone ? 'In this library' : 'On this computer'}: ${held.map(([n, t, h], i) => html`${i ? (i === held.length - 1 ? ' and ' : ', ') : ''}<a href="${h}">${compact(n)} ${t}</a>`)}.${app.status?.data?.lawsCurrentTo ? ` Federal law current to ${day(app.status.data.lawsCurrentTo)}.` : ''}</p>
        <p>This is legal information, not legal advice. The official versions are published by the Department of Justice.</p></footer>`,
    mount({ top, page, signal }) {
      wireCharts(page, signal);
      const form = $('#ask', top), input = $('input', form), mid = $('.ring-mid', top), rest = mid && mid.innerHTML;
      suggest(input);
      form.addEventListener('submit', (e) => { e.preventDefault(); const q = input.value.trim(); if (q) location.hash = url.search(q); else input.focus(); }, { signal });
      const canvas = $('.ring canvas', top); if (!canvas) return;
      const show = (s) => { mid.href = url.doc(s.id); mid.classList.remove('sw'); void mid.offsetWidth; mid.classList.add('sw'); set(mid, html`<b class="t">${s.title}</b><span>${s.year ? `${s.year === 1985 ? 'Passed in or before 1985' : `First passed ${s.year}`}, ` : ''}${num(s.words)} words</span>${topicTags(s.topic ? [s.topic] : [])}`); };
      const r = ring(canvas, d.shelf, { onPick: show, onOpen: (s) => { location.hash = url.doc(s.id); }, signal });
      input.addEventListener('input', debounce(() => {
        const q = input.value.trim(), n = r.filter(q);
        if (q.length > 1) { mid.href = url.search(q); set(mid, html`<b>${num(n)}</b><span>${n === 1 ? 'Act has' : 'Acts have'} “${q}” in the title. Press Enter to search the full text.</span>`); }
        else { mid.href = url.library({ kind: 'act' }); mid.innerHTML = rest; }
      }, 60), { signal });
    },
  };
}
export { raw, $$ };
