// The engine of the phone version, off the main thread. It runs the app's own
// program (engine.wasm) and SQLite, and reads the library in small pieces, so a
// phone downloads only what it looks at.
import { t as sqlite3InitModule } from './sqlite3.mjs';
import { inflateSync } from './fflate.mjs';
import './wasm_exec.js';

const base = new URL('../', import.meta.url), enc = new TextEncoder(), dec = new TextDecoder();
const piece = (n) => new URL(`data/${String(n).padStart(4, '0')}.txt`, base);
let info, have = new Map(); // piece number -> its bytes
const KEEP = 96;            // pieces held in memory: 96 MB

const unpack = (t) => inflateSync(Uint8Array.fromBase64 ? Uint8Array.fromBase64(t) : Uint8Array.from(atob(t), (c) => c.charCodeAt(0)));
function hold(n, packed) {
  const b = unpack(packed);
  have.set(n, b); if (have.size > KEEP) for (const k of have.keys()) { if (k !== n) { have.delete(k); break; } }
  return b;
}
function need(n) {
  let b = have.get(n); if (b) { have.delete(n); have.set(n, b); return b; }
  for (let tries = 0; ; tries++) {
    try {
      const x = new XMLHttpRequest(); x.open('GET', piece(n), false); x.send();
      if (x.status >= 200 && x.status < 300 && x.responseText) { self.lawbotFetched = (self.lawbotFetched || 0) + 1; return hold(n, x.responseText); }
    } catch { /* offline: try again below */ }
    if (tries === 2) throw new Error('offline');
  }
}
// The pieces needed at every start are kept on the device, under the date of this library.
let shelf = null;
async function kept(url) {
  const old = await shelf?.match(url); if (old) return old;
  const r = await fetch(url); if (r.ok) shelf?.put(url, r.clone()).catch(() => {}); return r;
}
async function openShelf() {
  try { const name = 'lawbot-' + info.id; shelf = await caches.open(name); for (const k of await caches.keys()) if (k.startsWith('lawbot-') && k !== name) caches.delete(k); } catch { /* the browser keeps nothing */ }
}
async function fetchAll(list, tick) {
  let i = 0, done = 0;
  await Promise.all(Array.from({ length: 8 }, async () => {
    while (i < list.length) {
      const n = list[i++];
      for (let t = 0; ; t++) { try { const r = await kept(piece(n)); if (!r.ok) throw new Error('status ' + r.status); hold(n, await r.text()); break; } catch (e) { if (t === 2) throw e; await new Promise((k) => setTimeout(k, 600)); } }
      tick(++done / list.length);
    }
  }));
}

/* ---------- SQLite ---------- */

