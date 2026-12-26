// The interface on a phone. Requests go to the engine in a worker instead of a server,
// and what you write is kept in your private storage as well as on the device.
export const phone = true;
export const place = 'this phone version';
document.documentElement.dataset.phone = '';

const LOCAL = 'lawbot-mine', waiting = new Map();
let ids = 0, opened, ready = new Promise((k) => { opened = k; }), failed = null;
const worker = new Worker(new URL('./engine.js', import.meta.url), { type: 'module' });

/* ---------- The loading screen ---------- */

const box = document.createElement('div'); box.className = 'boot'; box.setAttribute('role', 'status');
box.innerHTML = '<img src="img/icon.png" alt="" width="72" height="72"><h1>LawBot Canada</h1><p></p><div class="meter"><i></i></div><small></small>';
document.body.append(box);
const say = (text, pct, more = '') => { box.children[2].textContent = text; box.querySelector('i').style.transform = `scaleX(${pct})`; box.children[4].textContent = more; };
say('Getting the library ready', 0.01, 'The first time takes a little longer.');

worker.onmessage = ({ data: m }) => {
  if (m.id) { const w = waiting.get(m.id); waiting.delete(m.id); w?.(m); }
  else if (m.backup) { mine.json = m.backup; mine.dirty = true; keep(); later(); }
  else if (m.ready) { box.classList.add('gone'); setTimeout(() => box.remove(), 400); opened(); }
  else if (m.failed) stop(m.failed);
  else say(m.step, m.pct, 'The first time takes a little longer.');
};
worker.onerror = (e) => stop(e.message);
function stop(why) {
  if (failed) return; failed = why; console.error('LawBot could not start:', why);
  say(navigator.onLine === false ? 'You seem to be offline.' : 'LawBot could not start.', 0, navigator.onLine === false ? 'Connect to the internet and try again.' : 'Check your connection and try again. Your notes are safe.');
  const b = Object.assign(document.createElement('button'), { className: 'btn main', textContent: 'Try again' }); b.onclick = () => location.reload(); box.append(b);
}

export async function request(method, path, body, signal) {
  await ready; signal?.throwIfAborted();
  return new Promise((ok, no) => {
    const id = ++ids; waiting.set(id, (m) => ok({ status: m.status, data: m.text ? JSON.parse(m.text) : null }));
    signal?.addEventListener('abort', () => { if (waiting.delete(id)) { worker.postMessage({ drop: id }); no(signal.reason); } }, { once: true });
    worker.postMessage({ id, method, path, body: body ? JSON.stringify(body) : null, save: method !== 'GET' });
  });
}

/* ---------- What you wrote ---------- */

// json: everything, as a LawBot backup. rev: the stored version it comes from. dirty: changed since then.
const mine = { json: null, rev: '', dirty: false };
try { Object.assign(mine, JSON.parse(localStorage.getItem(LOCAL) || '{}')); } catch { /* storage is off */ }
const keep = () => { try { localStorage.setItem(LOCAL, JSON.stringify(mine)); } catch { /* full or off */ } };
let store = null, timer = 0, saving = null;
export const saved = { where: 'phone' }; // 'account' once the private storage answers

