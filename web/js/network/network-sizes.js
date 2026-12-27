
import { G5 } from './network-g5-pure.js';
import { graph } from './network-graph.js';
import { relativeSize } from './network-pure.js';
import { humanRadius } from './network-sizes-pure.js';

const view = /** @type {import('./network-style-3d.js').SceneGraph} */ (/** @type {unknown} */ (graph));

/**
 * @typedef {object} SizedNode
 * @property {number|null} [__vol]
 * @property {boolean} [__b2Shared]
 * @property {number} [msgs]
 * @property {number} [x]
 * @property {{messages?: number, sharing?: Sharing|null, partage?: Sharing|null, team_id?: number|null}|null} [fil]
 * @property {unknown} [humain]
 * @property {unknown} [invite]
 */
/** @typedef {{team?: {id?: number|null}|null}} Sharing */

/**
 * @param {SizedNode} n
 */
export function nodeRadius(n) {
  return G5.columnRadius;
}

/**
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
 * Shared B2 threads scale 1.4x as bridge beacons.
 * @param {SizedNode} n
 */
export function threadRadius(n) {
  const base = 4.5 + 17 * part(volume(n, n.fil && n.fil.messages));
  return isB2SharedThread(n) ? base * 1.4 : base;
}

/**
 * @param {SizedNode} o @param {number|null|undefined} period
 */
export function volume(o, period) {
  return (o.__vol !== null && o.__vol !== undefined ? o.__vol : period) || 0;
}

/**
 * Higher floor keeps mute humans and guests legible from afar.
 * @param {SizedNode} n
 */
export function radiusHuman(n) {
  return humanRadius(part(volume(n, n.msgs)), Boolean(n.invite));
}

/** @param {SizedNode} n */
export function radiusOf(n) {
  if (n.fil) return threadRadius(n);
  if (n.humain) return radiusHuman(n);
  return nodeRadius(n);
}
