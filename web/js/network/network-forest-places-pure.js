// @ts-check

import { crownPlan } from './network-city-seating-pure.js';

/**
 * @typedef {{id: string, code: string, launcher: string|null|undefined, started: number|null,
 *   repo: string}} Seated
 */

const ROOM = 100;

/**
 * @param {Seated[]} sessions @param {{repo: string, x: number, z: number, R: number}[]} islands
 * @param {import('./network-city-seating-pure.js').Net[]} nets
 * @returns {Map<string, {x: number, z: number}>}
 */
export function crownPlaces(sessions, islands, nets) {
  /** @type {Map<string, {x: number, z: number}>} */ const out = new Map();
  for (const island of islands) {
    const here = sessions.filter((s) => s.repo === island.repo)
      .sort((a, b) => (a.started || 0) - (b.started || 0) || (a.id < b.id ? -1 : 1));
    if (!here.length) continue;
    const ids = new Map(here.map((s) => [s.code, s.id]));
    // Require launcher older than child to prevent cycles.
    const order = new Map(here.map((s, i) => [s.id, i]));
    /** @type {Map<string, string>} */ const parent = new Map();
    for (const s of here) {
      const up = ids.get(s.launcher || '');
      if (up && /** @type {number} */ (order.get(up)) < /** @type {number} */ (order.get(s.id))) parent.set(s.id, up);
    }
    const plan = crownPlan(here.map((s) => s.id), parent, nets, ROOM);
    const k = Math.min(1.6, island.R / plan.R);
    for (const [id, p] of plan.at) out.set(id, { x: island.x + p.x * k, z: island.z + p.z * k });
  }
  return out;
}
