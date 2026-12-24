// @ts-check

import { clamp } from './network-forest-camera-pure.js';
import { talkingAt } from './network-forest-messages-pure.js';

/**
 * @typedef {{ thread: number | null, root: string | null }} Choice
 * @typedef {{ atMs: number, people: string[] }} Curve
 * @typedef {{ thread: number, curves: Curve[] }} Thread
 * @typedef {{ people: Map<string, number>, threads: Set<number> }} Links
 */

/**
 * @param {Choice} choice the discussion or the session chosen, or none
 * @param {Thread[]} threads the discussions, with the people who took part at each minute
 * @param {number} atMs the instant looked at
 * @returns {Links} the strength of each lineage linked to the choice at the instant, and the discussions linked to it
 */
export function linksOf(choice, threads, atMs) {
  /** @type {Map<string, number>} */
  const people = new Map();
  /** @type {Set<number>} */
  const linked = new Set();
  if (choice.thread !== null) {
    const thread = threads.find((t) => t.thread === choice.thread);
    const current = thread ? lastCurve(thread.curves, atMs) : null;
    if (thread && current) {
      linked.add(thread.thread);
      for (const p of current.people) people.set(p, 1);
    }
  } else if (choice.root !== null) {
    people.set(choice.root, 1);
    for (const t of threads) {
      for (const c of t.curves) {
        if (c.atMs > atMs || !talkingAt(c.atMs, atMs) || !c.people.includes(choice.root)) continue;
        linked.add(t.thread);
        for (const p of c.people) if (!people.has(p)) people.set(p, 0.6);
      }
    }
  }
  return { people, threads: linked };
}

/**
 * @template {{ id: string }} T
 * @param {T[]} heads the badges a click may reach, each by its lineage
 * @param {Links | null} links the links of the active choice, or null without one
 * @returns {T[]} the badges that answer: all of them without a choice, the linked ones with it
 */
export function answeringHeads(heads, links) {
  return links ? heads.filter((h) => links.people.has(h.id)) : heads;
}

/**
 * @param {{ x: number, z: number }[]} places the people and the nodes of a discussion up to the instant
 * @param {number} at the height of the instant
 * @param {number} startY the height of its first message
 * @returns {{ x: number, y: number, z: number, d: number } | null} the view of a discussion, its top in the picture as the page frames it
 */
export function frameOfDiscussion(places, at, startY) {
  const span = spanOf(places);
  if (!span) return null;
  const lo = Math.max(at - 2200, Math.min(at, startY));
  const d = clamp(Math.max(span.size * 1.5, (at - lo) * 1.9), 1100, 7000);
  return { x: span.x, y: Math.min(at - d * 0.12, (at + lo) / 2), z: span.z, d };
}

/**
 * @param {{ x: number, z: number }[]} places the session and the sessions it is linked to by its launch
 * @param {number} at the height of the instant
 * @param {number} endY the height where the session ends, Infinity while it goes on
 * @param {number} kinStartY the lowest height of its links, Infinity without any
 * @returns {{ x: number, y: number, z: number, d: number } | null} the view of a session with its kin, as the page frames it
 */
export function frameOfSession(places, at, endY, kinStartY) {
  const span = spanOf(places);
  if (!span) return null;
  const top = Math.min(at, endY);
  const lo = Math.max(top - 1500, Math.min(top, kinStartY));
  const d = clamp(Math.max(span.size * 1.5, (top - lo) * 2.1), 1300, 7000);
  return { x: span.x, y: Math.min(top - d * 0.12, (top + lo) / 2), z: span.z, d };
}

/**
 * @param {{ x: number, z: number }[]} places
 * @returns {{ x: number, z: number, size: number } | null} the centre of the places and the size of their box
 */
function spanOf(places) {
  if (places.length === 0) return null;
  const xs = places.map((p) => p.x), zs = places.map((p) => p.z);
  const minX = Math.min(...xs), maxX = Math.max(...xs), minZ = Math.min(...zs), maxZ = Math.max(...zs);
  return { x: (minX + maxX) / 2, z: (minZ + maxZ) / 2, size: Math.hypot(maxX - minX, maxZ - minZ) };
}

/**
 * @param {Curve[]} curves the curves of a discussion, in time order
 * @param {number} atMs
 * @returns {Curve | null} the last curve at or before the instant
 */
function lastCurve(curves, atMs) {
  /** @type {Curve | null} */
  let out = null;
  for (const c of curves) if (c.atMs <= atMs) out = c;
  return out;
}
