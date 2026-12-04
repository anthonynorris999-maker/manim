// Lily generator, adapted from ../index.html for the laptop-screen video.
// Coded lilies: every petal, hair, spot and thread is one short brush stroke.
// grow(seed, variety) builds the bouquet in 3D, projects it, and returns
// the strokes sorted far-to-near so they can be painted back to front.
const TAU = Math.PI * 2, CAM = 9, F = 9, EYE = [0, 0, CAM];
let rand = Math.random, Q = 1, X0, Y0, X1, Y1, D, WD, COL, BB, SS, GR, GROUPS, GID = 0;
// groups let the video sway each flower as one piece: 0 bends with the stems, others swing about an anchor
const group = c => { GROUPS.push([c[0] * F / (CAM - c[2]), c[1] * F / (CAM - c[2])]); return GROUPS.length - 1; };

const rnd = (a, b) => a + (b - a) * rand();
const add = (a, b) => [a[0] + b[0], a[1] + b[1], a[2] + b[2]];
const sub = (a, b) => [a[0] - b[0], a[1] - b[1], a[2] - b[2]];
const sc = (a, s) => [a[0] * s, a[1] * s, a[2] * s];
const ma = (a, b, s) => [a[0] + b[0] * s, a[1] + b[1] * s, a[2] + b[2] * s];
const dot = (a, b) => a[0] * b[0] + a[1] * b[1] + a[2] * b[2];
const crs = (a, b) => [a[1] * b[2] - a[2] * b[1], a[2] * b[0] - a[0] * b[2], a[0] * b[1] - a[1] * b[0]];
const nrm = a => { const l = Math.hypot(a[0], a[1], a[2]) || 1; return [a[0] / l, a[1] / l, a[2] / l]; };
const lin = (a, b, t) => [a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t, a[2] + (b[2] - a[2]) * t];
const cl = (x, a = 0, b = 1) => x < a ? a : x > b ? b : x;
const ss = (a, b, x) => { const t = cl((x - a) / (b - a)); return t * t * (3 - 2 * t); };
const mix = (a, b, t) => lin(a, b, cl(t));
const runit = () => { const z = rnd(-1, 1), t = rnd(0, TAU), r = Math.sqrt(1 - z * z); return [r * Math.cos(t), r * Math.sin(t), z]; };
const basis = ax => { const e1 = nrm(crs(ax, Math.abs(ax[1]) < 0.9 ? [0, 1, 0] : [1, 0, 0])); return [e1, crs(ax, e1)]; };
const LD = nrm([-0.45, 0.7, 0.55]);
let AMB = .36, DIF = .74;
const GREEN = { stem: [60, 138, 54], leaf: [44, 118, 44], mid: [140, 186, 92], back: [92, 150, 78] };

function seeded(a) {
  return () => { a = a + 0x6D2B79F5 | 0; let t = Math.imul(a ^ a >>> 15, 1 | a);
    t = t + Math.imul(t ^ t >>> 7, 61 | t) ^ t; return ((t ^ t >>> 14) >>> 0) / 4294967296; };
}

