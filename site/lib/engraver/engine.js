// A copperplate engraver in Canvas 2D.
// Every body part is a small 3D surface sampled on a grid (J lines x K samples). One light from the upper left turns the
// surface normal into a tone, the tone into the width of each engraved line, and the line runs along the form.
// Two layers: ink (full size) and tint (hand colouring, half size, printed slightly off register). Ported from the project film.

import { clamp, lerp, rng } from './util.js'

export const INK = '#1F1B16', PAPER = '#F4EFE2', CORAL = '#D96C4F', GREEN = '#5B8C7B', OCHRE = '#CB9A45', ROSE = '#E08F75', SAGE = '#8DB09F'
export const TAU = Math.PI * 2, rad = (d) => (d * Math.PI) / 180
const mk = (w, h) => { const c = document.createElement('canvas'); c.width = w; c.height = h; return c }

// ---------- repeatable noise
const NT = new Float32Array(4096); { const r = rng(7); for (let i = 0; i < 4096; i++) NT[i] = r() * 2 - 1 }
export const n1 = (x) => { const i = Math.floor(x), f = x - i, u = f * f * (3 - 2 * f); return lerp(NT[i & 4095], NT[(i + 1) & 4095], u) }
export const n2 = (x, y) => { const j = Math.floor(y), f = y - j, u = f * f * (3 - 2 * f); return lerp(n1(x + j * 57.31), n1(x + (j + 1) * 57.31), u) }
export const smooth = (a, b, x) => { const t = clamp((x - a) / (b - a)); return t * t * (3 - 2 * t) }

// ---------- 3D
export const v3 = { add: (a, b) => [a[0] + b[0], a[1] + b[1], a[2] + b[2]], sub: (a, b) => [a[0] - b[0], a[1] - b[1], a[2] - b[2]], mul: (a, s) => [a[0] * s, a[1] * s, a[2] * s], dot: (a, b) => a[0] * b[0] + a[1] * b[1] + a[2] * b[2], cross: (a, b) => [a[1] * b[2] - a[2] * b[1], a[2] * b[0] - a[0] * b[2], a[0] * b[1] - a[1] * b[0]], norm: (a) => { const l = Math.hypot(a[0], a[1], a[2]) || 1; return [a[0] / l, a[1] / l, a[2] / l] }, lerp: (a, b, t) => [lerp(a[0], b[0], t), lerp(a[1], b[1], t), lerp(a[2], b[2], t)] }
/** Creature frame -> screen. Local axes: x forward, y to the animal's near side, z up the back. */
export class View {
  /** roll 0 = seen from above, 90 = seen from the side; turn = heading on the page (degrees, clockwise); pitch tips the nose to the viewer */
  constructor({ x = 960, y = 540, s = 1000, roll = 72, turn = 0, pitch = 0, flip = 1, sx = 1, sy = 1, yaw = 0 } = {}) {
    const r = rad(roll), p = rad(pitch), a = rad(turn), cr = Math.cos(r), sr = Math.sin(r), cp = Math.cos(p), sp = Math.sin(p), ca = Math.cos(a), sa = Math.sin(a)
    // page axes: x' to the right, y' down the page, z' to the viewer
    const rot = (v) => [(v[0] * ca - v[1] * sa) * flip * sx, (v[0] * sa + v[1] * ca) * sy, v[2]], cy = Math.cos(rad(yaw)), sw = Math.sin(rad(yaw)), spun = (v) => (yaw ? [v[0] * cy + v[2] * sw, v[1], v[2] * cy - v[0] * sw] : v) // yaw spins the animal about the page's vertical
    this.ax = spun(rot([cp, 0, sp])); this.ay = spun(rot([-sr * sp, cr, sr * cp])); this.az = spun(rot([-cr * sp, -sr, cr * cp])); this.x = x; this.y = y; this.s = s; this.flip = flip; this.turn = a
  }
  p(v) { const s = this.s; return [this.x + s * (v[0] * this.ax[0] + v[1] * this.ay[0] + v[2] * this.az[0]), this.y + s * (v[0] * this.ax[1] + v[1] * this.ay[1] + v[2] * this.az[1]), s * (v[0] * this.ax[2] + v[1] * this.ay[2] + v[2] * this.az[2])] }
  d(v) { return [v[0] * this.ax[0] + v[1] * this.ay[0] + v[2] * this.az[0], v[0] * this.ax[1] + v[1] * this.ay[1] + v[2] * this.az[1], v[0] * this.ax[2] + v[1] * this.ay[2] + v[2] * this.az[2]] }
}