const PART = 60000; // characters; a stored document holds 256 KB
async function readStore() {
  const s = await store.doc('info').get(); if (!s.exists) return null;
  const { rev, slot, parts } = s.data(), all = await Promise.all(Array.from({ length: parts }, (_, i) => store.doc(slot + i).get()));
  if (all.some((p) => !p.exists || p.data().rev !== rev)) throw new Error('changed while reading');
  return { rev, slot, json: all.map((p) => p.data().text).join('') };
}
async function writeStore(json, slot) {
  const rev = Date.now().toString(36) + Math.random().toString(36).slice(2, 8), n = Math.max(1, Math.ceil(json.length / PART));
  // The new copy goes beside the old one, which stays whole until the last step.
  for (let i = 0; i < n; i++) await store.doc(slot + i).set({ rev, text: json.slice(i * PART, (i + 1) * PART) });
  await store.doc('info').set({ rev, slot, parts: n, at: new Date().toISOString() }); return rev;
}
/** Two devices both changed something: keep everything from both, and the newer of the same thing. */
function merge(a, b) {
  const x = JSON.parse(a), y = JSON.parse(b), when = (o) => o.updated || o.at || '';
  const both = (p, q, key) => { const m = new Map((p || []).map((o) => [key(o), o])); for (const o of q || []) { const k = key(o), old = m.get(k); if (!old || when(o) > when(old)) m.set(k, o); } return [...m.values()]; };
  const t = (o) => o.target, out = { ...x, ...y, stars: both(x.stars, y.stars, t), recent: both(x.recent, y.recent, t), notes: both(x.notes, y.notes, t),
    edits: both(x.edits, y.edits, (o) => o.target + ' ' + o.field), entries: both(x.entries, y.entries, (o) => o.type + ' ' + o.created), settings: { ...x.settings, ...y.settings } };
  const names = new Map(); for (const f of [...(x.folders || []), ...(y.folders || [])]) { const k = f.name.toLowerCase(), old = names.get(k); names.set(k, old ? { ...old, items: both(old.items, f.items, t) } : f); }
  out.folders = [...names.values()]; return JSON.stringify(out);
}
/** Brings the device and the private storage together. Answers true when the device's copy changed. */
async function sync() {
  const there = await readStore(); saved.where = 'account'; let changed = false;
  if (there && there.rev !== mine.rev) {
    if (mine.json && mine.dirty) mine.json = merge(there.json, mine.json); else mine.json = there.json;
    mine.rev = there.rev; changed = true;
  }
  if (mine.json && (mine.dirty || !there)) { const sent = mine.json; mine.rev = await writeStore(sent, there?.slot === 'a' ? 'b' : 'a'); if (mine.json === sent) mine.dirty = false; }
  keep(); return changed;
}
function later() { clearTimeout(timer); timer = setTimeout(flush, 1500); }
async function flush() {
  if (!store) return; if (saving) return later();
  try { saving = sync(); if (await saving) { await request0('restore', mine.json); document.dispatchEvent(new CustomEvent('synced')); } if (mine.dirty) later(); }
  catch (e) { saved.where = 'phone'; if (e?.code !== 'revoked') { clearTimeout(timer); timer = setTimeout(flush, 30000); } } finally { saving = null; }
}
const request0 = async (path, json) => { await ready; return new Promise((k) => { const id = ++ids; waiting.set(id, k); worker.postMessage({ id, method: 'POST', path, body: json }); }); };
document.addEventListener('visibilitychange', () => { if (store) { clearTimeout(timer); flush(); } });

const wait = (ms) => new Promise((k) => setTimeout(k, ms));
const connect = (async () => {
  if (!window.claude?.use) return;
  const [db, user] = await Promise.all([window.claude.use('db'), window.claude.use('user')]), id = await user?.id();
  if (db && id) store = db.collection('data/users/' + id);
})().catch(() => {});
// The storage gets six seconds to answer before the app opens without it. A late answer is taken in afterwards.
// Either way one sync runs at a time, and what it brings always reaches the engine.
let started = false;
saving = connect.then(async () => { if (store) return sync(); }).catch(() => {});
saving.then((changed) => { saving = null; if (!store) return; if (started && changed) request0('restore', mine.json).then(() => document.dispatchEvent(new CustomEvent('synced'))); if (mine.dirty || saved.where === 'phone') later(); });
Promise.race([saving, wait(6000)]).then(() => { started = true; worker.postMessage({ start: true, backup: mine.json }); });

/** Offers the backup file, where the page may. */
export async function saveFile(name) {
  const { status, data } = await request('GET', 'backup'); if (status !== 200) throw new Error('The backup could not be made.');
  const d = await window.claude?.use?.('downloads'); if (!d) throw new Error('This view cannot save files.');
  await d.save({ filename: name, data: JSON.stringify(data, null, 1) });
}
