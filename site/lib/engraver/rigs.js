// The specimens. Each rig takes genes (numbers read from a real Cambrian genome) and returns draw(stage, view, pose).
import { clamp, lerp } from './util.js'
import { tube, patch, eye, lineCount, v3, n1, n2, smooth, rad, TAU, CORAL, GREEN, OCHRE, ROSE, SAGE } from './engine.js'
const { sin, cos, PI, max, min, pow, abs, sqrt } = Math
const bez = (a, b, c, d, u) => { const m = 1 - u; return [0, 1, 2].map((i) => m * m * m * a[i] + 3 * m * m * u * b[i] + 3 * m * u * u * c[i] + u * u * u * d[i]) }
const dome = (u, p = 2) => pow(max(0, 1 - pow(abs(2 * u - 1), p)), 1 / p)
const hues = (chain) => (chain === 'solana' ? { main: CORAL, soft: ROSE, trim: OCHRE } : { main: GREEN, soft: SAGE, trim: OCHRE })

/** A chain of points that starts at p0 heading along angle a0 (in the x-z plane, 0 = towards the tail) and turns by bend(s). */
function chain(p0, len, n, bend, side = () => 0) { const pts = [p0]; let p = p0; for (let i = 1; i <= n; i++) { const s = (i - 0.5) / n, a = bend(s); p = [p[0] - (cos(a) * len) / n, side(i / n), p[2] - (sin(a) * len) / n]; pts.push(p) } return pts }
const onChain = (pts, s) => { const f = clamp(s) * (pts.length - 1), i = min(pts.length - 2, Math.floor(f)); return v3.lerp(pts[i], pts[i + 1], f - i) }

// ------------------------------------------------------------------ Waptia: momentum
/** genes: limbs (max daily trades), rings (look-back / 20 min), tail (stop-loss, 1 = 5 %), shell (position size, 1 = 50 %), feeler (strategist interval, 1 = 8 h), eye (model), chain */
export function waptia(g) {
  const { limbs = 6, rings = 12, tail = 1, shell = 1, feeler = 1, eyeSize = 1, seed = 1, chain: ch = 'solana' } = g, hue = hues(ch), bodyLen = 0.036 * rings
  return (st, V, q = {}) => {
    const reach = []; let flukeAt = null; const S = V.s, sp = st.spacing, { t = 0, flex = 0, beat = 0.35, rate = 1.1, gaze = [0, 0], stalk = 0, feel = 0, tailFan = 0, tailTint = null, limbMark = null, ringMark = null, limbCount = null, extra = null, limbTint = null, shellTint = null, ringTint = null, fade = 1 } = q, w = t * TAU * rate, id = seed * 100
    const J = (len, k = 1) => lineCount(len * S, sp * k)
    // body axis: rigid under the shell, then free
    const nose = [0.44, 0, 0.0], total = 0.36 + bodyLen
    const pts = chain(nose, total, 30, (s) => 0.05 + flex * 1.9 * smooth(0.36, 1.05, s) - 0.20 * smooth(0.62, 1, s) * (1 - abs(flex)) + 0.05 * sin(w - s * 5) * smooth(0.4, 1, s))
    const S0 = 0.30 / total, end = onChain(pts, 1), pre = onChain(pts, 0.96), dir = v3.norm(v3.sub(end, pre))
    const far = 0.62
    const feelerAt = (side) => { const L = 0.70 * feeler, sw = 0.10 * sin(w * 0.55 + side) + feel, a = [0.445, side * 0.018, 0.018], pp = []; for (let i = 0; i <= 26; i++) { const u = i / 26, lag = 0.055 * sin(w * 0.55 - u * 3.2 + side) * u; pp.push(bez(a, [0.62, side * 0.05, 0.10 + sw * 0.3], [0.60 - 0.05 * side, side * 0.08, 0.33 + sw * 0.7], [0.60 - L, side * 0.12, 0.27 + 0.03 * side + sw * 1.1], u).map((x, k) => (k === 2 ? x + lag : x))) } return pp }
    const drawFeeler = (side, f) => { const g = tube(V, feelerAt(side), (u) => { const r = lerp(0.0066, 0.0016, pow(u, 0.7)) * (1 - 0.93 * smooth(0.84, 1, u)); return [r, r] }, { J: J(0.78 * feeler, 0.95), K: 4, id: id + 1 + side }); st.surface(g, { tint: hue.trim, wash: 0.5, wash2: 0, fade: f, max: 0.5, t0: 0.12, outline: 1.15, cross: false, dots: false, ends: [0, 0] }) }
    const drawEye = (side, f) => { const b = [0.43, side * 0.02, 0.012], up = 0.055 + 0.012 * sin(w * 0.4 + side * 2), a = rad(38 + stalk * 34 - side * 12), e = [b[0] + cos(a) * 0.056, b[1] + side * 0.018, b[2] + sin(a) * up]; const g = tube(V, [b, v3.lerp(b, e, 0.5), e], (u) => { const r = 0.0085 + 0.004 * u; return [r, r] }, { J: J(0.06, 0.8), K: 6, id: id + 5 + side }); st.surface(g, { tint: hue.soft, fade: f, outline: 1.4, ends: [0, 0.8] }); const p = V.p(e); eye(st, p[0], p[1], 0.0232 * eyeSize * S, { gaze: [gaze[0], gaze[1]], id: id + side, tint: OCHRE }); return p }
    // gills: one pair per trade it may make in a day. A jointed shaft with a comb of blades behind it.
    const gapN = 0.066 * (6 / max(5, limbs)), gapNow = extra ? lerp(0.066 * (6 / (limbs + 1)), gapN, smooth(0.1, 0.9, extra.p)) : gapN
    const gill = (k, side, f, dz = 0, da = 0, dx = 0) => {
      const n = limbs, u0 = k / max(1, n - 1), gap = gapNow, x = 0.225 - gap * k + dx, base = [x, side * 0.030, -0.036 + 0.018 * u0 + dz], len = 0.262 - 0.05 * pow(abs(u0 - 0.4), 1.5) - 0.03 * u0, ph = w - k * 0.85 - (side < 0 ? 0.6 : 0)
      const pts2 = [base]; let p = base; const N = 10, A = []; for (let i = 1; i <= N; i++) { const u = i / N, a = rad(78) - 0.62 * u - beat * sin(ph - u * 1.25) * (0.4 + 0.9 * u) + da; A.push(a); p = [p[0] - (cos(a) * len) / N, base[1] + side * 0.05 * u, p[2] - (sin(a) * len) / N]; pts2.push(p) }
      if (side > 0 && dz === 0) reach[k] = pts2; const M = 22
      for (let i = M - 1; i >= 0; i--) { const u = 0.16 + 0.83 * (i / (M - 1)), b = onChain(pts2, u), aa = A[min(N - 1, Math.floor(u * N))] - 0.62 + 0.22 * u - 0.10 * beat * cos(ph - u), L = 0.072 * (0.45 + 0.75 * sin(PI * pow(u, 0.9) * 0.92)), d = [-cos(aa), 0, -sin(aa)], nn = [d[2], 0, -d[0]], wd = 0.0047
        const gg = patch(V, (a, v) => { const h = (a - 0.5) * 2 * wd * pow(sin(PI * (0.10 + 0.88 * v)), 0.7); return [b[0] + d[0] * L * v + nn[0] * h, b[1] + side * 0.003, b[2] + d[2] * L * v + nn[2] * h - 0.014 * v * v] }, { J: 2, K: 7, id: id + 40 + k * 20 + i }); st.surface(gg, { tint: hue.trim, wash: 0.5, wash2: 0, lift: 0, fade: f, outline: 0.95, ends: [1, 1], sides: [0.5, 1], lines: '0', cross: false, dots: false, rims: null }) }
      const gg = tube(V, pts2, (u) => { const r = lerp(0.0118, 0.0036, pow(u, 0.8)); return [r, r] }, { J: J(len, 0.85), K: 6, up: [1, 0, 0], id: id + 20 + k }); st.surface(gg, { tint: limbTint || ((limbMark && limbMark.k === k) || (limbCount !== null && side > 0 && k === Math.floor(limbCount / 1.6)) ? hue.trim : hue.main), force: !!limbTint && dz === 0, wash: limbTint ? 1 : 0.8, fade: f, outline: 1.35, ends: [0, 0.8], ao0: 0.3 })
    }
    const fluke = (side, f) => {
      const L = 0.185 * tail, spread = side * (0.20 + tailFan * 0.4), b = v3.add(end, v3.mul(dir, -0.02)), a0 = Math.atan2(-dir[2], -dir[0]) + spread, seg = [0.27, 0.30, 0.43]; let p = b, a = a0
      const segs = seg.map((s, i) => { const q0 = p, len = L * s; a += side * 0.07 * i + 0.10 * sin(w - 5.2 - i * 0.7); const d = [-cos(a), 0, -sin(a)]; p = v3.add(p, v3.mul(d, len)); if (side < 0 && i === 1) flukeAt = v3.add(q0, v3.mul(d, len * 0.45)); return { q0, d, len, i } })
      for (const { q0, d, len, i } of segs.reverse()) {
        const wd = [0.0145, 0.0200, 0.0225][i] * (0.75 + 0.25 * tail), up = v3.norm([-d[2], 0.42, d[0]]), prof = (u) => (i === 2 ? pow(sin(PI * (0.20 + 0.795 * u)), 0.75) : 0.66 + 0.34 * smooth(0, 0.85, u)), at = (u, v) => { const h = (v - 0.5) * 2 * wd * prof(u); return [q0[0] + d[0] * len * u * 1.1 + up[0] * h, q0[1] + side * 0.02 + up[1] * h + 0.010 * (1 - 4 * (v - 0.5) ** 2), q0[2] + d[2] * len * u * 1.1 + up[2] * h] }
        if (i > 0 && !st.shadowPaths) for (const v of [0, 1]) for (let m = 0; m < 13; m++) { const u = 0.12 + 0.9 * (m / 12), A1 = V.p(at(min(1, u), v)), B0 = at(min(1, u), v), o = v ? 1 : -1, B1 = V.p([B0[0] + up[0] * o * 0.012 + d[0] * 0.018, B0[1], B0[2] + up[2] * o * 0.012 + d[2] * 0.018]); st.stroke([A1, [lerp(A1[0], B1[0], 0.5), lerp(A1[1], B1[1], 0.5) + 0.6], B1], (x) => 0.95 * f * (1 - 0.8 * x), m + i * 31, 0.2) }
        const gg = patch(V, at, { J: J(len, 0.95), K: 12, id: id + 70 + i + side }); st.surface(gg, { tint: tailTint || hue.main, force: !!tailTint, wash: tailTint ? 0.95 : 0.7, fade: f, outline: 1.5, ends: [0.7, i === 2 ? 1 : 1.3], lines: 'j', ao0: 0.35, rims: [[0.5, 1.0, 0.04, 0.9]] })
      }
    }
    const lost = (side, f) => { if (extra && extra.p < 1) gill(limbs, side, f * (1 - smooth(0.42, 0.95, extra.p)), -0.001 - 0.075 * extra.p ** 1.5, -0.62 * extra.p, -0.30 * extra.p ** 1.35) }
    drawFeeler(-1, far * 0.9); drawEye(-1, far); lost(-1, far * 0.8); for (let k = limbs - 1; k >= 0; k--) gill(k, -1, far * 0.8)
    fluke(-1, far); fluke(1, 1); lost(1, 1); for (let k = limbs - 1; k >= 0; k--) gill(k, 1, 1)
    // body rings: look-back window, one ring per 20 minutes
    const rad0 = (s) => lerp(0.066, 0.025, pow(clamp((s - S0) / (1 - S0)), 0.85))
    for (let i = rings - 1; i >= 0; i--) {
      const a = S0 + ((1 - S0) * i) / rings, b = S0 + ((1 - S0) * (i + 1)) / rings + 0.012, R = rad0(a), pp = [0, 0.25, 0.5, 0.75, 1].map((k) => onChain(pts, lerp(a, min(1, b), k)))
      const gg = tube(V, pp, (u) => { const r = R * (0.915 + 0.115 * sin(PI * pow(u, 1.35)) + 0.045 * u - 0.07 * pow(max(0, u - 0.88) / 0.12, 2)) * (i === rings - 1 && u > 0.7 ? 1 - 0.5 * pow((u - 0.7) / 0.3, 2) : 1); return [r, r * 0.86] }, { J: J(0.036, 0.92), K: 18, near: true, id: id + 100 + i, bow: (u) => -0.0085 * u })
      const lit = ringMark !== null && abs(ringMark * (rings + 2) - i - 1) < 1.3; st.surface(gg, { tint: lit ? hue.trim : ringTint || hue.main, force: !!ringTint, wash: lit ? 1 : ringTint ? (i % 2 ? 0.95 : 0.8) : i % 2 ? 0.74 : 0.5, fade, outline: 1.6, ends: [0, 1.2], ao0: 0.5, pattern: (u, v) => 0.05 * smooth(0.6, 1, v) })
    }
    // small mouth limbs
    for (let k = 3; k >= 0; k--) { const b = [0.375 - k * 0.026, 0.024, -0.035], a = rad(48 + 10 * sin(w * 1.3 - k)), m = [b[0] + 0.055 * cos(a), 0.034, b[2] - 0.055 * sin(a)], e = [m[0] - 0.012, 0.034, m[2] - 0.050]; const gg = tube(V, [b, v3.lerp(b, m, 0.55), m, e], (u) => { const r = lerp(0.0088, 0.0018, u); return [r, r] }, { J: J(0.11, 0.9), K: 5, up: [1, 0, 0], id: id + 150 + k }); st.surface(gg, { tint: hue.trim, wash: 0.55, outline: 1.2, ends: [0, 0.6], cross: false }) }
    drawFeeler(1, 1)
    // head, then the near eye
    { const gg = tube(V, [[0.36, 0, -0.004], [0.41, 0, -0.004], [0.455, 0, -0.012]], (u) => { const r = 0.036 * (1 - 0.75 * u * u); return [r, r * 0.9] }, { J: J(0.095, 0.9), K: 12, near: true, id: id + 160 }); st.surface(gg, { tint: hue.soft, outline: 1.6, ends: [0, 1] }) }
    const ep = drawEye(1, 1)
    // the shell
    const Lx = 0.375 * (0.86 + 0.14 * shell), H = (u) => 0.080 * pow(sin(PI * (0.10 + 0.80 * u)), 0.6) * (0.80 + 0.24 * u) * shell, D = (u) => 0.098 * pow(sin(PI * (0.07 + 0.87 * u)), 0.72) * (0.74 + 0.34 * u) * shell
    const g0 = tube(V, [0, 0.2, 0.4, 0.6, 0.8, 1].map((u) => [0.415 - Lx * u, 0, 0.004 + 0.006 * sin(PI * u)]), (u) => [H(u), 0.082 * pow(sin(PI * (0.10 + 0.80 * u)), 0.5)], { J: J(Lx, 1), K: 26, near: true, phi: () => [-1.2, 2.62], id: id + 170 })
    { const K1 = g0.K + 1; for (let j = 0; j <= g0.J; j++) { const u = j / g0.J, c = V.p([0.415 - Lx * u, 0, 0.004 + 0.006 * sin(PI * u)]), dn = V.d([0, 0, -1]), bk = V.d([-1, 0, 0]); for (let k = 0; k <= g0.K; k++) { const v = k / g0.K, o = j * K1 + k; // stretch the belly side down to the shell's lower rim, notch the back edge
      const below = (g0.X[o] - c[0]) * dn[0] + (g0.Y[o] - c[1]) * dn[1]; if (below > 0) { const m = (D(u) / H(u) - 1) * below; g0.X[o] += dn[0] * m; g0.Y[o] += dn[1] * m }
      const nt = (0.030 * pow(u, 5) * -sin(PI * clamp(v * 1.05)) + 0.022 * pow(1 - u, 4) * sin(PI * clamp(v * 0.9 + 0.05)) * -1) * S; g0.X[o] += bk[0] * nt; g0.Y[o] += bk[1] * nt } } }
    st.surface(g0, { tint: shellTint || hue.main, force: !!shellTint, wash: shellTint ? 0.95 : 0.78, outline: 2.3, ends: [1, 1.1], sides: [1, 1.15], spec: 0.3, stipple: 420, rims: [[0.925, 1.15, 0.05, 0.95]], pattern: (u, v) => 0.16 * smooth(0.055, 0.0, abs(v - 0.93)) - 0.05 * smooth(0.3, 0.5, v) * smooth(0.75, 0.5, v) + 0.05 * sin(u * 9 + v * 3) * smooth(0.2, 0.6, v) })
    return { eye: ep, tail: V.p(v3.add(end, v3.mul(dir, 0.14 * tail))), fluke: V.p(flukeAt), tailMid: V.p(v3.add(end, v3.mul(dir, 0.07 * tail))), limb: (k, u = 0.7) => V.p(onChain(reach[k], u)), ring: (i) => V.p(onChain(pts, S0 + ((1 - S0) * (i + 0.5)) / rings)), shell: V.p([0.415 - Lx * 0.5, 0, 0.07]), pts }
  }
}

