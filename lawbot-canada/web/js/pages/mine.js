// My files: folders, stars, notes, the person's own entries and what they opened lately.
import { phone } from '../host.js';
import { $, $$, html, raw, set, num, ago, TOPICS, KINDS, md, plural, calm } from '../lib.js';
import { get, put, post, del } from '../api.js';
import { ic, me, loadMe, targetUrl, toast, oops, ask, confirmBox, empty, SWATCH, popMenu } from '../ui.js';
import { quietly } from '../app.js';

const iconFor = (t) => t.startsWith('q:') ? 'question' : t.startsWith('g:') ? 'list' : t.includes('#') ? 'act' : KINDS[t.split(':')[0]]?.icon || 'act';
const TYPE = { question: 'Question', law: 'Law or rule', note: 'Note' };

export default async function mine(route) {
  await loadMe();
  const TABS = [['folders', 'Folders', () => me.folders.length], ['starred', 'Starred', () => me.stars.length], ['notes', 'Notes', () => me.notes.length], ['entries', 'My entries', () => me.entries.length], ['recent', 'Opened lately', () => 0]];
  let tab = TABS.some(([k]) => k === route.parts[0]) ? route.parts[0] : 'folders', folder = Number(route.parts[1]) || me.folders[0]?.id || 0, inside = null;

  const item = (s, x) => html`<li data-target="${s.target}"><a href="${targetUrl(s.target)}">${ic(iconFor(s.target))}<span><b>${s.title || s.target}</b><small>${[s.sub, s.at && ago(s.at)].filter(Boolean).join(', ')}</small></span></a>${x}</li>`;
  const drop = (what, label) => html`<button type="button" class="icb" data-out="${what}" aria-label="${label}" title="${label}">${ic('close', 18)}</button>`;
  const views = {
    folders: () => { const f = me.folders.find((x) => x.id === folder); return html`<div class="fo"><nav class="fo-l" aria-label="Folders">${me.folders.map((x) => html`<button type="button" class="fo-b" data-f="${x.id}" aria-pressed="${x.id === folder ? 'true' : 'false'}"><span class="sw" style="background:${x.color}"></span><span>${x.name}</span><span class="n">${num(x.n)}</span></button>`)}<button type="button" class="btn small" data-new>${ic('folderPlus', 18)}New folder</button></nav>
      <div class="fo-r">${f ? html`<header><h2>${f.name}</h2><div class="acts"><button type="button" class="btn small" data-rename>${ic('edit', 16)}Rename</button><button type="button" class="icb" data-colour aria-haspopup="menu" aria-label="Folder colour" title="Folder colour"><span class="sw" style="background:${f.color}"></span></button><button type="button" class="icb" data-remove aria-label="Delete the folder" title="Delete the folder">${ic('trash', 18)}</button></div></header>
        ${inside === null ? html`<div class="skel" style="height:54px"></div>` : inside.length ? html`<ul class="feed plain sv">${inside.map((s) => item(s, drop('folder', 'Take out of this folder')))}</ul>` : empty('folder', 'This folder is empty', 'Open any law, question or section and press the folder button to file it here.')}`
      : empty('folderPlus', 'Make your first folder', 'File laws, sections and answers together, the way you would in a cabinet. Try one for each car, contract or claim.', html`<button type="button" class="btn main" data-new>New folder</button>`)}</div></div>`; },
    starred: () => me.stars.length ? html`<ul class="feed plain sv">${me.stars.map((s) => item(s, drop('star', 'Remove the star')))}</ul>` : empty('star', 'Nothing starred yet', 'Press the star beside any law, section or answer to keep it here.'),
    notes: () => me.notes.length ? html`<ul class="nt">${me.notes.map((n) => html`<li data-target="${n.target}" data-title="${n.title}" data-sub="${n.sub}"><a href="${targetUrl(n.target)}"><b>${n.title}</b><small>${[n.sub, n.updated && ago(n.updated)].filter(Boolean).join(', ')}</small></a><p>${n.body}</p><button type="button" class="btn small quiet" data-act="note">${ic('edit', 16)}Edit</button></li>`)}</ul>` : empty('note', 'No notes yet', 'Press the note button beside any law or section to write one.'),
    entries: () => html`<div class="h-line"><p class="legal">Your own questions, rules and reminders. They show up in search and in the section you choose.</p><button type="button" class="btn main" data-act="entry-new">${ic('plus', 18)}Add an entry</button></div>
      ${me.entries.length ? html`<ul class="en">${me.entries.map((e) => html`<li><div class="me"><span class="kind">${TYPE[e.type] || 'Entry'}</span>${TOPICS[e.topic] && html`<span class="tag ${e.topic}">${TOPICS[e.topic].title}</span>`}<span>${ago(e.updated || e.created)}</span></div><h2>${e.title}</h2><div class="md">${md(e.body)}</div>${e.link && html`<div class="cites"><a class="cite web" href="${e.link}" target="_blank" rel="noopener">${ic('external', 15)}<span>${e.link.replace(/^https?:\/\//, '')}</span></a></div>`}<div class="acts"><button type="button" class="btn small quiet" data-act="entry-edit" data-id="${e.id}">${ic('edit', 16)}Edit</button><button type="button" class="btn small quiet bad" data-act="entry-del" data-id="${e.id}">${ic('trash', 16)}Delete</button></div></li>`)}</ul>` : empty('edit', 'Add something of your own', 'A rule you were told about, an answer from your insurer, a reminder. It becomes part of your copy of LawBot.')}`,
    recent: () => me.recent.length ? html`<ul class="feed plain sv">${me.recent.map((s) => item(s, ''))}</ul>` : empty('clock', 'Nothing opened yet', 'The laws you read will be listed here.'),
  };
  const bar = () => html`<div class="tabs" role="tablist" aria-label="My files">${TABS.map(([k, t, n]) => html`<button type="button" role="tab" data-tab="${k}" aria-selected="${k === tab ? 'true' : 'false'}">${t}${n() > 0 && html`<span class="n">${num(n())}</span>`}</button>`)}</div>`;

  return {
    title: 'My files', cls: 'p-mine',
    top: html`<h1>My files</h1><p class="lead">Everything you keep, write and change. ${phone ? 'It is kept in your private storage, and only you can see it.' : 'It stays on this computer and survives every update.'}</p>`,
    body: html`<div class="lawbar" id="m-bar">${bar()}</div><div id="m-out">${views[tab]()}</div>`,
    change: async (r) => { const t = TABS.some(([k]) => k === r.parts[0]) ? r.parts[0] : 'folders'; await open(t, Number(r.parts[1])); return true; },
    mount({ page, signal }) {
      const out = $('#m-out', page);
      const draw = (move) => { set($('#m-bar', page), bar()); set(out, views[tab]()); if (move && !calm()) out.animate([{ opacity: 0, transform: 'translateY(10px)' }, { opacity: 1, transform: 'none' }], { duration: 360, easing: 'cubic-bezier(.22,1,.36,1)' }); };
      const fill = async () => { if (tab !== 'folders' || !folder) return; const id = folder; try { const r = await get('folder', { id }, { fresh: true }); if (id === folder) { inside = r.items || []; draw(); } } catch (e) { inside = []; oops(e); draw(); } };
      open = async (t, f) => { const moved = t !== tab; tab = t; if (f && f !== folder) { folder = f; inside = null; } draw(moved); await fill(); };
      fill();
      page.addEventListener('click', async (e) => {
        const q = (s) => e.target.closest(s);
        try {
          if (q('[data-tab]')) { const t = q('[data-tab]').dataset.tab; quietly(`#/mine/${t}`); return open(t); }
          if (q('[data-f]')) { folder = Number(q('[data-f]').dataset.f); inside = null; quietly(`#/mine/folders/${folder}`); draw(); return fill(); }
          if (q('[data-new]') || q('[data-rename]')) {
            const f = q('[data-rename]') && me.folders.find((x) => x.id === folder);
            const r = await ask(html`<form><h2>${f ? 'Rename the folder' : 'New folder'}</h2><label class="f">Name<input class="in" name="name" required maxlength="60" value="${f?.name || ''}"></label><div class="end"><button type="button" class="btn" data-x>Cancel</button><button class="btn main">${f ? 'Rename' : 'Create'}</button></div></form>`);
            const name = r?.name.trim(); if (!name) return;
            if (f) { await put('folder', { id: f.id, name, color: f.color }); f.name = name; } else { const n = await post('folder', { name, color: SWATCH[me.folders.length % SWATCH.length] }); me.folders.push({ n: 0, ...n }); folder = n.id; inside = []; }
            return draw();
          }
          if (q('[data-colour]')) {
            const f = me.folders.find((x) => x.id === folder), m = popMenu(q('[data-colour]'), html`<h4>Folder colour</h4><div class="sws">${SWATCH.map((c, i) => html`<button type="button" data-s="${c}" style="background:${c}" aria-label="Colour ${i + 1}"></button>`)}</div>`);
            m.onclick = async (ev) => { const c = ev.target.dataset.s; if (!c) return; m.hidePopover(); try { await put('folder', { id: f.id, name: f.name, color: c }); f.color = c; draw(); } catch (err) { oops(err); } }; return;
          }
          if (q('[data-remove]')) {
            const f = me.folders.find((x) => x.id === folder), items = inside || [];
            if (items.length && !await confirmBox(`Delete “${f.name}”?`, `The folder and its list of ${plural(items.length, 'item')} will go. The laws themselves stay in the library.`, 'Delete the folder')) return;
            await del('folder', { id: f.id }); await loadMe(); folder = me.folders[0]?.id || 0; inside = null; draw(); fill();
            return toast(`${f.name} deleted.`, { undo: async () => { try { const n = await post('folder', { name: f.name, color: f.color }); for (const s of [...items].reverse()) await put('file', { folder: n.id, target: s.target, title: s.title, sub: s.sub }); await loadMe(); folder = n.id; inside = null; draw(); fill(); } catch (err) { oops(err); } } });
          }
          const o = q('[data-out]');
          if (o) {
            const target = o.closest('[data-target]').dataset.target;
            if (o.dataset.out === 'folder') { const s = inside.find((x) => x.target === target), f = folder; await del('file', { folder: f, target }); await loadMe(); fill(); return toast('Taken out of the folder.', { undo: async () => { await put('file', { folder: f, target, title: s.title, sub: s.sub }); await loadMe(); fill(); } }); }
            const s = me.stars.find((x) => x.target === target); await put('star', { ...s, on: false }); me.stars = me.stars.filter((x) => x !== s); draw();
            return toast('Star removed.', { undo: async () => { await put('star', { ...s, on: true }); me.stars.unshift(s); draw(); } });
          }
        } catch (err) { oops(err); }
      }, { signal });
      document.addEventListener('mine', () => { if (tab !== 'folders') draw(); }, { signal });
    },
  };
}
let open = async () => {};
export { raw, $$ };