// ---------- the stage
const L = v3.norm([-0.56, -0.62, 0.56]) // the engraver's light: upper left, a little in front
const xs = new Float32Array(256), ys = new Float32Array(256), ws = new Float32Array(256)

export class Stage {
  /** w, h in canvas pixels. wash is the watercolour texture, optional. */
  constructor(w, h, wash = null) {
    this.w = w; this.h = h; this.hw = Math.ceil(w / 2); this.hh = Math.ceil(h / 2); this.wash = wash
    this.inkC = mk(w, h); this.ink = this.inkC.getContext('2d'); this.tintC = mk(this.hw, this.hh); this.tint = this.tintC.getContext('2d')
    this.maskC = mk(this.hw, this.hh); this.mask = this.maskC.getContext('2d'); this.tmpC = mk(w, h); this.tmp = this.tmpC.getContext('2d')
    this.spacing = 5; this.lw = 1; this.boil = 0; this.fade = 1; this.reg = [-2.4, 1.8]; this.quiet = false; this.shadowPaths = null; this.bounds = null
  }
  /** Where draw() would put ink, without drawing it: [x0, y0, x1, y1]. */
  measure(draw) {
    const b = this.bounds = [Infinity, Infinity, -Infinity, -Infinity], sp = this.spacing, st = this.stroke
    this.spacing = sp * 4; this.stroke = (pts) => { for (const p of pts) this.reach(p[0], p[1]) }
    try { draw() } finally { this.bounds = null; this.spacing = sp; this.stroke = st }
    return b
  }
  reach(x, y, r = 0) { const b = this.bounds; b[0] = Math.min(b[0], x - r); b[1] = Math.min(b[1], y - r); b[2] = Math.max(b[2], x + r); b[3] = Math.max(b[3], y + r) }
  begin() {
    for (const [c, w, h] of [[this.ink, this.w, this.h], [this.tint, this.hw, this.hh]]) { c.setTransform(1, 0, 0, 1, 0, 0); c.globalAlpha = 1; c.globalCompositeOperation = 'source-over'; c.clearRect(0, 0, w, h) }
    this.ink.fillStyle = INK; this.ink.strokeStyle = INK; this.tint.setTransform(0.5, 0, 0, 0.5, this.reg[0] / 2, this.reg[1] / 2); this.tint.lineJoin = 'round'
  }
  /** Prints the plate on a transparent canvas: colour first, then ink. The page supplies the paper. */
  end(ctx, { tint = 1, ink = 0.94 } = {}) {
    const t = this.tint
    if (this.wash) { t.setTransform(1, 0, 0, 1, 0, 0); t.globalCompositeOperation = 'destination-out'; const wp = t.createPattern(this.wash, 'repeat'); wp.setTransform(new DOMMatrix().scale(0.8)); t.fillStyle = wp; t.fillRect(0, 0, this.hw, this.hh); t.globalCompositeOperation = 'source-over' }
    ctx.setTransform(1, 0, 0, 1, 0, 0); ctx.clearRect(0, 0, this.w, this.h); ctx.globalCompositeOperation = 'source-over'; ctx.globalAlpha = tint; ctx.imageSmoothingEnabled = true; ctx.imageSmoothingQuality = 'high'; ctx.drawImage(this.tintC, 0, 0, this.w, this.h)
    ctx.globalAlpha = ink; ctx.drawImage(this.inkC, 0, 0); ctx.globalAlpha = 1
  }

