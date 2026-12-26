// Opens the built phone version once and lists the pieces it reads before the
// home page shows, so that the next build fetches those together at the start.
const { chromium } = require('playwright'), http = require('http'), fs = require('fs'), path = require('path');
const root = path.resolve(process.argv[2]), type = { '.html': 'text/html', '.css': 'text/css', '.wasm': 'application/wasm', '.json': 'application/json', '.js': 'text/javascript', '.mjs': 'text/javascript', '.png': 'image/png' };
const seen = [];
const server = http.createServer((q, a) => {
  const f = path.join(root, decodeURIComponent(q.url.split('?')[0]).replace(/\/$/, '/index.html')), m = /data[/\\](\d+)\.txt$/.exec(f); if (m) seen.push(Number(m[1]));
  fs.readFile(f, (e, b) => { a.writeHead(e ? 404 : 200, { 'Content-Type': type[path.extname(f)] || 'text/plain' }); a.end(b); });
}).listen(0, '127.0.0.1', async () => {
  const b = await chromium.launch(), p = await b.newPage(); let code = 0;
  try { await p.goto(`http://127.0.0.1:${server.address().port}/`); await p.waitForSelector('.doors', { timeout: 40000 }); await p.waitForTimeout(1500);
    const f = path.join(root, 'data/info.json'), info = JSON.parse(fs.readFileSync(f)); info.first = [...new Set(seen)].sort((x, y) => x - y); fs.writeFileSync(f, JSON.stringify(info));
    console.log(info.first.length, 'pieces at the start,', Math.round(info.first.reduce((n, k) => n + fs.statSync(path.join(root, 'data', String(k).padStart(4, '0') + '.txt')).size, 0) / 1e5) / 10, 'MB');
  } catch (e) { console.error(e.message); code = 1; } await b.close(); process.exit(code);
});
