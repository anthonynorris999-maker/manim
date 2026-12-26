// First run without a law database: explain, download, build, open.
import { $, html, set } from '../lib.js';
import { get, post } from '../api.js';
import { ic, oops } from '../ui.js';
import { app } from '../app.js';
import { jobView } from './settings.js';

export default async function setup() {
  const job = await get('job', null, { fresh: true }).catch(() => null), busy = job?.state === 'running';
  return {
    title: 'Set up', nav: '', cls: 'p-setup',
    top: html`<h1>Let’s put the law on this computer</h1><p class="lead">LawBot downloads the official text once. After that it works without the internet.</p>`,
    body: html`<div class="setup"><ol class="how"><li><b>Download</b><span>About 140 MB of official text from the Department of Justice.</span></li><li><b>Build the library</b><span>Every section is sorted, linked and made searchable. This takes a few minutes.</span></li><li><b>Read</b><span>The dashboard opens by itself when it is ready.</span></li></ol>
      <div id="job" aria-live="polite">${jobView(job)}</div><div class="acts"><button type="button" class="btn main" id="go" ${busy ? 'disabled' : ''}>${ic('download', 18)}Download the law</button></div></div>`,
    change: async () => app.status?.ready !== true,
    mount({ page, signal }) {
      const b = $('#go', page), out = $('#job', page);
      b.addEventListener('click', async () => { b.disabled = true; set(out, jobView({ state: 'running', step: 'Starting', pct: 0 })); try { await post('update', { what: 'all' }); } catch (e) { b.disabled = false; set(out, ''); oops(e); } }, { signal });
      document.addEventListener('job', (e) => { set(out, jobView(e.detail)); b.disabled = e.detail.state === 'running'; if (e.detail.state === 'done') setTimeout(() => { app.status = { ...app.status, ready: true }; location.hash = '#/'; }, 900); }, { signal });
    },
  };
}
