// @ts-check
/*
 * Odea v2 — network-g5-measures-pure.js: the measures of the G5 layout: its constants, the floors of the threads, the height and head of a column, the footprint and the plate of an island, the order of the islands, and the small geometric predicates and distances the other G5 modules read. It reads nothing of them: layer 0.
 *
 * Pure logic: neither DOM nor network.
 */

/**
 * The shapes the G5 modules hand to each other.
 *
 * @typedef {typeof G5} Measures
 * @typedef {Measures & {city?: boolean, plan?: boolean, circuit?: boolean, memory?: Memory|null, now?: number|null, tighten?: boolean,
 *   glideMs?: number|null, seats?: Map<string, import('./network-city-places-pure.js').Ground>,
 *   nets?: import('./network-city-seating-pure.js').Net[]}} Settings
 *
 * @typedef {{id?: string, handle?: string, name?: string}} Peer
 * @typedef {{id: number, name?: string, peers?: Peer[]}} Team
 * @typedef {{teams?: Team[]|null, standalonePeers?: Peer[]|null, organization?: {name?: string}|null}} Sharing
 *
 * @typedef {{id: string, repo?: string|null, working?: boolean, pct?: number|null, started?: number|null,
 *   chain?: string|null, isMine?: boolean, ownerName?: string|null, code?: string|null,
 *   launcher?: string|null, liaisonTeams?: number[]}} EntrySession
 * @typedef {{id: string, msgs?: number, members?: string[], human?: boolean, shared?: boolean,
 *   teamId?: number|null}} EntryThread
 * @typedef {{id: string, invite?: boolean, teammate?: boolean, peerName?: string|null,
 *   threads?: string[]}} EntryHuman
 * @typedef {{sessions?: EntrySession[], threads?: EntryThread[], humans?: EntryHuman[],
 *   sharing?: Sharing|null, unseen?: EntrySession[]}} Entry
 *
 * @typedef {{id: string, started: number|null, chain: string|null, repo: string, working: boolean,
 *   pct: number|null|undefined, isMine: boolean, ownerName: string|null, lentTeam: number|null,
 *   code: string|null, launcher: string|null}} Session
 * A session on its island: `lx`, `lz` come from the seating, `x`, `z` from `g5SessionPositions`.
 * @typedef {Session & {lx: number, lz: number, x: number, z: number, rank?: number, head?: boolean}} SeatedSession
 * @typedef {{id: string, msgs: number, human: boolean, shared: boolean, teamId: number|null,
 *   ps: Session[], mine: Session[], extPs: Session[]}} Thread
 * A thread once the thread floor gave it its radius and its place.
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
  maxHeight: 120,     // height of a column at 100% context
  base: 4,            // height of a column at 0%
  columnRadius: 7.5,   // half-width of a column hexagon
  floor: 70,           // height of the threads of the bottom floor (single repository,
                       // without the human)
  floorGap: 30,     // from one thread floor to the next (floors 70 / 100 / 130)
  elevation: 34,       // camera elevation, in degrees (for proportion and what hides)
  islandGap: 28,       // air between two neighboring islands
  minIslandRadius: 26,        // radius of a one-session island
  sessionGap: 30,      // air between two columns of an island (the columns do not touch)
  threadGap: 12,       // air between two floor threads
  plateFont: 8,           // font size of the name on the repository plate (scene units)
  circleMargin: 16,     // from the islands to the circle around them
  quarterMargin: 14,   // from that circle to the team quarters
  personMargin: 14,   // around the circle of a person, in their quarter
  personRadius: 44,   // circle of a person without agents
  agentRadius: 9,       // and more for each of their agents
  organizationMargin: 22, // from the quarters to the circle of the organization
  guestMargin: 46,    // from the last circle to the guests
  humanHeight: 164,     // height of the human, in the center, at the guests' level: the floor
                       // of their threads (130) + guestLift
  guestLift: 34,    // a guest floats this far above their thread
  humanRadius: 22,     // the human and their halo, not to be hidden
  mask: 0.8,         // share of the tallest column of an island that must not hide the
                       // human
};

export const NO_REPOSITORY = '(sans dépôt)';

/**
 * The floor of a thread. `human`: the human takes part; `depots`: the number of
 * repositories of its sessions. Top (`'human'`) as soon as the human is there; middle
 * (`'across'`) across repositories, bottom (`'repository'`) otherwise; the more participants, the higher.
 * @param {boolean} human @param {number} repos
 */
export function threadFloor(human, repos) {
  if (human) return 'human';
  return repos > 1 ? 'across' : 'repository';
}

/**
 * The heights of the three thread floors: bottom one repository, middle across, top human.
 */
export function floorHeights(r = G5) {
  const e = r.floorGap ?? G5.floorGap;
  return { repository: r.floor, across: r.floor + e, human: r.floor + 2 * e };
}

/**
 * The height of a column (the shaft top) for a context in %. Without a measure: low, 3%.
 * @param {number|null|undefined} pct @param {Measures} [r]
 */
export function columnHeight(pct, r = G5) {
  const p = pct == null || !Number.isFinite(pct) ? 3 : Math.max(0, Math.min(100, pct));
  return r.base + r.maxHeight * p / 100;
}