const VARIETIES = {
  red: { amb: .6, dif: .5, geo: { p0: .3, pm: 1.45, p1: 2.3, wi: .24, wo: .19, ruf: .2, cup: .3, tw: .4 },
    base: [244, 30, 82], deep: [170, 8, 48], light: [255, 104, 150], edge: [255, 224, 234], throat: [255, 218, 44], throat2: [248, 136, 26],
    back: [240, 150, 176], spot: [118, 0, 30], spots: .8, fuzz: [255, 245, 249], fil: [208, 224, 86],
    anther: [246, 122, 30], stigma: [176, 206, 72], budBase: [176, 218, 60], budTip: [226, 240, 92], budFlat: 1 },
  stargazer: { geo: { p0: .3, pm: 1.42, p1: 2.15, wi: .23, wo: .18, ruf: .18, cup: .32, tw: .35 },
    base: [212, 30, 95], deep: [138, 8, 56], light: [255, 128, 184], edge: [255, 226, 243], throat: [192, 222, 70],
    back: [232, 160, 198], spot: [112, 0, 40], spots: 1, fuzz: [255, 228, 247], fil: [178, 212, 122],
    anther: [182, 78, 34], stigma: [92, 122, 62], budBase: [112, 168, 68], budTip: [206, 112, 152] },
  casablanca: { geo: { p0: .28, pm: 1.32, p1: 1.9, wi: .25, wo: .2, ruf: .2, cup: .34, tw: .3 },
    base: [238, 236, 228], deep: [150, 156, 146], light: [255, 255, 252], edge: [255, 255, 255], throat: [196, 224, 104],
    back: [222, 230, 206], spot: [0, 0, 0], spots: 0, fuzz: [255, 255, 250], fil: [206, 226, 170],
    anther: [172, 92, 40], stigma: [118, 140, 78], budBase: [126, 176, 84], budTip: [222, 230, 192] },
  tiger: { geo: { p0: .36, pm: 1.62, p1: 2.85, wi: .17, wo: .14, ruf: .08, cup: .26, tw: .25 },
    base: [238, 96, 22], deep: [168, 42, 8], light: [255, 162, 72], edge: [255, 198, 132], throat: [244, 150, 40],
    back: [226, 126, 60], spot: [40, 8, 8], spots: 1.6, fuzz: [255, 216, 172], fil: [214, 148, 80],
    anther: [92, 34, 20], stigma: [118, 58, 30], budBase: [118, 160, 64], budTip: [214, 140, 68] }
};
for (const P of Object.values(VARIETIES)) P.fade = P.throat2 ? { ...P, base: [244, 184, 46], deep: [176, 98, 22], light: [255, 224, 112],
  edge: [255, 242, 222], throat: [236, 204, 70], throat2: [226, 150, 50], back: [236, 200, 118], fuzz: [255, 246, 228] } : { ...P,
  base: mix(P.base, [204, 200, 124], .62), deep: mix(P.deep, [104, 112, 52], .6), light: mix(P.light, [238, 232, 182], .6),
  edge: mix(P.edge, [250, 240, 226], .5), throat: [168, 194, 82], back: mix(P.back, [208, 204, 150], .6) };

// One stroke: world points p -> q, projected through a pinhole camera at z = CAM.
function seg(p, q, w, c, a, bb) {
  const qa = CAM - p[2], qb = CAM - q[2];
  X0.push(p[0] * F / qa); Y0.push(p[1] * F / qa); X1.push(q[0] * F / qb); Y1.push(q[1] * F / qb);
  D.push((qa + qb) / 2); WD.push(w * F / qa); BB.push(bb && a > .3 ? 1 : 0); GR.push(GID);
  COL.push(`rgba(${cl(c[0], 0, 255) | 0},${cl(c[1], 0, 255) | 0},${cl(c[2], 0, 255) | 0},${a.toFixed(2)})`);
}
function lit(c, n, p, j) {
  const vd = nrm(sub(EYE, p)), dif = Math.max(0, dot(n, LD));
  const sp = Math.max(0, dot(n, nrm(add(LD, vd)))) ** 30 * 80, s = (AMB + DIF * dif) * j;
  return [c[0] * s + sp, c[1] * s + sp, c[2] * s + sp];
}
function front(P, u, v) {
  const av = Math.abs(v);
  let c = mix(P.base, P.light, ss(.45, 1, av) * .75 + ss(.8, 1, u) * .25);
  c = mix(c, P.deep, (1 - ss(0, .09, av)) * .3 * (1 - u));
  c = mix(c, P.edge, ss(.86, 1, av) * .9);
  if (P.throat2) {
    c = mix(c, P.throat2, 1.15 * (1 - ss(.2, .76, u)) * (1 - ss(.08, .32 + .2 * (1 - u), av)));
    c = mix(c, P.throat, 1.35 * (1 - ss(.16, .68, u)) * (1 - ss(.03, .15 + .14 * (1 - u), av)));
  } else c = mix(c, P.throat, 1.3 * (1 - ss(.12, .58, u)) * (1 - ss(.05, .3 + .2 * (1 - u), av)));
  return mix(c, P.throat, (1 - ss(0, .12, u)) * .7);
}
function back(P, u, v) {
  const av = Math.abs(v);
  const c = mix(P.back, [150, 190, 95], (1 - ss(0, .22, av)) * (1 - u * .6) * .7);
  return mix(c, P.edge, ss(.8, 1, av) * .6);
}

