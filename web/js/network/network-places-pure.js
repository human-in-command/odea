// @ts-check
/*
 * Odea v2 — network-places-pure.js: where sessions and projects stand on the ground, whatever
 * view draws them. The result depends only on the sessions present (project, name and start of their
 * handoff chain, identifier), never on the order they arrived in, on their context or activity,
 * nor on what was drawn before: a reload finds the same places. It reads the measures only.
 *
 * Pure logic: neither DOM nor network.
 */

import { G5, cmp, extentOf, footprint, straddle } from './network-g5-measures-pure.js';

/** The context a session is measured with when it takes its ground: the real one changes at each turn. */
const NOMINAL_PCT = 50;
/** The rounds that draw the projects towards the center, and how much each takes. */
const ROUNDS = 1500;
const PULL = 0.994;

/**
 * @typedef {typeof G5} Measures
 * @typedef {{id: string, started?: number|null, chain?: string|null, travaille?: boolean, lx?: number, lz?: number}} Seated
 * @typedef {{repo: string, R: number, x?: number, z?: number}} Island
 * @typedef {{repo: string, R: number, x: number, z: number}} Placed
 */

/** The distance between two neighboring sessions of a project: the same for 3 sessions or 400. */
/** @param {Measures} [r] */
export function sessionSpacing(r = G5) { return footprint(NOMINAL_PCT) * 2.2 + r.airSession; }

/**
 * Who chooses first: the oldest chain. The heir of a handoff keeps the start of its chain, so
 * it chooses when its predecessor did.
 * @template {Seated} T
 * @param {T[]} members
 */
export function placeOrder(members) {
  return [...members].sort((a, b) => (a.started || 0) - (b.started || 0)
    || cmp(a.chain || '', b.chain || '') || cmp(a.id, b.id));
}

/**
 * The k-th place of a project, from its middle outwards (a sunflower).
 * @param {number} k @param {number} spacing
 */
export function slot(k, spacing) {
  if (k === 0) return { x: 0, z: 0 };
  const rho = spacing * 0.62 * Math.sqrt(k + 0.5), a = k * 2.39996 + 0.6;
  return { x: Math.cos(a) * rho, z: Math.sin(a) * rho };
}

/**
 * The radius of a project of `n` sessions: its ground grows like their number.
 * @param {number} n @param {Measures} [r]
 */
export function projectRadius(n, r = G5) { return sessionSpacing(r) * 0.7 * Math.sqrt(n); }

/**
 * A number in [0, 1) drawn from a name (FNV-1a, then mixed so that names one letter apart fall
 * far from each other).
 * @param {string} name
 */
export function drawn(name) {
  let h = 0x811c9dc5;
  for (let i = 0; i < name.length; i++) h = Math.imul(h ^ name.charCodeAt(i), 0x01000193);
  h = Math.imul(h ^ (h >>> 16), 0x85ebca6b);
  h = Math.imul(h ^ (h >>> 13), 0xc2b2ae35);
  return ((h ^ (h >>> 16)) >>> 0) / 4294967296;
}

/**
 * The point of its project a chain would like to stand on, drawn from its name and spread over
 * the whole ground of `n` sessions.
 * @param {string} chain @param {number} n @param {number} spacing
 */
function wish(chain, n, spacing) {
  const rho = spacing * 0.62 * Math.sqrt(n * drawn(chain + '/far')), a = drawn(chain) * Math.PI * 2;
  return { x: Math.cos(a) * rho, z: Math.sin(a) * rho };
}

/**
 * Gives each session of a project its place (`lx`, `lz`) and returns the sessions, in the order
 * of `placeOrder`, with the radius of the project. A project of `n` sessions has the `n` first
 * places; in that order, each session takes the free one nearest to the point its chain draws.
 * A departure therefore only moves the sessions that wanted the freed ground.
 * @template {Seated} T
 * @param {T[]} members @param {Measures} [r]
 */
