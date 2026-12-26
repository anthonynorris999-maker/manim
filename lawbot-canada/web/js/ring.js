// The rotunda: every Act of Parliament in force, shelved A to Z around a round library.
// Each spine is one Act. Length is its size, colour is its section. Point at it to read the title.
import { calm, clamp } from './lib.js';

const TAU = Math.PI * 2;
const COLOUR = { '': '#cfe3db', automotive: '#ff97a8', insurance: '#93c4ff', business: '#f3cf66' };
const ease = (t) => 1 - (1 - t) ** 4;

export function ring(canvas, shelf, { onPick, onOpen, signal }) {
  const g = canvas.getContext('2d'), n = shelf.length;
  const max = Math.log(Math.max(...shelf.map((s) => s.words), 1000)), min = Math.log(300);
  const size = shelf.map((s) => clamp((Math.log(Math.max(s.words, 300)) - min) / (max - min), 0, 1) ** 1.7);
  const glow = new Float32Array(n), want = new Float32Array(n);
  const letters = []; let last = '';
  shelf.forEach((s, i) => { const c = (s.title.normalize('NFD').match(/[A-Za-z]/) || ['#'])[0].toUpperCase(); if (c !== last) { letters.push({ c, i }); last = c; } });

  let w = 0, dpr = 1, born = 0, hot = 0, aim = null, mag = 0, magAim = 0, picked = -1, raf = 0, filtered = false, touched = false, timer = 0;
  const still = calm();
  if (still) born = -1e9;

  // Spread the spines around the one being pointed at, like leaning books apart with a finger.
  const angles = new Float32Array(n + 1);
  function lay() {
    const sig = 11, amp = 7 * mag; let sum = 0;
    const h = hot;
    for (let i = 0; i < n; i++) { let d = Math.abs(i - h); d = Math.min(d, n - d); angles[i] = sum; sum += 1 + amp * Math.exp(-(d * d) / (2 * sig * sig)); }
    angles[n] = sum;
    const hi = Math.floor(h), f = h - hi, at = angles[((hi % n) + n) % n] + f * (angles[((hi + 1) % n + n) % n] - angles[((hi % n) + n) % n] || 0);
    const k = TAU / sum, turn = (h / n) * TAU - at * k;
    for (let i = 0; i < n; i++) angles[i] = angles[i] * k + turn - Math.PI / 2;
    return k;
  }

  function draw(now) {
    raf = 0;
    if (!w) return;
    if (!born) born = now;
    const t = still ? 1 : clamp((now - born) / 1700, 0, 1);
    let moving = t < 1;
    if (aim !== null) { let d = aim - hot; d -= Math.round(d / n) * n; if (Math.abs(d) > .02) { hot += d * (touched ? .34 : .09); moving = true; } else hot = aim; }
    if (Math.abs(magAim - mag) > .004) { mag += (magAim - mag) * .13; moving = true; } else mag = magAim;
    for (let i = 0; i < n; i++) if (Math.abs(want[i] - glow[i]) > .01) { glow[i] += (want[i] - glow[i]) * .16; moving = true; } else glow[i] = want[i];

    const unit = lay(), c = w / 2, inner = w * .315, long = w * .165;
    g.setTransform(dpr, 0, 0, dpr, 0, 0); g.clearRect(0, 0, w, w);
    g.lineCap = 'butt';
    g.strokeStyle = 'rgba(207,227,219,.28)'; g.lineWidth = 1; g.beginPath(); g.arc(c, c, inner - 5, 0, TAU); g.stroke();

    const step = unit * inner;
    for (let i = 0; i < n; i++) {
      const p = clamp(t * 1.9 - (i / n) * .9, 0, 1); if (!p) continue;
      let d = Math.abs(i - hot); d = Math.min(d, n - d);
      const near = mag * Math.exp(-(d * d) / 72), on = i === picked && mag > .2;
      const len = (w * .012 + long * size[i] + w * .035 * near + w * .012 * glow[i]) * ease(p);
      const a = angles[i], x = Math.cos(a), y = Math.sin(a), topic = shelf[i].topic;
      const base = topic ? .95 : .5, dim = filtered ? .16 + .84 * glow[i] : 1;
      g.globalAlpha = on ? 1 : Math.min(1, (base + near * .4) * dim);
      g.strokeStyle = on ? '#ffffff' : COLOUR[topic] || COLOUR[''];
      g.lineWidth = Math.max(.8, Math.min(5, step * (.62 + mag * 6 * Math.exp(-(d * d) / 242) * .62)));
      g.beginPath(); g.moveTo(c + x * inner, c + y * inner); g.lineTo(c + x * (inner + len), c + y * (inner + len)); g.stroke();
    }
    g.globalAlpha = t; g.fillStyle = '#bcd3cb'; g.font = `600 ${Math.max(11, w * .0235)}px Atkinson, sans-serif`; g.textAlign = 'center'; g.textBaseline = 'middle';
    let prev = -9;
    for (let k = 0; k < letters.length; k++) {
      const a = angles[letters[k].i], end = k + 1 < letters.length ? angles[letters[k + 1].i] : angles[0] + TAU, mid = a + Math.min((end - a) / 2, .12), r = inner - w * .034;
      if ((mid - prev) * r < w * .034) continue; prev = mid;
      g.fillText(letters[k].c, c + Math.cos(mid) * r, c + Math.sin(mid) * r);
    }
    g.globalAlpha = 1;
    if (moving) kick();
  }
  const kick = () => { if (!raf) raf = requestAnimationFrame(draw); };

  const pick = (i, byHand) => { i = ((Math.round(i) % n) + n) % n; if (i !== picked) { picked = i; onPick(shelf[i], byHand); canvas.setAttribute('aria-valuenow', i + 1); canvas.setAttribute('aria-valuetext', shelf[i].title); } };
  const spot = (e) => {
    const r = canvas.getBoundingClientRect(), x = e.clientX - r.left - r.width / 2, y = e.clientY - r.top - r.height / 2, d = Math.hypot(x, y) / r.width;
    if (d < .26 || d > .56) return null;
    let a = Math.atan2(y, x), best = 0, gap = 9;
    for (let i = 0; i < n; i++) { const q = Math.abs(((a - angles[i] + Math.PI * 5) % TAU) - Math.PI); if (q < gap) { gap = q; best = i; } }
    return { best, raw: ((a + Math.PI / 2 + TAU) % TAU) / TAU * n };
  };
  const on = (type, fn) => canvas.addEventListener(type, fn, { signal });
  on('pointermove', (e) => {
    const s = spot(e); canvas.style.cursor = s ? 'pointer' : '';
    if (!s) { if (touched && e.pointerType === 'mouse') { magAim = .0; kick(); } return; }
    touched = true; stopTour(); magAim = 1; aim = s.raw; if (mag < .05) hot = aim; pick(s.best, true); kick();
  });
  on('pointerleave', () => { touched = false; magAim = 0; kick(); tour(6000); });
  on('click', (e) => { const s = spot(e); if (s && picked >= 0 && e.detail) onOpen(shelf[picked]); });
  on('keydown', (e) => {
    const by = { ArrowRight: 1, ArrowUp: 1, ArrowLeft: -1, ArrowDown: -1, PageDown: 25, PageUp: -25 }[e.key];
    if (by) { e.preventDefault(); stopTour(); touched = true; magAim = 1; aim = (((picked < 0 ? 0 : picked) + by) % n + n) % n; pick(aim, true); kick(); }
    if (e.key === 'Enter' && picked >= 0) { e.preventDefault(); onOpen(shelf[picked]); }
  });
  on('blur', () => { touched = false; magAim = 0; kick(); });

  // Left alone, the ring leafs through the shelves by itself.
  function stopTour() { clearTimeout(timer); timer = 0; }
  function tour(wait) {
    stopTour(); if (still || filtered) return;
    timer = setTimeout(() => {
      if (document.hidden || touched || filtered) return tour(4000);
      const i = Math.floor(Math.random() * n); magAim = .75; aim = i; pick(i, false); kick(); tour(5200);
    }, wait);
  }
  tour(2300);

  const fit = new ResizeObserver(() => { const s = canvas.clientWidth; if (!s) return; w = s; dpr = Math.min(devicePixelRatio || 1, 2); canvas.width = canvas.height = Math.round(s * dpr); kick(); });
  fit.observe(canvas);
  document.fonts?.ready.then(kick);
  signal.addEventListener('abort', () => { fit.disconnect(); stopTour(); cancelAnimationFrame(raf); });

  Object.entries({ role: 'slider', tabindex: 0, 'aria-label': 'Every federal Act in force, A to Z. Use the arrow keys to move and Enter to open.', 'aria-valuemin': 1, 'aria-valuemax': n, 'aria-valuenow': 1, 'aria-valuetext': shelf[0].title }).forEach(([k, v]) => canvas.setAttribute(k, v));

  return {
    /** Light up the Acts whose titles contain every word typed. Returns how many. */
    filter(q) {
      const words = q.toLowerCase().normalize('NFD').replace(/[\u0300-\u036f]/g, '').split(/\s+/).filter((x) => x.length > 1);
      filtered = words.length > 0; let hits = 0, first = -1;
      for (let i = 0; i < n; i++) { const s = shelf[i], hay = (s._f ||= s.title.toLowerCase().normalize('NFD').replace(/[\u0300-\u036f]/g, '')); const ok = filtered && words.every((x) => hay.includes(x)); want[i] = ok ? 1 : 0; if (ok) { hits++; if (first < 0) first = i; } }
      if (filtered) { stopTour(); touched = false; magAim = 0; } else tour(3000);
      kick(); return hits;
    },
  };
}