function connect(sqlite3) {
  const { capi: c, wasm: w } = sqlite3, dbs = {}, open = new Map(); let ids = 0, lost = false;
  // The library as a read-only file made of pieces.
  const vfs = new c.sqlite3_vfs(), io = new c.sqlite3_io_methods(), usual = new c.sqlite3_vfs(c.sqlite3_vfs_find(null));
  vfs.$iVersion = 1; vfs.$szOsFile = c.sqlite3_file.structInfo.sizeof; vfs.$mxPathname = 128;
  vfs.$xRandomness = usual.$xRandomness; vfs.$xSleep = usual.$xSleep; vfs.$zName = w.allocCString('pieces');
  sqlite3.vfs.installVfs({
    io: { struct: io, methods: {
      xClose: () => 0, xWrite: () => c.SQLITE_READONLY, xTruncate: () => c.SQLITE_READONLY, xSync: () => 0, xLock: () => 0, xUnlock: () => 0,
      xCheckReservedLock: (f, out) => { w.poke32(out, 0); return 0; }, xFileControl: () => c.SQLITE_NOTFOUND, xSectorSize: () => 4096,
      xDeviceCharacteristics: () => c.SQLITE_IOCAP_IMMUTABLE, xFileSize: (f, out) => { w.poke64(out, BigInt(info.size)); return 0; },
      xRead: (f, to, n, at) => {
        try {
          for (let off = Number(at), end = off + n, p = to; off < end;) {
            const k = Math.floor(off / info.piece), b = need(k), s = off - k * info.piece, part = b.subarray(s, s + end - off);
            if (!part.length) { w.heap8u().fill(0, Number(p), Number(to) + n); return c.SQLITE_IOERR_SHORT_READ; }
            w.heap8u().set(part, Number(p)); off += part.length; p += part.length;
          }
          return 0;
        } catch { lost = true; return c.SQLITE_IOERR_READ; }
      } } },
    vfs: { struct: vfs, methods: {
      xOpen: (v, name, f, flags, out) => { const s = new c.sqlite3_file(f); s.$pMethods = io.pointer; s.dispose(); if (out) w.poke32(out, c.SQLITE_OPEN_READONLY); return 0; },
      xDelete: () => 0, xAccess: (v, name, flags, out) => { w.poke32(out, 0); return 0; },
      xFullPathname: (v, name, n, out) => (w.cstrncpy(out, name, n) < n ? 0 : c.SQLITE_CANTOPEN), xGetLastError: () => 0,
      xCurrentTime: (v, out) => { w.poke(out, 2440587.5 + Date.now() / 864e5, 'double'); return 0; } } },
  });
  const fault = (db, code) => { const offline = lost; lost = false; return { code: code || 1, message: offline ? 'offline' : db ? c.sqlite3_errmsg(db) : 'could not open' }; };
  function prepare(name, sql, args) {
    const db = dbs[name], at = w.scopedAllocPush();
    try {
      const out = w.scopedAllocPtr(), rc = c.sqlite3_prepare_v2(db, sql, -1, out, null); if (rc) return fault(db, rc);
      const st = w.peekPtr(out);
      if (args) {
        const v = new DataView(args.buffer, args.byteOffset, args.byteLength);
        for (let p = 0, i = 1; p < args.length; i++) {
          const t = args[p++]; let rc2;
          if (t === 0) rc2 = c.sqlite3_bind_null(st, i);
          else if (t === 1) { rc2 = c.sqlite3_bind_int64(st, i, v.getBigInt64(p, true)); p += 8; }
          else if (t === 2) { rc2 = c.sqlite3_bind_double(st, i, v.getFloat64(p, true)); p += 8; }
          else { const n = v.getUint32(p, true), b = args.slice(p + 4, p + 4 + n); p += 4 + n; rc2 = t === 3 ? c.sqlite3_bind_text(st, i, dec.decode(b), -1, c.SQLITE_TRANSIENT) : c.sqlite3_bind_blob(st, i, b, n, c.SQLITE_TRANSIENT); }
          if (rc2) { const e = fault(db, rc2); c.sqlite3_finalize(st); return e; }
        }
      }
      return st;
    } finally { w.scopedAllocPop(at); }
  }
  const x = w.exports; let buf = new Uint8Array(1 << 18), view = new DataView(buf.buffer);
  const room = (n, more) => { if (n + more <= buf.length) return; const b = new Uint8Array(Math.max(buf.length * 2, n + more)); b.set(buf); buf = b; view = new DataView(b.buffer); };
  self.lawbotSQL = {
    open(name) {
      if (dbs[name]) return true;
      const at = w.scopedAllocPush();
      try {
        const out = w.scopedAllocPtr(), rc = name === 'law' ? c.sqlite3_open_v2('law.db', out, c.SQLITE_OPEN_READONLY, 'pieces') : c.sqlite3_open_v2(':memory:', out, c.SQLITE_OPEN_READWRITE | c.SQLITE_OPEN_CREATE, null);
        const db = w.peekPtr(out); if (rc) return fault(db, rc);
        c.sqlite3_exec(db, name === 'law' ? 'PRAGMA cache_size=-24000; PRAGMA temp_store=2; PRAGMA query_only=1' : 'PRAGMA foreign_keys=1', 0, 0, 0); dbs[name] = db; return true;
      } finally { w.scopedAllocPop(at); }
    },
    exec(name, sql, args) {
      const db = dbs[name];
      if (!args) { const rc = c.sqlite3_exec(db, sql, 0, 0, 0); if (rc) return fault(db, rc); }
      else { const st = prepare(name, sql, args); if (typeof st === 'object') return st; let rc; do rc = c.sqlite3_step(st); while (rc === c.SQLITE_ROW); const e = rc !== c.SQLITE_DONE && fault(db, rc); c.sqlite3_finalize(st); if (e) return e; }
      return [Number(c.sqlite3_last_insert_rowid(db)), c.sqlite3_changes(db)];
    },
    query(name, sql, args) {
      const st = prepare(name, sql, args); if (typeof st === 'object') return st;
      const cols = c.sqlite3_column_count(st), names = []; for (let i = 0; i < cols; i++) names.push(c.sqlite3_column_name(st, i));
      open.set(++ids, { st, db: dbs[name], cols, turn: 0 }); return [ids, names];
    },
    // Many rows at a time, but few at first: often only the first is wanted.
    step(id) {
      const q = open.get(id), { st, cols } = q, most = [1, 16, 128][q.turn++] || 4096; let n = 0, end = false;
      for (let r = 0; r < most && n < 1 << 17; r++) {
        const rc = x.sqlite3_step(st);
        if (rc === c.SQLITE_DONE) { end = true; break; }
        if (rc !== c.SQLITE_ROW) { const e = fault(q.db, rc); this.close(id); return e; }
        for (let i = 0; i < cols; i++) {
          room(n, 9);
          switch (x.sqlite3_column_type(st, i)) {
            case 1: buf[n++] = 1; view.setBigInt64(n, x.sqlite3_column_int64(st, i), true); n += 8; break;
            case 2: buf[n++] = 2; view.setFloat64(n, x.sqlite3_column_double(st, i), true); n += 8; break;
            case 5: buf[n++] = 0; break;
            default: { const text = x.sqlite3_column_type(st, i) === 3, p = text ? x.sqlite3_column_text(st, i) : x.sqlite3_column_blob(st, i), len = x.sqlite3_column_bytes(st, i); room(n, 5 + len); buf[n++] = text ? 3 : 4; view.setUint32(n, len, true); n += 4; buf.set(w.heap8u().subarray(p, p + len), n); n += len; }
          }
        }
      }
      if (end) this.close(id);
      return [buf.subarray(0, n), end];
    },
    close(id) { const q = open.get(id); if (q) { open.delete(id); c.sqlite3_finalize(q.st); } },
  };
}