/** A body axis seen from above: starts at the nose (x0) and runs to the tail, bending sideways by yaw(s) (radians) and up/down by lift(s). */
function spine(x0, len, n, yaw, lift = () => 0) {
  const P = [[x0, 0, lift(0)]], H = [yaw(0)]; let p = P[0]
  for (let i = 1; i <= n; i++) { const s = (i - 0.5) / n, a = yaw(s); p = [p[0] - (cos(a) * len) / n, p[1] - (sin(a) * len) / n, lift(i / n)]; P.push(p); H.push(yaw(i / n)) }
  return { P, at(s) { const f = clamp(s) * n, i = min(n - 1, Math.floor(f)), t = f - i, c = v3.lerp(P[i], P[i + 1], t), a = lerp(H[i], H[i + 1], t), T = [cos(a), sin(a), 0], N = [-sin(a), cos(a), 0]; return { c, T, N, a, put: (x, y, z) => [c[0] + T[0] * x + N[0] * y, c[1] + T[1] * x + N[1] * y, c[2] + z] } } }
}

// ------------------------------------------------------------------ Anomalocaris: yield rotation, seen from above
/** genes: lobes (5 + rebalance hours), claws (spine length on the arms, from the minimum yield difference), eyeSize, chain */
export function anomalocaris(g) {
  const { lobes = 11, claws = 1, eyeSize = 1, seed = 1, chain: ch = 'solana' } = g, hue = hues(ch)
  return (st, V, q = {}) => {
    const S = V.s, sp = st.spacing, { t = 0, rate = 0.9, wave = 0.35, flex = 0, gaze = [0, 0], gaze2 = null, look = 0, look2 = null, curl = 0, tail = 0, fade = 1, lobeTint = null, breathe = 0 } = q, w = t * TAU * rate, id = seed * 1000
    const J = (len, k = 1) => lineCount(len * S, sp * k), D = V.ay[2] > 0 ? 1 : -1 // which side leans to the viewer
    const ax = spine(0.30, 0.74, 28, (s) => flex * 1.5 * smooth(0.1, 1, s) + 0.035 * sin(w * 0.5 - s * 4) * s, (s) => 0.012 * sin(w - s * 5) * s)
    const bodyW = (s) => 0.086 * (1 - 0.70 * pow(s, 1.15)) * (0.86 + 0.14 * smooth(0, 0.16, s)), bodyH = (s) => 0.050 * (1 - 0.66 * pow(s, 1.2))
    // ---- tail fan: three pairs of blades and a middle one, stacked like cards
    const fan = (k, side) => {
      const base = ax.at(0.93 + 0.02 * k), ang = (side ? side * (0.26 + 0.33 * k + 0.10 * tail) : 0) + 0.05 * sin(w * 0.5 - 4 + k), L = [0.235, 0.225, 0.19][k] || 0.2, wd = [0.034, 0.038, 0.037][k] || 0.03, rise = 0.34 - 0.10 * k + 0.12 * sin(w - 5 + k) * wave
      const f = (u, v0) => { const v = 1 - pow(1 - v0, 1.5), h = (u - 0.5) * 2 * wd * pow(sin(PI * (0.12 + 0.88 * pow(v, 0.8))), 0.75), x = -L * v, a = ang + side * 0.16 * v; return base.put(x * cos(a) + h * sin(a), -x * sin(a) + h * cos(a), 0.012 + L * v * rise * 0.6 - 0.010 * k + 0.010 * (1 - 4 * (u - 0.5) ** 2)) }
      const gg = patch(V, f, { J: J(wd * 2, 0.8), K: 18, id: id + 10 + k * 2 + (side > 0 ? 1 : 0) }); st.surface(gg, { tint: k === 1 ? hue.soft : hue.main, wash: 0.72, fade, outline: 1.6, ends: [1, 1.15], sides: [0, 0], contrast: 0.7, base: -0.02, cross: false, dots: false, pattern: (u, v) => 0.26 * Math.exp(-v * 4) + 0.14 * smooth(0.10, 0, abs(u - 0.5)) })
    }
    for (const k of [2, 1, 0]) { fan(k, -1); fan(k, 1) }
    // ---- swimming lobes: a wave runs from the head to the tail
    const lobe = (i, side) => {
      const n = lobes, s = 0.012 + 0.87 * (i / (n - 1)), A = ax.at(s), u0 = i / (n - 1), span = 0.236 * pow(sin(PI * (0.215 + 0.63 * pow(u0, 0.86))), 0.95) * (1 - 0.14 * u0), chord = 0.150 * (1 - 0.36 * u0) * pow(11 / max(9, n), 0.5), ph = w - i * 0.62, up = 0.16 + wave * sin(ph), up2 = up + wave * 0.75 * cos(ph), sweep = 0.082 + 0.050 * u0 + 0.02 * sin(ph) * wave
      const yr = bodyW(s) * 0.62
      const f = (u, v0) => { const v = 1 - pow(1 - v0, 1.7), c = chord * pow(max(0, 1 - pow(v, 1.9)), 0.60), xl = chord * 0.46 - sweep * pow(v, 1.35) * 1.2, a = lerp(up, up2, v * v), y = yr + span * v * cos(a * 0.8), z = -0.012 + span * v * sin(a) * 0.62 + 0.022 * sin(PI * u) * (1 - 0.6 * v) - 0.02 * u * v; return A.put(xl - c * u, side * y, z) }
      const gg = patch(V, f, { J: J(chord, 0.80), K: 24, id: id + 40 + i * 2 + (side > 0 ? 1 : 0) }); const near = side * D > 0 ? 1 : 0.92
      st.surface(gg, { tint: lobeTint || (i % 2 ? hue.soft : hue.main), wash: 0.72, fade: fade * near, outline: 1.8, ends: [1.0, 1.15], sides: [0, 0], max: 0.6, base: 0.10, tmax: 0.78, dots: false, pattern: (u, v) => 0.30 * Math.exp(-v * 5.5) + 0.16 * smooth(0.66, 1, u) * (1 - 0.4 * v) - 0.12 * smooth(0.8, 1, v) - 0.08 * smooth(0.45, 0.25, abs(u - 0.28)) * smooth(0.15, 0.4, v) })
    }
    for (let i = lobes - 1; i >= 0; i--) { lobe(i, -D); lobe(i, D) }
    // ---- trunk: one ring for each pair of lobes, each tucked under the one before
    for (let i = lobes - 1; i >= 0; i--) {
      const a = (0.95 * i) / lobes, b = min(1, (0.95 * (i + 1)) / lobes + 0.022), pp = [0, 0.25, 0.5, 0.75, 1].map((k) => { const A = ax.at(lerp(a, b, k)); return v3.add(A.c, [0, 0, 0.004]) }), Rw = bodyW((a + b) / 2), Rh = bodyH((a + b) / 2)
      const gg = tube(V, pp, (u) => { const r = 0.90 + 0.13 * sin(PI * pow(u, 1.25)) + 0.03 * u - 0.10 * pow(max(0, u - 0.86) / 0.14, 2); return [Rh * r * (1 + 0.04 * breathe), Rw * r] }, { J: J(0.74 * (b - a), 0.92), K: 20, id: id + 100 + i, bow: (u) => -0.018 * u * (1 - 0.5 * i / lobes) })
      st.surface(gg, { tint: hue.main, wash: i % 2 ? 0.8 : 0.62, fade, outline: 1.65, ends: [0, 1.25], sides: [0.9, 1.1], ao0: 0.52, spec: 0.12, pattern: (u, v) => 0.14 * smooth(0.055, 0, abs(v - 0.5)) + 0.06 * smooth(0.12, 0.02, abs(v - 0.27)) + 0.06 * smooth(0.12, 0.02, abs(v - 0.73)) })
    }
    // ---- arms: thirteen joints, spines underneath, curled in front of the head
    const arm = (side, f) => {
      const n = 13, L = 0.375, pts = []; let p = [0.425, side * 0.050, -0.012], a = side * 0.44; const beatA = 0.10 * sin(w * 0.5 + side * 0.5)
      pts.push(p); for (let i = 1; i <= n; i++) { const u = i / n; a -= side * (0.030 + 0.40 * pow(u, 2.1) + (curl + beatA) * 0.14 * u); const k = ((L / n) * (1.25 - 0.62 * u)); p = [p[0] + cos(a) * k, p[1] + sin(a) * k, -0.012 - 0.040 * u * u]; pts.push(p) }
      const dirs = pts.map((_, i) => v3.norm(v3.sub(pts[min(n, i + 1)], pts[max(0, i - 1)])))
      const r = (u) => lerp(0.0320, 0.0055, pow(u, 0.85))
      if (!st.shadowPaths) for (let i = 1; i < n; i++) { // the spines, inside of the curve
        const u = i / n, d = dirs[i], nn = [-d[1] * -side, d[0] * -side, 0], len = (i % 2 ? 0.046 : 0.026) * (1 - 0.40 * u) * claws, b = v3.add(pts[i], v3.mul(nn, r(u) * 0.8)), tip = v3.add(b, v3.add(v3.mul(nn, len), v3.mul(d, len * 0.42)))
        const gg = tube(V, [b, v3.lerp(b, tip, 0.5), tip], (v) => { const q2 = 0.0062 * (1 - 0.92 * v) * (1 - 0.4 * u); return [q2, q2] }, { J: J(len, 0.8), K: 4, up: [0, 0, 1], id: id + 200 + i }); st.surface(gg, { tint: hue.trim, wash: 0.75, wash2: 0, fade: f, outline: 1.15, ends: [0, 0], cross: false, dots: false })
      }
      for (let i = n - 1; i >= 0; i--) { const u = i / n, pp = [pts[i], v3.lerp(pts[i], pts[i + 1], 0.55), v3.lerp(pts[i], pts[i + 1], 1.12)], R0 = r(u); const gg = tube(V, pp, (v) => { const k = 0.86 + 0.20 * sin(PI * pow(v, 1.3)) + 0.03 * v; return [R0 * k * 0.92, R0 * k] }, { J: J(L / n * (1.25 - 0.62 * u), 0.85), K: 9, id: id + 230 + i + (side > 0 ? 20 : 0), bow: (v) => 0.010 * v * (1 - u) }); st.surface(gg, { tint: i % 2 ? hue.main : hue.soft, wash: 0.78, fade: f, outline: 1.5, ends: [0.3, 1.05], ao0: 0.42 }) }
    }
    arm(-D, fade); arm(D, fade)
    // ---- eyes on stalks
    const eyeOut = []
    for (const side of [-D, D]) {
      const lk = side === D ? look : look2 ?? look, b = [0.355, side * 0.060, 0.010], e = [0.355 - 0.010 * cos(lk) + 0.092 * sin(lk) + 0.006 * sin(w * 0.35 + side), side * (0.060 + 0.092 * cos(lk) + 0.010 * sin(lk)), 0.030], gg = tube(V, [b, v3.lerp(b, e, 0.5), e], (u) => { const r = 0.026 - 0.006 * u; return [r, r] }, { J: J(0.09, 0.85), K: 9, id: id + 260 + side }); st.surface(gg, { tint: hue.soft, wash: 0.7, fade, outline: 1.5, ends: [0, 0.8], ao0: 0.3 })
      const p = V.p(e); eye(st, p[0], p[1], 0.0375 * eyeSize * S, { gaze: side === D ? gaze : gaze2 || gaze, id: id + side, tint: OCHRE }); eyeOut.push(p)
    }
    // ---- head shield
    { const pp = [0.478, 0.44, 0.40, 0.355, 0.31, 0.272].map((x, i) => [x, 0, 0.012 + 0.010 * sin((i / 5) * PI)]); const gg = tube(V, pp, (u) => { const r = pow(sin(PI * (0.055 + 0.80 * u)), 0.62); return [0.058 * r, 0.090 * r] }, { J: J(0.206, 0.92), K: 24, id: id + 280 }); st.surface(gg, { tint: hue.main, wash: 0.85, fade, outline: 2.0, ends: [1, 1.35], sides: [1, 1.1], spec: 0.35, stipple: 260, pattern: (u, v) => 0.12 * smooth(0.05, 0, abs(v - 0.5)) * smooth(0.1, 0.4, u) + 0.24 * smooth(0.90, 1.0, u), rims: null }) }
    return { eyes: eyeOut, head: V.p([0.36, 0, 0.05]), tail: V.p(ax.at(1).c), nose: V.p([0.48, 0, 0]) }
  }
}