function lily(f, P, fade) {
  const G = fade ? { p0: .16, pm: .6, p1: 1.15, wi: .15, wo: .12, ruf: .32, cup: .36, tw: .9 } : P.geo;
  const pal = fade ? P.fade : P, ax = nrm(f.a), [e1, e2] = basis(ax), L = f.L, th0 = rnd(0, TAU);
  GID = group(f.c);
  for (let k = 0; k < 6; k++) {
    const inner = k & 1, th = th0 + k * TAU / 6 + rnd(-.1, .1);
    const d = add(sc(e1, Math.cos(th)), sc(e2, Math.sin(th))), s0 = crs(ax, d);
    const len = L * (inner ? 1 : 1.04) * rnd(.94, 1.05), hw = len * (inner ? G.wi : G.wo) * rnd(.92, 1.08);
    const pm = G.pm + rnd(-.12, .12), p1 = G.p1 + rnd(-.2, .2), tw = rnd(-1, 1) * G.tw, ph = rnd(0, TAU);
    // spine: the tepal leaves the throat along the axis, opens flat, then its tip curls back
    const N = 40, sp = []; let p = ma(f.c, d, .025 * L);
    for (let i = 0; i <= N; i++) {
      const u = i / N, a = Math.min(u / .42, 1);
      const phi = G.p0 + (pm - G.p0) * (1 - (1 - a) ** 2) + (p1 - pm) * Math.max(0, (u - .5) / .5) ** 1.6;
      const t = add(sc(ax, Math.cos(phi)), sc(d, Math.sin(phi))), n0 = crs(t, s0);
      const c = Math.cos(tw * (u - .2)), si = Math.sin(tw * (u - .2));
      sp.push([p, t, add(sc(s0, c), sc(n0, si)), add(sc(n0, c), sc(s0, -si))]);
      p = ma(p, t, len / N);
    }
    const wf = u => hw * (Math.sin(Math.PI * u ** .72) ** .85 + .1 * (1 - u) ** 2);
    const at = (u, v) => {
      const x = u * N, i = Math.min(N - 1, x | 0), [q, t, s, n] = sp[i], w = wf(u);
      const off = G.cup * w * v * v + G.ruf * w * Math.sin(u * 15 + ph) * Math.abs(v) ** 2.5;
      return [add(ma(lin(q, sp[i + 1][0], x - i), s, v * w), sc(n, off)), t, s, nrm(sub(n, sc(s, 2 * G.cup * v)))];
    };
    const cnt = 4600 * len * (hw / (.15 * len)) * Q * (fade ? .8 : 1);
    for (let m = 0; m < cnt; m++) {
      let u; do u = rand(); while (rand() * hw * 1.05 > wf(u));
      const v = rand() * 2 - 1, [pt, t, , n0] = at(u, v), fr = dot(n0, sub(EYE, pt)) > 0;
      if (rand() < .12) SS.push(pt);
      const c = lit(fr ? front(pal, u, v) : back(pal, u, v), fr ? n0 : sc(n0, -1), pt, rnd(.86, 1.08));
      const l = len * rnd(.012, .03);
      seg(ma(pt, t, -l / 2), ma(pt, t, l / 2), len * rnd(.007, .012), c, rnd(.55, .9), 1);
    }
    // spots: dark papillae scattered over the inner face, thickest near the throat
    for (let m = 0; m < 110 * P.spots * len * (fade ? 0 : 1); m++) {
      const u = .08 + .62 * rand() ** 1.4, v = (rand() < .5 ? -1 : 1) * rnd(.12, .85 - .3 * u);
      const [pt, t, , n] = at(u, v);
      if (dot(n, sub(EYE, pt)) <= 0) continue;
      const r = len * rnd(.006, .016) * (1 - u * .5), q = ma(pt, n, .004 * len);
      seg(q, ma(q, t, r * rnd(.2, 1.2)), r, lit(pal.spot, n, pt, rnd(.8, 1.2)), .92, 1);
    }
    // frost: fine hairs combed outward from every edge and tip
    for (let m = 0; m < 1400 * len * Q; m++) {
      const tip = rand() < .12, sg = rand() < .5 ? -1 : 1;
      const u = tip ? rnd(.93, 1) : .03 + .95 * rand() ** .8, v = tip ? rnd(-1, 1) : sg * rnd(.92, 1);
      const [pt, t, s, n] = at(u, v);
      const dir = nrm(add(add(sc(s, tip ? v * .5 : sg), sc(t, tip ? 1 : rnd(-.6, .8))), add(sc(n, rnd(-.7, .7)), sc(runit(), .35))));
      seg(pt, ma(pt, dir, len * rnd(.015, .075) * (rand() < .1 ? 1.8 : 1)), len * rnd(.0025, .004), pal.fuzz, rnd(.2, .55), 0);
    }
  }
  if (fade) return;
  // six stamens arch out of the throat, each tipped with a swinging anther
  for (let k = 0; k < 6; k++) {
    const th = th0 + (k + .5) * TAU / 6 + rnd(-.15, .15), d = add(sc(e1, Math.cos(th)), sc(e2, Math.sin(th)));
    const Ls = L * rnd(.6, .74), cf = lit(P.fil, nrm(add(sc(d, .4), ax)), f.c, 1);
    let prev = ma(f.c, ax, .02 * L), last = prev;
    for (let i = 1; i <= 18; i++) {
      const u = i / 18, pt = add(ma(f.c, ax, Ls * (.88 * u - .08 * u * u)), sc(d, Ls * .5 * u ** 1.35));
      seg(prev, pt, L * .011, cf, .95, 1); last = prev; prev = pt;
    }
    const ao = nrm(add(crs(nrm(sub(prev, last)), d), sc(d, rnd(-.4, .4)))), la = L * rnd(.05, .065), q = ma(prev, EYE, .0004);
    seg(ma(prev, ao, -la), ma(prev, ao, la), L * .036, sc(P.anther, .55), .95, 1);
    for (let j = 0; j < 26; j++) {
      const w = rnd(-1, 1), g = add(ma(q, ao, w * la * .95), sc(runit(), L * .012 * Math.sqrt(1 - w * w)));
      seg(g, ma(g, ao, L * rnd(.008, .02)), L * rnd(.008, .014), lit(mix(P.anther, [250, 170, 90], rand() * .35), nrm(sub(EYE, g)), g, rnd(.9, 1.25)), .9, 1);
    }
    for (let j = 0; j < 8; j++) { const g = add(q, sc(runit(), L * .05)); seg(g, g, L * rnd(.005, .01), P.anther, .75, 0); }
  }
  const bd = basis(ax)[1], Lp = L * rnd(.7, .8);
  let prev = ma(f.c, ax, .02 * L);
  for (let i = 1; i <= 20; i++) {
    const u = i / 20, pt = add(ma(f.c, ax, Lp * u), sc(bd, Lp * .18 * u * u));
    seg(prev, pt, L * .016, lit(mix(P.fil, [120, 170, 80], .4), nrm(add(sc(bd, .5), ax)), pt, 1), .95, 1); prev = pt;
  }
  for (let j = 0; j < 3; j++) seg(prev, ma(prev, nrm(add(ax, sc(runit(), 1.2))), L * .022), L * .034, lit(P.stigma, ax, prev, 1.1), .95, 1);
}

