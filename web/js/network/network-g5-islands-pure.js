// @ts-check
/*
 * Odea v2 — network-g5-islands-pure.js: what stands on the islands of the G5 layout: the guests, the absolute positions of the sessions and the circle around the islands. It reads the measures only: layer 1.
 *
 * Pure logic: neither DOM nor network.
 */

import { G5, cmp, columnHead, extentOf } from './network-g5-measures-pure.js';

/**
 * The gateway guests. Height: one floor above their thread (the highest if several), placed
 * on the plane at the barycenter of the threads they have access to (one today), pushed one
 * step outward so as not to fall under the thread; several guests of one spot spread around.
 * Without a known thread: either side of the humans, as before. Pure.
 */
export function setGuests(guests, posFrom, posH, nHumans, r = G5) {
  const groups = new Map();
  let freeOnes = 0;
  for (const x of guests) {
    const ps = (x.fils || []).map((id) => posFrom.get(id)).filter(Boolean);
    if (!ps.length) {
      const edge = ((nHumans - 1) / 2) * 40 + 40;
      posH.set(x.id, { x: (freeOnes % 2 ? -1 : 1) * (edge + Math.floor(freeOnes / 2) * 40), y: r.hautHumain, z: 0 });
      freeOnes++;
      continue;
    }
    const cx = ps.reduce((a, p) => a + p.x, 0) / ps.length, cz = ps.reduce((a, p) => a + p.z, 0) / ps.length;
    const key = `${Math.round(cx)}|${Math.round(cz)}`;
    if (!groups.has(key)) groups.set(key, { cx, cz, cy: Math.max(...ps.map((p) => p.y)), rf: Math.max(...ps.map((p) => p.r || 0)), xs: [] });
    groups.get(key).xs.push(x);
  }
  for (const g of groups.values()) {
    // outward (away from the center, where the human is); at the center: forward
    const d = Math.hypot(g.cx, g.cz);
    const ux = d > 1e-6 ? g.cx / d : 0, uz = d > 1e-6 ? g.cz / d : 1;
    const pas = g.rf + 14;
    g.xs.forEach((x, i) => {
      const a = (i - (g.xs.length - 1) / 2) * 0.6;   // a fan around the axis
      const ca = Math.cos(a), sa = Math.sin(a);
      const vx = ux * ca - uz * sa, vz = ux * sa + uz * ca;
      posH.set(x.id, { x: g.cx + vx * pas, y: r.hautHumain, z: g.cz + vz * pas });
    });
  }
}

/**
 * The absolute positions of the sessions: each one on its island, its column height read from
 * its context percentage.
 */
export function g5SessionPositions(O, r) {
  const posS = new Map();
  for (const island of O) for (const n of island.m) {
    n.x = island.x + n.lx; n.z = island.z + n.lz;
    const t = columnHead(n.pct, r);
    posS.set(n.id, { x: n.x, y: t.y, z: n.z, h: t.h, ...(n.rank === undefined ? {} : { rank: n.rank }) });
  }
  return posS;
}

/**
 * The circle around my islands; one that straddles it, or that fades away, does not push it.
 */
export function g5CircleOf(islands, lentShares, r) {
  const there = islands.filter((island) => !island.ghost), home = there.filter((island) => !lentShares.has(island.repo));
  return Math.max(60, extentOf(home.length ? home : there)) + r.margeCercle;
}