  /** Adds one swelling line (n points in xs, ys, ws) to the open ink path, skipping stretches with no width. */
  line(n, min = 0.12) {
    const c = this.ink; let a = 0
    while (a < n) {
      while (a < n && ws[a] < min) a++
      if (a >= n) break
      let b = a; while (b + 1 < n && ws[b + 1] >= min) b++
      const s = Math.max(0, a - 1), e = Math.min(n - 1, b + 1)
      if (e > s) {
        for (let i = s; i <= e; i++) { const p = Math.max(s, i - 1), q = Math.min(e, i + 1); let dx = xs[q] - xs[p], dy = ys[q] - ys[p]; const l = Math.hypot(dx, dy) || 1; const h = (i < a || i > b ? 0.02 : ws[i]) * 0.5; const x = xs[i] - (dy / l) * h, y = ys[i] + (dx / l) * h; i === s ? c.moveTo(x, y) : c.lineTo(x, y) }
        for (let i = e; i >= s; i--) { const p = Math.max(s, i - 1), q = Math.min(e, i + 1); let dx = xs[q] - xs[p], dy = ys[q] - ys[p]; const l = Math.hypot(dx, dy) || 1; const h = (i < a || i > b ? 0.02 : ws[i]) * 0.5; c.lineTo(xs[i] + (dy / l) * h, ys[i] - (dx / l) * h) }
        c.closePath()
      }
      a = b + 2
    }
  }
  /** Free swelling stroke through points [[x, y], ...]; width(u) in px, u 0..1. */
  stroke(pts, width, seed = 1, wob = 0.6) {
    const c = this.ink, n = Math.min(255, pts.length); c.beginPath(); c.fillStyle = INK
    for (let i = 0; i < n; i++) { const u = i / (n - 1); const p = Math.max(0, i - 1), q = Math.min(n - 1, i + 1); const dx = pts[q][0] - pts[p][0], dy = pts[q][1] - pts[p][1], l = Math.hypot(dx, dy) || 1, o = wob * n1(seed * 13.7 + i * 0.35 + this.boil * 31.1); xs[i] = pts[i][0] - (dy / l) * o; ys[i] = pts[i][1] + (dx / l) * o; ws[i] = typeof width === 'function' ? width(u) : width }
    this.line(n, 0.05); c.fill()
  }

