// @ts-check

import { G5, cmp, columnHead, extentOf } from './network-g5-measures-pure.js';

/**
 * Guests float one step outward from their thread barycenter to avoid falling under it.
 * @typedef {import('./network-g5-measures-pure.js').Island} Island
 * @typedef {import('./network-g5-measures-pure.js').Measures} Measures
 * @typedef {{x: number, y: number, z: number, r?: number}} ThreadPlace
 * @param {Array<import('./network-g5-measures-pure.js').EntryHuman>} guests
 * @param {Map<string, ThreadPlace>} posFrom @param {Map<string, {x: number, y: number, z: number}>} posH
 * @param {number} nHumans @param {Measures} [r]
 */
export function setGuests(guests, posFrom, posH, nHumans, r = G5) {
  /** @type {Map<string, {cx: number, cz: number, cy: number, rf: number, xs: Array<{id: string}>}>} */
  const groups = new Map();
  let freeOnes = 0;
  for (const x of guests) {
    const ps = /** @type {ThreadPlace[]} */ ((x.threads || []).map((id) => posFrom.get(id)).filter(Boolean));
    if (!ps.length) {
      const edge = ((nHumans - 1) / 2) * 40 + 40;
      posH.set(x.id, { x: (freeOnes % 2 ? -1 : 1) * (edge + Math.floor(freeOnes / 2) * 40), y: r.humanHeight, z: 0 });
      freeOnes++;
      continue;
    }
    const cx = ps.reduce((a, p) => a + p.x, 0) / ps.length, cz = ps.reduce((a, p) => a + p.z, 0) / ps.length;
    const key = `${Math.round(cx)}|${Math.round(cz)}`;
    if (!groups.has(key)) groups.set(key, { cx, cz, cy: Math.max(...ps.map((p) => p.y)), rf: Math.max(...ps.map((p) => p.r || 0)), xs: [] });
    /** @type {{xs: Array<{id: string}>}} */ (groups.get(key)).xs.push(x);
  }
  for (const g of groups.values()) {
    // Push outward away from the central human (or forward when centered).
    const d = Math.hypot(g.cx, g.cz);
    const ux = d > 1e-6 ? g.cx / d : 0, uz = d > 1e-6 ? g.cz / d : 1;
    const step = g.rf + 14;
    g.xs.forEach((x, i) => {
      const a = (i - (g.xs.length - 1) / 2) * 0.6;
      const ca = Math.cos(a), sa = Math.sin(a);
      const vx = ux * ca - uz * sa, vz = ux * sa + uz * ca;
      posH.set(x.id, { x: g.cx + vx * step, y: r.humanHeight, z: g.cz + vz * step });
    });
  }
}

/**
 * @param {Island[]} O @param {Measures} r
 */
export function g5SessionPositions(O, r) {
  const posS = new Map();
  for (const island of O) for (const n of island.m) {
    n.x = island.x + n.lx; n.z = island.z + n.lz;
    const t = columnHead(n.pct, r);
    posS.set(n.id, { x: n.x, y: t.y, z: n.z, h: t.h, ...(n.rank === undefined ? {} : { rank: n.rank }), ...(n.head ? { head: true } : {}) });
  }
  return posS;
}

/**
 * Ghost and straddling islands do not push out the home circle.
 * @param {Island[]} islands @param {Map<string, number>} lentShares @param {Measures} r
 */
export function g5CircleOf(islands, lentShares, r) {
  const there = islands.filter((island) => !island.ghost), home = there.filter((island) => !lentShares.has(island.repo));
  return Math.max(60, extentOf(home.length ? home : there)) + r.circleMargin;
}
