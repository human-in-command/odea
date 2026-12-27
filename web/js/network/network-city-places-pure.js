// @ts-check

import { G5 } from './network-g5-measures-pure.js';
import { drawn, placeOrder, sessionSpacing } from './network-places-pure.js';

// Width multipliers by rank: individual, team lead, lead of leads.
export const CITY_WIDTHS = [1.4, 2, 2.5];
const WIDENS = true;
const WIDEST = 2.5;

export function cityWidth(/** @type {number} */ threads) {
  return CITY_WIDTHS[0] * (WIDENS ? Math.min(WIDEST, 1 + 0.2 * Math.log2(1 + threads)) : 1);
}

/**
 * @param {{state?: string, sessions?: {code: string, messages: number}[]|null}[]} threads
 * @param {(code: string) => string|null} idOf
 * @returns {Map<string, number>}
 */
export function writtenCounts(threads, idOf) {
  /** @type {Map<string, number>} */ const counts = new Map();
  for (const t of threads) {
    if (t.state === 'closed') continue;
    const who = new Set((t.sessions || []).filter((p) => p.messages > 0).map((p) => idOf(p.code)));
    for (const id of who) if (id) counts.set(id, (counts.get(id) || 0) + 1);
  }
  return counts;
}
export const CITY_HEIGHT = 200;
export const CITY_WORK_CAP = 45 * 60;
const HALF_HOUR = 30 * 60;
const AIR = 3, FULL = 0.5;
const LONE = { from: 7, step: 1.3 }, SHARED = { from: 38, step: 2 }, GROWTH = 1.2;
const LONE_MOST = 3;
// Golden angle turn between spiral seats.
const GOLDEN = Math.PI * (3 - Math.sqrt(5));
const SPIRAL = 1.8, APART = 1.8, DETOUR = 5;
const TURNS = 8;
const OUT = 0.45, FURTHER = 0.47, WITHIN = 0.95;
const GROVE_LEAST = 3;

/**
 * @typedef {{id: string, code?: string|null, handoffCodes?: string[]|null, launcher?: string|null, started?: number|null,
 *   chain?: string|null, lx?: number, lz?: number, rank?: number, head?: boolean}} Citizen
 * @typedef {{x: number, z: number, team: string|null|undefined, taken: boolean}} Cell
 * @typedef {{x: number, z: number, team: string, tree: string}} Seat
 * @typedef {{size: number, seats: Map<string, Seat>, at?: {x: number, z: number},
 *   aim?: {x: number, z: number, R: number, seats: Map<string, {x: number, z: number}>}}} Ground
 */

// Current + previous half-hour plus unelapsed fraction of the third prevents drops at boundaries.
/**
 * @param {number[]|null|undefined} halfHours
 * @param {number} nowMs
 */
export function cityWorkShare(halfHours, nowMs) {
  const h = halfHours || [], back = (/** @type {number} */ k) => h[h.length - k] || 0;
  const left = 1 - (nowMs / 1000 % HALF_HOUR) / HALF_HOUR;
  const seconds = back(1) + back(2) + back(3) * left;
  return Math.max(0, Math.min(100, seconds / CITY_WORK_CAP * 100));
}

export const CITY_CONTEXT_CAP = 300_000;
const ASLEEP = 4, NOTE_ADDS = 14, LONG_NOTE = 16_000;

export function cityContextShare(/** @type {number|null|undefined} */ tokens) {
  return Math.max(0, Math.min(100, (tokens || 0) / CITY_CONTEXT_CAP * 100));
}

export function citySleepShare(/** @type {number|null|undefined} */ noteChars) {
  return ASLEEP + NOTE_ADDS * Math.min(1, (noteChars || 0) / LONG_NOTE);
}

/**
 * @param {(number|null)[]|null|undefined} halfHours
 * @param {number} nowMs @param {number} atMs
 */
export function contextTokensAt(halfHours, nowMs, atMs) {
  if (!halfHours) return null;
  const half = HALF_HOUR * 1000;
  const back = Math.max(0, Math.floor(nowMs / half) - Math.floor((atMs - 1) / half));
  for (let i = halfHours.length - 1 - back; i >= 0; i--) {
    const tokens = halfHours[i];
    if (tokens != null) return tokens;
  }
  return null;
}

/**
 * @param {(number|null)[]|null|undefined} halfHours
 * @param {number} nowMs @param {number} atMs
 */
export function cityContextAt(halfHours, nowMs, atMs) {
  const tokens = contextTokensAt(halfHours, nowMs, atMs);
  return tokens === null ? null : cityContextShare(tokens);
}

const CITY_WORKED_S = 300;

/**
 * @param {number[]|null|undefined} halfHours
 * @param {number} nowMs @param {number} atMs
 */