  /**
   * Draws one surface. g = { J, K, X, Y, Z } (view space, (J+1)*(K+1) samples, line index first).
   * o: tint, wash (0..1), base (extra tone), contrast, pattern(u,v)->tone, lines 'j' | 'k' | 'jk', cross, outline (px), ends [w0,w1], sides [w0,w1], opaque, light
   */
  surface(g, o = {}) {
    const { J, K, X, Y, Z } = g, w1 = K + 1, c = this.ink, id = g.id || 1, lw = this.lw * (o.weight ?? 1), fade = this.fade * (o.fade ?? 1)
    const { base = 0, contrast = 1, pattern = null, lines = 'j', cross = true, outline = 1.7, ends = [1, 1], sides = [1, 1], opaque = true, t0 = 0.2, max = 0.6, rims = null, seams = null, stipple = 0, lift = 0.3, dots = true, spec = 0.0, ao0 = 0, ao1 = 0, aoSide = 0, tmax = 1.15 } = o
    const at = (j, k) => j * w1 + k
    if (this.bounds) { for (let i = 0; i < X.length; i++) this.reach(X[i], Y[i]); return }
    // silhouette
    const sil = new Path2D(); sil.moveTo(X[0], Y[0]); for (let j = 1; j <= J; j++) sil.lineTo(X[at(j, 0)], Y[at(j, 0)]); for (let k = 1; k <= K; k++) sil.lineTo(X[at(J, k)], Y[at(J, k)]); for (let j = J - 1; j >= 0; j--) sil.lineTo(X[at(j, K)], Y[at(j, K)]); for (let k = K - 1; k > 0; k--) sil.lineTo(X[at(0, k)], Y[at(0, k)]); sil.closePath()
    if (this.shadowPaths) { this.shadowPaths.push(sil); return }
    if (opaque) { c.globalCompositeOperation = 'destination-out'; c.fill(sil); c.globalCompositeOperation = 'source-over' }
    // tone from the light
    const S = g.S && g.S.length >= X.length ? g.S : (g.S = new Float32Array(X.length))
    for (let j = 0; j <= J; j++) for (let k = 0; k <= K; k++) {
      const a = at(Math.max(0, j - 1), k), b = at(Math.min(J, j + 1), k), d = at(j, Math.max(0, k - 1)), e = at(j, Math.min(K, k + 1))
      const ux = X[b] - X[a], uy = Y[b] - Y[a], uz = Z[b] - Z[a], vx = X[e] - X[d], vy = Y[e] - Y[d], vz = Z[e] - Z[d]
      let nx = uy * vz - uz * vy, ny = uz * vx - ux * vz, nz = ux * vy - uy * vx; let l = Math.hypot(nx, ny, nz) || 1; if (nz < 0) l = -l; nx /= l; ny /= l; nz /= l
      const nl = nx * L[0] + ny * L[1] + nz * L[2], lit = Math.max(0, nl); let t = 1 - (0.08 + 0.94 * Math.pow(lit, 0.95))
      if (nl < 0.25) t -= 0.2 * Math.pow(1 - nz, 2.2) * (0.25 - nl) // light reflected from the page into the shadow edge
      if (spec) t -= spec * Math.pow(Math.max(0, nl), 18)
      const u = j / J, v = k / K; if (ao0) t += ao0 * Math.exp(-u * 7); if (ao1) t += ao1 * Math.exp(-(1 - u) * 7); if (aoSide) t += aoSide * Math.exp(-(aoSide > 0 ? 1 - v : v) * 6)
      S[at(j, k)] = clamp((t - 0.5) * contrast + 0.5 + base + (pattern ? pattern(u, v) : 0), 0, tmax)
    }
    // hand colouring: a flat wash, then a second one on the shadow side
    if (o.tint && ((this.noTint && !o.force) || o.bare)) { const T = this.tint; T.globalCompositeOperation = 'destination-out'; T.globalAlpha = 1; T.fill(sil); T.globalCompositeOperation = 'source-over' }
    else if (o.tint) {
      const T = this.tint; T.globalCompositeOperation = 'destination-out'; T.globalAlpha = 1; T.fill(sil); T.globalCompositeOperation = 'source-over'; const al = Math.min(1, (o.wash ?? 0.62) * 1.5) * (0.35 + 0.65 * fade)
      T.fillStyle = o.tint; T.strokeStyle = o.tint; T.globalAlpha = al * 0.8; T.fill(sil); T.globalAlpha = al * 0.4; T.lineWidth = 3.2; T.stroke(sil)
      if (o.wash2 !== 0) {
        T.beginPath(); let left = 0; for (let j = 0; j <= J; j++) left += S[at(j, 0)] - S[at(j, K)]
        const sh = left > 0 ? 0 : K, dir = left > 0 ? 1 : -1, cut = []; for (let j = 0; j <= J; j++) { let k = sh; while (k >= 0 && k <= K && S[at(j, k)] > 0.52) k += dir; cut.push(at(j, clamp(k, 0, K))) }
        if (lift && K > 5) { // the colourist leaves the light bare
          const hi = []; for (let j = 0; j <= J; j++) { let a = -1, b = -1; for (let k = 0; k <= K; k++) if (S[at(j, k)] < 0.2) { if (a < 0) a = k; b = k } if (a >= 0 && b > a) hi.push([at(j, a), at(j, b)]) }
          if (hi.length > 2) { T.globalCompositeOperation = 'destination-out'; T.globalAlpha = lift * 0.55; T.beginPath(); hi.forEach(([a], i) => (i ? T.lineTo(X[a], Y[a]) : T.moveTo(X[a], Y[a]))); for (let i = hi.length - 1; i >= 0; i--) T.lineTo(X[hi[i][1]], Y[hi[i][1]]); T.closePath(); T.fill(); T.globalCompositeOperation = 'source-over'; T.beginPath() }
        }
        for (let j = 0; j <= J; j++) { const q = at(j, sh); j ? T.lineTo(X[q], Y[q]) : T.moveTo(X[q], Y[q]) } for (let j = J; j >= 0; j--) T.lineTo(X[cut[j]], Y[cut[j]]); T.closePath(); T.globalAlpha = al * (o.wash2 ?? 0.5); T.fillStyle = o.tint2 || o.tint; T.fill()
      }
      T.globalAlpha = 1
    }
    // engraved lines
    const minW = 0.12, boil = this.boil; c.fillStyle = INK; c.beginPath(); const dotList = []
    const run = (jl, nLines, nSamp, idx, lo, cap, ph) => {
      for (let a = jl; a < nLines; a++) {
        let any = 0
        for (let b = 0; b <= nSamp; b++) {
          const q = idx(a, b), n = idx(Math.min(nLines, a + 1), b), m = idx(Math.max(0, a - 1), b); let dx = X[n] - X[m], dy = Y[n] - Y[m]; const two = a > 0 && a < nLines ? 0.5 : 1; const sp = Math.hypot(dx, dy) * two
          const o = 0.2 * n2(a * 7.13 + id * 3.7 + ph, b * 0.33) + 0.035 * n2(a * 3.3 + boil * 91.7 + id, b * 0.5 + 40); xs[b] = X[q] + dx * two * o; ys[b] = Y[q] + dy * two * o
          const s = S[q]; let w = s <= lo ? 0 : Math.pow((s - lo) / (1 - lo), 1.12) * cap * sp * fade; if (w > 0) w = sp < 1.5 ? 0 : Math.min(w + 0.16 * lw, sp * (sp < 2.6 ? 0.36 : 0.72)); ws[b] = w * (0.94 + 0.12 * n1(a * 1.9 + b * 0.21 + id)); any = Math.max(any, ws[b])
        }
        if (any < minW) continue
        // a line does not stop dead at the light, it breaks into dots
        if (dots) for (let b = 1; b < nSamp; b++) { const up = ws[b] >= minW && ws[b - 1] < minW, dn = ws[b] >= minW && ws[b + 1] < minW; if (up || dn) { const st = up ? -1 : 1; let px = xs[b], py = ys[b], dd = 0, r = Math.min(0.85, 0.42 + ws[b] * 0.3) * lw, cnt = 0; for (let q = b + st; q >= 0 && q <= nSamp && cnt < 2; q += st) { dd += Math.hypot(xs[q] - px, ys[q] - py); px = xs[q]; py = ys[q]; if (dd > 4.2 * lw * (cnt + 1) + 1) { dotList.push(px, py, r * (1 - cnt * 0.28)); cnt++ } } } }
        this.line(nSamp + 1, minW)
      }
    }
    if (lines === 'j' || lines === 'jk') run(1, J, K, (a, b) => at(a, b), t0, max, 0)
    if (lines === 'k' || lines === 'jk') run(1, K, J, (a, b) => at(b, a), t0, max, 50)
    c.fill()
    // engraved rims (lines along the part) and seams (lines across it), and stipple
    if (rims || seams) { c.beginPath(); for (const [v, wt, u0 = 0, u1 = 1] of rims || []) { const m = Math.min(200, J), f = v * K, k = Math.min(K - 1, Math.floor(f)), r = f - k; let n = 0; for (let i = 0; i <= m; i++) { const u = i / m; if (u < u0 || u > u1) continue; const j = Math.round(u * J), a = at(j, k), b = at(j, k + 1); xs[n] = lerp(X[a], X[b], r); ys[n] = lerp(Y[a], Y[b], r); ws[n] = wt * lw * fade * (0.8 + 0.3 * n1(i * 0.31 + id)) * Math.min(1, 0.25 + 6 * Math.min(u - u0, u1 - u)); n++ } if (n > 1) this.line(n, 0.05) } for (const [u, wt] of seams || []) { const j = Math.round(u * J); for (let k = 0; k <= K; k++) { const a = at(j, k); xs[k] = X[a]; ys[k] = Y[a]; ws[k] = wt * lw * fade * Math.min(1, 0.3 + 5 * Math.min(k / K, 1 - k / K)) } this.line(K + 1, 0.05) } c.fill() }
    if (stipple && !this.quiet) { const r = rng(id * 977 + 5); c.beginPath(); for (let i = 0; i < stipple; i++) { const u = r(), v = r(), s = r(), j = Math.min(J - 1, Math.floor(u * J)), k = Math.min(K - 1, Math.floor(v * K)), a = at(j, k), b = at(j + 1, k + 1), f = u * J - j; const x = lerp(X[a], X[b], f), y = lerp(Y[a], Y[b], f), q = S[a]; if (q > 0.55 || q < 0.04) continue; const rr = lw * (0.45 + 0.6 * s * (0.4 + q)); c.moveTo(x + rr, y); c.arc(x, y, rr, 0, TAU) } c.globalAlpha = fade; c.fill(); c.globalAlpha = 1 }
    // second cut: fine lines across the first, only in the deep shadow, every other one shorter
    if (cross && !this.quiet && J > 3) {
      const jm = J >> 1; let girth = 0; for (let k = 1; k <= K; k++) girth += Math.hypot(X[at(jm, k)] - X[at(jm, k - 1)], Y[at(jm, k)] - Y[at(jm, k - 1)])
      const M = Math.min(90, Math.max(3, Math.round(girth / (this.spacing * 1.12)))), gs = girth / M, st = Math.max(1, Math.ceil((J + 1) / 250)), nj = Math.floor(J / st); c.beginPath()
      for (let a = 1; a < M; a++) { const f = (a / M) * K, k = Math.min(K - 1, Math.floor(f)), r = f - k, lo = 0.72 + (a % 2) * 0.09; let any = 0; for (let b = 0; b <= nj; b++) { const j = Math.min(J, b * st), p = at(j, k), q = at(j, k + 1), sv = lerp(S[p], S[q], r), oy = 0.12 * gs * n2(a * 5.7 + id * 1.9, b * 0.25); xs[b] = lerp(X[p], X[q], r); ys[b] = lerp(Y[p], Y[q], r) + oy; let w = sv <= lo ? 0 : Math.pow((sv - lo) / (1.05 - lo), 1.1) * 0.40 * gs * fade; if (w > 0) w = Math.min(w + 0.14 * lw, gs * 0.5); ws[b] = w; any = Math.max(any, w) } if (any > minW) this.line(nj + 1, minW) }
      c.fill()
    }
    if (dotList.length && !this.quiet) { c.beginPath(); for (let i = 0; i < dotList.length; i += 3) { c.moveTo(dotList[i] + dotList[i + 2], dotList[i + 1]); c.arc(dotList[i], dotList[i + 1], dotList[i + 2], 0, TAU) } c.globalAlpha = fade; c.fill(); c.globalAlpha = 1 }
    // contour: light where the light falls, heavy underneath
    if (outline > 0) {
      const edge = (n, idx, inn, wt) => { if (!wt) return; c.beginPath(); const m = Math.min(255, n + 1); for (let i = 0; i < m; i++) { const q = idx(i), p = inn(i); let ox = X[q] - X[p], oy = Y[q] - Y[p]; const l = Math.hypot(ox, oy) || 1; ox /= l; oy /= l; const lit = -(ox * -0.67 + oy * -0.74), u = i / n; const b = 0.35 * n2(id * 5.1 + i * 0.4, boil * 17.3); xs[i] = X[q] + ox * b; ys[i] = Y[q] + oy * b; ws[i] = outline * wt * lw * (0.62 + 0.72 * clamp(lit * 0.9 + 0.35, 0, 1.2)) * (0.9 + 0.2 * n1(id * 3.1 + i * 0.3)) * Math.min(1, 0.4 + u * 9, 0.4 + (1 - u) * 9) * (0.55 + 0.45 * fade) } this.line(m, 0.05); c.fill() }
      const st = Math.max(1, Math.ceil((J + 1) / 250)); const jn = Math.floor(J / st)
      edge(jn, (i) => at(Math.min(J, i * st), 0), (i) => at(Math.min(J, i * st), Math.min(K, 2)), sides[0]); edge(jn, (i) => at(Math.min(J, i * st), K), (i) => at(Math.min(J, i * st), Math.max(0, K - 2)), sides[1])
      edge(K, (i) => at(0, i), (i) => at(Math.min(J, 2), i), ends[0]); edge(K, (i) => at(J, i), (i) => at(Math.max(0, J - 2), i), ends[1])
    }
    return sil
  }

