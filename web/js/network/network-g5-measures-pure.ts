import type { Ground } from './network-circuit-places-pure.ts';
import type { Net } from './network-circuit-seating-pure.ts';

export type Measures = typeof G5;
export type Settings = Measures & {
  replay?: boolean;
  memory?: Memory | null;
  now?: number | null;
  tighten?: boolean;
  glideMs?: number | null;
  seats?: Map<string, Ground>;
  rim?: Rim | null;
  nets?: Net[];
};

export interface Peer { id?: string; handle?: string; name?: string }
export interface Team { id: number; name?: string; peers?: Peer[] }
export interface Sharing { teams?: Team[] | null; standalonePeers?: Peer[] | null; organization?: { name?: string } | null }

export interface EntrySession {
  id: string;
  repo?: string | null;
  working?: boolean;
  pct?: number | null;
  started?: number | null;
  chain?: string | null;
  isMine?: boolean;
  ownerName?: string | null;
  code?: string | null;
  handoffCodes?: string[] | null;
  launcher?: string | null;
  number?: number | null;
  formerNumbers?: number[] | null;
  launcherNumber?: number | null;
  liaisonTeams?: number[];
}
export interface EntryThread {
  id: string;
  msgs?: number;
  members?: string[];
  human?: boolean;
  shared?: boolean;
  teamId?: number | null;
}
export interface EntryHuman {
  id: string;
  invite?: boolean;
  teammate?: boolean;
  peerName?: string | null;
  threads?: string[];
}
export interface Entry {
  sessions?: EntrySession[];
  threads?: EntryThread[];
  humans?: EntryHuman[];
  sharing?: Sharing | null;
  unseen?: EntrySession[];
}

export interface Session {
  id: string;
  started: number | null;
  chain: string | null;
  repo: string;
  working: boolean;
  pct: number | null | undefined;
  isMine: boolean;
  ownerName: string | null;
  lentTeam: number | null;
  code: string | null;
  handoffCodes?: string[] | null;
  launcher: string | null;
  number?: number | null;
  formerNumbers?: number[] | null;
  launcherNumber?: number | null;
}
export type SeatedSession = Session & { lx: number; lz: number; x: number; z: number; rank?: number; head?: boolean };
export interface Thread {
  id: string;
  msgs: number;
  human: boolean;
  shared: boolean;
  teamId: number | null;
  ps: Session[];
  mine: Session[];
  extPs: Session[];
}
export type PlacedThread = Omit<Thread, 'ps' | 'mine' | 'extPs'> & {
  ps: SeatedSession[];
  mine: SeatedSession[];
  extPs: SeatedSession[];
  r: number;
  x: number;
  z: number;
};

export interface Island {
  repo: string;
  x: number;
  z: number;
  R: number;
  m: SeatedSession[];
  working: number;
  ghost?: boolean;
  fade?: number;
  groves?: { x: number; z: number; r: number; ids: string[] }[];
}

export interface IslandPlace { x: number; z: number; R: number; fade?: number; ids?: string }
export interface SessionPlace { lx: number; lz: number; repo?: string }
export interface Places {
  islands: Map<string, IslandPlace>;
  sessions: Map<string, SessionPlace>;
  circle?: number;
  shown?: Map<string, Shown>;
}
export interface Rim {
  circle: number;
  faced: boolean;
  teams: Map<number | null, number>;
  peers: Map<string, number>;
}
export type Shown = { x: number; z: number; home?: { x: number; z: number } };
export interface Glide { start: number; from: Places; to: Places & { circle: number } }
export interface Memory {
  islands: Map<string, IslandPlace>;
  sessions: Map<string, SessionPlace>;
  glide: Glide | null;
  circle: number;
  shown: Map<string, Shown>;
}

export const G5 = {
  maxHeight: 120,
  base: 4,
  columnRadius: 7.5,
  floor: 70,
  floorGap: 30,
  // Elevation degrees assumed by occlusion and label-overlap math.
  elevation: 34,
  islandGap: 28,
  minIslandRadius: 26,
  sessionGap: 30,
  threadGap: 12,
  plateFont: 8,
  circleMargin: 16,
  quarterMargin: 14,
  personMargin: 14,
  personRadius: 44,
  agentRadius: 9,
  organizationMargin: 22,
  guestMargin: 46,
  humanHeight: 164,
  guestLift: 34,
  humanRadius: 22,
  // Fraction of tallest island column that must not occlude the human.
  mask: 0.8,
};