// shared small parts
const J_ = (V, st, len, k = 1) => lineCount(len * V.s, st.spacing * k)
function limb(st, V, pts, r0, r1, o = {}) { const len = pts.reduce((a, p, i) => (i ? a + Math.hypot(...v3.sub(p, pts[i - 1])) : 0), 0), r = o.r || ((u) => lerp(r0, r1, pow(u, 0.8)) * (r1 < 0.0029 ? 1 - 0.92 * smooth(0.84, 1, u) : 1)); const gg = tube(V, pts, (u) => { const x = r(u); return Array.isArray(x) ? x : [x, x] }, { J: J_(V, st, len, o.jk || 0.86), K: o.K || 7, up: o.up || [1, 0, 0], id: o.id || 1, near: o.near, bow: o.bow || 0 }); st.surface(gg, { outline: 1.4, ends: [0, 0.9], wash: 0.75, ...o }); return gg }
/** a flat blade from base along dir, width wd, with an optional curve */
function blade(st, V, base, dir, wide, len, wd, o = {}) { const { curve = [0, 0, 0], shape = (v) => pow(sin(PI * (0.14 + 0.86 * v)), 0.8), swell = 0.3 } = o; const n3 = v3.norm(v3.cross(dir, wide)); const gg = patch(V, (u, v0) => { const v = 1 - pow(1 - v0, 1.4), h = (u - 0.5) * 2 * wd * shape(v), c = v * v * len, k = swell * wd * (1 - 4 * (u - 0.5) ** 2); return [0, 1, 2].map((i) => base[i] + dir[i] * len * v + wide[i] * h + curve[i] * c + n3[i] * k) }, { J: max(4, J_(V, st, wd * 2, o.jk || 0.8)), K: o.K || 12, id: o.id || 1 }); st.surface(gg, { outline: 1.4, ends: [1, 1.15], sides: [0, 0], contrast: 0.75, cross: false, dots: false, wash: 0.75, ...o }); return gg }