  /** A shadow on the page: the silhouettes of whatever draw() draws, shifted, ruled with horizontal lines like an engraver would. */
  shadow(draw, dx, dy, { alpha = 0.6, soft = 3, period = 5, ox = 0, oy = 0, thick = 0.36 } = {}) {
    const paths = []; this.shadowPaths = paths; const st = this.stroke; this.stroke = () => {}; try { draw() } finally { this.shadowPaths = null; this.stroke = st }
    const m = this.mask; m.setTransform(1, 0, 0, 1, 0, 0); m.globalCompositeOperation = 'source-over'; m.clearRect(0, 0, this.hw, this.hh); m.setTransform(0.5, 0, 0, 0.5, dx / 2, dy / 2); m.fillStyle = '#000'; m.globalAlpha = 1; for (const p of paths) m.fill(p)
    const t = this.tmp; t.setTransform(1, 0, 0, 1, 0, 0); t.globalCompositeOperation = 'source-over'; t.globalAlpha = 1; t.clearRect(0, 0, this.w, this.h); t.filter = soft ? `blur(${soft}px)` : 'none'; t.drawImage(this.maskC, 0, 0, this.w, this.h); t.filter = 'none'
    t.globalCompositeOperation = 'source-in'; t.fillStyle = this.rules(t, period, thick, ox, oy); t.fillRect(0, 0, this.w, this.h); const c = this.ink; c.globalAlpha = alpha; c.drawImage(this.tmpC, 0, 0); c.globalAlpha = 1
  }
  rules(ctx, period, thick, ox, oy) {
    const key = `${period}|${thick}`; this.ruleC ??= {}; let r = this.ruleC[key]
    if (!r) { const hh = 24, w = 1024, cv = mk(w, Math.round(period * hh)), k = cv.getContext('2d'); k.fillStyle = INK; for (let i = 0; i < hh; i++) { k.beginPath(); for (let x = 0; x <= w; x += 8) { const a = (x / w) * TAU, y = period * (i + 0.5) + 0.28 * Math.sin(a * 5 + i * 1.7) + 0.2 * Math.sin(a * 11 + i * 4.1), h = period * thick * 0.5 * (1 + 0.16 * Math.sin(a * 7 + i * 2.3)); x ? k.lineTo(x, y - h) : k.moveTo(x, y - h) } for (let x = w; x >= 0; x -= 8) { const a = (x / w) * TAU, y = period * (i + 0.5) + 0.28 * Math.sin(a * 5 + i * 1.7) + 0.2 * Math.sin(a * 11 + i * 4.1), h = period * thick * 0.5 * (1 + 0.16 * Math.sin(a * 7 + i * 2.3)); k.lineTo(x, y + h) } k.fill() } r = this.ruleC[key] = cv }
    const p = ctx.createPattern(r, 'repeat'); p.setTransform(new DOMMatrix().translate(ox, oy)); return p
  }
}

