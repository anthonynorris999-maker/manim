// A laptop in a dark room, filmed at an angle: code editor on the left, the lily
// bouquet playing in a browser on the right, backlit keyboard below. The bouquet
// sways in the wind and the camera drifts like a handheld phone.
{
  const VW = 1080, VH = 1920, FOC = 2.0, PXU = FOC * VH / 2;
  const cv = document.createElement('canvas'); cv.width = VW; cv.height = VH;
  const g = cv.getContext('2d', { alpha: false });
  let CE, CF, CR, CU;
  const setCam = (E, T) => { CE = E; CF = nrm(sub(T, E)); CR = nrm(crs(CF, [0, 1, 0])); CU = crs(CR, CF); };
  const P = w => { const d = sub(w, CE), z = dot(d, CF); return [VW / 2 + dot(d, CR) / z * PXU, VH / 2 - dot(d, CU) / z * PXU, z]; };

  // the screen is a 3.2 x 2.0 plane leaning back from the hinge
  const TILT = 13 * Math.PI / 180, SR = [1, 0, 0], SU = [0, Math.cos(TILT), -Math.sin(TILT)], SN = crs(SR, SU);
  const S0 = [-1.6, .14, -.02];
  const Sw = (a, b, n = 0) => [S0[0] + a, S0[1] + SU[1] * b + SN[1] * n, S0[2] + SU[2] * b + SN[2] * n];
  const Dk = (x, z, y = 0) => [x, y, z];

  const path = pts => { g.beginPath(); pts.forEach((w, i) => { const p = P(w); i ? g.lineTo(p[0], p[1]) : g.moveTo(p[0], p[1]); }); g.closePath(); };
  const quad = (map, u0, v0, u1, v1) => [map(u0, v0), map(u1, v0), map(u1, v1), map(u0, v1)];
  const rr = (map, u0, v0, u1, v1, r) => {
    const pts = [], cs = [[u1 - r, v1 - r], [u0 + r, v1 - r], [u0 + r, v0 + r], [u1 - r, v0 + r]];
    cs.forEach(([cu, cvv], q) => { for (let k = 0; k <= 4; k++) { const an = (q + k / 4) * Math.PI / 2; pts.push(map(cu + r * Math.cos(an), cvv + r * Math.sin(an))); } });
    return pts;
  };
  const fill = (pts, c) => { path(pts); g.fillStyle = c; g.fill(); };
  const scr = (a, b) => Sw(a, b, .001);

  // text laid on a plane, split into short chunks so each chunk gets its own perspective-correct affine
  function ptext(str, origin, ex, ey, fs, color, font, mono) {
    g.font = `${font.w} 40px ${font.f}`;
    const s = fs / 40, adv = mono ? g.measureText('M').width : 0;
    let x = 0;
    for (let i = 0; i < str.length; i += 5) {
      const ch = str.slice(i, i + 5), w = mono ? adv * ch.length : g.measureText(ch).width;
      if (ch.trim()) {
        const o3 = ma(origin, ex, x * s), o = P(o3), px = P(ma(o3, ex, 40 * s)), py = P(ma(o3, ey, -40 * s));
        g.setTransform((px[0] - o[0]) / 40, (px[1] - o[1]) / 40, (py[0] - o[0]) / 40, (py[1] - o[1]) / 40, o[0], o[1]);
        g.fillStyle = color; g.fillText(ch, 0, 0);
      }
      x += w;
    }
    g.setTransform(1, 0, 0, 1, 0, 0);
    return x * s;
  }
  const MONO = { w: 400, f: '"JetBrains Mono", ui-monospace, monospace' }, SANS = { w: 500, f: 'Inter, system-ui, sans-serif' };
  const stext = (str, a, b, fs, c, font = SANS, mono = false) => ptext(str, scr(a, b), SR, SU, fs, c, font, mono);

  // ---------- static content ----------
  let SCN, CODE, OPT = { caption: ['need FLOWERS?', 'You can CODE them', 'If none is giving you'] };
  const VP = { a0: 1.47, a1: 3.18, b0: .02, b1: 1.66 }, ED = { a0: .02, a1: 1.44 };
  let MAP;
  const KEYROWS = [
    [['esc', 1], ...Array.from({ length: 12 }, (_, i) => ['F' + (i + 1), 1]), ['', 1.5]],
    [['`', 1], ...'1234567890-='.split('').map(c => [c, 1]), ['delete', 1.5]],
    [['tab', 1.5], ...'QWERTYUIOP[]\\'.split('').map(c => [c, 1])],
    [['caps lock', 1.8], ...'ASDFGHJKL;\''.split('').map(c => [c, 1]), ['return', 1.7]],
    [['shift', 2.3], ...'ZXCVBNM,./'.split('').map(c => [c, 1]), ['shift', 2.2]],
    [['fn', 1], ['control', 1], ['option', 1], ['command', 1.25], ['', 5], ['command', 1.25], ['option', 1], ['◀', 1], ['▲', 1], ['▶', 1]]
  ];

  window.initScene = (src, opt = {}) => {
    Object.assign(OPT, opt);
    SCN = grow(OPT.seed || 20261204, 'red', { threadCount: 12000, q: 1 });
    const [x0, y0, x1, y1] = SCN.box, k = (VP.b1 - VP.b0) * 1.14 / (y1 - y0);
    MAP = { k, x0, y0, bw: x1 - x0, bh: y1 - y0, ac: (VP.a0 + VP.a1) / 2 - .02 - k * (x0 + x1) / 2, bc: VP.b0 - .02 - k * y0 };
    const RE = /(\/\/[^\n]*)|\b(const|let|function|for|of|return|if|while|do|new|continue)\b|(\b\d*\.?\d+(?:e\d+)?\b)|([A-Za-z_]\w*)(?=\()/g;
    CODE = src.split('\n').map(line => {
      const toks = []; let last = 0;
      line.replace(RE, (m, c, kw, n, f, at) => {
        if (at > last) toks.push([line.slice(last, at), '#c9d1d9']);
        toks.push([m, c ? '#6a737d' : kw ? '#ff7b9c' : n ? '#79c0ff' : '#d2a8ff']);
        last = at + m.length; return m;
      });
      if (last < line.length) toks.push([line.slice(last), '#c9d1d9']);
      return toks;
    });
    const n = document.createElement('canvas'); n.width = n.height = 256;
    const nx = n.getContext('2d'), id = nx.createImageData(256, 256);
    for (let i = 0; i < id.data.length; i += 4) { const v = Math.random() * 255; id.data[i] = id.data[i + 1] = id.data[i + 2] = v; id.data[i + 3] = 255; }
    nx.putImageData(id, 0, 0); window.__noise = g.createPattern(n, 'repeat');
    return SCN.N;
  };

  // ---------- per frame ----------
  const sway = (t, x) => .6 * Math.sin(1.25 * t + .5 * x) + .3 * Math.sin(2.55 * t + 1.1 + .9 * x) + .12 * Math.sin(5.1 * t + 2.3 + 2 * x);

  function laptop(t) {
    // deck and keyboard
    fill(quad(Dk, -1.7, -.02, 1.7, 2.4), '#0b0b0e');
    path([Dk(-1.7, 2.4), Dk(1.7, 2.4)]); g.strokeStyle = 'rgba(140,140,155,.35)'; g.lineWidth = 2; g.stroke();
    fill(rr((x, z) => Dk(x, z, .002), -1.44, .2, 1.44, 1.3, .03), '#0a1020');
    const KW = 2.76, rowsD = [.1, .175, .175, .175, .175, .175];
    let z = .24;
    KEYROWS.forEach((row, ri) => {
      const units = row.reduce((s, k) => s + k[1], 0), u = KW / units, dz = rowsD[ri];
      let x = -KW / 2;
      for (const [lab, wu] of row) {
        const kx0 = x + .012, kx1 = x + wu * u - .012, kz0 = z + .012, kz1 = z + dz - .012;
        const pts = rr((a, b) => Dk(a, b, .016), kx0, kz0, kx1, kz1, .018);
        fill(pts, '#0e0e12'); g.strokeStyle = 'rgba(140,175,255,.32)'; g.lineWidth = 1.3; g.stroke();
        if (lab) {
          g.shadowColor = 'rgba(150,180,255,.9)'; g.shadowBlur = 7;
          const single = [...lab].length === 1, fs = single ? .062 : .036;
          ptext(lab, Dk(single ? (kx0 + kx1) / 2 - fs * .3 : kx0 + .025, single ? (kz0 + kz1) / 2 + fs * .35 : kz1 - .028, .017), [1, 0, 0], [0, 0, -1], fs, 'rgba(232,240,255,.95)', SANS, false);
          g.shadowBlur = 0;
        }
        x += wu * u;
      }
      z += dz;
    });
    fill(rr((x, zz) => Dk(x, zz, .001), -.66, 1.42, .66, 2.2, .05), '#0d0d10');
    // lid and screen
    fill(rr(Sw, -.08, -.12, 3.28, 2.13, .06), '#08080a');
    path(rr(Sw, -.08, -.12, 3.28, 2.13, .06)); g.strokeStyle = 'rgba(120,120,135,.4)'; g.lineWidth = 2; g.stroke();
    fill(quad(scr, 0, 0, 3.2, 2.0), '#0b0b0e');
    fill(quad(scr, 0, 1.96, 3.2, 2.0), '#1d1d22');
  }

  function editor(t) {
    fill(quad(scr, ED.a0, 0, ED.a1, 1.95), '#16171c');
    fill(quad(scr, ED.a0, 0, ED.a0 + .07, 1.95), '#111216');
    fill(quad(scr, ED.a0, 1.88, ED.a1, 1.95), '#1e1f25');
    stext('lilies.js', ED.a0 + .14, 1.9, .034, '#aeb4bf');
    // faint bouquet showing through the editor
    g.save(); path(quad(scr, ED.a0, 0, ED.a1, 1.88)); g.clip(); g.globalAlpha = .16;
    strokes(t, -1.36, 3, 1); g.globalAlpha = 1; g.restore();
    const LH = .056, fs = .036, start = 128, top = 1.82;
    g.globalAlpha = .74;
    for (let i = 0; i < 33; i++) {
      const line = CODE[start + i]; if (!line) break;
      const b = top - i * LH;
      stext(String(start + i + 1).padStart(3), ED.a0 + .09, b, fs, '#4b5160', MONO, true);
      let a = ED.a0 + .26;
      for (const [s, c] of line) { if (a > ED.a1 + .4) break; a += stext(s, a, b, fs, c, MONO, true); }
    }
    g.globalAlpha = 1;
  }

  function browser(t) {
    const A0 = VP.a0 - .02, A1 = 3.2;
    fill(quad(scr, A0, 1.86, A1, 1.95), '#1c1d21');
    ['#ff5f57', '#febc2e', '#28c840'].forEach((c, i) => fill(rr(scr, A0 + .05 + i * .05, 1.895, A0 + .085 + i * .05, 1.93, .017), c));
    fill(rr(scr, A0 + .22, 1.86, A0 + .82, 1.94, .02), '#2b2c31');
    stext('Lily strokes', A0 + .27, 1.885, .032, '#e3e5e8');
    stext('×', A0 + .76, 1.885, .034, '#9aa0a6');
    stext('+', A0 + .87, 1.884, .04, '#9aa0a6');
    fill(quad(scr, A0, 1.67, A1, 1.86), '#2b2c31');
    ['‹', '›', '↻'].forEach((s, i) => stext(s, A0 + .06 + i * .09, 1.79, .05, '#c4c7cc'));
    fill(rr(scr, A0 + .34, 1.765, A1 - .1, 1.835, .035), '#1d1e22');
    stext('localhost:5500/lilies.html', A0 + .42, 1.788, .036, '#d5d8dc');
    ['Dashboard', 'Sketches', 'Docs', 'Music', 'Reading list'].forEach((s, i, arr) => {
      const a = A0 + .08 + i * .33;
      fill(rr(scr, a, 1.69, a + .03, 1.72, .006), ['#4d8cf5', '#f28b82', '#81c995', '#fdd663', '#c58af9'][i]);
      stext(s, a + .05, 1.693, .028, '#c4c7cc');
    });
    fill(quad(scr, A0, 0, A1, 1.67), '#000000');
  }

  // the bouquet strokes, swayed in the wind, painted onto the screen plane
  function strokes(t, shift = 0, step = 1, ghost = 0) {
    const { N, order, X0, Y0, X1, Y1, WD, COL, GR, GROUPS } = SCN, M = MAP;
    const n = Math.min(N, Math.round(N * (t >= OPT.paint ? 1 : sine(t / OPT.paint))));
    const amp = .05 * M.bh * (.8 + .2 * Math.sin(.4 * t)), y0 = M.y0, H = M.bh;
    const bend = (x, y) => { const h = cl((y - y0) / H, 0, 1.2); return amp * sway(t, x) * h * h; };
    const GP = GROUPS.map(([ax, ay], i) => {
      const o = bend(ax, ay), th = -o / H * 1.4 + .025 * Math.sin(2.1 * t + i * 1.7);
      return [ax, ay, o, Math.cos(th), Math.sin(th)];
    });
    // screen plane (a, b) -> camera space is affine, so precompute it
    const D0 = sub(Sw(0, 0, .002), CE);
    const cx0 = dot(D0, CR), cxa = dot(SR, CR), cxb = dot(SU, CR);
    const cy0 = dot(D0, CU), cya = dot(SR, CU), cyb = dot(SU, CU);
    const cz0 = dot(D0, CF), cza = dot(SR, CF), czb = dot(SU, CF);
    const ac = M.ac + shift, bc = M.bc, k = M.k;
    for (let i = 0; i < n; i += step) {
      const j = order[i], gi = GR[j];
      let xa = X0[j], ya = Y0[j], xb = X1[j], yb = Y1[j];
      if (gi === 0) { xa += bend(xa, ya); xb += bend(xb, yb); }
      else {
        const [ax, ay, o, c, s] = GP[gi], dxa = xa - ax, dya = ya - ay, dxb = xb - ax, dyb = yb - ay;
        xa = ax + c * dxa - s * dya + o; ya = ay + s * dxa + c * dya;
        xb = ax + c * dxb - s * dyb + o; yb = ay + s * dxb + c * dyb;
      }
      const a0 = ac + k * xa, b0 = bc + k * ya, a1 = ac + k * xb, b1 = bc + k * yb;
      const za = cz0 + cza * a0 + czb * b0, zb = cz0 + cza * a1 + czb * b1;
      g.strokeStyle = COL[j];
      g.lineWidth = Math.max(.6, WD[j] * k * PXU / za);
      g.beginPath();
      g.moveTo(VW / 2 + (cx0 + cxa * a0 + cxb * b0) / za * PXU, VH / 2 - (cy0 + cya * a0 + cyb * b0) / za * PXU);
      g.lineTo(VW / 2 + (cx0 + cxa * a1 + cxb * b1) / zb * PXU + .01, VH / 2 - (cy0 + cya * a1 + cyb * b1) / zb * PXU);
      g.stroke();
    }
  }
  const sine = x => x <= 0 ? 0 : x >= 1 ? 1 : (1 - Math.cos(Math.PI * x)) / 2;

  function camera(t) {
    const E0 = OPT.eye || [-.49, 2.15, 3.37], T0 = OPT.target || [.3, .72, 0];
    const push = .035 * sine(t / 14);
    const E = [E0[0] + .035 * Math.sin(.61 * t + .3) + .012 * Math.sin(1.7 * t + 2), E0[1] + .025 * Math.sin(.83 * t + 1.1) + .01 * Math.sin(2.1 * t),
      E0[2] + .03 * Math.sin(.47 * t + 2.2)];
    const T = [T0[0] + .02 * Math.sin(.71 * t + 1.4), T0[1] + .015 * Math.sin(.97 * t + .2), T0[2]];
    setCam(lin(E, T, push), T);
  }

  window.renderFrame = t => {
    camera(t);
    g.setTransform(1, 0, 0, 1, 0, 0); g.globalCompositeOperation = 'source-over'; g.globalAlpha = 1;
    g.fillStyle = '#030304'; g.fillRect(0, 0, VW, VH);
    g.lineCap = 'round'; g.lineJoin = 'round';
    laptop(t); editor(t); browser(t);
    g.save(); path(quad(scr, 0, 0, 3.2, 1.95)); g.clip(); strokes(t); g.restore();
    // light from the flowers spilling onto the keys, and a faint glare on the glass
    const hp = P(Sw(2.3, 0));
    g.globalCompositeOperation = 'lighter';
    let gr = g.createRadialGradient(hp[0], hp[1] + 140, 20, hp[0], hp[1] + 140, 620);
    gr.addColorStop(0, 'rgba(255,60,110,.09)'); gr.addColorStop(1, 'rgba(255,60,110,0)');
    g.fillStyle = gr; g.fillRect(0, 0, VW, VH);
    g.save(); path(quad(scr, 0, 0, 3.2, 2.0)); g.clip();
    gr = g.createLinearGradient(0, 0, VW, VH * .6);
    gr.addColorStop(.25, 'rgba(255,255,255,0)'); gr.addColorStop(.42, 'rgba(255,255,255,.035)'); gr.addColorStop(.6, 'rgba(255,255,255,0)');
    g.fillStyle = gr; g.fillRect(0, 0, VW, VH); g.restore();
    g.globalCompositeOperation = 'source-over';
    // caption
    if (OPT.caption.length) {
      g.font = '600 66px "Roboto Condensed", "Arial Narrow", sans-serif'; g.textAlign = 'center'; g.textBaseline = 'alphabetic';
      g.shadowColor = 'rgba(0,0,0,.75)'; g.shadowBlur = 10; g.fillStyle = '#ffffff';
      OPT.caption.forEach((s, i) => g.fillText(s, VW * .47, VH * .705 + i * 74));
      g.shadowBlur = 0; g.textAlign = 'start';
    }
    // vignette and a little sensor grain
    gr = g.createRadialGradient(VW / 2, VH * .45, VH * .25, VW / 2, VH * .5, VH * .75);
    gr.addColorStop(0, 'rgba(0,0,0,0)'); gr.addColorStop(1, 'rgba(0,0,0,.55)');
    g.fillStyle = gr; g.fillRect(0, 0, VW, VH);
    g.globalCompositeOperation = 'overlay'; g.globalAlpha = .07;
    g.setTransform(1, 0, 0, 1, -Math.random() * 256, -Math.random() * 256);
    g.fillStyle = window.__noise; g.fillRect(0, 0, VW + 256, VH + 256);
    g.setTransform(1, 0, 0, 1, 0, 0); g.globalAlpha = 1; g.globalCompositeOperation = 'source-over';
    return cv.toDataURL('image/jpeg', .92).slice(23);
  };
  OPT.paint = 2.2;
}