/* ---------- The program ---------- */

// It expects a disk. It is told that every file is there; the two it uses are the databases above.
const stat = { dev: 0, ino: 0, mode: 0o100644, nlink: 1, uid: 0, gid: 0, rdev: 0, size: 1, blksize: 4096, blocks: 1, atimeMs: 0, mtimeMs: 0, ctimeMs: 0, isDirectory: () => false };
const folder = { ...stat, mode: 0o40755, isDirectory: () => true };
const isFile = (p) => /\.\w+$/.test(p), last = (a) => a[a.length - 1];
for (const k of ['stat', 'lstat']) globalThis.fs[k] = (p, cb) => cb(null, isFile(p) ? stat : folder);
for (const k of ['mkdir', 'rename', 'unlink', 'chmod']) globalThis.fs[k] = (...a) => last(a)(null);
globalThis.fs.readdir = (p, cb) => cb(null, []);

const queue = [], gone = new Set(); let busy = false;
async function work() {
  if (busy) return; busy = true;
  while (queue.length) {
    const m = queue.shift();
    if (!gone.delete(m.id)) {
      const [status, text] = await new Promise((k) => self.lawbotAnswer(m.method, m.path, m.body ?? null, (...a) => k(a)));
      postMessage({ id: m.id, status, text });
      if (m.save && status < 300) await new Promise((k) => self.lawbotAnswer('GET', 'backup', null, (s, t) => { if (s === 200) postMessage({ backup: t }); k(); }));
    }
    await new Promise((k) => setTimeout(k)); // let newer messages in, such as "never mind that one"
  }
  busy = false;
}
onmessage = async ({ data: m }) => {
  if (m.drop) { if (queue.some((q) => q.id === m.drop)) gone.add(m.drop); return; }
  if (m.id) { queue.push(m); return work(); }
  try {
    const say = (pct, step) => postMessage({ pct, step });
    say(0.02, 'Getting the library ready');
    const r = await fetch(new URL('data/info.json', base)); if (!r.ok) throw new Error('status ' + r.status);
    info = await r.json(); await openShelf();
    const go = new globalThis.Go(), code = kept(new URL('data/engine.txt', base)).then((q) => { if (!q.ok) throw new Error('status ' + q.status); return q.text(); });
    const lib = kept(new URL('js/sqlite3.wasm', base)).then((q) => q.arrayBuffer());
    const [sqlite3, prog] = await Promise.all([
      lib.then((b) => sqlite3InitModule({ wasmBinary: new Uint8Array(b), print() {}, printErr() {} })),
      code.then((b) => WebAssembly.instantiate(unpack(b), go.importObject)),
      fetchAll(info.first, (p) => say(0.05 + p * 0.75, 'Getting the library ready')),
    ]);
    connect(sqlite3); say(0.85, 'Opening the law');
    await new Promise((ok, no) => { self.lawbotReady = (e) => (e ? no(new Error(e)) : ok()); go.run(prog.instance); });
    if (m.backup) await new Promise((k) => self.lawbotAnswer('POST', 'restore', m.backup, k));
    postMessage({ ready: true });
  } catch (e) { postMessage({ failed: String(e?.message || e) }); }
};