// ---------- surfaces
const grid = (J, K, id) => ({ J, K, id, X: new Float32Array((J + 1) * (K + 1)), Y: new Float32Array((J + 1) * (K + 1)), Z: new Float32Array((J + 1) * (K + 1)) })
export const lineCount = (len, spacing) => Math.max(3, Math.round(len / spacing))

/**
 * A bent tube. pts: centres in creature space, r(u) -> [half height along up, half width along side], up: reference direction (creature space).
 * Only the side that faces the viewer is built. near: sample 0 is the back, sample K the belly. phi: optional [min, max] limits in radians,
 * measured from up towards the near side, for shells that do not close.
 */
export function tube(view, pts, r, { J, K = 10, up = [0, 0, 1], id = 1, upAt = null, phi = null, near = false, bow = 0 } = {}) {
  const n = pts.length, C = pts.map((p) => view.p(p)), g = grid(J, K, id), U = view.d(up)
  const Cx = (f) => { const i = Math.min(n - 2, Math.floor(f)), t = f - i; const p0 = C[Math.max(0, i - 1)], p1 = C[i], p2 = C[i + 1], p3 = C[Math.min(n - 1, i + 2)]; const h = (a, b, c, d) => 0.5 * (2 * b + (c - a) * t + (2 * a - 5 * b + 4 * c - d) * t * t + (3 * b - a - 3 * c + d) * t * t * t); return [h(p0[0], p1[0], p2[0], p3[0]), h(p0[1], p1[1], p2[1], p3[1]), h(p0[2], p1[2], p2[2], p3[2])] }
  for (let j = 0; j <= J; j++) {
    const u = j / J, f = u * (n - 1), c = Cx(f), a = Cx(Math.max(0, f - 0.05)), b = Cx(Math.min(n - 1, f + 0.05)); const T = v3.norm(v3.sub(b, a)); const R = upAt ? view.d(upAt(u)) : U
    let N = v3.sub(R, v3.mul(T, v3.dot(R, T))); N = v3.norm(N); let B = v3.cross(T, N); if ((near || phi) && v3.dot(B, view.ay) < 0) B = v3.mul(B, -1); const [ra, rb] = r(u), s = view.s
    const p0 = Math.atan2(-N[2] / Math.max(ra, 1e-6), B[2] / Math.max(rb, 1e-6)); let lo = p0, hi = p0 + Math.PI
    if (phi) { const [mn, mx] = phi(u); const w = (x) => { while (x < p0 - 1e-6) x += TAU; while (x > p0 + TAU) x -= TAU; return x }; const m0 = w(mn), m1 = w(mx); if (m0 < hi) lo = m0; if (m1 < hi) hi = m1 }
    const bw = typeof bow === 'function' ? bow(u) : bow
    for (let k = 0; k <= K; k++) { const bo = bw ? -bw * s * Math.pow(Math.sin(Math.PI * (k / K)), 0.8) : 0, ph = lerp(lo, hi, k / K), ca = Math.cos(ph) * ra * s, sa = Math.sin(ph) * rb * s, q = j * (K + 1) + k; g.X[q] = c[0] + N[0] * ca + B[0] * sa - T[0] * bo; g.Y[q] = c[1] + N[1] * ca + B[1] * sa - T[1] * bo; g.Z[q] = c[2] + N[2] * ca + B[2] * sa - T[2] * bo }
  }
  return g
}
/** Any patch: f(u, v) -> creature-space point; u runs across the lines (J of them), v along each line. */
export function patch(view, f, { J, K = 10, id = 1 } = {}) { const g = grid(J, K, id); for (let j = 0; j <= J; j++) for (let k = 0; k <= K; k++) { const p = view.p(f(j / J, k / K)), q = j * (K + 1) + k; g.X[q] = p[0]; g.Y[q] = p[1]; g.Z[q] = p[2] } return g }

