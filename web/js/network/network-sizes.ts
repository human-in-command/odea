
import { G5 } from './network-g5-pure.ts';
import { graph } from './network-graph.ts';
import { relativeSize } from './network-pure.ts';
import { humanRadius } from './network-sizes-pure.ts';
import type { SceneGraph } from './network-style-3d.ts';

const view = graph as unknown as SceneGraph;

export type Sharing = { team?: { id?: number | null } | null };

export interface SizedNode {
  __vol?: number | null;
  __b2Shared?: boolean;
  msgs?: number;
  x?: number;
  fil?: { messages?: number; sharing?: Sharing | null; partage?: Sharing | null; team_id?: number | null } | null;
  humain?: unknown;
  invite?: unknown;
}

export function nodeRadius(n: SizedNode) {
  return G5.columnRadius;
}

export function part(v: number) { return relativeSize(v, view.nmax, view.longue); }

export function isB2SharedThread(n: SizedNode | null | undefined) {
  if (!n || !n.fil || !view.b2Model) return false;
  const sh = n.fil.sharing || n.fil.partage;
  const teamId = n.fil.team_id ?? (sh && sh.team && sh.team.id) ?? null;
  return Boolean(sh || teamId != null || n.__b2Shared);
}

// Shared B2 threads scale 1.4x as bridge beacons.
export function threadRadius(n: SizedNode) {
  const base = 4.5 + 17 * part(volume(n, n.fil && n.fil.messages));
  return isB2SharedThread(n) ? base * 1.4 : base;
}

export function volume(o: SizedNode, period: number | null | undefined) {
  return (o.__vol !== null && o.__vol !== undefined ? o.__vol : period) || 0;
}

// Higher floor keeps mute humans and guests legible from afar.
export function radiusHuman(n: SizedNode) {
  return humanRadius(part(volume(n, n.msgs)), Boolean(n.invite));
}

export function radiusOf(n: SizedNode) {
  if (n.fil) return threadRadius(n);
  if (n.humain) return radiusHuman(n);
  return nodeRadius(n);
}
