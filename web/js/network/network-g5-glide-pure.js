// @ts-check
/*
 * Odea v2 — network-g5-glide-pure.js: the glide of the G5 layout: its duration, the glide plans and the room made for a bite. It reads nothing: layer 0.
 *
 * Pure logic: neither DOM nor network.
 */

/**
 * The glide: islands, sessions and the circles around them reach their new place together in
 * `ms`; an emptied island fades where it was.
 */
export const GLIDE = { ms: 2000 };

export function membership(island) { return island.m.map((n) => n.id).sort().join(' '); }

/** The places of a layout: what a glide leaves from, and where it goes. */
export function placesOf(O) {
  return {
    islands: new Map(O.map((i) => [i.repo, { x: i.x, z: i.z, R: i.R, fade: i.fade ?? 1 }])),
    sessions: new Map(O.flatMap((i) => i.m.map((n) => [n.id, { lx: n.lx, lz: n.lz }]))),
  };
}

/**
 * The glide from `from` to `to`, or null if nothing moves (unless `always`). What is new is
 * simply there.
 */
export function planGlide(from, to, now, always) {
  const moves = (a, b) => a && Object.keys(b).some((k) => Math.abs(a[k] - b[k]) > 0.01);
  const any = [...to.islands].some(([repo, b]) => moves(from.islands.get(repo), b))
    || [...to.sessions].some(([id, b]) => moves(from.sessions.get(id), b))
    || Math.abs((from.circle ?? to.circle) - to.circle) > 0.01;
  return any || always ? { start: now, from, to } : null;
}

/** Moves islands and sessions to their point of the glide; returns its progress, 0 to 1. */
export function applyGlide(O, glide, now, ms) {
  const t = ms > 0 ? Math.min(1, Math.max(0, (now - glide.start) / ms)) : 1;
  const k = t * t * (3 - 2 * t);
  // at the end, the target itself: a sum could miss it by the last bit
  const mix = (a, b) => (k >= 1 ? b : a + (b - a) * k);
  for (const island of O) {
    const a = glide.from.islands.get(island.repo), b = glide.to.islands.get(island.repo);
    for (const n of island.m) {
      const q = glide.to.sessions.get(n.id), p = glide.from.sessions.get(n.id) || q;
      if (q) { n.lx = mix(p.lx, q.lx); n.lz = mix(p.lz, q.lz); }
    }
    if (!b) continue;
    const c = a || b;
    island.x = mix(c.x, b.x); island.z = mix(c.z, b.z); island.R = mix(c.R, b.R);
    if (island.ghost) island.fade = mix(c.fade, b.fade);
  }
  return k;
}

/**
 * Makes room for a bitten island: the other islands (the lightest elements) move apart, just
 * enough, so that the larger circle covers none of them; they keep clear of each other too.
 * Mutates `x` and `z` of `others`; returns the ones that moved.
 */
export function makeRoomForBite(bite, others, gap = 24, passes = 10) {
  const moved = new Set();
  const push = (o, fx, fz, d, need) => {
    const ux = d > 1e-6 ? fx / d : 1, uz = d > 1e-6 ? fz / d : 0;
    o.x += ux * (need - d); o.z += uz * (need - d);
    moved.add(o);
  };
  for (let pass = 0; pass < passes; pass++) {
    let any = false;
    for (const o of others) {
      const d = Math.hypot(o.x - bite.x, o.z - bite.z), need = o.R + bite.R + gap;
      if (d < need) { push(o, o.x - bite.x, o.z - bite.z, d, need); any = true; }
    }
    for (let i = 0; i < others.length; i++) {
      for (let j = i + 1; j < others.length; j++) {
        const a = others[i], b = others[j];
        const d = Math.hypot(b.x - a.x, b.z - a.z), need = a.R + b.R + gap;
        if (d < need) {
          const half = (need - d) / 2, ux = d > 1e-6 ? (b.x - a.x) / d : 1, uz = d > 1e-6 ? (b.z - a.z) / d : 0;
          a.x -= ux * half; a.z -= uz * half; b.x += ux * half; b.z += uz * half;
          moved.add(a); moved.add(b); any = true;
        }
      }
    }
    if (!any) break;
  }
  return [...moved];
}
