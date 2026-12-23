/*
 * Odea v2 — the user's interface, network-sizes.js:
 * the size of the nodes of the Network view: radius of a session ball, a thread diamond and a
 * human, from the volume of the period (square root up to 24 h, logarithm beyond). Stateless:
 * reads `graph` (largest volume, long period, shared-thread model) and the chosen rendering.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { G5 } from './network-g5-pure.js';
import { graph } from './network-graph.js';
import { relativeSize } from './network-pure.js';
import { rendered } from './network-renders.js';

const view = /** @type {import('./network-style-3d.js').SceneGraph} */ (/** @type {unknown} */ (graph));   // see `SceneGraph`

/**
 * The fields of a scene node that give its size.
 * @typedef {object} SizedNode
 * @property {number|null} [__vol] messages up to the replay slice
 * @property {boolean} [__b2Shared]
 * @property {number} [msgs]
 * @property {number} [x] its place, set by the simulation
 * @property {{messages?: number, sharing?: Sharing|null, partage?: Sharing|null, team_id?: number|null}|null} [fil]
 * @property {unknown} [humain]
 * @property {unknown} [invite]
 */
/** @typedef {{team?: {id?: number|null}|null}} Sharing */

/**
 * Radius of a session ball: 3 + 13 x sqrt(messages / nmax), nmax = the largest volume of
 * the period (sessions and threads): the scale stays the same whatever the period. A mute
 * session (alive, without message) keeps the floor, 3.
 * @param {SizedNode} n
 */
export function nodeRadius(n) {
  // the column head has a fixed size: height says context
  if (rendered().g5) return G5.rayonColonne;
  return 3 + 13 * part(volume(n, n.msgs));
}

/**
 * the share of a volume on the scale, capped at 1: square root up to 24 h, logarithm beyond,
 * where the root left 88% of sessions at the floor (`network-pure.relativeSize`).
 * @param {number} v
 */
export function part(v) { return relativeSize(v, view.nmax, view.longue); }

/** @param {SizedNode|null|undefined} n */
export function isB2SharedThread(n) {
  if (!n || !n.fil || !view.b2Model) return false;
  const sh = n.fil.sharing || n.fil.partage;
  const teamId = n.fil.team_id ?? (sh && sh.team && sh.team.id) ?? null;
  return Boolean(sh || teamId != null || n.__b2Shared);
}

/**
 * Radius of a thread diamond: 4.5 + 17 x sqrt(messages / nmax). At equal volume, a thread
 * is always bigger than a session: hubs orient the graph, they read at least as big.
 * Shared-thread diamonds in B2 mode are scaled up (~1.4x) as bridge beacons.
 * @param {SizedNode} n
 */
export function threadRadius(n) {
  const base = 4.5 + 17 * part(volume(n, n.fil && n.fil.messages));
  return isB2SharedThread(n) ? base * 1.4 : base;
}

/**
 * The volume giving size: that of the period, or in replay the messages up to the slice.
 * @param {SizedNode} o @param {number|null|undefined} period
 */
export function volume(o, period) {
  return (o.__vol !== null && o.__vol !== undefined ? o.__vol : period) || 0;
}

/**
 * Radius of a human: 5 + 12 x sqrt(messages / nmax). Higher floor than a session: mute,
 * the human stays well visible — "I do not see myself" is what must no longer happen.
 * @param {SizedNode} n
 */
export function radiusHuman(n) {
  // a guest is seen from afar, even mute (higher floor).
  return (n.invite ? 10 : 5) + 12 * part(volume(n, n.msgs));
}

/** @param {SizedNode} n */
export function radiusOf(n) {
  if (n.fil) return threadRadius(n);
  if (n.humain) return radiusHuman(n);
  return nodeRadius(n);
}
