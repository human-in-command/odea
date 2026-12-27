// @ts-check

/**
 * @typedef {typeof G5} Measures
 * @typedef {Measures & {city?: boolean, plan?: boolean, circuit?: boolean, replay?: boolean, memory?: Memory|null, now?: number|null, tighten?: boolean,
 *   glideMs?: number|null, seats?: Map<string, import('./network-city-places-pure.js').Ground>,
 *   nets?: import('./network-city-seating-pure.js').Net[]}} Settings
 *
 * @typedef {{id?: string, handle?: string, name?: string}} Peer
 * @typedef {{id: number, name?: string, peers?: Peer[]}} Team
 * @typedef {{teams?: Team[]|null, standalonePeers?: Peer[]|null, organization?: {name?: string}|null}} Sharing
 *
 * @typedef {{id: string, repo?: string|null, working?: boolean, pct?: number|null, started?: number|null,
 *   chain?: string|null, isMine?: boolean, ownerName?: string|null, code?: string|null,
 *   handoffCodes?: string[]|null, launcher?: string|null, liaisonTeams?: number[]}} EntrySession
 * @typedef {{id: string, msgs?: number, members?: string[], human?: boolean, shared?: boolean,
 *   teamId?: number|null}} EntryThread
 * @typedef {{id: string, invite?: boolean, teammate?: boolean, peerName?: string|null,
 *   threads?: string[]}} EntryHuman
 * @typedef {{sessions?: EntrySession[], threads?: EntryThread[], humans?: EntryHuman[],
 *   sharing?: Sharing|null, unseen?: EntrySession[]}} Entry
 *
 * @typedef {{id: string, started: number|null, chain: string|null, repo: string, working: boolean,
 *   pct: number|null|undefined, isMine: boolean, ownerName: string|null, lentTeam: number|null,
 *   code: string|null, handoffCodes?: string[]|null, launcher: string|null}} Session
 * @typedef {Session & {lx: number, lz: number, x: number, z: number, rank?: number, head?: boolean}} SeatedSession
 * @typedef {{id: string, msgs: number, human: boolean, shared: boolean, teamId: number|null,
 *   ps: Session[], mine: Session[], extPs: Session[]}} Thread
 * @typedef {Omit<Thread, 'ps'|'mine'|'extPs'> & {ps: SeatedSession[], mine: SeatedSession[],
 *   extPs: SeatedSession[], r: number, x: number, z: number}} PlacedThread
 *
 * @typedef {{repo: string, x: number, z: number, R: number, m: SeatedSession[], working: number,
 *   ghost?: boolean, fade?: number,
 *   groves?: {x: number, z: number, r: number, ids: string[]}[]}} Island
 *
 * @typedef {{x: number, z: number, R: number, fade?: number, ids?: string}} IslandPlace
 * @typedef {{lx: number, lz: number, repo?: string}} SessionPlace
 * @typedef {{islands: Map<string, IslandPlace>, sessions: Map<string, SessionPlace>, circle?: number,
 *   shown?: Map<string, {x: number, z: number}>}} Places
 * @typedef {{start: number, from: Places, to: Places & {circle: number}}} Glide
 * @typedef {{islands: Map<string, IslandPlace>, sessions: Map<string, SessionPlace>, glide: Glide|null,
 *   circle: number, shown: Map<string, {x: number, z: number}>}} Memory
 */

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

/**
 * @param {boolean} human @param {number} repos
 */
export function threadFloor(human, repos) {
  if (human) return 'human';
  return repos > 1 ? 'across' : 'repository';
}

export function floorHeights(r = G5) {
  const e = r.floorGap ?? G5.floorGap;
  return { repository: r.floor, across: r.floor + e, human: r.floor + 2 * e };
}

/**
 * @param {number|null|undefined} pct @param {Measures} [r]
 */
