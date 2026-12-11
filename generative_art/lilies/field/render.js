// Renders the seed-to-field video (1080x1920, 30 fps) with Playwright + ffmpeg.
//   node render.js [out.mp4] [--seconds 25] [--workers 4] [--message "WILL YOU|BE MY|GIRLFRIEND?"] [--stills 0.5,3,8]
const { chromium } = require('playwright');
const { spawn } = require('child_process');
const fs = require('fs'), os = require('os'), path = require('path');

const args = process.argv.slice(2), flag = (n, d) => { const i = args.indexOf('--' + n); return i < 0 ? d : args[i + 1]; };
const OUT = path.resolve(args[0] && !args[0].startsWith('--') ? args[0] : 'seed-to-field.mp4');
const SECONDS = +flag('seconds', 25), FPS = 30, WORKERS = +flag('workers', 4);
const message = flag('message', null), stills = flag('stills', null), from = +flag('from', 0);
const opt = message ? { message: message.split('|') } : {};

async function worker(times, write) {
  const browser = await chromium.launch();
  const page = await browser.newPage({ viewport: { width: 300, height: 300 } });
  page.on('console', m => m.type() === 'error' && console.error('page:', m.text()));
  page.on('pageerror', e => console.error('page error:', e.message));
  await page.goto('file://' + path.join(__dirname, 'frame.html'));
  await page.evaluate(() => document.fonts.load('100px "Lilita One"')).catch(() => {});
  const info = await page.evaluate(o => window.initScene(o), opt);
  if (times.length && times[0][0] === 0) console.log('scene', JSON.stringify(info));
  for (const [i, t] of times) {
    const t0 = Date.now();
    write(i, Buffer.from(await page.evaluate(t => window.renderFrame(t), t), 'base64'), Date.now() - t0);
  }
  await browser.close();
}

(async () => {
  if (stills) {
    const ts = stills.split(',').map(Number);
    await worker(ts.map((t, i) => [i, t]), (i, b, ms) => {
      fs.writeFileSync(`${OUT.replace(/\.mp4$/, '')}-${ts[i]}.jpg`, b);
      console.log(`still ${ts[i]}s ${ms} ms`);
    });
    return;
  }
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'field-frames-')), N = Math.round(SECONDS * FPS);
  const all = Array.from({ length: N }, (_, i) => [i, from + i / FPS]);
  const jobs = Array.from({ length: WORKERS }, (_, w) => all.filter(([i]) => i % WORKERS === w));
  let done = 0; const t0 = Date.now();
  await Promise.all(jobs.map(j => worker(j, (i, b) => {
    fs.writeFileSync(path.join(dir, `f${String(i).padStart(5, '0')}.jpg`), b);
    if (++done % 60 === 0) console.log(`frame ${done}/${N}  ${((Date.now() - t0) / 1000).toFixed(0)} s`);
  })));
  await new Promise((res, rej) => spawn('ffmpeg', ['-y', '-loglevel', 'error', '-framerate', String(FPS), '-i', path.join(dir, 'f%05d.jpg'),
    '-c:v', 'libx264', '-preset', 'slow', '-crf', '18', '-pix_fmt', 'yuv420p', '-movflags', '+faststart', OUT], { stdio: 'inherit' })
    .on('close', c => c ? rej(new Error('ffmpeg exited ' + c)) : res()));
  fs.rmSync(dir, { recursive: true, force: true });
  console.log('wrote', OUT);
})();