export const NO_REPOSITORY = '(sans dépôt)';

export function threadFloor(human: boolean, repos: number) {
  if (human) return 'human';
  return repos > 1 ? 'across' : 'repository';
}

export function floorHeights(r = G5) {
  const e = r.floorGap ?? G5.floorGap;
  return { repository: r.floor, across: r.floor + e, human: r.floor + 2 * e };
}

export function columnHeight(pct: number | null | undefined, r: Measures = G5) {
  const p = pct == null || !Number.isFinite(pct) ? 3 : Math.max(0, Math.min(100, pct));
  return r.base + r.maxHeight * p / 100;
}

export function columnHead(pct: number | null | undefined, r: Measures = G5) {
  const ts = r.columnRadius * 2.6;
  return { h: columnHeight(pct, r), ts, y: columnHeight(pct, r) + ts * 0.42 };
}

export function footprint(pct: number | null | undefined) {
  const p = pct == null || !Number.isFinite(pct) ? 4 : Math.min(100, Math.max(0, pct));
  return 4 + 14 * Math.sqrt(p / 100);
}

export function plateWidth(name: string, r: Measures = G5) {
  return (String(name).length * 0.6 + 0.64) * r.plateFont + (r.plateFont * 0.9);
}

export function cmp(a: string | number, b: string | number) { return a < b ? -1 : a > b ? 1 : 0; }

export function islandHeight(island: { m: Array<{ pct?: number | null }> }, r: Measures) {
  if (!island.m.length) return 0;
  return Math.max(...island.m.map((n) => { const t = columnHead(n.pct, r); return t.y + t.ts * 0.6; }));
}

export function hidesHuman(x: number, z: number, R: number, height: number, r: Measures) {
  const el = r.elevation * Math.PI / 180;
  return z > 0 && Math.abs(x) < R + r.humanRadius
    && (z - R) * Math.sin(el) - height * r.mask * Math.cos(el) < -r.humanHeight * Math.cos(el) + r.humanRadius;
}

export function nameHalf(island: { repo: string }, r: Measures) { return Math.min(30, plateWidth(island.repo, r) / 2); }

export interface NamedIsland {
  repo: string;
  x: number;
  z: number;
  R: number;
  m: Array<{ lx: number; lz: number; pct?: number | null }>;
}

export function coversName(a: NamedIsland, b: NamedIsland, r: Measures) {
  const [front, back] = a.z > b.z ? [a, b] : [b, a];
  const el = r.elevation * Math.PI / 180, reach = Math.cos(el) / Math.sin(el);
  // Plates sit on the camera-facing edge (+z).
  const z = back.z + back.R, half = nameHalf(back, r) + r.columnRadius;
  return front.m.some((n) => {
    const zc = front.z + n.lz;
    return zc > z && Math.abs(front.x + n.lx - back.x) < half
      && zc - reach * columnHeight(Math.max(35, n.pct || 0), r) < z;
  });
}

export function namesTouch(
  a: { repo: string; x: number; z: number; R: number },
  b: { repo: string; x: number; z: number; R: number },
  unit: number,
  r: Measures,
) {
  // Distant plates keep a minimum pixel height for legibility.
  const sE = Math.sin(r.elevation * Math.PI / 180), h = Math.max(r.plateFont * 1.3, 26 * unit);
  const half = (i: { repo: string }) => (String(i.repo).length * 0.6 + 2.2) * h / 1.3 / 2;
  return Math.abs(a.z + a.R - b.z - b.R) * sE < h && Math.abs(a.x - b.x) < half(a) + half(b);
}

export const unitOf = (C: number) => (C + 150) / 530;

export function extentOf(O: Array<{ x: number; z: number; R: number }>) { return Math.max(0, ...O.map((i) => Math.hypot(i.x, i.z) + i.R)); }

export function clearOf(a: NamedIsland, b: NamedIsland, unit: number, r: Measures) {
  const dx = a.x - b.x, dz = a.z - b.z, min = a.R + b.R + r.islandGap;
  return dx * dx + dz * dz >= min * min && !namesTouch(a, b, unit, r) && !coversName(a, b, r);
}

export function straddle(C: number, R: number, share: number, r: Measures) { return C + r.circleMargin + r.quarterMargin + (2 * share - 1) * R; }
