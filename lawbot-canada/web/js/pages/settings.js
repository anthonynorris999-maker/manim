// Settings: how it looks, updates, backup, and where the law comes from.
import { $, $$, html, raw, set, num, day } from '../lib.js';
import { get, post, forget } from '../api.js';
import { ic, setting, toast, oops, confirmBox, loadMe } from '../ui.js';
import { look, app } from '../app.js';
import * as host from '../host.js';
const { phone } = host;

const LOOK = [
  ['theme', 'Theme', [['auto', phone ? 'Match phone' : 'Match Windows'], ['light', 'Light'], ['dark', 'Dark']], 'auto'],
  ['size', 'Size of the law text', [['s', 'Small'], ['m', 'Normal'], ['l', 'Large'], ['xl', 'Largest']], 'm'],
  ['face', 'Typeface for the law', [['serif', 'Book'], ['sans', 'Plain']], 'serif'],
  ['motion', 'Motion', [['on', 'Smooth'], ['off', 'Off']], 'on'],
];

export function jobView(j, { quiet = false } = {}) {
  if (!j || j.state === 'idle' || (quiet && j.state !== 'running')) return '';
  if (j.state === 'error') return html`<p class="banner out">${ic('alert', 20)}<span><b>The update did not finish.</b> ${j.error} Your current copy still works.</span></p>`;
  if (j.state === 'done') return html`<p class="banner good">${ic('check', 20)}<span><b>Up to date.</b> ${j.detail || ''}</span></p>`;
  return html`<div class="job"><p><b>${j.step || 'Working'}</b><span>${Math.round(j.pct || 0)}%</span></p><div class="meter"><i style="transform:scaleX(${(j.pct || 0) / 100})"></i></div><p class="legal">${j.detail || 'You can keep using the app while this runs.'}</p></div>`;
}