/**
 * The side of a column head (the session sprite) and its center.
 * @param {number|null|undefined} pct @param {Measures} [r]
 */
export function columnHead(pct, r = G5) {
  const ts = r.columnRadius * 2.6;
  return { h: columnHeight(pct, r), ts, y: columnHeight(pct, r) + ts * 0.42 };
}

/**
 * The footprint radius of a session on its island (the larger the context, the more air).
 * @param {number|null|undefined} pct
 */
export function footprint(pct) {
  const p = pct == null || !Number.isFinite(pct) ? 4 : Math.min(100, Math.max(0, pct));
  return 4 + 14 * Math.sqrt(p / 100);
}

/**
 * The approximate width of a plate name, in scene units (mono 0.6 em, margins included).
 * @param {string} name @param {Measures} [r]
 */
export function plateWidth(name, r = G5) {
  return (String(name).length * 0.6 + 0.64) * r.plateFont + (r.plateFont * 0.9);
}

/** @param {string|number} a @param {string|number} b */
export function cmp(a, b) { return a < b ? -1 : a > b ? 1 : 0; }

/**
 * The top of an island seen from the camera: its tallest column, head included.
 * @param {{m: Array<{pct?: number|null}>}} island @param {Measures} r
 */
export function islandHeight(island, r) {
  if (!island.m.length) return 0;
  return Math.max(...island.m.map((n) => { const t = columnHead(n.pct, r); return t.y + t.ts * 0.6; }));
}

/**
 * Seen from the camera, does a front island at `(x, z)` hide the human at the center?
 * @param {number} x @param {number} z @param {number} R @param {number} height @param {Measures} r
 */
export function hidesHuman(x, z, R, height, r) {
  const el = r.elevation * Math.PI / 180;
  return z > 0 && Math.abs(x) < R + r.humanRadius
    && (z - R) * Math.sin(el) - height * r.mask * Math.cos(el) < -r.humanHeight * Math.cos(el) + r.humanRadius;
}

/**
 * Half the width of the name of an island, as much as its columns keep clear of it.
 * @param {{repo: string}} island @param {Measures} r
 */
export function nameHalf(island, r) { return Math.min(30, plateWidth(island.repo, r) / 2); }

/**
 * Seen from the camera, does a column of the front island stand before the name of the other?
 * @typedef {{repo: string, x: number, z: number, R: number,
 *   m: Array<{lx: number, lz: number, pct?: number|null}>}} NamedIsland
 * @param {NamedIsland} a @param {NamedIsland} b @param {Measures} r
 */
export function coversName(a, b, r) {
  const [front, back] = a.z > b.z ? [a, b] : [b, a];
  const el = r.elevation * Math.PI / 180, reach = Math.cos(el) / Math.sin(el);
  const z = back.z + back.R, half = nameHalf(back, r) + r.columnRadius;   // the name is on the edge facing the camera
  return front.m.some((n) => {
    const zc = front.z + n.lz;
    return zc > z && Math.abs(front.x + n.lx - back.x) < half
      && zc - reach * columnHeight(Math.max(35, n.pct || 0), r) < z;
  });
}

/**
 * Would the names of two islands touch on screen? `unit`: scene units per pixel.
 * @param {{repo: string, x: number, z: number, R: number}} a
 * @param {{repo: string, x: number, z: number, R: number}} b
 * @param {number} unit @param {Measures} r
 */
export function namesTouch(a, b, unit, r) {
  const sE = Math.sin(r.elevation * Math.PI / 180), h = Math.max(r.plateFont * 1.3, 26 * unit);   // far away, a name keeps a size in pixels
  const half = (/** @type {{repo: string}} */ i) => (String(i.repo).length * 0.6 + 2.2) * h / 1.3 / 2;
  return Math.abs(a.z + a.R - b.z - b.R) * sE < h && Math.abs(a.x - b.x) < half(a) + half(b);
}

/**
 * Scene units per pixel once the view frames a crown of radius `C` and the circles around it.
 * @param {number} C
 */
export const unitOf = (C) => (C + 150) / 530;

/**
 * The radius of the crown: from the human to the far edge of the islands.
 * @param {Array<{x: number, z: number, R: number}>} O
 */
export function extentOf(O) { return Math.max(0, ...O.map((i) => Math.hypot(i.x, i.z) + i.R)); }

/**
 * Do two islands keep their distance, and does each leave the name of the other readable?
 * @param {NamedIsland} a @param {NamedIsland} b @param {number} unit @param {Measures} r
 */
export function clearOf(a, b, unit, r) {
  const dx = a.x - b.x, dz = a.z - b.z, min = a.R + b.R + r.islandGap;
  return dx * dx + dz * dz >= min * min && !namesTouch(a, b, unit, r) && !coversName(a, b, r);
}

/**
 * The distance from the human to an island that straddles a crown of radius `C` (`lentPlan`).
 * @param {number} C @param {number} R @param {number} share @param {Measures} r
 */
export function straddle(C, R, share, r) { return C + r.circleMargin + r.quarterMargin + (2 * share - 1) * R; }