/** Compound eye: black bead, engraved facets, one window of light. gaze [-1..1, -1..1] moves the dark spot that reads as a pupil. */
export function eye(st, x, y, r, { gaze = [0, 0], id = 1, lid = 0, tint = null } = {}) {
  if (st.bounds) { st.reach(x, y, r); return }
  if (st.shadowPaths) { const p = new Path2D(); p.arc(x, y, r, 0, TAU); st.shadowPaths.push(p); return }
  const c = st.ink; c.globalCompositeOperation = 'destination-out'; c.beginPath(); c.arc(x, y, r, 0, TAU); c.fill(); c.globalCompositeOperation = 'source-over'; c.fillStyle = INK
  if (tint) { const T = st.tint; T.globalCompositeOperation = 'destination-out'; T.beginPath(); T.arc(x, y, r, 0, TAU); T.fill(); T.globalCompositeOperation = 'source-over'; if (!st.noTint) { T.globalAlpha = 0.85; T.fillStyle = tint; T.beginPath(); T.arc(x, y, r, 0, TAU); T.fill() } T.globalCompositeOperation = 'destination-out'; T.globalAlpha = 1; T.beginPath(); T.ellipse(x - r * 0.33 + 4, y - r * 0.36 - 3, r * 0.3, r * 0.22, -0.7, 0, TAU); T.fill(); T.globalCompositeOperation = 'source-over' }
  const gx = x + gaze[0] * r * 0.34, gy = y + gaze[1] * r * 0.34
  // pupil-like dark spot, then rings that thin towards the rim
  c.beginPath(); c.arc(gx, gy, r * 0.47, 0, TAU); c.fill()
  const rings = Math.max(3, Math.round(r / 4.2)); c.beginPath()
  for (let i = 1; i <= rings; i++) { const f = i / (rings + 0.4), rr = lerp(r * 0.47, r, f), cx = lerp(gx, x, f), cy = lerp(gy, y, f), n = 40; for (let j = 0; j <= n; j++) { const a = (j / n) * TAU; xs[j] = cx + Math.cos(a) * rr; ys[j] = cy + Math.sin(a) * rr; const lit = Math.cos(a) * -0.67 + Math.sin(a) * -0.74; ws[j] = Math.max(0, (r * 0.53 / rings) * (0.5 - 0.42 * lit)) } st.line(n + 1, 0.1) }
  c.fill(); c.beginPath(); { const n = 48; for (let j = 0; j <= n; j++) { const a = (j / n) * TAU; xs[j] = x + Math.cos(a) * r; ys[j] = y + Math.sin(a) * r; const lit = Math.cos(a) * -0.67 + Math.sin(a) * -0.74; ws[j] = st.lw * (1.7 - 0.8 * lit) } st.line(n + 1, 0.1) } c.fill()
  // the window of light, and a softer one below
  c.globalCompositeOperation = 'destination-out'; c.beginPath(); c.ellipse(x - r * 0.33, y - r * 0.36, r * 0.25, r * 0.17, -0.7, 0, TAU); c.fill(); c.globalAlpha = 0.55; c.lineWidth = r * 0.07; c.beginPath(); c.arc(x, y, r * 0.72, 0.35, 1.25); c.stroke(); c.globalAlpha = 1; c.globalCompositeOperation = 'source-over'
}