export function columnHeight(pct, r = G5) {
  const p = pct == null || !Number.isFinite(pct) ? 3 : Math.max(0, Math.min(100, pct));
  return r.base + r.maxHeight * p / 100;
}

/**
 * @param {number|null|undefined} pct @param {Measures} [r]
 */
export function columnHead(pct, r = G5) {
  const ts = r.columnRadius * 2.6;
  return { h: columnHeight(pct, r), ts, y: columnHeight(pct, r) + ts * 0.42 };
}

/**
 * @param {number|null|undefined} pct
 */
export function footprint(pct) {
  const p = pct == null || !Number.isFinite(pct) ? 4 : Math.min(100, Math.max(0, pct));
  return 4 + 14 * Math.sqrt(p / 100);
}

/**
 * @param {string} name @param {Measures} [r]
 */
export function plateWidth(name, r = G5) {
  return (String(name).length * 0.6 + 0.64) * r.plateFont + (r.plateFont * 0.9);
}

/** @param {string|number} a @param {string|number} b */
export function cmp(a, b) { return a < b ? -1 : a > b ? 1 : 0; }

/**
 * @param {{m: Array<{pct?: number|null}>}} island @param {Measures} r
 */
export function islandHeight(island, r) {
  if (!island.m.length) return 0;
  return Math.max(...island.m.map((n) => { const t = columnHead(n.pct, r); return t.y + t.ts * 0.6; }));
}

/**
 * @param {number} x @param {number} z @param {number} R @param {number} height @param {Measures} r
 */
export function hidesHuman(x, z, R, height, r) {
  const el = r.elevation * Math.PI / 180;
  return z > 0 && Math.abs(x) < R + r.humanRadius
    && (z - R) * Math.sin(el) - height * r.mask * Math.cos(el) < -r.humanHeight * Math.cos(el) + r.humanRadius;
}

/**
 * @param {{repo: string}} island @param {Measures} r
 */
export function nameHalf(island, r) { return Math.min(30, plateWidth(island.repo, r) / 2); }

/**
 * @typedef {{repo: string, x: number, z: number, R: number,
 *   m: Array<{lx: number, lz: number, pct?: number|null}>}} NamedIsland
 * @param {NamedIsland} a @param {NamedIsland} b @param {Measures} r
 */
export function coversName(a, b, r) {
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

/**
 * @param {{repo: string, x: number, z: number, R: number}} a
 * @param {{repo: string, x: number, z: number, R: number}} b
 * @param {number} unit @param {Measures} r
 */
export function namesTouch(a, b, unit, r) {
  // Distant plates keep a minimum pixel height for legibility.
  const sE = Math.sin(r.elevation * Math.PI / 180), h = Math.max(r.plateFont * 1.3, 26 * unit);
  const half = (/** @type {{repo: string}} */ i) => (String(i.repo).length * 0.6 + 2.2) * h / 1.3 / 2;
  return Math.abs(a.z + a.R - b.z - b.R) * sE < h && Math.abs(a.x - b.x) < half(a) + half(b);
}

/**
 * @param {number} C
 */
export const unitOf = (C) => (C + 150) / 530;

/**
 * @param {Array<{x: number, z: number, R: number}>} O
 */
export function extentOf(O) { return Math.max(0, ...O.map((i) => Math.hypot(i.x, i.z) + i.R)); }

/**
 * @param {NamedIsland} a @param {NamedIsland} b @param {number} unit @param {Measures} r
 */
export function clearOf(a, b, unit, r) {
  const dx = a.x - b.x, dz = a.z - b.z, min = a.R + b.R + r.islandGap;
  return dx * dx + dz * dz >= min * min && !namesTouch(a, b, unit, r) && !coversName(a, b, r);
}

/**
 * @param {number} C @param {number} R @param {number} share @param {Measures} r
 */
export function straddle(C, R, share, r) { return C + r.circleMargin + r.quarterMargin + (2 * share - 1) * R; }