function bud(f, P) {
  const ax = nrm(f.a), [e1, e2] = basis(ax), L = f.L, R = L * .15, bend = sc(e1, L * rnd(-.1, .1));
  GID = group(f.c);
  const prof = u => .22 * (1 - u) + Math.sin(Math.PI * u ** 1.5) ** .7;
  for (let m = 0; m < (P.budFlat ? 11000 : 5200) * L * Q; m++) {
    const u = rand(), ang = rand() * TAU, rib = 1 + .09 * Math.cos(3 * ang);
    const r = R * prof(u) * rib, dr = R * rib * (prof(Math.min(1, u + .01)) - prof(Math.max(0, u - .01))) / .02;
    const rad = add(sc(e1, Math.cos(ang)), sc(e2, Math.sin(ang)));
    const pt = add(ma(f.c, ax, u * L), add(sc(bend, u * u), sc(rad, r))), n = nrm(ma(rad, ax, -dr / L));
    const vd = nrm(sub(EYE, pt)), fa = dot(n, vd);
    if (fa < 0) continue;
    if (rand() < .12) SS.push(pt);
    if (fa < .3 && rand() < .25) seg(pt, ma(pt, nrm(add(n, sc(runit(), .4))), L * rnd(.015, .05)), L * .003, P.fuzz, rnd(.2, .5), 0);
    let c = mix(P.budBase, P.budTip, ss(.35, 1, u));
    c = mix(c, sc(c, .78), (1 - (Math.cos(3 * ang) + 1) / 2) ** 2 * (P.budFlat ? .2 : .5));
    const t = nrm(add(sc(ax, L), add(sc(bend, 2 * u), sc(rad, dr)))), l = L * rnd(.015, .035);
    seg(ma(pt, t, -l / 2), ma(pt, t, l / 2), L * rnd(.008, .012) * (P.budFlat ? 1.5 : 1), lit(c, P.budFlat ? nrm(add(n, sc(nrm(sub(EYE, pt)), .8))) : n, pt, rnd(.88, 1.08)), rnd(.6, .9), 1);
  }
}