// ------------------------------------------------------------------ Opabinia: yield rotation on the other chain. Five eyes and a trunk.
export function opabinia(g) {
  const { lobes = 11, claws = 1, eyeSize = 1, seed = 2, chain: ch = 'base' } = g, hue = hues(ch)
  return (st, V, q = {}) => {
    const { t = 0, rate = 0.8, wave = 0.4, flex = 0, gaze = [0, 0], trunk = 0, fade = 1 } = q, w = t * TAU * rate, id = seed * 1000
    const pts = chain([0.27, 0, 0.02], 0.62, 26, (s) => -0.10 + 0.34 * s + flex * s * 1.4 + 0.07 * sin(w - s * 5)), at = (s) => onChain(pts, s), dirAt = (s) => v3.norm(v3.sub(at(min(1, s + 0.02)), at(max(0, s - 0.02))))
    const R = (s) => 0.078 * (1 - 0.66 * pow(s, 1.25)) * (0.80 + 0.2 * smooth(0, 0.2, s))
    // tail fan
    const e = at(0.97), d = dirAt(0.99)
    for (const [k, side] of [[2, -1], [2, 1], [1, -1], [1, 1], [0, -1], [0, 1]]) { const lift = 0.95 - 0.36 * k + 0.05 * sin(w - 5), dir = v3.norm([d[0] * cos(lift) - d[2] * sin(lift) * 0, side * (0.22 + 0.16 * k), d[2] + sin(lift) * 0.95]); blade(st, V, e, dir, v3.norm([0.35, side * 0.2, 0.55 - 0.3 * k]), 0.165 - 0.016 * k, 0.034, { id: id + 10 + k * 2 + (side > 0), tint: k % 2 ? hue.soft : hue.main, fade: fade * (side > 0 ? 1 : 0.8), pattern: (u, v) => 0.22 * Math.exp(-v * 4) }) }
    const lobe = (i, side) => {
      const n = lobes, s = 0.03 + 0.84 * (i / (n - 1)), c = at(s), d = dirAt(s), u0 = i / (n - 1), span = 0.150 * pow(sin(PI * (0.24 + 0.58 * u0)), 0.8), chord = 0.098 * (1 - 0.25 * u0), ph = w - i * 0.62, a = 1.02 + (side > 0 ? 0 : 0.16) + wave * 0.5 * sin(ph), a2 = a + wave * 0.45 * cos(ph), r = R(s)
      const f = (u, v0) => { const v = 1 - pow(1 - v0, 1.7), cc = chord * pow(max(0, 1 - pow(v, 2.1)), 0.6), xl = chord * 0.45 - 0.075 * pow(v, 1.3), aa = lerp(a, a2, v), y = side * (r * 0.55 + span * v * cos(aa)), z = -r * 0.30 - span * v * sin(aa) + 0.012 * sin(PI * u); const x = xl - cc * u; return [c[0] - d[0] * x, y, c[2] - d[2] * x + z] }
      st.surface(patch(V, f, { J: J_(V, st, chord, 0.78), K: 20, id: id + 40 + i * 2 + (side > 0) }), { tint: i % 2 ? hue.soft : hue.main, wash: 0.72, fade: fade * (side > 0 ? 1 : 0.75), outline: 1.7, ends: [1, 1.15], sides: [0, 0], base: 0.08, tmax: 0.85, dots: false, pattern: (u, v) => 0.34 * Math.exp(-v * 5) + 0.16 * smooth(0.66, 1, u) - 0.12 * smooth(0.8, 1, v) })
    }
    for (let i = lobes - 1; i >= 0; i--) lobe(i, -1)
    for (let i = lobes - 1; i >= 0; i--) lobe(i, 1)
    for (let i = lobes - 1; i >= 0; i--) { const a = 0.96 * i / lobes, b = min(1, 0.96 * (i + 1) / lobes + 0.024), Rm = R((a + b) / 2); const gg = tube(V, [0, .25, .5, .75, 1].map((k) => at(lerp(a, b, k))), (u) => { const r = Rm * (0.90 + 0.13 * sin(PI * pow(u, 1.25)) - 0.10 * pow(max(0, u - 0.86) / 0.14, 2)); return [r, r * 0.95] }, { J: J_(V, st, 0.62 * (b - a), 0.92), K: 18, near: true, id: id + 100 + i, bow: (u) => -0.012 * u }); st.surface(gg, { tint: hue.main, wash: i % 2 ? 0.8 : 0.64, fade, outline: 1.6, ends: [0, 1.25], ao0: 0.5, spec: 0.12 }) }
    // the trunk: a ringed hose with a claw
    const T0 = [0.315, 0, -0.012], tp = [T0]; { let p = T0, a = -0.95 - 0.12 * sin(w * 0.6) - 0.16 * min(0, trunk); const n = 20, L = 0.42; for (let i = 1; i <= n; i++) { const u = i / n; a += (0.050 + 0.155 * u) * (trunk < 0 ? 1 + 0.42 * trunk : 1) + max(0, trunk) * 0.05 + 0.03 * sin(w * 0.6 - u * 4); p = [p[0] + cos(a) * L / n, 0.02 * u, p[2] + sin(a) * L / n]; tp.push(p) } }
    { const n = tp.length - 1, d2 = v3.norm(v3.sub(tp[n], tp[n - 1])), per = [-d2[2], 0, d2[0]]; for (const sd of [-1, 1]) { const b = tp[n], m = v3.add(b, v3.add(v3.mul(d2, 0.034), v3.mul(per, sd * 0.026))), e2 = v3.add(b, v3.add(v3.mul(d2, 0.078), v3.mul(per, sd * (0.006 + 0.012 * (1 + sin(w * 0.8)))))); limb(st, V, [b, v3.lerp(b, m, 0.6), m, v3.lerp(m, e2, 0.6), e2], 0.0100, 0.0012, { id: id + 150 + sd, tint: hue.trim, fade, outline: 1.3 }); } }
    limb(st, V, tp, 0, 0, { r: (u) => lerp(0.0225, 0.0130, u) * (0.93 + 0.07 * abs(sin(u * PI * 17))), up: [0, 1, 0], K: 10, jk: 0.75, id: id + 160, tint: hue.soft, wash: 0.8, fade, outline: 1.6, pattern: (u, v) => 0.24 * pow(abs(cos(u * PI * 17)), 6) })
    // head and five eyes
    const eyes = []; const E = [[0.255, -0.038, 0.062, 0.021], [0.300, -0.030, 0.050, 0.018], [0.275, 0, 0.080, 0.0225], [0.312, 0.026, 0.044, 0.018], [0.265, 0.040, 0.052, 0.0225]]
    const doEye = ([x, y, z, r], i) => { const b = [x - 0.01, y * 0.6, 0.035], e3 = [x + 0.006 * sin(w * 0.4 + i * 2), y * 1.25, z + 0.022]; limb(st, V, [b, v3.lerp(b, e3, 0.5), e3], 0.0105, 0.0085, { id: id + 170 + i, tint: hue.soft, fade, outline: 1.3, up: [1, 0, 0] }); const p = V.p(e3); eye(st, p[0], p[1], r * eyeSize * V.s, { gaze, id: id + i, tint: OCHRE }); eyes.push(p) }
    doEye(E[0], 0); doEye(E[1], 1)
    { const gg = tube(V, [[0.225, 0, 0.018], [0.27, 0, 0.016], [0.31, 0, 0.006], [0.345, 0, -0.012]], (u) => { const r = 0.066 * pow(sin(PI * (0.30 + 0.63 * u)), 0.7); return [r, r * 0.95] }, { J: J_(V, st, 0.13, 0.9), K: 18, near: true, id: id + 180 }); st.surface(gg, { tint: hue.main, wash: 0.82, fade, outline: 1.9, ends: [0.9, 1.1], spec: 0.25 }) }
    doEye(E[2], 2); doEye(E[3], 3); doEye(E[4], 4)
    return { eyes, head: V.p([0.29, 0, 0.03]), claw: V.p(tp[tp.length - 1]) }
  }
}

// ------------------------------------------------------------------ Hallucigenia: liquidity provision. It walks on tentacles under a row of spikes.
/** genes: spine (range width, 1 = 21 %), size */
export function hallucigenia(g) {
  const { spine: sl = 1, pairs = 7, eyeSize = 1, seed = 3, chain: ch = 'solana' } = g, hue = hues(ch)
  return (st, V, q = {}) => {
    const { t = 0, rate = 0.55, gaze = [0, 0], flex = 0, fade = 1, step = 1, slump = 0 } = q, w = t * TAU * rate, id = seed * 1000
    const pts = chain([0.40, 0, 0.055 - 0.05 * slump], 0.80, 30, (s) => -0.10 * cos(s * 4.2) - 0.55 * smooth(0.22, 0, s) + 0.42 * smooth(0.82, 1, s) + 0.05 * sin(w * 2 - s * 6) + flex * 2.4 * (s - 0.3)), at = (s) => onChain(pts, s), up = (s) => { const d = v3.sub(at(min(1, s + 0.02)), at(max(0, s - 0.02))); return v3.norm([d[2], 0, -d[0]]) }
    const S = (k) => 0.24 + 0.68 * (k / (pairs - 1)), R = (s) => 0.047 * (0.74 + 0.26 * smooth(0, 0.3, s)) * (1 - 0.40 * smooth(0.8, 1, s)) * pow(max(0.02, 1 - pow(max(0, s - 0.9) / 0.1, 2.4)), 0.5) * (1 + 0.07 * cos((s - 0.24) / 0.68 * (pairs - 1) * TAU))
    const spike = (k, side) => { const s = S(k), u = up(s), b = v3.add(at(s), [0, side * 0.020, R(s) * 0.55]), lean = -0.36 + 0.10 * k / pairs + 0.05 * sin(w * 2 - k * 0.8), L = 0.285 * sl * (0.84 + 0.16 * sin(PI * (k + 0.6) / pairs)), d = v3.norm([u[0] + lean, side * 0.26, u[2]]); const m = v3.add(b, v3.mul(d, L * 0.5)), e = v3.add(b, v3.add(v3.mul(d, L), [-0.035, 0, 0.0])); limb(st, V, [b, m, e], 0, 0, { r: (x) => 0.0150 * (1 - 0.94 * pow(x, 0.9)) * (x < 0.06 ? 1.25 : 1), id: id + 20 + k * 2 + (side > 0), tint: hue.trim, wash: 0.8, fade: fade * (side > 0 ? 1 : 0.72), jk: 0.95, ends: [1, 0], outline: 1.5 }) }
    const leg = (k, side) => {
      const s = S(k) - 0.012, b = v3.add(at(s), [0, side * 0.018, -R(s) * 0.55]), ph = w - k * 0.9 + (side > 0 ? 0 : PI), sw = step * 0.062 * cos(ph), h = step * max(0, sin(ph)) * 0.050, ground = -0.165, foot = [b[0] + 0.010 + sw, side * 0.050, ground + h], knee = [b[0] + 0.024 + sw * 0.25, side * 0.040, lerp(b[2], ground + h, 0.55)]
      const pp = []; for (let i = 0; i <= 12; i++) pp.push(bez(b, [b[0] + 0.012, side * 0.03, b[2] - 0.07], knee, foot, i / 12)); for (const c of [-1, 1]) { const e = [foot[0] + 0.016 + c * 0.007, foot[1], foot[2] - 0.016]; if (!st.shadowPaths) st.stroke([V.p(foot), V.p([foot[0] + 0.012 + c * 0.012, foot[1], foot[2] - 0.004]), V.p(e)], (x) => 2.4 * st.lw * (1 - 0.8 * x), k + c, 0) }
      limb(st, V, pp, 0.0165, 0.0070, { id: id + 50 + k * 2 + (side > 0), tint: hue.soft, fade: fade * (side > 0 ? 1 : 0.72), up: [1, 0, 0], jk: 0.85, pattern: (u) => 0.12 * pow(abs(cos(u * PI * 9)), 8) }) }
    for (let k = pairs - 1; k >= 0; k--) { spike(k, -1); leg(k, -1) }
    for (let k = 0; k < 3; k++) for (const side of [-1]) { const b = at(0.10 + 0.045 * k), e = [b[0] + 0.02 + 0.018 * sin(w * 1.4 + k), side * 0.03, b[2] - 0.105 + 0.012 * k]; limb(st, V, [b, [b[0] + 0.022, side * 0.03, b[2] - 0.05], e], 0.0062, 0.0018, { id: id + 80 + k, tint: hue.trim, fade: fade * 0.75, outline: 1.1, cross: false }) }
    { const gg = tube(V, pts, (u) => { const r = R(u); return [r, r * 0.95] }, { J: J_(V, st, 0.80, 0.9), K: 16, near: true, id: id + 100 }); st.surface(gg, { tint: hue.main, wash: 0.8, fade, outline: 1.8, ends: [0, 1.2], spec: 0.15, pattern: (u, v) => 0.10 * pow(abs(cos(u * PI * 26)), 10) }) }
    for (let k = 0; k < 3; k++) { const b = at(0.10 + 0.045 * k), e = [b[0] + 0.03 + 0.018 * sin(w * 1.4 + k + 2), 0.03, b[2] - 0.11 + 0.012 * k]; limb(st, V, [[b[0], 0.02, b[2] - 0.02], [b[0] + 0.026, 0.03, b[2] - 0.06], e], 0.0066, 0.0018, { id: id + 90 + k, tint: hue.trim, fade, outline: 1.1, cross: false }) }
    // head
    const h = pts[0], hd = v3.norm(v3.sub(pts[0], pts[3])); { const c = (x) => v3.add(h, v3.mul(hd, x)); const gg = tube(V, [c(-0.05), c(0), c(0.045), c(0.085)], (u) => { const r = 0.047 * pow(sin(PI * (0.26 + 0.68 * u)), 0.75); return [r, r * 0.95] }, { J: J_(V, st, 0.135, 0.9), K: 16, near: true, id: id + 120 }); st.surface(gg, { tint: hue.main, wash: 0.88, fade, outline: 1.9, ends: [0.6, 1.1], spec: 0.25 }) }
    const p = V.p([h[0] + hd[0] * 0.030, 0.045, h[2] + hd[2] * 0.03 + 0.010]); eye(st, p[0], p[1], 0.0175 * eyeSize * V.s, { gaze, id, tint: OCHRE })
    for (let k = pairs - 1; k >= 0; k--) { spike(k, 1) } for (let k = pairs - 1; k >= 0; k--) leg(k, 1)
    return { eyes: [p], head: V.p(h) }
  }
}