export function seatProject(members, r = G5) {
  const m = placeOrder(members), spacing = sessionSpacing(r);
  const free = m.map((_, i) => slot(i, spacing));
  for (const n of m) {
    const w = wish(n.chain || n.id, m.length, spacing);
    let best = 0, near = Infinity;
    free.forEach((p, i) => {
      const d = Math.hypot(p.x - w.x, p.z - w.z);
      if (d < near) { near = d; best = i; }
    });
    const [p] = free.splice(best, 1);
    n.lx = p.x; n.lz = p.z;
  }
  return { m, R: projectRadius(m.length, r) };
}

/**
 * The direction a project stands in, seen from the center: drawn from its name.
 * @param {string} name
 */
export function projectAngle(name) { return drawn(name) * Math.PI * 2; }

/**
 * Pushes overlapping projects apart until `gap` separates them, the smaller one stepping
 * aside the most, for `rounds` rounds at most.
 * @param {Placed[]} set @param {number} gap @param {number} rounds
 */
export function apart(set, gap, rounds) {
  for (let k = 0, moved = true; moved && k < rounds; k++) {
    moved = false;
    for (let i = 0; i < set.length; i++) for (let j = i + 1; j < set.length; j++) {
      const a = set[i], b = set[j];
      let dx = b.x - a.x, dz = b.z - a.z, d = Math.hypot(dx, dz);
      const q = a.R + b.R + gap - d;
      if (q <= 1e-6) continue;
      if (d < 1e-6) { dx = 1; dz = 0; d = 1; }
      const share = b.R * b.R / (a.R * a.R + b.R * b.R), e = q / d;
      a.x -= dx * e * share; a.z -= dz * e * share;
      b.x += dx * e * (1 - share); b.z += dz * e * (1 - share);
      moved = true;
    }
  }
}

/**
 * The center of the smallest circle around the projects (approached step by step).
 * @param {Placed[]} set
 */
function middle(set) {
  if (set.length === 1) return { x: set[0].x, z: set[0].z };
  let x = 0, z = 0;
  for (let t = 1; t < 2000 && set.length; t++) {
    let farthest = set[0], far = -1;
    for (const p of set) {
      const d = Math.hypot(p.x - x, p.z - z) + p.R;
      if (d > far) { far = d; farthest = p; }
    }
    x += (farthest.x - x) / (t + 1); z += (farthest.z - z) / (t + 1);
  }
  return { x, z };
}

/**
 * Sets `x`, `z` on each project: each starts on its own side, then all are drawn towards the
 * center, the same gap (`ecartIles`) kept between neighbors, and the whole is centered on the
 * human. A project whose sessions are partly lent to a team (`lent`: name -> share) straddles
 * the circle around the others.
 * @param {Island[]} islands @param {Measures} [r] @param {Map<string, number>} [lent]
 */
export function placeProjects(islands, r = G5, lent = new Map()) {
  const all = /** @type {Placed[]} */ ([...islands]).sort((a, b) => b.R - a.R || cmp(a.repo, b.repo));
  const home = all.filter((p) => !lent.has(p.repo));
  const reach = Math.sqrt(home.reduce((a, p) => a + (p.R + r.ecartIles / 2) ** 2, 0));
  for (const p of home) {
    const angle = projectAngle(p.repo);
    p.x = Math.cos(angle) * reach; p.z = Math.sin(angle) * reach;
  }
  apart(home, r.ecartIles, 200);
  for (let t = 0; t < ROUNDS; t++) {
    for (const p of home) { p.x *= PULL; p.z *= PULL; }
    apart(home, r.ecartIles, 3);
  }
  apart(home, r.ecartIles, 400);
  const c = middle(home);
  // `+ 0`: never -0 at the center
  for (const p of home) { p.x = p.x - c.x + 0; p.z = p.z - c.z + 0; }
  const crown = extentOf(home);
  for (const p of all.filter((q) => lent.has(q.repo))) {
    const d = Math.max(0, straddle(crown, p.R, lent.get(p.repo) ?? 0, r)), angle = projectAngle(p.repo);
    p.x = Math.cos(angle) * d; p.z = Math.sin(angle) * d;
  }
}
