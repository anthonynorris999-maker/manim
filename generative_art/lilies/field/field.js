// Seed to field: a glowing seed cracks open, a lily bouquet grows and blooms in the wind,
// then the camera rises over a night field where flowers bloom to spell a message.
// Every petal, hair, blade and thread is one short brush stroke. The whole world is
// rebuilt each frame from fixed seeds, so plants can grow, open and sway without flicker.
{
  const TAU = Math.PI * 2, VW = 1080, VH = 1920, FOC = 2, PXU = FOC * VH / 2, NEAR = .004;
  const cv = document.createElement('canvas'); cv.width = VW; cv.height = VH;
  const g = cv.getContext('2d', { alpha: false });

  // ---------- vector kit ----------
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
  const ease = x => x <= 0 ? 0 : x >= 1 ? 1 : x * x * x * (x * (x * 6 - 15) + 10);
  const mix = (a, b, t) => lin(a, b, cl(t));
  const basis = ax => { const e1 = nrm(crs(ax, Math.abs(ax[1]) < .9 ? [0, 1, 0] : [1, 0, 0])); return [e1, crs(ax, e1)]; };
  const rot = (p, o, k, a) => { // rotate p about the line through o along unit k
    const v = sub(p, o), c = Math.cos(a), s = Math.sin(a);
    return add(o, add(add(sc(v, c), sc(crs(k, v), s)), sc(k, dot(k, v) * (1 - c))));
  };
  function seeded(a) {
    return () => { a = a + 0x6D2B79F5 | 0; let t = Math.imul(a ^ a >>> 15, 1 | a);
      t = t + Math.imul(t ^ t >>> 7, 61 | t) ^ t; return ((t ^ t >>> 14) >>> 0) / 4294967296; };
  }
  const RNG = (...k) => { let h = 2166136261; for (const x of k) { h = Math.imul(h ^ (x | 0), 16777619); h ^= h >>> 13; h = Math.imul(h, 1540483477); h ^= h >>> 15; } return seeded(h); };
  const runitR = R => { const z = R() * 2 - 1, t = R() * TAU, r = Math.sqrt(1 - z * z); return [r * Math.cos(t), r * Math.sin(t), z]; };

  // ---------- options and timeline ----------
  const OPT = {
    seed: 20261214, message: ['WILL YOU', 'BE MY', 'GIRLFRIEND?'], msgTop: 955, msgBottom: 1835, msgWidth: 990, msgMax: [230, 270, 240], font: 'Lilita One',
    msgTimes: [[13.3, 1.5], [15.0, 1.0], [16.2, 2.1]], layoutT: 17, threads: 2600, clumps: 5200, bgFlowers: 170, soil: 30000
  };
  const TL = { crack: 1.9, grow: 2.0, growDur: 4.3, open: [6.6, 7.3, 8.0, 8.7], openDur: 1.9, threads: [8.8, 11.2], field: 10.3, fieldSpeed: .17, end: 25 };
  const KEYS = [
    { t: 0, T: [0, .07, 0], d: .78, yaw: -14, pitch: 13 },
    { t: 1.9, T: [0, .08, 0], d: .9, yaw: -10, pitch: 11 },
    { t: 3.7, T: [0, .62, 0], d: 1.9, yaw: -5, pitch: 7 },
    { t: 5.7, T: [0, 1.75, 0], d: 3.7, yaw: 2, pitch: 4 },
    { t: 7.7, T: [0, 2.55, 0], d: 5.2, yaw: 7, pitch: 3 },
    { t: 10.3, T: [.05, 2.5, 0], d: 5.5, yaw: -4, pitch: 6 },
    { t: 13.6, T: [0, .9, 1.1], d: 9.4, yaw: -1, pitch: 18 },
    { t: 15.7, T: [0, 0, 1.03], d: 11.4, yaw: 0, pitch: 22 },
    { t: 25, T: [0, 0, 1.0], d: 11.1, yaw: .6, pitch: 22.3 }
  ];

  // ---------- camera ----------
  let E = [0, 0, 1], CF = [0, 0, -1], CR = [1, 0, 0], CU = [0, 1, 0];
  const setCam = (e, t) => { E = e; CF = nrm(sub(t, e)); CR = nrm(crs(CF, [0, 1, 0])); CU = crs(CR, CF); };
  const proj = p => { const d = sub(p, E), z = dot(d, CF); return [VW / 2 + dot(d, CR) / z * PXU, VH / 2 - dot(d, CU) / z * PXU, z]; };
  function herm(t, f) {
    const K = KEYS; let i = 0;
    while (i < K.length - 2 && t > K[i + 1].t) i++;
    const k0 = K[i], k1 = K[i + 1], h = k1.t - k0.t, u = cl((t - k0.t) / h);
    const m = j => j <= 0 || j >= K.length - 1 ? 0 : (f(K[j + 1]) - f(K[j - 1])) / (K[j + 1].t - K[j - 1].t) * h;
    const u2 = u * u, u3 = u2 * u;
    return (2 * u3 - 3 * u2 + 1) * f(k0) + (u3 - 2 * u2 + u) * m(i) + (3 * u2 - 2 * u3) * f(k1) + (u3 - u2) * m(i + 1);
  }
  function camAt(t, shake = 1) {
    const T = [0, 1, 2].map(j => herm(t, k => k.T[j])), d = Math.exp(herm(t, k => Math.log(k.d)));
    const yw = herm(t, k => k.yaw) * Math.PI / 180, pt = herm(t, k => k.pitch) * Math.PI / 180;
    let e = add(T, sc([Math.sin(yw) * Math.cos(pt), Math.sin(pt), Math.cos(yw) * Math.cos(pt)], d)), tg = T;
    if (shake) {
      const a = d * .009;
      e = add(e, [a * (Math.sin(.61 * t + .3) + .4 * Math.sin(1.7 * t + 2)), a * .7 * Math.sin(.83 * t + 1.1), a * Math.sin(.47 * t + 2.2)]);
      tg = add(T, [a * .5 * Math.sin(.71 * t + 1.4), a * .4 * Math.sin(.97 * t + .2), 0]);
    }
    setCam(e, tg);
  }
  const ray = (x, y) => nrm(add(CF, add(sc(CR, (x - VW / 2) / PXU), sc(CU, -(y - VH / 2) / PXU))));
  const hitGround = (x, y) => { const d = ray(x, y); if (d[1] > -1e-4) return null; const tt = -E[1] / d[1]; return { p: ma(E, d, tt), s: PXU / (tt * dot(d, CF)) }; };
  const horizonY = () => { const d = nrm([CF[0], 0, CF[2]]); return VH / 2 - dot(d, CU) / dot(d, CF) * PXU; };

  // ---------- stroke buffer: projected, fogged, depth-sorted, then painted far to near ----------
  const CAP = 1 << 21, SX0 = new Float32Array(CAP), SY0 = new Float32Array(CAP), SX1 = new Float32Array(CAP), SY1 = new Float32Array(CAP);
  const SW = new Float32Array(CAP), SD = new Float32Array(CAP), SC = new Uint32Array(CAP), KEY = new Uint16Array(CAP), ORD = new Uint32Array(CAP), CNT = new Uint32Array(65537);
  let NS = 0, POSE = false, SS = [];
  const HAZE = [12, 13, 26];
  function seg(p, q, w, c, a) {
    if (POSE || NS >= CAP) return;
    const ax = p[0] - E[0], ay = p[1] - E[1], az = p[2] - E[2], bx = q[0] - E[0], by = q[1] - E[1], bz = q[2] - E[2];
    const za = ax * CF[0] + ay * CF[1] + az * CF[2], zb = bx * CF[0] + by * CF[1] + bz * CF[2];
    if (za < NEAR || zb < NEAR) return;
    const sa = PXU / za, sb = PXU / zb;
    const x0 = VW / 2 + (ax * CR[0] + ay * CR[1] + az * CR[2]) * sa, y0 = VH / 2 - (ax * CU[0] + ay * CU[1] + az * CU[2]) * sa;
    const x1 = VW / 2 + (bx * CR[0] + by * CR[1] + bz * CR[2]) * sb, y1 = VH / 2 - (bx * CU[0] + by * CU[1] + bz * CU[2]) * sb;
    const zm = (za + zb) / 2;
    let wp = w * PXU / zm;
    if ((x0 < -wp && x1 < -wp) || (x0 > VW + wp && x1 > VW + wp) || (y0 < -wp && y1 < -wp) || (y0 > VH + wp && y1 > VH + wp)) return;
    if (wp < .7) { a *= wp / .7; wp = .7; }
    if (a < .012) return;
    const f = ss(12, 42, zm) * .88;
    const r = c[0] + (HAZE[0] - c[0]) * f, gg = c[1] + (HAZE[1] - c[1]) * f, b = c[2] + (HAZE[2] - c[2]) * f;
    SX0[NS] = x0; SY0[NS] = y0; SX1[NS] = x1; SY1[NS] = y1; SW[NS] = wp; SD[NS] = zm;
    SC[NS++] = ((cl(r, 0, 255) & 252) << 24 | (cl(gg, 0, 255) & 252) << 16 | (cl(b, 0, 255) & 252) << 8 | Math.round(cl(a) * 63) << 2) >>> 0;
  }
  const CSTR = new Map();
  const colStr = k => { let s = CSTR.get(k); if (!s) { s = `rgba(${k >>> 24},${k >>> 16 & 255},${k >>> 8 & 255},${((k & 255) >> 2) / 63})`; CSTR.set(k, s); } return s; };
  function paint() {
    CNT.fill(0);
    for (let i = 0; i < NS; i++) { const k = 65535 - (cl((Math.log(SD[i]) + 5.4) * 5800, 0, 65535) | 0); KEY[i] = k; CNT[k + 1]++; }
    for (let k = 0; k < 65536; k++) CNT[k + 1] += CNT[k];
    for (let i = 0; i < NS; i++) ORD[CNT[KEY[i]]++] = i;
    g.lineCap = 'round';
    let last = -1;
    for (let n = 0; n < NS; n++) {
      const i = ORD[n], c = SC[i];
      if (c !== last) { g.strokeStyle = colStr(c); last = c; }
      g.lineWidth = SW[i];
      g.beginPath(); g.moveTo(SX0[i], SY0[i]); g.lineTo(SX1[i] + .01, SY1[i]); g.stroke();
    }
  }
  // how many pixels a world unit spans at c, or null when c is off screen
  function LOD(c, rad) {
    if (POSE) return { s: 400 };
    const d = sub(c, E), z = dot(d, CF);
    if (z < -rad) return null;
    if (z < rad * 1.2) return { s: PXU / Math.max(z, rad * .6, NEAR) };
    const s = PXU / z, x = VW / 2 + dot(d, CR) * s, y = VH / 2 - dot(d, CU) * s, rp = rad * s + 30;
    if (x + rp < 0 || x - rp > VW || y + rp < 0 || y - rp > VH) return null;
    return { s };
  }

  // ---------- light and palettes ----------
  const LD = nrm([-.45, .7, .55]);
  let AMB = .36, DIF = .74;
  const GREEN = { stem: [60, 138, 54], leaf: [44, 118, 44], mid: [140, 186, 92], back: [92, 150, 78] };
  function lit(c, n, p, j) {
    const vd = nrm(sub(E, p)), df = Math.max(0, dot(n, LD));
    const sp = Math.max(0, dot(n, nrm(add(LD, vd)))) ** 30 * 80, s = (AMB + DIF * df) * j;
    return [c[0] * s + sp, c[1] * s + sp, c[2] * s + sp];
  }
  const VAR = {
    red: { amb: .6, dif: .5, geo: { p0: .3, pm: 1.45, p1: 2.3, wi: .24, wo: .19, ruf: .2, cup: .3, tw: .4 },
      base: [244, 30, 82], deep: [170, 8, 48], light: [255, 104, 150], edge: [255, 224, 234], throat: [255, 218, 44], throat2: [248, 136, 26],
      back: [240, 150, 176], spot: [118, 0, 30], spots: .8, fuzz: [255, 245, 249], fil: [208, 224, 86],
      anther: [246, 122, 30], stigma: [176, 206, 72], budBase: [150, 200, 60], budTip: [214, 236, 92], budFlat: 1 }
  };
  VAR.yellow = { ...VAR.red, base: [246, 186, 44], deep: [184, 104, 20], light: [255, 226, 110], edge: [255, 244, 222], throat: [255, 120, 36],
    throat2: [250, 154, 40], back: [238, 204, 120], spot: [150, 40, 12], spots: .5, fuzz: [255, 248, 230], anther: [214, 86, 30] };
  VAR.white = { ...VAR.red, amb: .5, dif: .55, base: [236, 234, 226], deep: [150, 156, 146], light: [255, 255, 252], edge: [255, 255, 255],
    throat: [200, 226, 110], throat2: null, back: [222, 230, 206], spots: 0, fuzz: [255, 255, 250], anther: [172, 92, 40] };
  VAR.pink = { ...VAR.red, base: [236, 120, 170], deep: [170, 50, 110], light: [255, 190, 220], edge: [255, 236, 246], throat: [255, 226, 120],
    throat2: null, back: [240, 186, 210], spots: .6 };
  VAR.msg = { ...VAR.red, amb: .8, dif: .42 };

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
  const budCol = (P, u, v, bl) => mix(sc(mix(P.budBase, P.budTip, ss(.3, 1, u)), 1 - .14 * v * v), mix(P.back, P.base, .45), bl * (.35 + .65 * u));

  // ---------- a lily that opens: o = 0 is a closed green bud, o = 1 is fully open ----------
  function lily(key, f, P, o, opt = {}) {
    const L = f.L, ax = nrm(f.a), lod = LOD(f.c, L * 1.9);
    if (!lod || L <= 0) return;
    const px = L * lod.s, kap = POSE ? 1 : Math.max(1, (opt.wmin || 1.15) / (L * .0095 * lod.s)), dim = opt.dim || 1;
    AMB = P.amb; DIF = P.dif;
    const R = RNG(key, 0), [e1, e2] = basis(ax), th0 = R() * TAU, G = P.geo;
    const op = ss(.12, .72, o), bl = opt.blush || 0, hairK = POSE ? 0 : cl((px - 14) / 140) ** 1.5 * (.25 + .75 * ss(.6, 1, o));
    for (let k = 0; k < 6; k++) {
      const inner = k & 1, th = th0 + k * TAU / 6 + R() * .2 - .1;
      const r1 = R(), r2 = R(), r3 = R(), r4 = R(), r5 = R(), ph = R() * TAU;
      const d = add(sc(e1, Math.cos(th)), sc(e2, Math.sin(th))), s0 = crs(ax, d);
      const len = L * (inner ? 1 : 1.04) * (.94 + .11 * r1), hw = len * (inner ? G.wi : G.wo) * (.92 + .16 * r2);
      const pm = G.pm + r3 * .24 - .12, p1 = G.p1 + r4 * .4 - .2, tw = (r5 * 2 - 1) * G.tw;
      // open spine: leaves the throat along the axis, opens flat, then the tip curls back
      const N = px > 120 ? 36 : 14, sp = [];
      let p = ma(f.c, d, .025 * L);
      for (let i = 0; i <= N; i++) {
        const u = i / N, a = Math.min(u / .42, 1);
        const phi = G.p0 + (pm - G.p0) * (1 - (1 - a) ** 2) + (p1 - pm) * Math.max(0, (u - .5) / .5) ** 1.6;
        const t = add(sc(ax, Math.cos(phi)), sc(d, Math.sin(phi))), n0 = crs(t, s0);
        const c = Math.cos(tw * (u - .2)), si = Math.sin(tw * (u - .2));
        sp.push([p, t, add(sc(s0, c), sc(n0, si)), add(sc(n0, c), sc(s0, -si))]);
        p = ma(p, t, len / N);
      }
      const wf = u => Math.sin(Math.PI * u ** .72) ** .85 + .1 * (1 - u) ** 2;
      const br = inner ? 1 : 1.08, bmax = (inner ? 1.2 : 1.35) * Math.PI / 6;
      const at = (u, v) => {
        const x = u * N, i = Math.min(N - 1, x | 0), [q, t, s, n] = sp[i], w = hw * wf(u);
        const off = G.cup * w * v * v + G.ruf * w * Math.sin(u * 15 + ph) * Math.abs(v) ** 2.5;
        const po = add(ma(lin(q, sp[i + 1][0], x - i), s, v * w), sc(n, off)), no = nrm(sub(n, sc(s, 2 * G.cup * v)));
        const b = o >= 1 ? 1 : ease(o * 1.35 - (1 - u) * .35);
        if (b >= 1) return [po, t, s, no];
        // closed: an arc of the bud's skin, wrapped around the axis
        const rb = len * br * (.035 * (1 - u) + .135 * Math.sin(Math.PI * u ** .75) ** .9);
        const be = v * bmax, cb = Math.cos(be), sb = Math.sin(be), rad = add(sc(d, cb), sc(s0, sb));
        const pc = add(ma(f.c, ax, u * len * .97), sc(rad, rb));
        return [lin(pc, po, b), nrm(lin(ax, t, b)), nrm(lin(add(sc(d, -sb), sc(s0, cb)), s, b)), nrm(lin(sc(rad, -1), no, b))];
      };
      const cnt = Math.round(3.6 * 7218 * (hw / len) / (kap * kap)), RS = RNG(key, k, 1);
      for (let m = 0; m < cnt; m++) {
        let u; do u = RS(); while (RS() * 1.05 > wf(u));
        const v = RS() * 2 - 1, jr = RS(), lr = RS(), wr = RS(), ar = RS();
        const [pt, t, , n0] = at(u, v), vd = sub(E, pt), fr = dot(n0, vd) > 0;
        if (POSE) { if (m % 7 === 0) SS.push(pt); continue; }
        let c = fr ? front(P, u, v) : back(P, u, v), n = fr ? n0 : sc(n0, -1);
        if (op < 1) { c = mix(budCol(P, u, v, bl), c, op); n = nrm(add(n, sc(nrm(vd), .8 * (1 - op)))); }
        c = sc(lit(c, n, pt, .86 + .22 * jr), dim);
        const l = len * (.012 + .018 * lr) * kap;
        seg(ma(pt, t, -l / 2), ma(pt, t, l / 2), len * (.007 + .005 * wr) * kap, c, .55 + .35 * ar);
      }
      if (POSE) continue;
      // spots: dark papillae on the inner face
      if (P.spots && kap < 4 && o > .3) {
        const RP = RNG(key, k, 2), ns = Math.round(110 * P.spots / kap), sa = ss(.3, .8, o);
        for (let m = 0; m < ns; m++) {
          const ur = RP(), vr = RP(), sg = RP() < .5 ? -1 : 1, rr = RP(), lr = RP(), jr = RP();
          const u = .08 + .62 * ur ** 1.4, v = sg * (.12 + (.73 - .3 * u) * vr), [pt, t, , n] = at(u, v);
          if (dot(n, sub(E, pt)) <= 0) continue;
          const r = len * (.006 + .01 * rr) * (1 - u * .5) * kap, q = ma(pt, n, .004 * len);
          seg(q, ma(q, t, r * (.2 + lr)), r, sc(lit(P.spot, n, pt, .8 + .4 * jr), dim), .92 * sa);
        }
      }
      // frost: fine hairs combed outward from every edge and tip
      const nh = Math.round(1400 * hairK), RH = RNG(key, k, 3);
      for (let m = 0; m < nh; m++) {
        const tip = RH() < .12, sg = RH() < .5 ? -1 : 1, ur = RH(), vr = RH(), a1 = RH(), a2 = RH(), ru = runitR(RH), lr = RH(), lg = RH() < .1, wr = RH(), ar = RH();
        const u = tip ? .93 + .07 * ur : .03 + .95 * ur ** .8, v = tip ? vr * 2 - 1 : sg * (.92 + .08 * vr), [pt, t, s, n] = at(u, v);
        const dir = nrm(add(add(sc(s, tip ? v * .5 : sg), sc(t, tip ? 1 : a1 * 1.4 - .6)), add(sc(n, a2 * 1.4 - .7), sc(ru, .35))));
        seg(pt, ma(pt, dir, len * (.015 + .06 * lr) * (lg ? 1.8 : 1)), len * (.0025 + .0015 * wr), sc(P.fuzz, dim), (.2 + .35 * ar) * (.5 + .5 * op));
      }
    }
    if (POSE || o < .35) return;
    // stamens arch out of the throat, each tipped with a fuzzy anther; then the pistil
    const so = ss(.35, .95, o);
    if (px * so < 22) {
      const RA = RNG(key, 40);
      for (let j = 0; j < 7; j++) {
        const q = add(ma(f.c, ax, L * .45 * so), sc(runitR(RA), L * .18 * so)), ar = RA();
        seg(q, q, L * .07 * kap * .5, sc(mix(P.anther, P.fil, ar * .4), dim), .9 * so);
      }
      return;
    }
    for (let k = 0; k < 6; k++) {
      const RA = RNG(key, 50 + k), th = th0 + (k + .5) * TAU / 6 + RA() * .3 - .15, d = add(sc(e1, Math.cos(th)), sc(e2, Math.sin(th)));
      const Ls = L * (.6 + .14 * RA()) * so, cf = sc(lit(P.fil, nrm(add(sc(d, .4), ax)), f.c, 1), dim);
      let prev = ma(f.c, ax, .02 * L), last = prev;
      for (let i = 1; i <= 18; i++) {
        const u = i / 18, pt = add(ma(f.c, ax, Ls * (.88 * u - .08 * u * u)), sc(d, Ls * .5 * u ** 1.35));
        seg(prev, pt, L * .011, cf, .95); last = prev; prev = pt;
      }
      const ao = nrm(add(crs(nrm(sub(prev, last)), d), sc(d, RA() * .8 - .4))), la = L * (.05 + .015 * RA()), q = ma(prev, nrm(sub(E, prev)), .0004);
      seg(ma(prev, ao, -la), ma(prev, ao, la), L * .036, sc(P.anther, .55 * dim), .95);
      for (let j = 0; j < 26; j++) {
        const w = RA() * 2 - 1, gq = add(ma(q, ao, w * la * .95), sc(runitR(RA), L * .012 * Math.sqrt(1 - w * w))), l = RA(), wd = RA(), mx = RA(), jj = RA();
        seg(gq, ma(gq, ao, L * (.008 + .012 * l)), L * (.008 + .006 * wd), sc(lit(mix(P.anther, [250, 170, 90], mx * .35), nrm(sub(E, gq)), gq, .9 + .35 * jj), dim), .9);
      }
      for (let j = 0; j < 8; j++) { const gq = add(q, sc(runitR(RA), L * .05)), wd = RA(); seg(gq, gq, L * (.005 + .005 * wd), sc(P.anther, dim), .75); }
    }
    const RQ = RNG(key, 60), bd = basis(ax)[1], Lp = L * (.7 + .1 * RQ()) * so;
    let prev = ma(f.c, ax, .02 * L);
    for (let i = 1; i <= 20; i++) {
      const u = i / 20, pt = add(ma(f.c, ax, Lp * u), sc(bd, Lp * .18 * u * u));
      seg(prev, pt, L * .016, sc(lit(mix(P.fil, [120, 170, 80], .4), nrm(add(sc(bd, .5), ax)), pt, 1), dim), .95); prev = pt;
    }
    for (let j = 0; j < 3; j++) seg(prev, ma(prev, nrm(add(ax, sc(runitR(RQ), 1.2))), L * .022), L * .034, sc(lit(P.stigma, ax, prev, 1.1), dim), .95);
  }

  // ---------- stems and leaves ----------
  function stem(key, p0, p1, p2, r, gr) {
    const B = t => add(add(sc(p0, (1 - t) ** 2), sc(p1, 2 * (1 - t) * t)), sc(p2, t * t));
    const dB = t => add(sc(sub(p1, p0), 2 * (1 - t)), sc(sub(p2, p1), 2 * t));
    if (gr <= 0) return B;
    const len = Math.hypot(...sub(p2, p0)) * 1.15, lod = LOD(B(.5), len * .6 + .1);
    if (!lod) return B;
    const rg = r * (.4 + .6 * ss(0, .6, gr)), kap = POSE ? 1 : Math.max(1, 1.1 / (rg * .45 * lod.s));
    const cnt = Math.round(52 * len / rg / (kap * kap)), RS = RNG(key, 1);
    AMB = .36; DIF = .74;
    for (let m = 0; m < cnt; m++) {
      const t = RS(), ang = RS() * TAU, mr = RS(), jr = RS(), lr = RS(), wr = RS(), ar = RS();
      if (t < 1 - gr) continue;
      const c = B(t), tn = nrm(dB(t)), x = crs(tn, [0, 0, 1]);
      const n1 = Math.hypot(...x) < 1e-3 ? [1, 0, 0] : nrm(x), n2 = crs(tn, n1);
      const nn = add(sc(n1, Math.cos(ang)), sc(n2, Math.sin(ang))), rr = rg * (1 + .35 * t), pt = ma(c, nn, rr);
      if (dot(nn, sub(E, pt)) < 0) continue;
      if (POSE) { if (m % 5 === 0 && pt[1] > .7) SS.push(pt); continue; }
      const col = sc(lit(mix(GREEN.stem, GREEN.mid, mr * .25), nn, pt, .85 + .23 * jr), .45 + .55 * ss(0, .3, pt[1]));
      const l = rr * 1.25 * (.6 + .8 * lr) * kap;
      seg(ma(pt, tn, -l / 2), ma(pt, tn, l / 2), rr * (.35 + .2 * wr) * kap, col, .6 + .3 * ar);
    }
    return B;
  }

  function leaf(key, base, dir, len0, hw0, droop, gr) {
    if (gr <= 0) return;
    const len = len0 * ease(gr), hw = hw0 * ease(gr) ** .7, lod = LOD(ma(base, dir, len * .5), len * .6 + .02);
    if (!lod || len < 1e-3) return;
    const kap = POSE ? 1 : Math.max(1, 1.1 / (len * .0105 * lod.s)), R = RNG(key, 0), tw0 = R() * 1.8 - .9, tw1 = R() * 2.4 - 1.2;
    AMB = .36; DIF = .74;
    const N = 24, sp = [];
    let p = base;
    for (let i = 0; i <= N; i++) {
      const u = i / N, t = nrm(add(dir, [0, -droop * u * 1.6 * ease(gr), 0])), x = crs(t, [0, 0, 1]);
      const s = Math.hypot(...x) < 1e-3 ? [1, 0, 0] : nrm(x), n0 = crs(s, t), c = Math.cos(tw0 + tw1 * u), si = Math.sin(tw0 + tw1 * u);
      sp.push([p, t, add(sc(s, c), sc(n0, si)), add(sc(n0, c), sc(s, -si))]);
      p = ma(p, t, len / N);
    }
    const wf = u => .12 * (1 - u) + Math.sin(Math.PI * u ** .8) ** .9;
    const cnt = Math.round(29000 * (hw0 / len0) / (kap * kap)), RS = RNG(key, 1);
    for (let m = 0; m < cnt; m++) {
      let u; do u = RS(); while (RS() * 1.05 > wf(u));
      const v = RS() * 2 - 1, jr = RS(), lr = RS(), wr = RS(), ar = RS();
      const x = u * N, i = Math.min(N - 1, x | 0), [q, t, s, n0] = sp[i], w = hw * wf(u), av = Math.abs(v);
      const pt = add(ma(lin(q, sp[i + 1][0], x - i), s, v * w), sc(n0, .35 * w * av));
      if (POSE) { if (m % 8 === 0) SS.push(pt); continue; }
      let n = nrm(sub(n0, sc(s, .35 * Math.sign(v)))); const fr = dot(n, sub(E, pt)) > 0;
      if (!fr) n = sc(n, -1);
      let c = fr ? mix(GREEN.leaf, GREEN.mid, (1 - ss(0, .1, av)) * .8) : mix(GREEN.back, GREEN.mid, (1 - ss(0, .1, av)) * .5);
      c = mix(c, GREEN.mid, ss(.85, 1, av) * .35);
      const l = len * (.02 + .025 * lr) * kap;
      seg(ma(pt, t, -l / 2), ma(pt, t, l / 2), len * (.008 + .005 * wr) * kap, lit(c, n, pt, .85 + .23 * jr), .6 + .3 * ar);
    }
  }

  // ---------- wind ----------
  const gust = (x, z, t) => .55 + .45 * Math.sin(.55 * t - .32 * z + .21 * x + 1.3);
  const windAt = (x, z, t) => (.6 * Math.sin(1.35 * t + .45 * x - .25 * z) + .28 * Math.sin(2.3 * t + 1.7 + .8 * x + .3 * z) + .12 * Math.sin(4.3 * t + .5 + 1.9 * x)) * gust(x, z, t);
  const windVec = (p, t) => [windAt(p[0], p[2], t), 0, .35 * windAt(p[0] + 7, p[2] - 3, t * 1.07)];

  // ---------- the bouquet ----------
  let BQ;
  function makeBouquet(seed) {
    const R = seeded(seed), rn = (a, b) => a + (b - a) * R(), J = (v, a) => v + rn(-a, a), Y = 2.55;
    const fl = [
      { c: [-.6, .8, .05], a: [-.55, .32, .78], L: .95, P: 'red' },
      { c: [.6, .22, .25], a: [.38, .04, .93], L: 1, P: 'red' },
      { c: [-.48, -.82, .15], a: [-.3, -.45, .84], L: .92, P: 'red' },
      { c: [.86, -.95, -.1], a: [.55, -.2, .78], L: .8, P: 'yellow' },
      { c: [.22, .92, -.35], a: [.18, 1, -.12], L: .78, P: 'red', bud: true }
    ].map((f, i) => ({ ...f, i, c: [J(f.c[0], .08), J(f.c[1], .08) + Y, J(f.c[2], .08)], a: nrm([J(f.a[0], .12), J(f.a[1], .12), f.a[2]]), L: f.L * rn(.94, 1.05) }));
    const delay = [0, .12, .32, .46, .2];
    for (const f of fl) {
      f.p1 = ma(f.c, f.a, -(f.bud ? .5 : .7) * f.L); f.root = [rn(-.012, .012), 0, rn(-.012, .012)];
      f.g0 = TL.grow + delay[f.i]; f.g1 = f.g0 + TL.growDur; f.o0 = f.bud ? null : TL.open[f.i];
    }
    const leaves = [];
    for (let j = 0; j < 8; j++) {
      const si = j < 4 ? j : R() * 5 | 0, out = Math.sign(fl[si].c[0]) || 1;
      leaves.push({ j, si, t: j < 2 ? rn(.72, .86) : rn(.32, .72), dir: nrm([out * rn(.4, 1), rn(.2, 1), rn(-.6, .15)]), len: rn(.7, 1.05), hw: rn(.06, .085), droop: rn(.3, .7) });
    }
    BQ = { fl, leaves, H: 3.6 };
  }
  function bouquet(t, windOn = true) {
    const main = ease((t - BQ.fl[0].g0) / TL.growDur), amp = windOn ? .17 * ss(.25, 1, main) : 0;
    for (const f of BQ.fl) {
      const gr = ease((t - f.g0) / (f.g1 - f.g0));
      if (gr <= 0) continue;
      const W = sc(windVec(f.c, t), amp * (f.c[1] / BQ.H) ** 2), wob = amp ? .03 * Math.sin(2.1 * t + f.i * 1.7) : 0;
      const c = add(f.c, W), p1 = add(f.p1, sc(W, Math.min(1, f.p1[1] / f.c[1]) ** 2 * .8));
      const B = stem(200 + f.i, c, p1, f.root, .026, gr);
      for (const lf of BQ.leaves) if (lf.si === f.i && gr > 1 - lf.t) {
        const fl = sc(windVec(B(lf.t), t * 1.3 + lf.j), amp * .6);
        leaf(300 + lf.j, B(lf.t), nrm(add(lf.dir, fl)), lf.len, lf.hw, lf.droop, (gr - (1 - lf.t)) / .28);
      }
      const P = VAR[f.P];
      if (gr < 1) {
        const tip = B(1 - gr);
        lily(100 + f.i, { c: tip, a: nrm(lin(nrm(sub(tip, B(Math.min(1, 1 - gr + .01)))), f.a, ss(.6, 1, gr))), L: f.L * (.06 + .94 * ss(0, 1, gr) ** 1.3) }, P, 0, { blush: f.bud ? 0 : ss(f.o0 - 1.8, f.o0 + .3, t) });
      } else {
        const o = f.bud ? 0 : ease((t - f.o0) / TL.openDur);
        lily(100 + f.i, { c, a: nrm(add(add(f.a, sc(W, 1.1)), [wob, 0, 0])), L: f.L }, P, o, { blush: f.bud ? 0 : ss(f.o0 - 1.8, f.o0 + .3, t) });
      }
    }
  }

  // ---------- threads: faint horizontal lines strung between points at the same height ----------
  let THREADS = [];
  function makeThreads(n) {
    const R = RNG(55), bh = .022, bins = new Map();
    SS.forEach((p, i) => { const k = Math.floor(p[1] / bh); if (!bins.has(k)) bins.set(k, []); bins.get(k).push(i); });
    let made = 0, guard = 0;
    while (made < n && guard++ < 400000) {
      const a = SS[R() * SS.length | 0], row = bins.get(Math.floor(a[1] / bh)), b = SS[row[R() * row.length | 0]], zr = R(), gr = R(), wr = R(), ar = R();
      const dx = Math.abs(b[0] - a[0]);
      if (dx < .25 || dx > 1.3) continue;
      const gg = 150 + 95 * gr;
      THREADS.push({ a: [a[0], a[1], Math.min(a[2], b[2]) - .2 - .3 * zr], bx: b[0], w: .002 + .0025 * wr, c: [gg, gg * .96, gg * .97], al: .05 + .13 * ar });
      made++;
    }
  }
  function threads(t) {
    const k = ss(TL.threads[0], TL.threads[1], t) * (1 - ss(6.5, 10, Math.hypot(...sub(E, [0, 2.4, 0]))));
    if (k <= 0) return;
    const amp = .17;
    for (const th of THREADS) {
      const W = sc(windVec([(th.a[0] + th.bx) / 2, 0, th.a[2]], t), amp * (th.a[1] / BQ.H) ** 2), p = add(th.a, W);
      seg(p, [th.bx + W[0], p[1], p[2]], th.w, th.c, th.al * k);
    }
  }

  // ---------- the seed ----------
  const SEED = { c: [0, .03, 0], A: nrm([1, .16, .42]), hl: .075, r1: .046, r2: .04 };
  const beat = x => Math.exp(-((x / .065) ** 2));
  const seedGlow = t => (t < 2.2 ? (.3 + .55 * (beat(t - .55) + .7 * beat(t - .78) + beat(t - 1.35) + .7 * beat(t - 1.58))) * ss(0, .5, t) : 0)
    + 1.25 * Math.exp(-(((t - TL.crack - .06) / .16) ** 2)) + (t > TL.crack ? .8 * Math.exp(-(t - TL.crack) / 1.4) : 0);
  function seedObj(t) {
    const { c, A, hl, r1, r2 } = SEED, lod = LOD(c, hl * 1.3);
    if (!lod) return;
    const B1 = nrm(crs(A, crs([0, 1, 0], A))), B2 = crs(A, B1), pivot = ma(c, B1, -r1 * .9);
    const op = .62 * ease((t - TL.crack) / .7), kap = Math.max(1, 1.1 / (hl * .05 * lod.s)), RS = RNG(5, 1), glow = seedGlow(t);
    AMB = .45; DIF = .7;
    const cnt = Math.round(9000 / (kap * kap));
    for (let m = 0; m < cnt; m++) {
      const uu = RS() * 2 - 1, ang = RS() * TAU, jr = RS(), lr = RS(), wr = RS(), ar = RS(), side = RS() < .5;
      const sq = Math.sqrt(1 - uu * uu), radial = add(sc(B1, Math.cos(ang) * r1), sc(B2, Math.sin(ang) * r2));
      let pt = add(ma(c, A, hl * uu), sc(radial, sq)), n = nrm(add(sc(A, uu / hl), sc(add(sc(B1, Math.cos(ang) / r1), sc(B2, Math.sin(ang) / r2)), sq)));
      const half = Math.sin(ang) >= 0 ? 1 : -1;
      if (side) { pt = ma(pt, n, -.002); n = sc(n, -1); } // inner lining
      if (op > 0) { pt = rot(pt, pivot, A, half * op); n = rot(n, [0, 0, 0], A, half * op); }
      if (dot(n, sub(E, pt)) < 0) continue;
      const top = Math.cos(ang), stripe = .78 + .22 * Math.cos(ang * 11 + uu * 2);
      let col = side ? mix([236, 214, 160], [255, 220, 130], .5 + .5 * top) : sc(mix([112, 72, 38], [176, 124, 66], .5 + .5 * top), stripe);
      col = lit(col, n, pt, .85 + .25 * jr);
      // light leaks out of the seam before it splits, and spills over the inner lining afterwards
      const seam = top > 0 ? Math.exp(-((Math.sin(ang) / .16) ** 2)) : 0;
      col = mix(col, [255, 214, 120], cl((side ? .9 : .55 * seam) * glow * (1 - .4 * Math.abs(uu))));
      const tn = nrm(add(A, sc(B1, (lr - .5) * .2))), l = hl * (.04 + .05 * lr) * kap;
      seg(ma(pt, tn, -l / 2), ma(pt, tn, l / 2), hl * (.03 + .02 * wr) * kap, col, .7 + .25 * ar);
    }
  }

  // ---------- ground, grass and field flowers ----------
  let SOIL = [], GRASS = [], BG = [], MSG = [], FAT = () => false, STARS = [], FLIES = [];
  function buildSoil() {
    const R = RNG(99);
    for (let k = 0; k < OPT.soil; k++) {
      const r = .02 * Math.exp(R() * Math.log(22 / .02)), th = R() * TAU, sz = cl(.0012 + r * .0045, .0008, .02) * (.5 + R()), ang = R() * Math.PI, v = R(), peb = R() < .03, hr = R();
      const lum = peb ? 34 + 40 * v : 9 + 30 * v * v;
      SOIL.push({ p: [r * Math.cos(th), peb ? sz * .3 * hr : 0, r * Math.sin(th)], d: [Math.cos(ang), 0, Math.sin(ang)], sz: peb ? sz * 2 : sz,
        c: [lum * 1.12, lum * .94, lum * .8], a: peb ? .9 : .55 + .4 * hr, peb });
    }
  }
  function soil() {
    AMB = .55; DIF = .5;
    for (const s of SOIL) {
      const q = ma(s.p, s.d, s.sz * (s.peb ? 1 : 1.6));
      seg(s.p, q, s.sz, s.peb ? lit(s.c, [0, 1, 0], s.p, 1) : s.c, s.a);
    }
  }

  function buildField() {
    const R = RNG(88), yh = horizonY(), y0 = Math.max(0, yh + 3);
    for (let k = 0; k < OPT.clumps; k++) {
      const px = -160 + R() * (VW + 320), py = y0 + (VH + 90 - y0) * R(), nb = 3 + (R() * 4 | 0), cr = R();
      const h = hitGround(px, py);
      if (!h) { for (let b = 0; b < nb * 7; b++) R(); continue; }
      const inMsg = FAT(px, py), rr = Math.hypot(h.p[0], h.p[2]);
      for (let b = 0; b < nb; b++) {
        const jx = R() - .5, jz = R() - .5, hr = R(), la = R() * TAU, lk = R(), cv2 = R(), tr = R();
        const H = (15 + 26 * hr) / h.s * (inMsg ? .32 : 1);
        GRASS.push({ p: [h.p[0] + jx * 9 / h.s, 0, h.p[2] + jz * 9 / h.s], h: H, lean: [Math.cos(la) * .35 * lk, Math.sin(la) * .2 * lk], w: H * .075,
          c0: [10 + 8 * cv2, 24 + 14 * cv2, 18 + 8 * cv2], c1: [40 + 30 * cv2 + 20 * cr, 78 + 40 * cv2, 52 + 20 * cv2], t0: TL.field + rr * TL.fieldSpeed + tr * .45 });
      }
    }
    // a scattering of small pale flowers between the words
    const pals = ['white', 'white', 'yellow', 'pink'];
    for (let k = 0; k < OPT.bgFlowers; k++) {
      const px = 20 + R() * (VW - 40), py = y0 + 40 + (VH - y0 - 40) * R(), sz = R(), pr = R(), tr = R(), ax = runitR(R);
      const h = hitGround(px, py);
      if (!h || FAT(px, py) || (px > 230 && px < 850 && py < 960)) continue;
      const L = (9 + 7 * sz) * .62 / h.s, toCam = nrm(sub(E, h.p)), rr = Math.hypot(h.p[0], h.p[2]);
      BG.push({ key: 20000 + k, c: [h.p[0], L * .55, h.p[2]], a: nrm(add(add(sc(toCam, .5), [0, .7, 0]), sc(ax, .25))), L, P: VAR[pals[pr * 4 | 0]], t0: TL.field + rr * TL.fieldSpeed + .5 + tr * 1.1 });
    }
  }
  function grass(t) {
    for (const b of GRASS) {
      const gr = ss(b.t0, b.t0 + .9, t);
      if (gr <= 0) continue;
      const h = b.h * gr, w = windAt(b.p[0], b.p[2], t), wz = .3 * windAt(b.p[0] + 7, b.p[2] - 3, t);
      const tip = [b.p[0] + (b.lean[0] + .42 * w) * h, h * (1 - .12 * Math.abs(w)), b.p[2] + (b.lean[1] + .42 * wz) * h];
      const mid = [b.p[0] + (b.lean[0] + .42 * w) * h * .3, h * .55, b.p[2] + (b.lean[1] + .42 * wz) * h * .3];
      seg(b.p, mid, b.w, b.c0, .95); seg(mid, tip, b.w * .55, b.c1, .9);
    }
  }

  function buildMessage() {
    const m = document.createElement('canvas'); m.width = VW; m.height = VH;
    const x = m.getContext('2d'), lines = OPT.message;
    x.textAlign = 'center'; x.textBaseline = 'alphabetic'; x.fillStyle = '#fff'; x.strokeStyle = '#fff'; x.lineJoin = 'round';
    const font = s => `${s}px "${OPT.font}", "Arial Black", sans-serif`;
    const sizes = lines.map((s, i) => { x.font = font(100); return Math.min(OPT.msgMax[i] || 220, 100 * OPT.msgWidth / x.measureText(s).width); });
    const cap = sizes.map(s => s * .7), gap = 52, tot = cap.reduce((a, b) => a + b, 0) + gap * (lines.length - 1);
    let y = (OPT.msgTop + OPT.msgBottom) / 2 - tot / 2;
    const LS = lines.map((s, i) => { y += cap[i]; const l = { s, size: sizes[i], base: y, top: y - cap[i] }; y += gap; return l; });
    LS.forEach(l => { x.font = font(l.size); x.fillText(l.s, VW / 2, l.base); });
    const ink = x.getImageData(0, 0, VW, VH).data;
    x.lineWidth = 30; LS.forEach(l => { x.font = font(l.size); x.strokeText(l.s, VW / 2, l.base); });
    const fat = x.getImageData(0, 0, VW, VH).data;
    const inside = (D, px, py) => { px |= 0; py |= 0; return px >= 0 && py >= 0 && px < VW && py < VH && D[(py * VW + px) * 4 + 3] > 127; };
    FAT = (px, py) => inside(fat, px, py);
    // distance from each ink pixel to the nearest edge (two-pass chamfer), so flowers can trace each outline first
    const DT = new Float32Array(VW * VH);
    for (let i = 0; i < VW * VH; i++) DT[i] = ink[i * 4 + 3] > 127 ? 1e6 : 0;
    for (let y = 1; y < VH - 1; y++) for (let x = 1; x < VW - 1; x++) {
      const i = y * VW + x; if (!DT[i]) continue;
      DT[i] = Math.min(DT[i], DT[i - 1] + 1, DT[i - VW] + 1, DT[i - VW - 1] + 1.414, DT[i - VW + 1] + 1.414);
    }
    for (let y = VH - 2; y > 0; y--) for (let x = VW - 2; x > 0; x--) {
      const i = y * VW + x; if (!DT[i]) continue;
      DT[i] = Math.min(DT[i], DT[i + 1] + 1, DT[i + VW] + 1, DT[i + VW + 1] + 1.414, DT[i + VW - 1] + 1.414);
    }
    const R = RNG(77);
    LS.forEach((l, li) => {
      x.font = font(l.size);
      const w = x.measureText(l.s).width, x0 = VW / 2 - w / 2 - 10, x1 = VW / 2 + w / 2 + 10, y0 = l.top - l.size * .12, y1 = l.base + l.size * .14;
      const sp = cl(l.size * .062, 9.5, 15), cell = sp * .92 / Math.SQRT2, gw = Math.ceil((x1 - x0) / cell) + 1, gh = Math.ceil((y1 - y0) / cell) + 1;
      const grid = new Int32Array(gw * gh).fill(-1), pts = [], cand = [];
      const tries = Math.round((x1 - x0) * (y1 - y0) / (sp * sp) * 60);
      for (let k = 0; k < tries; k++) {
        const px = x0 + R() * (x1 - x0), py = y0 + R() * (y1 - y0), pr = R();
        const d = px >= 0 && py >= 0 && px < VW && py < VH ? DT[(py | 0) * VW + (px | 0)] : 0;
        if (d < sp * .3) continue;
        cand.push([px, py, Math.abs(d - sp * .5) < sp * .2 ? pr : 1 + pr]);   // outline band first, then the inside
      }
      cand.sort((a, b) => a[2] - b[2]);
      for (const [px, py] of cand) {
        const gx = (px - x0) / cell | 0, gy = (py - y0) / cell | 0;
        let ok = true;
        for (let yy = Math.max(0, gy - 2); yy <= Math.min(gh - 1, gy + 2) && ok; yy++)
          for (let xx = Math.max(0, gx - 2); xx <= Math.min(gw - 1, gx + 2) && ok; xx++) {
            const j = grid[yy * gw + xx];
            if (j >= 0 && Math.hypot(pts[j][0] - px, pts[j][1] - py) < sp * .92) ok = false;
          }
        if (!ok) continue;
        grid[gy * gw + gx] = pts.length; pts.push([px, py]);
      }
      for (const [px, py] of pts) {
        const h = hitGround(px, py);
        if (!h) continue;
        const L = sp * .74 / h.s, toCam = nrm(sub(E, h.p)), jit = runitR(R), tr = R(), dr = R();
        MSG.push({ key: 10000 + MSG.length, c: [h.p[0], L * .45, h.p[2]], a: nrm(add(add(sc(toCam, .6), [0, .55, 0]), sc(jit, .18))), L, sp,
          t0: OPT.msgTimes[li][0] + (px - x0) / (x1 - x0) * OPT.msgTimes[li][1] + tr * .25, dim: .9 + .2 * dr });
      }
    });
  }
  function fieldFlowers(t) {
    for (const f of BG) {
      const k = ss(f.t0, f.t0 + .4, t);
      if (k <= 0) continue;
      const w = windAt(f.c[0], f.c[2], t) * f.L * .5, c = [f.c[0] + w, f.c[1] * (.4 + .6 * k), f.c[2]];
      lily(f.key, { c, a: f.a, L: f.L * (.3 + .7 * k) }, f.P, ease((t - f.t0 - .3) / .9), { wmin: 1.2, dim: .62, blush: ss(f.t0, f.t0 + .5, t) });
    }
    for (const f of MSG) {
      const k = ss(f.t0, f.t0 + .35, t);
      if (k <= 0) continue;
      const w = windAt(f.c[0], f.c[2], t) * f.L * .35, c = [f.c[0] + w, f.c[1] * (.4 + .6 * k), f.c[2]];
      lily(f.key, { c, a: f.a, L: f.L * (.3 + .7 * k) }, VAR.msg, ease((t - f.t0 - .22) / .85), { wmin: 1.25, dim: f.dim, blush: ss(f.t0, f.t0 + .3, t) });
    }
  }

  // ---------- sky, fireflies, glows ----------
  function buildSky() {
    const R = RNG(33);
    for (let k = 0; k < 900; k++) {
      const az = (R() - .5) * 2.2, el = Math.asin(R() * .95) * .9 + .01, b = R() ** 3, f = .6 + 2.4 * R(), ph = R() * TAU, hue = R();
      STARS.push({ d: [Math.sin(az) * Math.cos(el), Math.sin(el), -Math.cos(az) * Math.cos(el)], b: .25 + .75 * b, r: .5 + 1.3 * b, f, ph,
        col: hue < .2 ? '#ffd9c4' : hue < .45 ? '#cfe0ff' : '#ffffff' });
    }
    const R2 = RNG(34);
    for (let k = 0; k < 150; k++) {
      const field = k >= 45, ph = [R2() * TAU, R2() * TAU, R2() * TAU, R2() * TAU], sp = .6 + R2(), px = R2(), py = R2(), hy = R2();
      let p;
      if (!field) p = [(px - .5) * 3.8, .4 + 3.6 * py, (hy - .5) * 2.6];
      else {
        camAt(OPT.layoutT, 0);
        const h = hitGround(px * VW, horizonY() + 60 + py * (VH - horizonY() - 60));
        if (!h) continue;
        p = [h.p[0], .15 + hy * 1.1, h.p[2]];
      }
      FLIES.push({ p, ph, sp, t0: field ? 11.5 + py * 2 : 6.6 + py * 2, r: field ? .028 : .035 });
    }
  }
  const flyPos = (f, t) => add(f.p, [.28 * Math.sin(.37 * t + f.ph[0]) + .1 * Math.sin(1.1 * t + f.ph[3]), .14 * Math.sin(.53 * t + f.ph[1]), .26 * Math.sin(.29 * t + f.ph[2])]);
  const flyB = (f, t) => ss(f.t0, f.t0 + 1.5, t) * (.25 + .75 * ((.5 + .5 * Math.sin(1.3 * t * f.sp + f.ph[3])) ** 2));
  function fliesCore(t) {
    for (const f of FLIES) {
      const b = flyB(f, t);
      if (b < .02) continue;
      const p = flyPos(f, t);
      seg(p, p, f.r * .25, [255, 246, 200], .9 * b);
    }
  }
  function glowAt(p, rad, rgba, flat) {
    const q = proj(p);
    if (q[2] < NEAR) return;
    const r = rad * PXU / q[2];
    if (r < .5 || q[0] + r < 0 || q[0] - r > VW || q[1] + r < 0 || q[1] - r > VH) return;
    g.save(); g.translate(q[0], q[1]);
    if (flat) g.scale(1, Math.max(.08, Math.abs(dot(nrm(sub(p, E)), [0, 1, 0]))));
    const gr = g.createRadialGradient(0, 0, 0, 0, 0, r);
    gr.addColorStop(0, rgba(1)); gr.addColorStop(.35, rgba(.45)); gr.addColorStop(1, rgba(0));
    g.fillStyle = gr; g.fillRect(-r, -r, 2 * r, 2 * r); g.restore();
  }

  function sky(t) {
    const yh = horizonY();
    if (yh > 0) {
      const gr = g.createLinearGradient(0, yh - 1500, 0, yh);
      gr.addColorStop(0, '#020309'); gr.addColorStop(.72, '#080a19'); gr.addColorStop(1, '#191530');
      g.fillStyle = gr; g.fillRect(0, 0, VW, Math.min(VH, yh + 2));
      for (const s of STARS) {
        const z = dot(s.d, CF);
        if (z <= 0) continue;
        const x = VW / 2 + dot(s.d, CR) / z * PXU, y = VH / 2 - dot(s.d, CU) / z * PXU;
        if (x < -4 || x > VW + 4 || y < -4 || y > yh - 2) continue;
        g.globalAlpha = s.b * (.6 + .4 * Math.sin(t * s.f + s.ph)) * ss(0, 160, yh - y) * ss(0, 1.2, t);
        g.fillStyle = s.col; g.beginPath(); g.arc(x, y, s.r, 0, TAU); g.fill();
      }
      g.globalAlpha = 1;
      // the moon, low over the field
      const md = nrm([-.2, .29, -1]), z = dot(md, CF);
      if (z > 0) {
        const x = VW / 2 + dot(md, CR) / z * PXU, y = VH / 2 - dot(md, CU) / z * PXU;
        if (y < yh + 60) {
          g.globalCompositeOperation = 'lighter';
          let gr2 = g.createRadialGradient(x, y, 30, x, y, 420);
          gr2.addColorStop(0, 'rgba(190,190,230,.16)'); gr2.addColorStop(1, 'rgba(190,190,230,0)');
          g.fillStyle = gr2; g.fillRect(x - 420, y - 420, 840, 840);
          g.globalCompositeOperation = 'source-over';
          gr2 = g.createRadialGradient(x - 10, y - 12, 4, x, y, 44);
          gr2.addColorStop(0, '#fbf5e6'); gr2.addColorStop(.8, '#e9e0cb'); gr2.addColorStop(1, '#cfc6b4');
          g.fillStyle = gr2; g.beginPath(); g.arc(x, y, 44, 0, TAU); g.fill();
          [[-12, -6, 16], [11, 9, 12], [6, -17, 8], [-6, 17, 9]].forEach(([a, b, r]) => {
            const m = g.createRadialGradient(x + a, y + b, 0, x + a, y + b, r);
            m.addColorStop(0, 'rgba(140,132,120,.2)'); m.addColorStop(1, 'rgba(140,132,120,0)');
            g.fillStyle = m; g.beginPath(); g.arc(x + a, y + b, r, 0, TAU); g.fill();
          });
        }
      }
      // haze along the horizon
      const hz = g.createLinearGradient(0, yh - 220, 0, yh + 40);
      hz.addColorStop(0, 'rgba(60,40,90,0)'); hz.addColorStop(.8, 'rgba(70,46,96,.22)'); hz.addColorStop(1, 'rgba(70,46,96,0)');
      g.fillStyle = hz; g.fillRect(0, yh - 220, VW, 260);
    }
    const gy = Math.max(0, yh);
    if (gy < VH) {
      const gr = g.createLinearGradient(0, gy, 0, VH);
      gr.addColorStop(0, '#120f1d'); gr.addColorStop(.18, '#0a0910'); gr.addColorStop(1, '#060505');
      g.fillStyle = gr; g.fillRect(0, gy, VW, VH - gy);
    }
  }

  // ---------- frame ----------
  window.initScene = (opt = {}) => {
    Object.assign(OPT, opt);
    makeBouquet(OPT.seed);
    POSE = true; SS = []; camAt(9, 0); bouquet(TL.end, false); POSE = false;
    makeThreads(OPT.threads);
    camAt(OPT.layoutT, 0);
    buildMessage(); buildField(); buildSoil(); buildSky();
    const n = document.createElement('canvas'); n.width = n.height = 256;
    const nx = n.getContext('2d'), id = nx.createImageData(256, 256);
    for (let i = 0; i < id.data.length; i += 4) { const v = Math.random() * 255; id.data[i] = id.data[i + 1] = id.data[i + 2] = v; id.data[i + 3] = 255; }
    nx.putImageData(id, 0, 0); window.__noise = g.createPattern(n, 'repeat');
    return { threads: THREADS.length, msg: MSG.length, grass: GRASS.length, bg: BG.length };
  };

  window.renderFrame = (t, info) => {
    camAt(t);
    g.setTransform(1, 0, 0, 1, 0, 0); g.globalCompositeOperation = 'source-over'; g.globalAlpha = 1;
    sky(t);
    // light on the ground: the seed's glow, then the message's
    g.globalCompositeOperation = 'lighter';
    const sg = seedGlow(t);
    if (sg > .01) glowAt([0, 0, 0], .5, a => `rgba(255,176,80,${(.32 * sg * a).toFixed(3)})`, true);
    for (const f of MSG) {
      const k = ss(f.t0 + .15, f.t0 + 1.1, t);
      if (k > 0) glowAt([f.c[0], 0, f.c[2]], f.L * 2.4, a => `rgba(255,40,100,${(.11 * k * a).toFixed(3)})`, true);
    }
    g.globalCompositeOperation = 'source-over';
    NS = 0;
    soil(); seedObj(t); bouquet(t); threads(t); grass(t); fieldFlowers(t); fliesCore(t);
    const n = NS;
    paint();
    // glows over everything: seed, fireflies
    g.globalCompositeOperation = 'lighter';
    if (sg > .01) {
      glowAt(SEED.c, .16 + .05 * sg, a => `rgba(255,190,90,${(.55 * cl(sg, 0, 1.6) * a).toFixed(3)})`);
      glowAt(SEED.c, .05, a => `rgba(255,236,190,${(.5 * cl(sg, 0, 1.6) * a).toFixed(3)})`);
    }
    for (const f of FLIES) {
      const b = flyB(f, t);
      if (b > .02) glowAt(flyPos(f, t), f.r * 2.2, a => `rgba(255,226,140,${(.45 * b * a).toFixed(3)})`);
    }
    const fl = 1.25 * Math.exp(-(((t - TL.crack - .06) / .16) ** 2));
    if (fl > .01) { g.fillStyle = `rgba(255,190,110,${(.12 * fl).toFixed(3)})`; g.fillRect(0, 0, VW, VH); }
    g.globalCompositeOperation = 'source-over';
    // vignette, grain, and a fade up from black
    let gr = g.createRadialGradient(VW / 2, VH * .48, VH * .26, VW / 2, VH * .5, VH * .78);
    gr.addColorStop(0, 'rgba(0,0,0,0)'); gr.addColorStop(1, 'rgba(0,0,0,.6)');
    g.fillStyle = gr; g.fillRect(0, 0, VW, VH);
    g.globalCompositeOperation = 'overlay'; g.globalAlpha = .06;
    g.setTransform(1, 0, 0, 1, -Math.random() * 256, -Math.random() * 256);
    g.fillStyle = window.__noise; g.fillRect(0, 0, VW + 256, VH + 256);
    g.setTransform(1, 0, 0, 1, 0, 0); g.globalAlpha = 1; g.globalCompositeOperation = 'source-over';
    const fin = 1 - ss(0, .7, t);
    if (fin > 0) { g.fillStyle = `rgba(0,0,0,${fin.toFixed(3)})`; g.fillRect(0, 0, VW, VH); }
    if (info) return n;
    return cv.toDataURL('image/jpeg', .92).slice(23);
  };
}