// ------------------------------------------------------------------ Wiwaxia: liquidity provision on the other chain. A dome of overlapping scales.
/** genes: spine (range width, 1 = 13 %) */
export function wiwaxia(g) {
  const { spine: sl = 1, eyeSize = 1, seed = 4, chain: ch = 'base', size = 1 } = g, hue = hues(ch)
  return (st, V, q = {}) => {
    const { t = 0, rate = 0.5, fade = 1, gaze = [0, 0], bristle = 0, hump = 0 } = q, w = t * TAU * rate, id = seed * 1000
    const br = 1 + 0.025 * sin(w * 2) + hump * 0.1, LX = 0.36, HZ = 0.235 * br, WY = 0.20
    const P = (a, b, r = 1) => { /* a: 0 front .. 1 back, b: 0 rim .. 1 top */ const x = LX * cos(PI * a), e = pow(max(0, 1 - (x / LX) ** 2), 0.5), th = b * PI / 2, creep = 0.010 * sin(w * 2 - a * 5) * (1 - b); return [x * (0.55 + 0.45 * cos(th * 0.9)) * r + creep - 0.02 * b, (WY * e * cos(th) + 0.03) * r, (HZ * sin(th) * (0.62 + 0.38 * e) + 0.0) * r - 0.09] }
    const row = 9
    const spikeAt = (k, n, side) => { const a = 0.14 + 0.74 * (k / (n - 1)), b0 = P(a, side > 0 ? 0.66 : 1.36), b = [b0[0], b0[1], b0[2]], L = 0.215 * sl * (0.70 + 0.42 * sin(PI * (0.15 + 0.75 * k / (n - 1)))) * (1 - 0.04 * bristle), d = v3.norm([-0.55 * (a - 0.42) * 1.9 * (1 + 0.75 * bristle) - 0.06, side * (0.36 + 0.20 * bristle), 1]); blade(st, V, b, d, v3.norm([1, 0, 0.2 + 0.5 * (a - 0.5)]), L, 0.0165, { id: id + 300 + k * 2 + (side > 0), curve: [-0.34 + 0.26 * bristle + 0.03 * sin(w * 2 - k), 0, 0], shape: (v) => pow(max(0, 1 - pow(v, 1.5)), 0.7) * (0.72 + 0.28 * sin(PI * min(1, v * 2))), tint: hue.trim, wash: 0.8, fade: fade * (side > 0 ? 1 : 0.72), jk: 0.62, pattern: (u, v) => 0.30 * smooth(0.18, 0, abs(u - 0.5)) + 0.25 * Math.exp(-v * 9) }) }
    const n = 9; for (let k = n - 1; k >= 0; k--) spikeAt(k, n, -1)
    // the body under the scales
    { const gg = patch(V, (u, v) => { const p = P(1 - u, 1.55 - v * 1.55, 0.95); return p }, { J: J_(V, st, 0.72, 1.1), K: 12, id: id + 1 }); st.surface(gg, { tint: hue.main, wash: 0.8, fade, outline: 1.4, base: 0.25, cross: false }) }
    // scales, lower rows first, each row from the back to the front
    for (let r = 0; r < row; r++) { const m = 17 - Math.round(r * 0.6); for (let i = m - 1; i >= 0; i--) { const a = Math.acos(clamp(1 - 2 * ((i + (r % 2 ? 0.5 : 0) + 0.35) / (m + 0.2)), -1, 1)) / PI * 0.55 + 0.45 * ((i + (r % 2 ? 0.5 : 0) + 0.35) / (m + 0.2)), b = 0.08 + 1.24 * (r / (row - 1)); if (a > 0.99) continue; const o = P(a, b, 1.0), dn = P(a, max(-0.12, b - 0.27), 1.04), fw = P(max(0, a - 0.03), b, 1.0), d0 = v3.sub(dn, o), len = Math.hypot(...d0) * (r === 0 ? 0.95 : 1.12) + 0.012, d = v3.norm([d0[0] - 0.020 * (a > 0.2 ? 1 : -0.6), d0[1], d0[2]]), wide = v3.norm(v3.sub(fw, o)); blade(st, V, o, d, wide, len, 0.0300 * (1 - 0.02 * r) * (0.55 + 0.50 * sin(PI * clamp(a, 0.06, 0.94))), { id: id + 10 + r * 20 + i, shape: (v) => pow(max(0, 1 - pow(v, 3.2)), 0.6) * (0.66 + 0.40 * sin(PI * (0.12 + 0.62 * v))), jk: 0.62, K: 8, swell: 0.5, tint: (i + r) % 3 === 0 ? hue.soft : hue.main, wash: 0.70 + 0.12 * ((i * 7 + r * 3) % 3) / 2, fade, outline: 1.25, contrast: 1, base: 0.02 + 0.14 * (1 - b), pattern: (u, v) => 0.42 * Math.exp(-v * 5.5) + 0.12 * smooth(0.12, 0, abs(u - 0.5)) }) } }
    for (let k = n - 1; k >= 0; k--) spikeAt(k, n, 1)
    const p0 = P(0.02, 0.16), p = V.p([p0[0] + 0.004, p0[1] + 0.02, p0[2]]); eye(st, p[0], p[1], 0.0160 * eyeSize * V.s, { gaze, id, tint: OCHRE })
    return { eyes: [p], head: p }
  }
}

