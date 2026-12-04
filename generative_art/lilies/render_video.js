// Renders the lily bouquet from index.html into a vertical 1080x1920 MP4:
// the generator code scrolls by, the lilies paint themselves stroke by stroke,
// then the camera eases in on the finished bouquet.
//
// Usage: node render_video.js [out.mp4] [seed] [variety]
// Needs Playwright (Chromium) and ffmpeg with libx264.
const { chromium } = require('playwright');
const { spawn } = require('child_process');
const path = require('path');

const OUT = path.resolve(process.argv[2] || 'coded-lilies.mp4');
const SEED = +(process.argv[3] || 20261204);
const VARIETY = process.argv[4] || 'stargazer';
const FPS = 30, W = 1080, H = 1920;
const CODE_END = 3.0, PAINT_END = 13.0, TOTAL = 18.0;

const setup = ({ W, H, SEED, VARIETY }) => {
  const S = 1.5; // paint layer is supersampled, then drawn down for clean edges
  const out = Object.assign(document.createElement('canvas'), { width: W, height: H });
  const paint = Object.assign(document.createElement('canvas'), { width: W * S, height: H * S });
  const o = out.getContext('2d'), p = paint.getContext('2d');
  const sc = grow(SEED, VARIETY, { threads: true, q: 1 });
  const [x0, y0, x1, y1] = sc.box, cy = H * .47;
  const k = Math.min((W - 190) / (x1 - x0), (H - 560) / (y1 - y0)) * S;
  const ox = W * S / 2 - k * (x0 + x1) / 2, oy = cy * S + k * (y0 + y1) / 2;
  p.lineCap = 'round';

  // syntax-coloured lines of the real generator source
  const src = document.getElementById('gen').textContent.trim();
  const RE = /(\/\/[^\n]*)|\b(const|let|function|for|of|return|if|while|do|new|continue)\b|(\b\d*\.?\d+(?:e\d+)?\b)|([A-Za-z_]\w*)(?=\()/g;
  const lines = src.split('\n').map(line => {
    const toks = []; let last = 0;
    line.replace(RE, (m, c, kw, n, f, at) => {
      if (at > last) toks.push([line.slice(last, at), '#e4dae0']);
      toks.push([m, c ? '#8a7984' : kw ? '#ff6fa8' : n ? '#a6e07e' : '#8fb6ff']);
      last = at + m.length; return m;
    });
    if (last < line.length) toks.push([line.slice(last), '#e4dae0']);
    return toks;
  });
  const FS = 40, LH = 60;
  const drawCode = (t, alpha) => {
    if (alpha <= 0) return;
    o.save(); o.globalAlpha = alpha; o.font = `${FS}px "JetBrains Mono", ui-monospace, monospace`;
    o.textBaseline = 'alphabetic';
    const cw = o.measureText('M').width, scroll = 120 + t * 95, first = Math.max(0, Math.floor((scroll - LH) / LH));
    for (let i = first; i < lines.length && i * LH - scroll < H + LH; i++) {
      let x = 44; const y = 260 + i * LH - scroll;
      for (const [s, c] of lines[i]) { o.fillStyle = c; for (const ch of s) { if (ch !== ' ') o.fillText(ch, x, y); x += cw; } }
    }
    o.restore();
    const g = o.createLinearGradient(0, 0, 0, H);
    g.addColorStop(0, '#050305'); g.addColorStop(.12, 'rgba(5,3,5,0)');
    g.addColorStop(.85, 'rgba(5,3,5,0)'); g.addColorStop(1, '#050305');
    o.fillStyle = g; o.fillRect(0, 0, W, H);
  };

  let drawn = 0;
  const paintTo = n => {
    for (; drawn < Math.min(n, sc.N); drawn++) {
      const j = sc.order[drawn];
      p.strokeStyle = sc.COL[j]; p.lineWidth = Math.max(.75, sc.WD[j] * k);
      p.beginPath(); p.moveTo(ox + sc.X0[j] * k, oy - sc.Y0[j] * k);
      p.lineTo(ox + sc.X1[j] * k + .01, oy - sc.Y1[j] * k); p.stroke();
    }
  };
  window.__frame = ({ t, codeA, frac, zoom }) => {
    o.fillStyle = '#050305'; o.fillRect(0, 0, W, H);
    drawCode(t, codeA);
    paintTo(Math.round(frac * sc.N));
    o.imageSmoothingQuality = 'high';
    const w = W * zoom, h = H * zoom;
    o.drawImage(paint, 0, 0, W * S, H * S, W / 2 - w / 2, cy - cy * zoom, w, h);
    return out.toDataURL('image/jpeg', .93).slice(23);
  };
  return sc.N;
};

const ease = x => x <= 0 ? 0 : x >= 1 ? 1 : x < .5 ? 4 * x ** 3 : 1 - (-2 * x + 2) ** 3 / 2;
const sine = x => x <= 0 ? 0 : x >= 1 ? 1 : (1 - Math.cos(Math.PI * x)) / 2;

(async () => {
  const browser = await chromium.launch();
  const page = await browser.newPage({ viewport: { width: 400, height: 400 } });
  await page.goto('file://' + path.join(__dirname, 'index.html'));
  await page.evaluate(() => document.fonts.load('40px "JetBrains Mono"')).catch(() => {});
  const N = await page.evaluate(setup, { W, H, SEED, VARIETY });
  console.log(`seed ${SEED}, ${VARIETY}, ${N} strokes`);

  const ff = spawn('ffmpeg', ['-y', '-loglevel', 'error', '-f', 'image2pipe', '-framerate', String(FPS), '-c:v', 'mjpeg', '-i', '-',
    '-c:v', 'libx264', '-preset', 'slow', '-crf', '17', '-pix_fmt', 'yuv420p', '-movflags', '+faststart', OUT], { stdio: ['pipe', 'inherit', 'inherit'] });
  const frames = Math.round(TOTAL * FPS);
  for (let f = 0; f < frames; f++) {
    const t = f / FPS;
    const codeA = Math.min(1, t / .5) * (1 - sine((t - CODE_END + .4) / 1.8));
    const frac = sine((t - CODE_END) / (PAINT_END - CODE_END)) * .985 + ease((t - CODE_END) / (PAINT_END - CODE_END)) * .015;
    const zoom = 1 + .06 * sine((t - PAINT_END + .5) / (TOTAL - PAINT_END + .5));
    const b64 = await page.evaluate(a => window.__frame(a), { t, codeA, frac, zoom });
    if (!ff.stdin.write(Buffer.from(b64, 'base64'))) await new Promise(r => ff.stdin.once('drain', r));
    if (f % 60 === 0) console.log(`frame ${f}/${frames}`);
  }
  ff.stdin.end();
  await new Promise((res, rej) => ff.on('close', c => c ? rej(new Error('ffmpeg exited ' + c)) : res()));
  await browser.close();
  console.log('wrote', OUT);
})();