export default async function settings() {
  const [s, job] = await Promise.all([get('status', null, { fresh: true }).catch(() => app.status || {}), get('job', null, { fresh: true }).catch(() => null)]), d = s.data || {}, c = d.counts || {};
  const row = ([k, t, opts, def]) => { const now = setting('look.' + k, def); return html`<div class="set"><span id="l-${k}">${t}</span><div class="seg" role="radiogroup" aria-labelledby="l-${k}">${opts.map(([v, n]) => html`<label><input type="radio" name="${k}" value="${v}" ${raw(v === now ? 'checked' : '')}><span>${n}</span></label>`)}</div></div>`; };
  return {
    title: 'Settings', cls: 'p-set',
    top: html`<h1>Settings</h1>`,
    body: html`<div class="sets">
      <section><h2>How it looks</h2>${LOOK.map(row)}<div class="sample law"><b>Sample.</b> Every person who applies for registration shall pay the fee set out in the schedule.</div></section>
      <section><h2>Keep the law up to date</h2>
        <dl class="facts"><div><dt>Federal law current to</dt><dd>${day(d.lawsCurrentTo) || 'Not loaded yet'}</dd></div><div><dt>Bills current to</dt><dd>${day(d.billsCurrentTo) || 'Not loaded yet'}</dd></div><div><dt>${phone ? 'In this library' : 'On this computer'}</dt><dd>${num(c.act)} Acts, ${num(c.reg)} regulations, ${num(c.enacted)} Acts as passed, ${num(c.bill)} bills, ${num(c.sections)} pieces of text</dd></div></dl>
        ${phone ? html`<p>This phone version shows the library as of the dates above. It does not update by itself yet.</p>` : html`<p>Updating needs the internet. It downloads the official text again and rebuilds the library. Your notes, folders and edits are not touched.</p>
        <div class="acts"><button type="button" class="btn main" data-up="all">${ic('refresh', 18)}Update everything</button><button type="button" class="btn" data-up="laws">Laws only</button><button type="button" class="btn" data-up="bills">Bills only</button></div><div id="job" aria-live="polite">${jobView(job, { quiet: true })}</div>`}</section>
      <section><h2>Your notes and changes</h2>${phone && html`<p>${host.saved.where === 'account' ? 'Your notes are saved in your private storage, so they are here when you open this page on another device.' : 'Your notes are saved on this device only for now. They move to your private storage when it can be reached.'}</p>`}<p>Save everything you wrote, starred, filed and edited to one file. ${phone ? 'You can open that file in LawBot on your computer, and the other way round.' : 'Use it to move to another computer.'}</p>
        <div class="acts">${phone ? html`<button type="button" class="btn" id="save-b">${ic('download', 18)}Save a backup</button>` : html`<a class="btn" href="/api/backup" download="lawbot-backup.json">${ic('download', 18)}Save a backup</a>`}<button type="button" class="btn" id="restore">${ic('upload', 18)}Bring back a backup</button><input type="file" id="r-file" accept=".json,application/json" hidden></div></section>
      ${!phone && html`<section><h2>This app</h2><div class="acts"><button type="button" class="btn" id="shortcut">${ic('monitor', 18)}Put a shortcut on the desktop</button><button type="button" class="btn" id="quit">${ic('quit', 18)}Close LawBot</button></div>
        <h3>Change the app itself</h3><p>Everything you see is plain HTML, CSS and JavaScript. Run <code>LawBot.exe export</code> to write the pages into a <code>web</code> folder beside the app. LawBot uses that folder from then on, so any change you make there shows up when you reload. Delete the folder to go back.</p>
        <h3>Keyboard</h3><dl class="keys"><div><dt><kbd>Ctrl</kbd> <kbd>K</kbd></dt><dd>Search or jump anywhere</dd></div><div><dt><kbd>/</kbd></dt><dd>Go to the search box on this page</dd></div><div><dt><kbd>Alt</kbd> <kbd>←</kbd></dt><dd>Back</dd></div><div><dt><kbd>Esc</kbd></dt><dd>Close a panel</dd></div></dl></section>`}
      <section><h2>Where the law comes from</h2><ul class="who-l">
        <li><a href="https://laws-lois.justice.gc.ca/eng/" target="_blank" rel="noopener">Justice Laws Website${ic('external', 15)}</a><p>Acts, regulations and Acts as passed. Department of Justice Canada, under the Open Government Licence.</p></li>
        <li><a href="https://publications.gc.ca/site/eng/442179/publication.html" target="_blank" rel="noopener">The Constitution Acts${ic('external', 15)}</a><p>With the Charter. Department of Justice Canada, official text of January 1, 2013. Changes made since then are added or noted beside the section.</p></li>
        <li><a href="https://www.parl.ca/legisinfo/en/bills" target="_blank" rel="noopener">LEGISinfo${ic('external', 15)}</a><p>Bills since 1994. Parliament of Canada.</p></li>
        <li><b>Rundowns, answers and written summaries</b><p>Researched for this app from the law and official pages, with the source shown on each one. They can contain mistakes. The official text always wins.</p></li></ul>
        <p class="legal">LawBot Canada is not connected with the Government of Canada. It gives legal information, not legal advice. Version ${s.version || 'in development'}.</p></section></div>`,
    mount({ page, signal }) {
      page.addEventListener('change', (e) => { if (e.target.type === 'radio') look(e.target.name, e.target.value); }, { signal });
      $$('[data-up]', page).forEach((b) => b.addEventListener('click', async () => { try { set($('#job', page), jobView({ state: 'running', step: 'Starting', pct: 0 })); await post('update', { what: b.dataset.up }); } catch (e) { set($('#job', page), ''); oops(e); } }, { signal }));
      document.addEventListener('job', (e) => { const r = e.detail.state === 'running'; $$('[data-up]', page).forEach((b) => { b.disabled = r; }); if (r || e.detail.state === 'error') set($('#job', page), jobView(e.detail)); }, { signal });
      const file = $('#r-file', page);
      $('#restore', page).addEventListener('click', () => file.click(), { signal });
      file.addEventListener('change', async () => {
        const f = file.files[0]; if (!f) return;
        try { const data = JSON.parse(await f.text()); if (!await confirmBox('Bring back this backup?', 'Your current notes, stars, folders and edits will be replaced by the ones in the file.', 'Replace them')) return; await post('restore', data); forget(); await loadMe(); toast('Your backup is back.'); }
        catch (e) { toast(e instanceof SyntaxError ? 'That file is not a LawBot backup.' : e.message); } finally { file.value = ''; }
      }, { signal });
      $('#save-b', page)?.addEventListener('click', () => host.saveFile('lawbot-backup.json').then(() => toast('Backup saved.')).catch((e) => { if (!/declin|cancel/i.test(e?.code || '')) oops(e); }), { signal });
      $('#shortcut', page)?.addEventListener('click', async () => { try { await post('shortcut'); toast('The shortcut is on your desktop.'); } catch (e) { oops(e); } }, { signal });
      $('#quit', page)?.addEventListener('click', async () => { try { await post('quit'); } catch { /* it stops answering, as asked */ } document.body.replaceChildren(Object.assign(document.createElement('p'), { className: 'bye', textContent: 'LawBot is closed. You can close this window.' })); }, { signal });
    },
  };
}