export function cityWorkAt(halfHours, nowMs, atMs) {
  const h = halfHours || [], half = HALF_HOUR * 1000;
  const back = Math.max(0, Math.floor(nowMs / half) - Math.floor((atMs - 1) / half));
  const until = h.slice(0, Math.max(0, h.length - back));
  return { pct: cityWorkShare(until, back ? atMs - 1 : nowMs), works: (until[until.length - 1] || 0) >= CITY_WORKED_S };
}

// Unborn when started after replay instant and chain had no work yet.
/**
 * @param {Record<string, any>[]} sessions
 * @param {number|null} atMs
 * @param {number} nowMs
 */
export function markThen(sessions, atMs, nowMs) {
  for (const s of sessions) {
    if (atMs === null) { delete s.__then; continue; }
    const then = cityWorkAt(s.work_half_hours, nowMs, atMs);
    s.__then = { ...then, context: cityContextAt(s.context_half_hours, nowMs, atMs), tokens: contextTokensAt(s.context_half_hours, nowMs, atMs), unborn: Date.parse(s.started_at) >= atMs && !then.pct && !then.works };
  }
}

// Sorted nearest-first so a larger ground is a superset of a smaller one.
/**
 * @param {number} size @param {number} spacing
 */
function ground(size, spacing) {
  const m = Math.ceil(Math.sqrt(size)) + 3;
  /** @type {Cell[]} */ const cells = [];
  for (let i = -m; i <= m; i++) for (let j = -m; j <= m; j++) {
    cells.push({ x: spacing * (i + (j & 1) / 2), z: spacing * Math.sqrt(3) / 2 * j, team: undefined, taken: false });
  }
  cells.sort((a, b) => Math.hypot(a.x, a.z) - Math.hypot(b.x, b.z) || a.x - b.x || a.z - b.z);
  cells.length = size;
  return cells;
}

// Reclaim seats of departed sessions oldest-first while keeping present sessions pinned.
function takeBack(/** @type {Map<string, Seat>} */ seats, /** @type {Set<string>} */ present,
  /** @type {number} */ room) {
  for (const name of [...seats.keys()]) {
    if (seats.size <= room) return;
    if (!present.has(name)) seats.delete(name);
  }
}

function sizeOf(/** @type {number} */ count, /** @type {number|undefined} */ had) {
  if (had) {
    let size = had;
    while (count > size * FULL) size = Math.ceil(size * GROWTH);
    return size;
  }
  const { from, step } = count > LONE_MOST ? SHARED : LONE;
  let size = from;
  while (size < count * AIR) size = Math.ceil(size * step);
  return size;
}

/** @param {Citizen} n */
const nameOf = (n) => n.chain || n.id;

// Oldest chain first, launcher before launched; ignores missing or cyclic launchers.
/**
 * @param {Citizen[]} ordered
 */
export function families(ordered) {
  /** @type {Map<string, Citizen>} */ const byCode = new Map();
  for (const n of ordered) {
    for (const code of [n.code, ...(n.handoffCodes || [])]) if (code) byCode.set(code, n);
  }
  /** @type {Map<Citizen, Citizen>} */ const parent = new Map();
  for (const n of ordered) {
    const lead = n.launcher ? byCode.get(n.launcher) : undefined;
    let up = lead;
    while (up && up !== n) up = parent.get(up);
    if (lead && !up) parent.set(n, lead);
  }
  /** @type {Set<Citizen>} */ const turns = new Set();
  const turn = (/** @type {Citizen} */ n) => {
    if (turns.has(n)) return;
    const lead = parent.get(n);
    if (lead) turn(lead);
    turns.add(n);
  };
  ordered.forEach(turn);
  return { turns: [...turns], parent };
}

/** @param {Citizen[]} m @param {Map<Citizen, Citizen>} parent */
export function setRanks(m, parent) {
  for (const n of m) n.rank = 0;
  for (const lead of parent.values()) lead.rank = 1;
  for (const lead of parent.values()) {
    const above = parent.get(lead);
    if (above) above.rank = 2;
  }
}

/**
 * @param {Cell[]} cells @param {Seat} seat @param {number} spacing
 */
function take(cells, seat, spacing) {
  for (const c of cells) {
    const d = Math.hypot(c.x - seat.x, c.z - seat.z);
    if (d < spacing / 2) c.taken = true;
    if (d < spacing * APART) c.team = c.team === undefined || c.team === seat.tree ? seat.tree : null;
  }
}

function cellFor(/** @type {Cell[]} */ cells, /** @type {{x: number, z: number}} */ wish,
  /** @type {string} */ team, /** @type {number} */ spacing) {
  let clear = null, near = null, clearAt = Infinity, nearAt = Infinity;
  for (const c of cells) {
    if (c.taken) continue;
    const d = Math.hypot(c.x - wish.x, c.z - wish.z);
    if (d < nearAt - 1e-9) { near = c; nearAt = d; }
    if (d < clearAt - 1e-9 && (c.team === undefined || c.team === team)) { clear = c; clearAt = d; }
  }
  // Ground is at most half full so a cell is always free.
  return /** @type {Cell} */ (clear && clearAt < nearAt + spacing * DETOUR ? clear : near);
}

