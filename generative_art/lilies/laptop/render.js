// Renders the laptop-screen lily video (1080x1920, 30 fps) with Playwright + ffmpeg.
//   node render.js [out.mp4] [--seconds 14] [--workers 3] [--caption "line 1|line 2"] [--stills 0.5,3,8]
const { chromium } = require('playwright');
const { spawn } = require('child_process');
const fs = require('fs'), os = require('os'), path = require('path');

const args = process.argv.slice(2), flag = (n, d) => { const i = args.indexOf('--' + n); return i < 0 ? d : args[i + 1]; };
const OUT = path.resolve(args[0] && !args[0].startsWith('--') ? args[0] : 'lilies-laptop.mp4');
const SECONDS = +flag('seconds', 14), FPS = 30, WORKERS = +flag('workers', 3);
const caption = flag('caption', null), stills = flag('stills', null);
const opt = caption === null ? {} : { caption: caption ? caption.split('|') : [] };
const src = fs.readFileSync(path.join(__dirname, 'gen.js'), 'utf8');

async function worker(times, write) {
  const browser = await chromium.launch();
  const page = await browser.newPage({ viewport: { width: 300, height: 300 } });
  await page.goto('file://' + path.join(__dirname, 'frame.html'));
  await page.evaluate(() => Promise.all(['40px "JetBrains Mono"', '500 40px Inter', '600 66px "Roboto Condensed"'].map(f => document.fonts.load(f)))).catch(() => {});
  await page.evaluate(([s, o]) => window.initScene(s, o), [src, opt]);
  for (const [i, t] of times) write(i, Buffer.from(await page.evaluate(t => window.renderFrame(t), t), 'base64'));
  await browser.close();
}

(async () => {
  if (stills) {
    const ts = stills.split(',').map(Number);
    await worker(ts.map((t, i) => [i, t]), (i, b) => fs.writeFileSync(`${OUT.replace(/\.mp4$/, '')}-still-${ts[i]}.jpg`, b));
    return console.log('stills written');
  }
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'lily-frames-')), N = Math.round(SECONDS * FPS);
  const jobs = Array.from({ length: WORKERS }, (_, w) => Array.from({ length: N }, (_, i) => [i, i / FPS]).filter(([i]) => i % WORKERS === w));
  let done = 0;
  await Promise.all(jobs.map(j => worker(j, (i, b) => {
    fs.writeFileSync(path.join(dir, `f${String(i).padStart(5, '0')}.jpg`), b);
    if (++done % 60 === 0) console.log(`frame ${done}/${N}`);
  })));
  await new Promise((res, rej) => spawn('ffmpeg', ['-y', '-loglevel', 'error', '-framerate', String(FPS), '-i', path.join(dir, 'f%05d.jpg'),
    '-c:v', 'libx264', '-preset', 'slow', '-crf', '18', '-pix_fmt', 'yuv420p', '-movflags', '+faststart', OUT], { stdio: 'inherit' })
    .on('close', c => c ? rej(new Error('ffmpeg exited ' + c)) : res()));
  fs.rmSync(dir, { recursive: true, force: true });
  console.log('wrote', OUT);
})();
