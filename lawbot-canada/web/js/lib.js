// Small helpers used everywhere. No framework, no build step.

const map = { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' };
export const esc = (s) => String(s ?? '').replace(/[&<>"']/g, (c) => map[c]);

class Safe { constructor(s) { this.s = s; } toString() { return this.s; } }
/** Marks a string as already-safe HTML (our own markup or the importer's output). */
export const raw = (s) => new Safe(String(s ?? ''));
const put = (v) => (v == null || v === false || v === true) ? '' : v instanceof Safe ? v.s : Array.isArray(v) ? v.map(put).join('') : esc(v);
/** Tagged template that escapes every value unless it is raw() or html``. */
export const html = (parts, ...vals) => new Safe(parts.reduce((out, p, i) => out + put(vals[i - 1]) + p));

export const $ = (sel, root = document) => root.querySelector(sel);
export const $$ = (sel, root = document) => [...root.querySelectorAll(sel)];
export const set = (el, content) => { if (el) el.innerHTML = put(content); return el; };
export const make = (content) => { const t = document.createElement('template'); t.innerHTML = put(content).trim(); return t.content.firstElementChild; };

export const num = (n) => Number(n || 0).toLocaleString('en-CA');
export const compact = (n) => n >= 1e6 ? `${(n / 1e6).toFixed(1).replace(/\.0$/, '')} million` : num(n);
export const plural = (n, one, many = one + 's') => `${num(n)} ${n === 1 ? one : many}`;
export const debounce = (fn, ms = 160) => { let t; return (...a) => { clearTimeout(t); t = setTimeout(() => fn(...a), ms); }; };
export const clamp = (v, a, b) => Math.min(b, Math.max(a, v));
export const calm = () => document.documentElement.dataset.motion === 'off' || matchMedia('(prefers-reduced-motion: reduce)').matches;

const months = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December'];
/** ISO date to "July 1, 2026" without any time zone surprise. Partial dates stay partial. */
export function day(iso, short = false) {
  const m = /^(\d{4})(?:-(\d{2}))?(?:-(\d{2}))?/.exec(iso || '');
  if (!m) return '';
  const mon = m[2] ? (short ? months[m[2] - 1].slice(0, 3) : months[m[2] - 1]) : '';
  return m[3] ? `${mon} ${Number(m[3])}, ${m[1]}` : mon ? `${mon} ${m[1]}` : m[1];
}
export function ago(iso) {
  const t = Date.parse(iso); if (!t) return '';
  const s = (Date.now() - t) / 1000;
  if (s < 90) return 'just now';
  if (s < 3600) return `${Math.round(s / 60)} min ago`;
  if (s < 86400) return plural(Math.round(s / 3600), 'hour') + ' ago';
  if (s < 86400 * 14) return plural(Math.round(s / 86400), 'day') + ' ago';
  return day(new Date(t).toLocaleDateString('en-CA'));
}

export const TOPICS = {
  automotive: { title: 'Automotive', icon: 'car', line: 'Buying, selling, repairing, driving, importing and running vehicles' },
  insurance: { title: 'Insurance', icon: 'umbrella', line: 'Cover, claims, insurers, brokers and what happens when they say no' },
  business: { title: 'Business', icon: 'store', line: 'Starting, running, hiring, selling, borrowing and closing' },
};
export const KINDS = {
  act: { one: 'Act', many: 'Acts', icon: 'act' },
  reg: { one: 'Regulation', many: 'Regulations', icon: 'reg' },
  enacted: { one: 'Act as passed', many: 'Acts as passed', icon: 'passed' },
  bill: { one: 'Bill', many: 'Bills', icon: 'bill' },
  prov: { one: 'Provincial law', many: 'Provincial laws', icon: 'building' },
};
const STATUS = { in_force: 'In force', repealed: 'Repealed', not_in_force: 'Not in force', passed: 'Passed', law: 'Became law', active: 'Before Parliament', died: 'Did not pass', defeated: 'Defeated', withdrawn: 'Withdrawn' };
export const statusWord = (s) => STATUS[s] || s || '';
export const statusClass = (s) => (s === 'repealed' || s === 'defeated' || s === 'died' || s === 'withdrawn') ? 'stat-out' : (s === 'not_in_force' || s === 'active') ? 'stat-wait' : '';

/** How to name one piece of a law in an address. A schedule can hold its own "section 1" and every Part
    its own "Division 1", so only the numbered sections of the body go by number. The rest go by their anchor. */
export const secRef = (r) => (r.kind === 'section' && r.label && r.anchor === 's-' + r.label ? r.label : r.anchor || r.label || '');
/** The schedule a piece of text sits in, if any: "Schedule II". */
export function inSchedule(toc, r) {
  if (r.kind !== 'section' || !/^sch-/.test(r.anchor || '')) return '';
  const s = (toc || []).filter((t) => t.kind === 'schedule' && t.ord < r.ord && r.anchor.startsWith(t.anchor + '-')).at(-1);
  return s ? s.label || s.title || 'Schedule' : 'Schedule';
}

/** Links. Everything after # so the same files work from any server. */
export const url = {
  doc: (id, sec, hl) => `#/law/${encodeURIComponent(id)}${sec ? '/' + encodeURIComponent(sec) : ''}${hl ? '?hl=' + encodeURIComponent(hl) : ''}`,
  topic: (t, tab, item) => `#/${t}${tab ? '/' + tab : ''}${item ? '/' + encodeURIComponent(item) : ''}`,
  row: (id, r, hl) => url.doc(id, secRef(r), hl),
  search: (q, more = {}) => '#/search?' + new URLSearchParams({ q, ...more }),
  library: (o = {}) => { const p = new URLSearchParams(Object.entries(o).filter(([, v]) => v)); return '#/library' + (String(p) ? '?' + p : ''); },
};

/** The little bit of Markdown the research files use: paragraphs, lists, bold, italic, links. */
export function md(text) {
  const inline = (s) => esc(s)
    .replace(/\*\*(.+?)\*\*/g, '<b>$1</b>')
    .replace(/(^|[^*\w])\*([^*\s][^*]*?)\*(?![*\w])/g, '$1<i>$2</i>')
    .replace(/\[([^\]]+)\]\((https:\/\/[^\s)]+)\)/g, '<a href="$2" target="_blank" rel="noopener">$1</a>');
  const out = []; let list = null;
  const close = () => { if (list) { out.push(`<${list.t}>${list.i.map((x) => `<li>${inline(x)}</li>`).join('')}</${list.t}>`); list = null; } };
  let para = [];
  const flush = () => { if (para.length) { out.push(`<p>${inline(para.join(' '))}</p>`); para = []; } };
  for (const line of String(text || '').replace(/\r/g, '').split('\n')) {
    const b = /^\s*[-*•]\s+(.*)/.exec(line), n = /^\s*\d+[.)]\s+(.*)/.exec(line);
    if (b || n) { flush(); const t = b ? 'ul' : 'ol'; if (list && list.t !== t) close(); (list ||= { t, i: [] }).i.push((b || n)[1]); }
    else if (!line.trim()) { flush(); close(); }
    else if (list && /^\s{2,}/.test(line)) list.i[list.i.length - 1] += ' ' + line.trim();
    else { close(); para.push(line.trim()); }
  }
  flush(); close();
  return raw(out.join(''));
}

/** Copy text and say so. */
export async function copy(text) {
  try { await navigator.clipboard.writeText(text); return true; } catch {
    const t = document.createElement('textarea'); t.value = text; t.style.cssText = 'position:fixed;opacity:0'; document.body.append(t); t.select();
    const ok = document.execCommand('copy'); t.remove(); return ok;
  }
}
