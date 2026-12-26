// The three section pictures. Flat shapes on the section's own colour; the moving parts are animated in CSS.
import { raw } from './lib.js';

const car = `<svg class="art art-auto" viewBox="0 0 360 200" aria-hidden="true">
  <defs><linearGradient id="beam" x1="0" x2="1"><stop offset="0" stop-color="#ffe7a8" stop-opacity=".95"/><stop offset=".35" stop-color="#ffe7a8" stop-opacity=".42"/><stop offset=".7" stop-color="#ffe7a8" stop-opacity=".12"/><stop offset="1" stop-color="#ffe7a8" stop-opacity="0"/></linearGradient></defs>
  <path d="M0 168h360" stroke="#fff" stroke-opacity=".22" stroke-width="2"/>
  <g class="road" stroke="#fff" stroke-opacity=".34" stroke-width="3" stroke-linecap="round"><path d="M14 183h26M84 183h26M154 183h26M224 183h26M294 183h26M364 183h26"/></g>
  <path class="beam" d="M252 121 372 82v84l-120-28z" fill="url(#beam)"/>
  <g class="body">
    <path d="M22 146c-6 0-10-4-10-10v-9c0-12 8-20 20-22l26-5c17-24 36-37 66-37h22c26 0 43 11 61 35l29 6c17 4 27 12 27 27v7c0 5-4 8-9 8z" fill="#f4c9d0"/>
    <path d="M12 126c0-12 8-20 20-22l26-4h149l29 6c17 4 27 12 27 25z" fill="#fff" fill-opacity=".34"/>
    <path d="M72 100c13-17 27-26 47-26h8v26z" fill="#571526"/><path d="M136 74h10c20 0 33 7 47 26h-57z" fill="#571526"/>
    <path d="M131 104v38" stroke="#571526" stroke-opacity=".35" stroke-width="2"/><rect x="141" y="110" width="15" height="4" rx="2" fill="#571526" fill-opacity=".6"/>
    <path d="M240 113c8 1 15 4 19 9h-17c-4 0-6-2-6-5s1-4 4-4z" fill="#ffe7a8"/><path d="M13 116h13c3 0 4 2 4 4s-1 5-4 5H12z" fill="#ff7086"/>
  </g>
  ${[64, 210].map((x) => `<g class="wheel" style="transform-origin:${x}px 146px"><circle cx="${x}" cy="146" r="23" fill="#2c0a13"/><circle cx="${x}" cy="146" r="11" fill="#f4c9d0"/><path d="M${x} 135v22M${x - 11} 146h22" stroke="#571526" stroke-width="3"/></g>`).join('')}
</svg>`;

const drops = [[30, 14], [78, 40], [120, 6], [168, 26], [214, 4], [262, 36], [306, 12], [338, 48], [52, 74], [318, 86], [18, 104], [346, 124], [40, 146], [326, 158]];
const umbrella = `<svg class="art art-ins" viewBox="0 0 360 200" aria-hidden="true">
  <g class="rain" stroke="#a9cdf7" stroke-width="3" stroke-linecap="round">${drops.map(([x, y], i) => `<path style="--d:${(i * 137) % 900}ms" d="M${x} ${y}l-4 15"/>`).join('')}</g>
  <path d="M0 184h360" stroke="#fff" stroke-opacity=".22" stroke-width="2"/>
  <g><path d="M120 184v-39l33-26 33 26v39z" fill="#dce9f8"/><path d="M112 148l41-32 41 32" fill="none" stroke="#fff" stroke-width="7" stroke-linecap="round" stroke-linejoin="round"/><path d="M144 184v-20c0-5 4-9 9-9s9 4 9 9v20z" fill="#17375f"/><rect class="lamp" x="168" y="153" width="12" height="12" rx="2" fill="#ffd98a"/></g>
  <g class="brolly"><path d="M187 48v117c0 14 20 14 20 0" fill="none" stroke="#fff" stroke-width="6" stroke-linecap="round"/>
    <path d="M69 104C74 54 124 22 187 22s113 32 118 82c-13-13-27-13-39 0-13-13-27-13-39 0-13-13-27-13-40 0-13-13-27-13-39 0-13-13-27-13-40 0-12-13-26-13-39 0z" fill="#7fb4ef"/>
    <path d="M187 22c-24 16-38 46-39 82 13-13 26-13 39 0 13-13 27-13 40 0-1-36-15-66-40-82z" fill="#bfdcfa"/><path d="M187 12v11" stroke="#fff" stroke-width="6" stroke-linecap="round"/></g>
</svg>`;

const stripe = (i) => { const x = 86 + i * 27; return `<path d="M${x} 62h27v36c0 7-6 13-13.500 13S${x} 105 ${x} 98z" fill="${i % 2 ? '#fff3cf' : '#eabf45'}"/>`; };
const shop = `<svg class="art art-biz" viewBox="0 0 360 200" aria-hidden="true">
  <path d="M0 184h360" stroke="#fff" stroke-opacity=".22" stroke-width="2"/>
  <rect x="92" y="60" width="177" height="124" fill="#8a6b17"/><rect x="82" y="40" width="197" height="24" rx="5" fill="#c79a24"/><rect x="138" y="47" width="85" height="9" rx="4.500" fill="#4a3806" fill-opacity=".55"/>
  <rect class="lit" x="106" y="116" width="82" height="48" rx="3" fill="#ffe9ac"/><g fill="#4a3806" fill-opacity=".7"><path d="M118 164v-17h14v17zM138 164v-26h12v26zM156 164v-13h20v13z"/></g><path d="M106 164h82" stroke="#5d4910" stroke-width="5"/>
  <path d="M206 184v-62c0-4 3-7 7-7h32c4 0 7 3 7 7v62z" fill="#3b2c04"/><rect class="lit" x="214" y="123" width="30" height="36" rx="3" fill="#ffe9ac"/><circle cx="246" cy="167" r="3" fill="#eabf45"/>
  <g class="sign"><path d="M229 123v8" stroke="#3b2c04" stroke-width="2"/><rect x="216" y="131" width="26" height="14" rx="3" fill="#9c1f3a"/><path d="M221 138h16" stroke="#fff" stroke-width="3" stroke-linecap="round"/></g>
  <g class="awning">${[0, 1, 2, 3, 4, 5, 6].map(stripe).join('')}</g>
  <path d="M302 184v-24h20v24zM304 160c-9-9-6-24 8-28 14 4 17 19 8 28z" fill="#c79a24"/><path d="M42 184v-66M42 118c-10 0-16-7-16-16M42 118c10 0 16-7 16-16" fill="none" stroke="#c79a24" stroke-width="4" stroke-linecap="round"/><circle class="lit" cx="26" cy="98" r="7" fill="#ffe9ac"/><circle class="lit" cx="58" cy="98" r="7" fill="#ffe9ac"/>
</svg>`;

export const ART = { automotive: raw(car), insurance: raw(umbrella), business: raw(shop) };