// ------------------------------------------------------------------ Marrella: liquidation hunting. Swept horns and a lace of legs, seen from above.
/** genes: limbs (max liquidations a day), horn (position size, 1 = 500) */
export function marrella(g) {
  const { limbs = 10, horn = 1, eyeSize = 1, seed = 5, chain: ch = 'solana' } = g, hue = hues(ch)
  return (st, V, q = {}) => {
    const { t = 0, rate = 1.0, flex = 0, gaze = [0, 0], fade = 1, spread = 0, limbTint = null, ant = 1 } = q, w = t * TAU * rate, id = seed * 1000, D = V.ay[2] > 0 ? 1 : -1
    const ax = spine(0.24, 0.50, 24, (s) => flex * 1.6 * s + 0.05 * sin(w * 0.5 - s * 4) * s, (s) => 0.010 * sin(w - s * 6) * s)
    const Rb = (s) => 0.046 * (1 - 0.80 * pow(s, 1.1))
    // legs: a walking branch and a feathered one behind it
    const leg = (i, side) => {
      const n = limbs, u0 = i / (n - 1), s = 0.06 + 0.84 * u0, A = ax.at(s), L = 0.245 * (1 - 0.62 * pow(u0, 1.3)) * (0.86 + 0.14 * smooth(0, 0.2, u0)), ph = w - i * 0.72 + (side > 0 ? 0 : 0.5), sw = 0.16 * sin(ph), a0 = 0.16 + 0.72 * u0 + sw + 0.17 * spread
      const root = Rb(s) * 0.6, N = 12, pp = [], fe = []; for (let k = 0; k <= N; k++) { const v = k / N, a = a0 + 0.55 * v * v; pp.push(A.put(-sin(a) * L * v * 0.9 + 0.02 * sin(PI * v), side * (root + cos(a * 0.7) * L * v), -0.012 + 0.052 * sin(PI * v * 0.95) - 0.05 * v)); const b = a0 + 0.42 + 0.30 * v; fe.push(A.put(-sin(b) * L * v * 0.86, side * (root + cos(b * 0.75) * L * v * 0.86), -0.02 + 0.02 * sin(PI * v))) }
      const f = fade * (side === D ? 1 : 0.86)
      if (!st.shadowPaths) { const M = Math.round(24 * (1 - 0.4 * u0)), T = st.tint; const poly = []; const tips = []
        for (let m = 0; m <= M; m++) { const v = 0.10 + 0.90 * (m / M), b = onChain(fe, v), d = v3.norm(v3.sub(onChain(fe, min(1, v + 0.05)), onChain(fe, max(0, v - 0.05)))), back = v3.norm([-1, side * 0.28, 0]), ln = 0.070 * (1 - 0.45 * u0) * pow(sin(PI * (0.12 + 0.80 * v)), 0.6), e = v3.add(b, v3.add(v3.mul(back, ln), v3.mul(d, ln * 0.35))); tips.push([V.p(b), V.p(e)]) }
        T.globalAlpha = 0.45 * f; T.fillStyle = hue.trim; T.beginPath(); tips.forEach(([b], k) => (k ? T.lineTo(b[0], b[1]) : T.moveTo(b[0], b[1]))); for (let k = tips.length - 1; k >= 0; k--) T.lineTo(tips[k][1][0], tips[k][1][1]); T.closePath(); T.fill(); T.globalAlpha = 1
        for (const [k, [b, e]] of tips.entries()) st.stroke([b, [lerp(b[0], e[0], 0.5) + 0.8, lerp(b[1], e[1], 0.5)], e], (x) => 1.05 * st.lw * f * (1 - 0.72 * x), k + i * 40, 0.2) }
      limb(st, V, fe, 0.0056, 0.0022, { id: id + 20 + i * 2 + (side > 0), tint: hue.trim, fade: f, outline: 1.0, cross: false, up: [0, 0, 1], K: 5 })
      limb(st, V, pp, 0, 0, { r: (v) => lerp(0.0112, 0.0030, pow(v, 0.8)) * (1 - 0.16 * pow(abs(cos(v * PI * 5)), 6)), id: id + 60 + i * 2 + (side > 0), tint: limbTint || hue.main, force: !!limbTint, wash: limbTint ? 1 : 0.8, fade: f, outline: 1.35, up: [0, 0, 1], K: 7, jk: 0.8, pattern: (v) => 0.26 * pow(abs(cos(v * PI * 5)), 10) })
    }
    for (let i = limbs - 1; i >= 0; i--) { leg(i, -D); leg(i, D) }
    // antennae
    for (const side of [-D, D]) { const pp = []; for (let i = 0; i <= 24; i++) { const u = i / 24, sw = 0.05 * sin(w * 0.45 + side - u * 2.6); pp.push(bez([0.315, side * 0.024, 0.0], [0.45, side * 0.06, 0.02], [0.52 + 0.05 * (1 - ant), side * (0.20 * ant + sw), 0.02], [0.60 + 0.09 * (1 - ant), side * (0.40 * ant + 1.6 * sw), 0], u)) } limb(st, V, pp, 0.0078, 0.0018, { id: id + 110 + side, tint: hue.trim, fade, outline: 1.15, up: [0, 0, 1], K: 5, jk: 0.9, cross: false }) }
    // body rings
    const nr = 14; for (let i = nr - 1; i >= 0; i--) { const a = i / nr, b = min(1, (i + 1) / nr + 0.02), Rm = Rb((a + b) / 2); const gg = tube(V, [0, .25, .5, .75, 1].map((k) => ax.at(lerp(a, b, k)).c), (u) => { const r = Rm * (0.90 + 0.14 * sin(PI * pow(u, 1.25))); return [r * 0.8, r] }, { J: J_(V, st, 0.50 * (b - a), 0.95), K: 12, id: id + 130 + i, bow: (u) => 0.008 * u }); st.surface(gg, { tint: i % 2 ? hue.soft : hue.main, wash: 0.75, fade, outline: 1.4, ends: [0, 1.15], ao0: 0.5 }) }
    // horns: an outer pair and an inner pair, both swept back
    const horns = (side, inner) => { const pp = [], L = horn; for (let i = 0; i <= 18; i++) { const u = i / 18; pp.push(inner ? bez([0.275, side * 0.030, 0.025], [0.285, side * 0.115 * L, 0.095], [0.10, side * 0.150 * L, 0.120], [0.24 - 0.52 * L, side * 0.075 * L, 0.10], u) : bez([0.290, side * 0.050, 0.005], [0.330, side * 0.230 * L, 0.050], [0.14, side * 0.330 * L, 0.060], [0.25 - 0.50 * L, side * 0.300 * L, 0.03], u)) } limb(st, V, pp, 0, 0, { r: (u) => 0.0255 * (1 - 0.93 * pow(u, 0.95)) * (0.9 + 0.1 * sin(u * 30)), id: id + 160 + side + (inner ? 10 : 0), tint: inner ? hue.soft : hue.main, wash: 0.9, fade, outline: 1.75, up: [0, 0, 1], K: 11, jk: 0.9, spec: 0.2 }) }
    horns(-D, false); horns(D, false)
    const eyes = []; for (const side of [-D, D]) { const p = V.p([0.292, side * 0.066, 0.030]); eye(st, p[0], p[1], 0.0170 * eyeSize * V.s, { gaze, id: id + side, tint: OCHRE }); eyes.push(p) }
    { const gg = tube(V, [[0.345, 0, 0.005], [0.315, 0, 0.012], [0.28, 0, 0.018], [0.235, 0, 0.018], [0.19, 0, 0.012]], (u) => { const r = pow(sin(PI * (0.10 + 0.72 * u)), 0.7); return [0.040 * r, 0.060 * r] }, { J: J_(V, st, 0.155, 0.92), K: 16, id: id + 180 }); st.surface(gg, { tint: hue.main, wash: 0.9, fade, outline: 1.9, ends: [1, 1.2], spec: 0.3, stipple: 60 }) }
    horns(-D, true); horns(D, true)
    return { eyes, head: V.p([0.28, 0, 0.03]) }
  }
}

// ------------------------------------------------------------------ Pikaia: liquidation hunting on the other chain. A swimming leaf with chevrons.
/** genes: chevrons (3 x max liquidations a day), size (position size) */
export function pikaia(g) {
  const { chevrons = 30, deep = 1, eyeSize = 1, seed = 6, chain: ch = 'base' } = g, hue = hues(ch)
  return (st, V, q = {}) => {
    const { t = 0, rate = 0.9, amp = 1, flex = 0, gaze = [0, 0], fade = 1 } = q, w = t * TAU * rate, id = seed * 1000
    // the body lies in the x-z plane and waves in it, like a ribbon drawn on the page
    const N = 60, C = []; { let p = [0.44, 0, 0.0]; for (let i = 0; i <= N; i++) { const s = i / N, a = amp * (0.10 + 0.52 * s) * sin(w - s * 5.4) + flex * 3.2 * (s - 0.25); C.push([p[0], p[2], a]); p = [p[0] - cos(a) * 0.90 / N, 0, p[2] - sin(a) * 0.90 / N] } }
    const at = (s) => { const f = clamp(s) * N, i = min(N - 1, Math.floor(f)), k = f - i; return [lerp(C[i][0], C[i + 1][0], k), lerp(C[i][1], C[i + 1][1], k), lerp(C[i][2], C[i + 1][2], k)] }
    const H = (s) => 0.088 * deep * pow(max(0, sin(PI * pow(clamp(s * 0.985 + 0.015), 0.72))), 0.80)
    const P = (s, h, z = 0) => { const [x, y, a] = at(s); return [x + sin(a) * h * -1 * -1, z, y + cos(a) * h * 1].map((v, i) => (i === 0 ? x - sin(a) * -h * -1 : v)) }
    const pt = (s, h, z = 0) => { const [x, y, a] = at(s); return [x + sin(a) * h, z, y - cos(a) * h * -1] }
    // fins: fine rays along the back and the belly, wide at the tail
    const fin = (sg) => { const f = (u, v) => { const s = lerp(0.18, 1.0, u), h = H(s), e = (0.014 + 0.036 * smooth(0.62, 0.92, s) * (1 - 0.5 * smooth(0.95, 1, s))) * smooth(0.18, 0.4, s); return pt(min(1, s + v * 0.02), sg * (h * 0.94 + e * v * 1.1), 0) }; st.surface(patch(V, f, { J: J_(V, st, 0.75, 0.75), K: 6, id: id + 5 + sg }), { tint: hue.trim, wash: 0.55, wash2: 0, fade, outline: 1.2, ends: [0, 1], sides: [0, 1], cross: false, dots: false, contrast: 0.4, base: -0.05 }) }
    fin(1); fin(-1)
    const chev = (v) => 0.034 * (1 - pow(abs(2 * v - 0.84), 1.0)) - 0.018 * pow(abs(2 * v - 0.84), 2) // the V of each muscle block
    const J = J_(V, st, 0.90, 0.92), per = chevrons, f = (u, v) => { const s = clamp(u * 1.0), b = (v - 0.5) * 2, k = smooth(0.03, 0.12, s) * smooth(1.0, 0.92, s), s2 = clamp(s - chev(v) * k), h = H(s2); return pt(s2, -b * h, 0.052 * sqrt(max(0, 1 - b * b)) * (h / 0.088) + 0.002) }
    st.surface(patch(V, f, { J, K: 26, id: id + 10 }), { tint: hue.main, wash: 0.8, fade, outline: 1.9, ends: [0, 0], sides: [1, 1.1], base: 0.05, spec: 0.1, pattern: (u, v) => { const x = (u * per) % 1; return u < 0.09 ? 0 : (0.34 * pow(x, 5) - 0.10 * smooth(0.15, 0.5, x) * smooth(0.95, 0.6, x)) * smooth(0.09, 0.16, u) } })
    // backbone line, then the gut
    { const pp = []; for (let i = 0; i <= 80; i++) { const s = 0.07 + 0.90 * i / 80, p = V.p(pt(s, H(s) * 0.42, 0.05)); pp.push(p) } st.stroke(pp, (u) => 1.8 * st.lw * (1 - 0.6 * u), 3, 0.2); const p2 = pp.map(([x, y]) => [x, y + 4.5 * st.lw]); st.stroke(p2, (u) => 0.9 * st.lw * (1 - 0.6 * u), 4, 0.2) }
    // head: two feelers and a row of small gills
    for (const sd of [-1, 1]) { const b = pt(0.012, 0.004, 0.02), pp = []; for (let i = 0; i <= 12; i++) { const u = i / 12; pp.push([b[0] + 0.085 * u, 0.02, b[2] + sd * 0.045 * pow(u, 0.7) + 0.012 * sin(w * 1.2 - u * 3 + sd) * u]) } limb(st, V, pp, 0.0062, 0.0020, { id: id + 30 + sd, tint: hue.trim, fade, outline: 1.2, up: [0, 0, 1], K: 5, cross: false }) }
    for (let k = 8; k >= 0; k--) { const s = 0.085 + 0.020 * k, b = pt(s, -H(s) * 0.72, 0.05), a = 0.35 * sin(w * 1.2 - k * 0.6), e = [b[0] - 0.012 + 0.018 * a, 0.06, b[2] - 0.040]; limb(st, V, [b, v3.lerp(b, e, 0.5), e], 0.0056, 0.0020, { id: id + 40 + k, tint: hue.trim, fade, outline: 1.1, K: 5, cross: false }) }
    const p = V.p(pt(0.045, H(0.045) * 0.22, 0.05)); eye(st, p[0], p[1], 0.0150 * eyeSize * V.s, { gaze, id, tint: OCHRE })
    return { eyes: [p], head: p, at: (s) => V.p(pt(s, 0)) }
  }
}

