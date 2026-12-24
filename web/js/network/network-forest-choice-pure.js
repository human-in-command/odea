// @ts-check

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
 * @returns {Links} the strength of each lineage linked to the choice at the instant (1 for the chosen ones, 0.6 for the
 *   participants of the recent discussions of a chosen session), and the discussions linked to it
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