function stem(p0, p1, p2, r, rootY) {
  GID = 0;
  const B = t => add(add(sc(p0, (1 - t) ** 2), sc(p1, 2 * (1 - t) * t)), sc(p2, t * t));
  const dB = t => add(sc(sub(p1, p0), 2 * (1 - t)), sc(sub(p2, p1), 2 * t));
  const len = Math.hypot(...sub(p2, p0)) * 1.15;
  for (let m = 0; m < 1700 * len * Q; m++) {
    const t = rand(), c = B(t), tn = nrm(dB(t)), x = crs(tn, [0, 0, 1]);
    const n1 = Math.hypot(...x) < 1e-3 ? [1, 0, 0] : nrm(x), n2 = crs(tn, n1), ang = rand() * TAU;
    const nn = add(sc(n1, Math.cos(ang)), sc(n2, Math.sin(ang))), rr = r * (1 + .35 * t), pt = ma(c, nn, rr);
    if (dot(nn, sub(EYE, pt)) < 0) continue;
    const col = lit(mix(GREEN.stem, GREEN.mid, rand() * .25), nn, pt, rnd(.85, 1.08)), l = rnd(.02, .045);
    seg(ma(pt, tn, -l / 2), ma(pt, tn, l / 2), rr * rnd(.35, .55), col, rnd(.6, .9) * ss(rootY - .1, rootY + 1.1, pt[1]), 1);
  }
  return B;
}

function leaf(base, dir, len, hw, droop) {
  GID = 0;
  const N = 30, sp = [], tw0 = rnd(-.9, .9), tw1 = rnd(-1.2, 1.2);
  let p = base;
  for (let i = 0; i <= N; i++) {
    const u = i / N, t = nrm(add(dir, [0, -droop * u * 1.6, 0])), x = crs(t, [0, 0, 1]);
    const s = Math.hypot(...x) < 1e-3 ? [1, 0, 0] : nrm(x), n0 = crs(s, t), c = Math.cos(tw0 + tw1 * u), si = Math.sin(tw0 + tw1 * u);
    sp.push([p, t, add(sc(s, c), sc(n0, si)), add(sc(n0, c), sc(s, -si))]);
    p = ma(p, t, len / N);
  }
  const wf = u => hw * (.12 * (1 - u) + Math.sin(Math.PI * u ** .8) ** .9);
  for (let m = 0; m < 2400 * len * (hw / .07) * Q; m++) {
    let u; do u = rand(); while (rand() * hw * 1.05 > wf(u));
    const v = rand() * 2 - 1, x = u * N, i = Math.min(N - 1, x | 0), [q, t, s, n0] = sp[i], w = wf(u), av = Math.abs(v);
    const pt = add(ma(lin(q, sp[i + 1][0], x - i), s, v * w), sc(n0, .35 * w * av));
    let n = nrm(sub(n0, sc(s, .35 * Math.sign(v)))); const fr = dot(n, sub(EYE, pt)) > 0;
    if (!fr) n = sc(n, -1);
    if (rand() < .1) SS.push(pt);
    let c = fr ? mix(GREEN.leaf, GREEN.mid, (1 - ss(0, .1, av)) * .8) : mix(GREEN.back, GREEN.mid, (1 - ss(0, .1, av)) * .5);
    c = mix(c, GREEN.mid, ss(.85, 1, av) * .35);
    const l = len * rnd(.02, .045);
    seg(ma(pt, t, -l / 2), ma(pt, t, l / 2), len * rnd(.008, .013), lit(c, n, pt, rnd(.85, 1.08)), rnd(.6, .9), 1);
  }
}