// ------------------------------------------------------------------ Aysheaia: momentum on the other chain. A soft ringed walker.
/** genes: limbs (max trades a day), rings (look-back / 20 min), curl pose rolls it up */
export function aysheaia(g) {
  const { limbs = 6, rings = 12, eyeSize = 1, seed = 8, chain: ch = 'base' } = g, hue = hues(ch)
  return (st, V, q = {}) => {
    const { t = 0, rate = 0.5, gaze = [0, 0], fade = 1, step = 1, curl = 0, lid = 0, droop = 0, limp = 0 } = q, w = t * TAU * rate, id = seed * 1000
    const len = 0.74, c0 = [0.36 - 0.10 * curl, 0, 0.03 - 0.02 * droop + 0.05 * curl], pts0 = chain(c0, len, 40, (s) => lerp(-0.42 * smooth(0.18, 0, s) + 0.30 * smooth(0.8, 1, s) + 0.05 * sin(w * 2 - s * 6) * step - 0.10 * droop * smooth(0.3, 0, s), -2.9 + 7.3 * s, curl))
    const cen = pts0.reduce((a, p) => v3.add(a, v3.mul(p, 1 / pts0.length)), [0, 0, 0]), mv = [-cen[0] * curl, 0, (-0.05 - cen[2]) * curl], pts = pts0.map((p) => v3.add(p, mv))
    const at = (s) => onChain(pts, s), up = (s) => { const d = v3.sub(at(min(1, s + 0.02)), at(max(0, s - 0.02))); return v3.norm([d[2], 0, -d[0]]) }, R = (s) => 0.066 * (0.70 + 0.30 * smooth(0, 0.18, s)) * (1 - 0.30 * smooth(0.78, 1, s)) * pow(max(0.03, 1 - pow(max(0, s - 0.88) / 0.12, 2.2)), 0.5)
    const S = (k) => 0.20 + 0.68 * (k / max(1, limbs - 1))
    const leg = (k, side) => {
      const s = S(k), u = up(s), b = v3.add(at(s), v3.add(v3.mul(u, -R(s) * 0.62), [0, side * 0.030, 0])), ph = w - k * 1.05 + (side > 0 ? 0 : PI), sw = step * (1 - curl) * 0.050 * cos(ph), lift = step * (1 - curl) * max(0, sin(ph)) * 0.036, L = 0.120 * (1 - 0.25 * curl), d = v3.norm([-u[0] + sw * 5 + 0.10 + limp * 0.3 * sin(k * 2.1), 0, -u[2]]), foot = v3.add(b, v3.add(v3.mul(d, L), [0, side * 0.022, lift])), mid = v3.add(v3.lerp(b, foot, 0.5), [0.010, side * 0.012, 0])
      if (!st.shadowPaths) for (let c = 0; c < 4; c++) { const dd = v3.norm(v3.add(d, [0.5 * (c - 0.8) * 0.8, 0, 0])), p0 = v3.add(foot, v3.mul(dd, 0.006)), p1 = v3.add(foot, v3.add(v3.mul(dd, 0.030), [0.010, 0, 0])), p2 = v3.add(p1, [0.004, 0, -0.022]); { const pp = []; for (let m = 0; m <= 8; m++) { const x = m / 8, y = 1 - x; pp.push(V.p([0, 1, 2].map((i) => y * y * p0[i] + 2 * x * y * p1[i] + x * x * p2[i]))) } st.stroke(pp, (x) => 4.2 * st.lw * fade * (1 - 0.86 * x), k + c, 0) } }
      limb(st, V, [b, v3.lerp(b, mid, 0.5), mid, v3.lerp(mid, foot, 0.5), foot], 0, 0, { r: (x) => lerp(0.0340, 0.0150, pow(x, 0.85)) * (0.95 + 0.05 * sin(x * 40)), id: id + 20 + k * 2 + (side > 0), tint: hue.soft, wash: 0.85, fade: fade * (side > 0 ? 1 : 0.74), up: [1, 0, 0], K: 11, jk: 0.85, outline: 1.6, ao0: 0.35, pattern: (x) => 0.22 * pow(abs(cos(x * PI * 5)), 10) })
    }
    for (let k = limbs - 1; k >= 0; k--) leg(k, -1)
    // front feelers
    const feeler = (side, f) => { for (let j = 0; j < 3; j++) { const b = v3.add(at(0.055), [0, side * 0.03, -0.012]), d0 = v3.norm(v3.sub(at(0), at(0.06))), a = 0.55 * (j - 1) - 0.25 + 0.12 * sin(w * 1.3 + j + side), d = [d0[0] * cos(a) - d0[2] * sin(a), 0, d0[0] * sin(a) + d0[2] * cos(a)], e = v3.add(b, v3.mul(d, 0.105 - 0.012 * j)), m = v3.add(v3.lerp(b, e, 0.55), [0, side * 0.01, 0.008]); limb(st, V, [b, m, e], 0.0105, 0.0030, { id: id + 60 + j + side * 5, tint: hue.trim, fade: f, outline: 1.2, up: [0, 0, 1], K: 6, cross: false }) } }
    feeler(-1, fade * 0.75)
    for (let k = limbs - 1; k >= 0; k--) leg(k, 1)
    // rings: one for every twenty minutes of look-back, each with a row of warts
    for (let i = rings - 1; i >= 0; i--) {
      const a = i / rings, b = min(1, (i + 1) / rings + 0.016), Rm = R((a + b) / 2), end = i === rings - 1, beg = i === 0
      const gg = tube(V, [0, .25, .5, .75, 1].map((k) => at(lerp(a, b, k))), (u) => { let r = Rm * (0.91 + 0.13 * sin(PI * pow(u, 1.1))); if (end) r *= pow(max(0.0008, 1 - pow(u, 2.4)), 0.5) / 0.95; if (beg) r *= pow(sin(PI * (0.16 + 0.34 * u)), 0.7); return [r, r * 0.95] }, { J: J_(V, st, len / rings, 0.92), K: 18, near: true, upAt: (u) => up(lerp(a, b, u)), id: id + 100 + i, bow: (u) => -0.008 * u })
      st.surface(gg, { tint: hue.main, wash: i % 2 ? 0.86 : 0.70, fade, outline: 1.75, ends: [beg ? 1 : 0, end ? 1 : 1.1], ao0: 0.34, spec: 0.1, pattern: (u, v) => 0.18 * pow(abs(cos((u) * PI * 2)), 14) })
      if (!st.shadowPaths) { const c = st.ink; for (let k = 0; k < 5; k++) { const K1 = gg.K + 1, jj = Math.round(gg.J * 0.52), o = jj * K1 + 2 + k * 3 + (i % 2), r = 0.0052 * V.s * (0.8 + 0.1 * k); if (o >= gg.X.length) continue; const x = gg.X[o], y = gg.Y[o]; c.globalCompositeOperation = 'destination-out'; c.beginPath(); c.arc(x, y, r, 0, TAU); c.fill(); c.globalCompositeOperation = 'source-over'; c.beginPath(); const n = 14; for (let m = 0; m <= n; m++) { const aa = -0.9 + (m / n) * 4.0; st.wart?.(m, aa) } st.stroke(Array.from({ length: 11 }, (_, m) => { const aa = -0.6 + (m / 10) * 3.6; return [x + cos(aa) * r, y + sin(aa) * r] }), 1.25 * st.lw * fade, 1, 0) } }
    }
    feeler(1, fade)
    const h = at(0.045), hu = up(0.05), p = V.p(v3.add(h, v3.add(v3.mul(hu, 0.014), [0.004, 0.05, 0]))); eye(st, p[0], p[1], 0.0165 * eyeSize * V.s, { gaze, id, tint: OCHRE })
    if (lid && !st.shadowPaths) { const r = 0.0185 * eyeSize * V.s, c = st.ink; c.save(); c.beginPath(); c.rect(p[0] - r * 1.1, p[1] - r * 1.1, r * 2.2, r * 2.2 * lid); c.clip(); c.globalCompositeOperation = 'destination-out'; c.beginPath(); c.arc(p[0], p[1], r, 0, TAU); c.fill(); c.globalCompositeOperation = 'source-over'; c.restore(); st.stroke([[-1, 0], [-0.5, 0.35], [0, 0.45], [0.5, 0.35], [1, 0]].map(([x, y]) => [p[0] + x * r, p[1] - r + 2 * r * lid * 0.8 + y * r * 0.5]), 2.2 * st.lw, 1, 0) }
    return { eyes: [p], head: p, body: V.p(at(0.5)) }
  }
}

