// @ts-check

export const GLIDE = { ms: 2000 };

/**
 * @typedef {import('./network-g5-measures-pure.js').Island} Island
 * @typedef {import('./network-g5-measures-pure.js').Places} Places
 * @typedef {import('./network-g5-measures-pure.js').Glide} Glide
 */

/** @param {{m: Array<{id: string}>}} island */
export function membership(island) { return island.m.map((n) => n.id).sort().join(' '); }

/**
 * @param {Island[]} O
 */
export function placesOf(O) {
  return {
    islands: new Map(O.map((i) => [i.repo, { x: i.x, z: i.z, R: i.R, fade: i.fade ?? 1 }])),
    sessions: new Map(O.flatMap((i) => i.m.map((n) => [n.id, { lx: n.lx, lz: n.lz }]))),
  };
}

/**
 * @param {Places} from @param {Places & {circle: number}} to @param {number} now @param {boolean} always
 */
export function planGlide(from, to, now, always) {
  const moves = (/** @type {object|undefined} */ a, /** @type {object} */ b) => a && Object.keys(b)
    .some((k) => Math.abs(/** @type {Record<string, number>} */ (a)[k] - /** @type {Record<string, number>} */ (b)[k]) > 0.01);
  const any = [...to.islands].some(([repo, b]) => moves(from.islands.get(repo), b))
    || [...to.sessions].some(([id, b]) => moves(from.sessions.get(id), b))
    || Math.abs((from.circle ?? to.circle) - to.circle) > 0.01;
  return any || always ? { start: now, from, to } : null;
}

/**
 * @param {Island[]} O @param {Glide} glide @param {number} now @param {number} ms
 */
export function applyGlide(O, glide, now, ms) {
  const t = ms > 0 ? Math.min(1, Math.max(0, (now - glide.start) / ms)) : 1;
  const k = t * t * (3 - 2 * t);
  // Snap at k >= 1 so float drift never misses the exact target.
  const mix = (/** @type {number} */ a, /** @type {number} */ b) => (k >= 1 ? b : a + (b - a) * k);
  for (const island of O) {
    const a = glide.from.islands.get(island.repo), b = glide.to.islands.get(island.repo);
    for (const n of island.m) {
      const q = glide.to.sessions.get(n.id), p = /** @type {{lx: number, lz: number}} */ (glide.from.sessions.get(n.id) || q);
      if (q) { n.lx = mix(p.lx, q.lx); n.lz = mix(p.lz, q.lz); }
    }
    if (!b) continue;
    const c = a || b;
    island.x = mix(c.x, b.x); island.z = mix(c.z, b.z); island.R = mix(c.R, b.R);
    if (island.ghost) island.fade = mix(/** @type {number} */ (c.fade), /** @type {number} */ (b.fade));
  }
  return k;
}

/** @typedef {{x: number, z: number, R: number}} Circle */

/**
 * Push other islands apart just enough so the bitten circle covers none, keeping them mutually clear.
 * @template T
 * @param {T & Circle} bite @param {Array<T & Circle>} others @param {number} [gap] @param {number} [passes]
 * @returns {Array<T & Circle>}
 */
export function makeRoomForBite(bite, others, gap = 24, passes = 10) {
  /** @type {Set<T & Circle>} */
  const moved = new Set();
  const push = (/** @type {T & Circle} */ o, /** @type {number} */ fx, /** @type {number} */ fz,
    /** @type {number} */ d, /** @type {number} */ need) => {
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
  return /** @type {Array<T & Circle>} */ ([...moved]);
}