// Horizontal threads: pair up surface points at the same height and string a faint line behind them.
function threads(n) {
  GID = 0;
  const bh = .022, bins = new Map();
  SS.forEach((p, i) => { const k = Math.floor(p[1] / bh); if (!bins.has(k)) bins.set(k, []); bins.get(k).push(i); });
  let made = 0, guard = 0;
  while (made < n && guard++ < 200000) {
    const a = SS[rand() * SS.length | 0], row = bins.get(Math.floor(a[1] / bh)), b = SS[row[rand() * row.length | 0]];
    const dx = Math.abs(b[0] - a[0]);
    if (dx < .25 || dx > 1.3) continue;
    const z = Math.min(a[2], b[2]) - rnd(.2, .5), g = rnd(150, 245);
    seg([a[0], a[1], z], [b[0], a[1], z], rnd(.002, .0045), [g, g * .96, g * .97], n > 6000 ? rnd(.06, .21) : rnd(.05, .17), 0);
    made++;
  }
}

function grow(seed, variety, opt = {}) {
  rand = seeded(seed); Q = opt.q || 1;
  X0 = []; Y0 = []; X1 = []; Y1 = []; D = []; WD = []; COL = []; BB = []; SS = []; GR = []; GROUPS = [[0, 0]]; GID = 0;
  const P = VARIETIES[variety] || VARIETIES.stargazer; AMB = P.amb || .36; DIF = P.dif || .74;
  const mir = rand() < .5 ? -1 : 1, J = (v, a) => v + rnd(-a, a);
  const F3 = [
    { c: [-.6, .8, .05], a: [-.55, .32, .78], L: .95 },
    { c: [.6, .22, .25], a: [.38, .04, .93], L: 1 },
    { c: [-.48, -.82, .15], a: [-.3, -.45, .84], L: .92 }
  ].map(f => ({ c: [mir * J(f.c[0], .08), J(f.c[1], .08), J(f.c[2], .08)], a: [mir * J(f.a[0], .15), J(f.a[1], .15), f.a[2]], L: f.L * rnd(.92, 1.06) }));
  const bd = { c: [mir * J(.22, .08), J(.92, .06), -.35], a: [mir * J(.18, .1), 1, J(-.12, .1)], L: rnd(.72, .86) };
  const fd = { c: [mir * J(.86, .06), J(-.95, .06), -.1], a: [mir * .35, -.9, .28], L: rnd(.68, .78) };
  const root = [mir * .05, -2.55, -.25], stems = [];
  for (const f of [...F3, fd]) stems.push(stem(f.c, ma(f.c, nrm(f.a), -.7 * f.L), root, .026, root[1]));
  stems.push(stem(bd.c, ma(bd.c, nrm(bd.a), -.45), root, .024, root[1]));
  for (let i = 0; i < 6; i++) {
    const base = stems[rand() * stems.length | 0](rnd(.3, .75)), out = base[0] >= root[0] ? 1 : -1;
    leaf(base, nrm([out * rnd(.4, 1), rnd(.2, 1), rnd(-.6, .1)]), rnd(.7, 1.05), rnd(.06, .085), rnd(.3, .7));
  }
  bud(bd, P);
  lily(fd, P, true);
  for (const f of F3) lily(f, P, false);
  if (opt.threads !== false) threads(opt.threadCount || 4500);
  const N = D.length, order = new Uint32Array(N).map((_, i) => i), box = [1e9, 1e9, -1e9, -1e9];
  order.sort((a, b) => D[b] - D[a]);
  for (let i = 0; i < N; i++) if (BB[i]) {
    box[0] = Math.min(box[0], X0[i], X1[i]); box[1] = Math.min(box[1], Y0[i], Y1[i]);
    box[2] = Math.max(box[2], X0[i], X1[i]); box[3] = Math.max(box[3], Y0[i], Y1[i]);
  }
  const f32 = a => Float32Array.from(a);
  return { N, order, box, X0: f32(X0), Y0: f32(Y0), X1: f32(X1), Y1: f32(Y1), WD: f32(WD), COL, GR: Uint16Array.from(GR), GROUPS };
}
