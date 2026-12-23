// @ts-check
/*
 * Odea v2 — network-forest-places-pure.js: where the sessions of a project stand in the forest
 * of time: each in the middle of the crown of those it launched, those who share threads next
 * to each other (`crownPlan`), drawn in to hold on the ground of the project.
 *
 * Pure logic: neither DOM nor network.
 */

import { crownPlan } from './network-city-seating-pure.js';

/**
 * @typedef {{id: string, code: string, launcher: string|null|undefined, started: number|null,
 *   repo: string}} Seated
 */

/** The room asked between two sessions, before the crowns are drawn in. */
const ROOM = 100;

/**
 * The place of each session on the ground of its project.
 *
 * @param {Seated[]} sessions @param {{repo: string, x: number, z: number, R: number}[]} islands
 * @param {import('./network-city-seating-pure.js').Net[]} nets the threads, `ends` as session ids
 * @returns {Map<string, {x: number, z: number}>} by session id
 */
export function crownPlaces(sessions, islands, nets) {
  /** @type {Map<string, {x: number, z: number}>} */ const out = new Map();
  for (const island of islands) {
    const here = sessions.filter((s) => s.repo === island.repo)
      .sort((a, b) => (a.started || 0) - (b.started || 0) || (a.id < b.id ? -1 : 1));
    if (!here.length) continue;
    const ids = new Map(here.map((s) => [s.code, s.id]));
    // a launcher older than the one it launched: no loop of launchers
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