// ------------------------------------------------------------------ The two reviewers. A horned trilobite for the bull ...
export function bull(g = {}) {
  const { seed = 21, eyeSize = 1 } = g
  return (st, V, q = {}) => {
    const { t = 0, gaze = [0, 0], fade = 1, toss = 0 } = q, w = t * TAU * 0.8, id = seed * 1000, D = V.ay[2] > 0 ? 1 : -1, tint = '#C98A5A', soft = '#D9A97C'
    const W0 = 0.215, n = 9
    // legs, only their tips show
    for (let i = n - 1; i >= 0; i--) for (const side of [-D, D]) { const x = 0.13 - 0.056 * i, ph = w * 1.4 - i * 0.8 + (side > 0 ? 0 : PI), wd = W0 * (1 - 0.30 * pow(i / n, 1.6)), b = [x, side * wd * 0.7, -0.03], e = [x - 0.03 + 0.03 * cos(ph), side * (wd + 0.055), -0.06]; limb(st, V, [b, v3.add(v3.lerp(b, e, 0.55), [0.012, 0, 0.012]), e], 0.0100, 0.0030, { id: id + 10 + i * 2 + (side > 0), tint: OCHRE, fade, outline: 1.3, up: [0, 0, 1], K: 6 }) }
    // tail shield
    st.surface(patch(V, (u, v) => { const a = (v - 0.5) * PI, r = u, y = sin(a) * W0 * 0.62 * r, x = -0.37 - cos(a) * 0.115 * r; return [x, y, 0.058 * sqrt(max(0, 1 - r * r * 0.96)) - 0.03] }, { J: J_(V, st, 0.13, 0.9), K: 26, id: id + 40 }), { tint, wash: 0.85, fade, outline: 1.8, ends: [0, 1.2], sides: [1, 1], pattern: (u, v) => 0.16 * pow(abs(cos(v * PI * 8)), 12) })
    // nine ribs, three lobes each
    for (let i = n - 1; i >= 0; i--) { const x0 = 0.150 - 0.058 * i, wd = W0 * (1 - 0.34 * pow(i / n, 1.7)); st.surface(patch(V, (u, v) => { const y = (v - 0.5) * 2, ay = abs(y), ax = ay < 0.33, z = ax ? 0.040 + 0.040 * sqrt(max(0, 1 - (y / 0.33) ** 2)) : 0.040 * pow(max(0, 1 - ((ay - 0.33) / 0.67) ** 2.1), 0.6), sw = -0.060 * pow(max(0, ay - 0.30) / 0.7, 1.7) - (ax ? 0 : 0.006); return [x0 - 0.064 * u + sw + 0.004 * sin(w - i * 0.5) * ay, y * wd, z - 0.02 + 0.012 * sin(PI * u)] }, { J: J_(V, st, 0.060, 0.82), K: 34, id: id + 50 + i }), { tint: i % 2 ? soft : tint, wash: 0.85, fade, outline: 1.55, ends: [0, 1.2], sides: [1.1, 1.1], ao0: 0.42, pattern: (u, v) => 0.40 * smooth(0.045, 0, abs(abs(v - 0.5) * 2 - 0.34)) }) }
    // horns, forward and up
    const horn = (side) => { const pp = []; for (let i = 0; i <= 18; i++) { const u = i / 18; pp.push(bez([0.250, side * 0.150, 0.02], [0.290, side * 0.300, 0.05], [0.420, side * (0.310 + 0.02 * toss), 0.10], [0.530 + 0.02 * toss, side * 0.175, 0.17], u)) } limb(st, V, pp, 0, 0, { r: (u) => 0.0400 * (1 - 0.94 * pow(u, 1.15)) * (0.96 + 0.04 * sin(u * 60 * (1 - u * 0.4))), id: id + 80 + side, tint: OCHRE, wash: 0.9, fade, outline: 1.9, up: [0, 0, 1], K: 13, jk: 0.9, spec: 0.25 }) }
    horn(-D); horn(D)
    // head shield
    st.surface(patch(V, (u, v) => { const a = (v - 0.5) * PI * 1.02, r = 0.04 + 0.96 * u; return [0.150 + cos(a) * 0.215 * r, sin(a) * W0 * 1.08 * r, 0.100 * sqrt(max(0, 1 - r * r * 0.97)) - 0.02] }, { J: J_(V, st, 0.215, 0.85), K: 30, id: id + 90 }), { tint, wash: 0.92, fade, outline: 2.1, ends: [0, 1.15], sides: [1.2, 1.2], spec: 0.2, pattern: (u, v) => 0.26 * smooth(0.05, 0, abs(u - 0.86)) + 0.05 })
    // glabella: the swollen middle of the head, and the ring in its nose
    { const gg = tube(V, [[0.145, 0, 0.055], [0.20, 0, 0.070], [0.27, 0, 0.066], [0.335, 0, 0.040]], (u) => { const r = pow(sin(PI * (0.20 + 0.70 * u)), 0.6); return [0.045 * r, 0.082 * r * (0.86 + 0.24 * u)] }, { J: J_(V, st, 0.19, 0.9), K: 18, id: id + 95 }); st.surface(gg, { tint: soft, wash: 0.9, fade, outline: 1.7, ends: [0.4, 1.2], sides: [1, 1.1], spec: 0.3, stipple: 70 }) }
    const eyes = []; for (const side of [-D, D]) { const p = V.p([0.225, side * 0.122, 0.082]); eye(st, p[0], p[1], 0.0290 * eyeSize * V.s, { gaze, id: id + side, tint: OCHRE }); eyes.push(p) }
    if (!st.shadowPaths) { const c = V.p([0.392, 0, 0.0 + 0.004 * sin(w)]), r = 0.040 * V.s, R = (a) => [c[0] + cos(a) * r * 0.8, c[1] + sin(a) * r], T = st.tint; T.globalAlpha = 0.95; T.strokeStyle = OCHRE; T.lineWidth = 0.017 * V.s; T.beginPath(); T.ellipse(c[0], c[1], r * 0.8, r, 0, -PI * 0.70, PI * 0.70); T.stroke(); T.globalAlpha = 1; const ring = (d, wt) => st.stroke(Array.from({ length: 40 }, (_, i) => { const a = -PI * 0.70 + (i / 39) * PI * 1.40; return [c[0] + cos(a) * (r + d) * 0.8, c[1] + sin(a) * (r + d)] }), wt * st.lw, 1, 0); ring(0.0088 * V.s, 2.0); ring(-0.0088 * V.s, 1.5); ring(0.002 * V.s, 0.9) }
    return { eyes, head: V.p([0.3, 0, 0.05]) }
  }
}
// ------------------------------------------------------------------ ... and a water bear for the bear.
export function bear(g = {}) {
  const { seed = 22, eyeSize = 1 } = g
  return (st, V, q = {}) => {
    const { t = 0, gaze = [0, 0], fade = 1, rear = 0 } = q, w = t * TAU * 0.6, id = seed * 1000, tint = '#8A7A66', soft = '#A99A83'
    const pts = chain([0.405, 0, 0.012], 0.75, 30, (s) => -0.34 * smooth(0.34, 0, s) + 0.55 * smooth(0.62, 1, s) - rear * 0.5 * (1 - s) + 0.03 * sin(w * 2 - s * 4)), at = (s) => onChain(pts, s), up = (s) => { const d = v3.sub(at(min(1, s + 0.02)), at(max(0, s - 0.02))); return v3.norm([d[2], 0, -d[0]]) }
    const R = (s) => 0.150 * pow(sin(PI * clamp(0.06 + 0.83 * s, 0.02, 0.98)), 0.62) * (0.80 + 0.24 * smooth(0, 0.35, s))
    const leg = (k, side) => { const s = [0.31, 0.50, 0.69, 0.88][k], u = up(s), b = v3.add(at(s), v3.add(v3.mul(u, -R(s) * 0.62), [0, side * 0.055, 0])), ph = w * 1.3 - k * 1.2 + (side > 0 ? 0 : PI), d = v3.norm([-u[0] * 0.6 + 0.16 * cos(ph) + (k === 3 ? -0.35 : 0.10), 0, -1]), L = 0.125, foot = v3.add(b, v3.add(v3.mul(d, L), [0, side * 0.03, 0.02 * max(0, sin(ph))])), mid = v3.add(v3.lerp(b, foot, 0.5), [0.012, 0, 0]); if (!st.shadowPaths) for (let c = 0; c < 4; c++) { const a = -0.5 + c * 0.42, e = [foot[0] + 0.050 * sin(a + 0.35), foot[1], foot[2] - 0.050 * cos(a)], m = [foot[0] + 0.036 * sin(a + 0.2), foot[1], foot[2] - 0.020]; const pp = []; for (let i = 0; i <= 8; i++) { const x = i / 8, y = 1 - x; pp.push(V.p([0, 1, 2].map((j) => y * y * foot[j] + 2 * x * y * m[j] + x * x * e[j]))) } st.stroke(pp, (x) => 5.5 * st.lw * fade * (1 - 0.86 * x), c, 0) } limb(st, V, [b, v3.lerp(b, mid, 0.5), mid, v3.lerp(mid, foot, 0.5), foot], 0, 0, { r: (x) => lerp(0.066, 0.034, pow(x, 0.8)), id: id + 20 + k * 2 + (side > 0), tint: soft, wash: 0.9, fade: fade * (side > 0 ? 1 : 0.72), K: 12, outline: 1.7, ao0: 0.35, pattern: (x) => 0.16 * pow(abs(cos(x * PI * 3)), 10) }) }
    for (let k = 3; k >= 0; k--) leg(k, -1)
    { const p = at(0.215), e = v3.add(p, [-0.012, -0.06, 0.146]); limb(st, V, [[p[0] - 0.006, -0.05, p[2] + 0.060], v3.lerp(p, e, 0.8), e], 0, 0, { r: (x) => 0.034 * pow(sin(PI * (0.42 + 0.55 * x)), 0.6), id: id + 12, tint: soft, fade: fade * 0.8, K: 9, outline: 1.6, wash: 0.9, up: [1, 0, 0] }) }
    for (let k = 3; k >= 0; k--) leg(k, 1)
    // five plump folds; the first one runs out into the snout
    const cut = [0, 0.27, 0.44, 0.62, 0.81, 1]; for (let i = 4; i >= 0; i--) { const a = cut[i], b = min(1, cut[i + 1] + 0.03); const gg = tube(V, [0, .2, .4, .6, .8, 1].map((k) => at(lerp(a, b, k))), (u) => { let r = R(lerp(a, b, u)) * (0.90 + 0.15 * sin(PI * pow(u, 1.0))); if (i === 4) r *= pow(max(0.0008, 1 - pow(u, 3)), 0.5); if (i === 0) r = lerp(0.050 * pow(max(0.02, 1 - pow(1 - clamp(u / 0.16), 2.6)), 0.5) * (1 + 0.10 * u), r, smooth(0.26, 0.78, u)); return [r, r * 0.95] }, { J: J_(V, st, 0.75 * (b - a), 0.92), K: 22, near: true, upAt: (u) => up(lerp(a, b, u)), id: id + 100 + i, bow: (u) => -0.014 * u }); st.surface(gg, { tint, wash: i % 2 ? 0.95 : 0.8, fade, outline: 1.9, ends: [i ? 0 : 1, 1.1], ao0: 0.36, stipple: 60, pattern: (u, v) => 0.10 * pow(abs(cos(u * PI * 3)), 16) }) }
    // round ear, snout, small dark eye
    { const p = at(0.225), e = v3.add(p, [-0.026, 0.06, 0.146]); limb(st, V, [[p[0] - 0.014, 0.06, p[2] + 0.070], v3.lerp(p, e, 0.75), e], 0, 0, { r: (x) => 0.037 * pow(sin(PI * (0.42 + 0.55 * x)), 0.6), id: id + 14, tint: soft, fade, K: 10, outline: 1.8, wash: 0.95, up: [1, 0, 0] }) }
    { const h = at(0.004), n = V.p([h[0] + 0.004, 0.06, h[2] + 0.018]); if (!st.shadowPaths) { const c = st.ink; c.beginPath(); c.ellipse(n[0], n[1], 0.0165 * V.s, 0.0125 * V.s, 0.5, 0, TAU); c.fill() } }
    const p = V.p(v3.add(at(0.155), [0.0, 0.12, 0.034])); eye(st, p[0], p[1], 0.0185 * eyeSize * V.s, { gaze, id, tint: OCHRE })
    return { eyes: [p], head: p }
  }
}
