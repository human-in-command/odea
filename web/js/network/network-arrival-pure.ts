// Seed radius from neighbors (link length 40) and max settle speed per step before friction.
export const ARRIVAL = { rayon: 18, vitesseMax: 2.5 };
const GOLDEN_ANGLE = 2.399963229728653;


export type NodeId = string;
export type Pos = { x: number; y: number; z: number };
export type ArrivalNode = { id: NodeId; x: number; y: number; z: number; pinned?: boolean; isThread?: boolean; repo?: string | null };
export type ArrivalLink = { a: NodeId; b: NodeId; key: NodeId };

const done3 = (n: ArrivalNode|undefined): boolean => !!n && Number.isFinite(n.x) && Number.isFinite(n.y) && Number.isFinite(n.z);

// Keep placed/pinned nodes fixed on rebuild; only new nodes, settling nodes, and new non-thread endpoints move.
export function arrivalPlan(nodeList: ArrivalNode[], links: ArrivalLink[], { connus: knownList, knownLinks = new Set(), enCours: inProgress = new Set(),
  rayon: radius = ARRIVAL.rayon }: {connus?: Set<NodeId>|null, knownLinks?: Set<NodeId>, enCours?: Set<NodeId>, rayon?: number} = {}): {mobiles: Set<NodeId>, positions: Map<NodeId, Pos>} {
  const byId = new Map(nodeList.map((n) => ([n.id, n] as [NodeId, ArrivalNode])));
    const place: Map<NodeId, Pos> = new Map();
  for (const n of nodeList) if (knownList && knownList.has(n.id) && done3(n)) place.set(n.id, { x: n.x, y: n.y, z: n.z });
    const movable: Set<NodeId> = new Set();
  const newOnes = nodeList.filter((n) => !place.has(n.id)).map((n) => n.id);
  for (const id of newOnes) movable.add(id);
  for (const id of inProgress) if (byId.has(id) && !((byId.get(id) as ArrivalNode)).pinned) movable.add(id);
    const neighbors: Map<NodeId, NodeId[]> = new Map(nodeList.map((n) => [n.id, []]));
  for (const l of links) {
    if (!neighbors.has(l.a) || !neighbors.has(l.b)) continue;
    (neighbors.get(l.a) as NodeId[]).push(l.b);
    (neighbors.get(l.b) as NodeId[]).push(l.a);
    if (knownLinks.has(l.key) || !place.has(l.a) || !place.has(l.b)) continue;
    // New link between two placed nodes: move only the non-thread endpoint.
    for (const id of [l.a, l.b]) {
      const n = (byId.get(id) as ArrivalNode);
      if (!n.isThread && !n.pinned) movable.add(id);
    }
  }
    const positions: Map<NodeId, Pos> = new Map();
  if (!place.size) return { mobiles: movable, positions }; // nothing placed: full initial spread
  let cx = 0, cy = 0, cz = 0;
  for (const q of place.values()) { cx += q.x; cy += q.y; cz += q.z; }
  cx /= place.size; cy /= place.size; cz /= place.size;
    const seenOnes: Map<string, number> = new Map();
    const seed = (id: NodeId, pts: Pos[]) => {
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
    const setOnes: Set<NodeId> = new Set(place.keys());
    const neighborsIn = (id: NodeId, ens: Set<NodeId>|Map<NodeId, Pos>): Pos[] => (neighbors.get(id) as NodeId[]).filter((v) => ens.has(v)).map((v) => (place.get(v) as Pos));
    const brothers = (id: NodeId): Pos[] => {
    const d = (byId.get(id) as ArrivalNode).repo;
    return d ? nodeList.filter((m) => m.repo === d && setOnes.has(m.id)).map((m) => (place.get(m.id) as Pos)) : [];
  };
    let remainder: NodeId[] = [];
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
        const next: NodeId[] = [];
    for (const id of remainder) {
      const pts = neighborsIn(id, place);
      if (pts.length) seed(id, pts); else next.push(id);
    }
    if (next.length === remainder.length) seed((next.shift() as NodeId), [{ x: cx, y: cy, z: cz }]);
    remainder = next;
  }
  return { mobiles: movable, positions };
}

export function arrivalBrake(vx: number, vy: number, vz: number, max: number = ARRIVAL.vitesseMax): number {
  const v = Math.hypot(vx, vy, vz);
  return v > max ? max / v : 1;
}

export function newIds(oldOnes: Set<NodeId>, currentOnes: Set<NodeId>|Iterable<NodeId>): Set<NodeId> {
  const out = new Set<NodeId>();
  for (const id of currentOnes) if (!oldOnes.has(id)) out.add(id);
  return out;
}

// Normalized coords in [-1, 1]; z > 1 is behind the camera.
export function outOfFrame(points: Array<{ x: number, y: number, z: number }>, margin: number = 0): boolean {
  const lim = 1 - margin;
  for (const p of points) {
    if (!Number.isFinite(p.x) || !Number.isFinite(p.y)) continue;
    if (Math.abs(p.x) > lim || Math.abs(p.y) > lim || p.z > 1) return true;
  }
  return false;
}