/**
 * @param {{x: number, z: number, count: number}|undefined} team
 */
function wishOf(/** @type {string} */ name,
  /** @type {{x: number, z: number, count: number}|undefined} */ team, /** @type {boolean} */ first,
  /** @type {number} */ R, /** @type {number} */ spacing) {
  const polar = (/** @type {number} */ rho, /** @type {number} */ a) => ({ x: Math.cos(a) * rho, z: Math.sin(a) * rho });
  const turn = drawn(name) * Math.PI * 2;
  if (!team) return polar(first ? 0 : R * (OUT + FURTHER * Math.sqrt(drawn(name + '/far'))), turn);
  const rho = spacing * SPIRAL * Math.sqrt(team.count), a = team.count * GOLDEN + turn;
  for (let k = 0; k < TURNS; k++) {
    const spot = polar(rho, a + k * GOLDEN), x = team.x + spot.x, z = team.z + spot.z;
    if (Math.hypot(x, z) <= R * WITHIN) return { x, z };
  }
  // Fallback inside ground rather than piling on the edge when spiral overflows.
  return polar(R * WITHIN * Math.sqrt(drawn(name + '/in')), turn);
}

/**
 * @param {Citizen[]} m @param {Map<string, Seat>} seats @param {number} R @param {number} spacing
 */
function grovesOf(m, seats, R, spacing) {
  /** @type {Map<string, {id: string, x: number, z: number}[]>} */ const teams = new Map();
  const leads = new Set(m.filter((n) => n.rank).map(nameOf));
  for (const n of m) {
    const seat = /** @type {Seat} */ (seats.get(nameOf(n)));
    const team = leads.has(nameOf(n)) ? nameOf(n) : seat.team;
    if (!teams.has(team)) teams.set(team, []);
    teams.get(team)?.push({ id: n.id, x: seat.x, z: seat.z });
  }
  return [...teams.values()].filter((g) => g.length >= GROVE_LEAST).map((g) => {
    const x = g.reduce((a, n) => a + n.x, 0) / g.length, z = g.reduce((a, n) => a + n.z, 0) / g.length;
    const far = Math.sqrt(g.reduce((a, n) => a + (n.x - x) ** 2 + (n.z - z) ** 2, 0) / g.length);
    const r = Math.max(spacing, Math.min(far * 1.15 + spacing * 0.6, (R - Math.hypot(x, z)) / 1.1));
    return { x, z, r, ids: g.map((n) => n.id) };
  });
}

function teamOf(/** @type {Map<string, Seat>} */ seats, /** @type {string} */ lead) {
  const at = seats.get(lead);
  if (!at) return undefined;
  let count = 1;
  for (const s of seats.values()) if (s.team === lead && s !== at) count++;
  return { x: at.x, z: at.z, count };
}

/**
 * @template {Citizen} T
 * @param {T[]} members @param {typeof G5} [r] @param {Ground} [kept]
 */
export function seatCity(members, r = G5, kept) {
  const m = placeOrder(members), spacing = sessionSpacing(r);
  const { turns, parent } = families(m);
  setRanks(m, parent);
  /** @type {Map<string, Seat>} */ const seats = new Map(kept?.seats);
  const newcomers = turns.filter((n) => !seats.has(nameOf(n)));
  if (kept) takeBack(seats, new Set(m.map(nameOf)), Math.floor(kept.size * FULL) - newcomers.length);
  const size = sizeOf(seats.size + newcomers.length, kept?.size);
  const cells = ground(size, spacing);
  const last = cells[cells.length - 1];
  const R = Math.hypot(last.x, last.z) + spacing / 2;
  for (const seat of seats.values()) take(cells, seat, spacing);
  for (const n of newcomers) {
    const lead = parent.get(n);
    const above = lead && /** @type {Seat} */ (seats.get(nameOf(lead)));
    const team = lead ? nameOf(lead) : nameOf(n), tree = above ? above.tree : nameOf(n);
    const cell = cellFor(cells, wishOf(nameOf(n), lead && teamOf(seats, team), !seats.size, R, spacing), tree, spacing);
    const seat = { x: cell.x, z: cell.z, team, tree };
    seats.set(nameOf(n), seat);
    take(cells, seat, spacing);
  }
  for (const n of m) {
    const seat = /** @type {Seat} */ (seats.get(nameOf(n)));
    n.lx = seat.x; n.lz = seat.z;
  }
  return { m, R, groves: grovesOf(m, seats, R, spacing), kept: /** @type {Ground} */ ({ size, seats }) };
}
