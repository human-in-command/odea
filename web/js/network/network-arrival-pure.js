// @ts-check

// Seed radius from neighbors (link length 40) and max settle speed per step before friction.
export const ARRIVAL = { rayon: 18, vitesseMax: 2.5 };
const GOLDEN_ANGLE = 2.399963229728653;

/**
 * @typedef {string} NodeId
 * @typedef {{ x: number, y: number, z: number }} Pos
 * @typedef {{ id: NodeId, x: number, y: number, z: number, pinned?: boolean, isThread?: boolean, repo?: string | null }} ArrivalNode
 * @typedef {{ a: NodeId, b: NodeId, key: NodeId }} ArrivalLink
 */

/**
 * @param {ArrivalNode|undefined} n
 * @returns {boolean}
 */
const done3 = (n) => !!n && Number.isFinite(n.x) && Number.isFinite(n.y) && Number.isFinite(n.z);

// Keep placed/pinned nodes fixed on rebuild; only new nodes, settling nodes, and new non-thread endpoints move.
/**
 * @param {ArrivalNode[]} nodeList
 * @param {ArrivalLink[]} links
 * @param {{connus?: Set<NodeId>|null, knownLinks?: Set<NodeId>, enCours?: Set<NodeId>,
 *          rayon?: number}} [options]
 * @returns {{mobiles: Set<NodeId>, positions: Map<NodeId, Pos>}}
 */
export function arrivalPlan(nodeList, links, { connus: knownList, knownLinks = new Set(), enCours: inProgress = new Set(),
  rayon: radius = ARRIVAL.rayon } = {}) {
  const byId = new Map(nodeList.map((n) => /** @type {[NodeId, ArrivalNode]} */ ([n.id, n])));
  /** @type {Map<NodeId, Pos>} */
  const place = new Map();
  for (const n of nodeList) if (knownList && knownList.has(n.id) && done3(n)) place.set(n.id, { x: n.x, y: n.y, z: n.z });
  /** @type {Set<NodeId>} */
  const movable = new Set();
  const newOnes = nodeList.filter((n) => !place.has(n.id)).map((n) => n.id);
  for (const id of newOnes) movable.add(id);
  for (const id of inProgress) if (byId.has(id) && !(/** @type {ArrivalNode} */ (byId.get(id))).pinned) movable.add(id);
  /** @type {Map<NodeId, NodeId[]>} */
  const neighbors = new Map(nodeList.map((n) => [n.id, []]));
  for (const l of links) {
    if (!neighbors.has(l.a) || !neighbors.has(l.b)) continue;
    /** @type {NodeId[]} */ (neighbors.get(l.a)).push(l.b);
    /** @type {NodeId[]} */ (neighbors.get(l.b)).push(l.a);
    if (knownLinks.has(l.key) || !place.has(l.a) || !place.has(l.b)) continue;
    // New link between two placed nodes: move only the non-thread endpoint.
    for (const id of [l.a, l.b]) {
      const n = /** @type {ArrivalNode} */ (byId.get(id));
      if (!n.isThread && !n.pinned) movable.add(id);
    }
  }
  /** @type {Map<NodeId, Pos>} */
  const positions = new Map();
  if (!place.size) return { mobiles: movable, positions }; // nothing placed: full initial spread
  let cx = 0, cy = 0, cz = 0;
  for (const q of place.values()) { cx += q.x; cy += q.y; cz += q.z; }
  cx /= place.size; cy /= place.size; cz /= place.size;
  /** @type {Map<string, number>} */
  const seenOnes = new Map();
  /**
   * @param {NodeId} id
   * @param {Pos[]} pts
   */
  const seed = (id, pts) => {
    let bx = 0, by = 0, bz = 0;
    for (const q of pts) { bx += q.x; by += q.y; bz += q.z; }
    bx /= pts.length; by /= pts.length; bz /= pts.length;
    const key = `${Math.round(bx)}|${Math.round(by)}`;
    const k = seenOnes.get(key) || 0;
    seenOnes.set(key, k + 1);
    let a = Math.atan2(by - cy, bx - cx);
    if (Math.hypot(bx - cx, by - cy) < 1e-6) a = 0;
    a += k * GOLDEN_ANGLE; // spread coincident seeds around the barycenter
    const q = { x: bx + Math.cos(a) * radius, y: by + Math.sin(a) * radius, z: bz };
    positions.set(id, q);
    place.set(id, q);
  };
  // Seed order: placed neighbors -> same-repo sessions -> seeded neighbors -> graph center.
  /** @type {Set<NodeId>} */
  const setOnes = new Set(place.keys());
  /**
   * @param {NodeId} id
   * @param {Set<NodeId>|Map<NodeId, Pos>} ens
   * @returns {Pos[]}
   */
  const neighborsIn = (id, ens) => /** @type {NodeId[]} */ (neighbors.get(id)).filter((v) => ens.has(v)).map((v) => /** @type {Pos} */ (place.get(v)));
  /**
   * @param {NodeId} id
   * @returns {Pos[]}
   */
  const brothers = (id) => {
    const d = /** @type {ArrivalNode} */ (byId.get(id)).repo;
    return d ? nodeList.filter((m) => m.repo === d && setOnes.has(m.id)).map((m) => /** @type {Pos} */ (place.get(m.id))) : [];
  };
  /** @type {NodeId[]} */
  let remainder = [];
  for (const id of newOnes) {
    const pts = neighborsIn(id, setOnes);
    if (pts.length) seed(id, pts); else remainder.push(id);
  }
  remainder = remainder.filter((id) => {
    const pts = brothers(id);
    if (pts.length) { seed(id, pts); return false; }
    return true;
  });
  while (remainder.length) {
    /** @type {NodeId[]} */
    const next = [];
    for (const id of remainder) {
      const pts = neighborsIn(id, place);
      if (pts.length) seed(id, pts); else next.push(id);
    }
    if (next.length === remainder.length) seed(/** @type {NodeId} */ (next.shift()), [{ x: cx, y: cy, z: cz }]);
    remainder = next;
  }
  return { mobiles: movable, positions };
}

/**
 * @param {number} vx
 * @param {number} vy
 * @param {number} vz
 * @param {number} [max]
 * @returns {number}
 */
export function arrivalBrake(vx, vy, vz, max = ARRIVAL.vitesseMax) {
  const v = Math.hypot(vx, vy, vz);
  return v > max ? max / v : 1;
}

/**
 * @param {Set<NodeId>} oldOnes
 * @param {Set<NodeId>|Iterable<NodeId>} currentOnes
 * @returns {Set<NodeId>}
 */
export function newIds(oldOnes, currentOnes) {
  const out = new Set();
  for (const id of currentOnes) if (!oldOnes.has(id)) out.add(id);
  return out;
}

// Normalized coords in [-1, 1]; z > 1 is behind the camera.
/**
 * @param {Array<{ x: number, y: number, z: number }>} points
 * @param {number} [margin]
 * @returns {boolean}
 */
export function outOfFrame(points, margin = 0) {
  const lim = 1 - margin;
  for (const p of points) {
    if (!Number.isFinite(p.x) || !Number.isFinite(p.y)) continue;
    if (Math.abs(p.x) > lim || Math.abs(p.y) > lim || p.z > 1) return true;
  }
  return false;
}
