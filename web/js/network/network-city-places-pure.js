// @ts-check
/*
 * Odea v2 — network-city-places-pure.js: where the sessions of a project stand, in the city and
 * in the forest alike, and how wide and tall their columns are. Each project has one ground of
 * cells. From the oldest chain to the newest, a launcher first, each session takes the free cell
 * nearest to the spot it wishes: a team opens on a spot drawn from its name, anywhere on the
 * ground (the first one in the middle), and grows in a spiral around it, air between two teams.
 * A place never reads activity or context. A seat once taken is kept while the page is open
 * (`Ground`): a newcomer chooses last, a departure leaves its cell empty, and a ground that
 * grows gains cells at its edge only.
 *
 * Pure logic: neither DOM nor network.
 */

import { G5 } from './network-g5-measures-pure.js';
import { drawn, placeOrder, sessionSpacing } from './network-places-pure.js';

/** The width of a column by rank, as a share of the usual one: leads nobody, a team, teams. */
export const CITY_WIDTHS = [1.4, 2, 2.5];
/** Whether a tower of the city widens with the threads its session writes in; false: all as wide. */
const WIDENS = true;
const WIDEST = 2.5;

/** The width of a tower of the city, from the open threads its session wrote in over the period. */
export function cityWidth(/** @type {number} */ threads) {
  return CITY_WIDTHS[0] * (WIDENS ? Math.min(WIDEST, 1 + 0.2 * Math.log2(1 + threads)) : 1);
}

/**
 * How many open threads each session wrote in over the period.
 * @param {{state?: string, sessions?: {code: string, messages: number}[]|null}[]} threads
 * @param {(code: string) => string|null} idOf the session of a code, a session handed over under
 *   each of its codes
 * @returns {Map<string, number>} by session id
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
/** The height of the tallest column of the city, taller than in the other renderings. */
export const CITY_HEIGHT = 200;
/** The work that makes a column its tallest, in seconds. */
export const CITY_WORK_CAP = 45 * 60;
const HALF_HOUR = 30 * 60;
/** Cells a ground opens with for each session, and the share of them past which it grows. */
const AIR = 3, FULL = 0.5;
/** The sizes a ground opens with, and by how much a full one grows. */
const LONE = { from: 7, step: 1.3 }, SHARED = { from: 38, step: 2 }, GROWTH = 1.2;
/** The sessions of a project that opens on the small sizes. */
const LONE_MOST = 3;
/** The golden angle, the turn from one seat of a spiral to the next. */
const GOLDEN = Math.PI * (3 - Math.sqrt(5));
/** Cell spacings: the spiral of a team, the air around it, and what it gives up to keep that air. */
const SPIRAL = 1.8, APART = 1.8, DETOUR = 5;
/** The turns a spiral tries to fall on the ground. */
const TURNS = 8;
/** Where a team opens, as shares of the radius of the ground: from, to more; the spiral stays within. */
const OUT = 0.45, FURTHER = 0.47, WITHIN = 0.95;
/** The members a team needs for its light on the ground. */
const GROVE_LEAST = 3;

/**
 * @typedef {{id: string, code?: string|null, launcher?: string|null, started?: number|null,
 *   chain?: string|null, lx?: number, lz?: number, rank?: number, head?: boolean}} Citizen
 * @typedef {{x: number, z: number, team: string|null|undefined, taken: boolean}} Cell
 * @typedef {{x: number, z: number, team: string, tree: string}} Seat the team a session sits with
 *   (that of who launched it) and the family it belongs to (that of the first launcher)
 * @typedef {{size: number, seats: Map<string, Seat>, at?: {x: number, z: number}}} Ground the seats
 *   taken on a project's ground, by the name of their chain, how many cells it has, and where
 *   it stands
 */

/**
 * The work of the last hour as a share of the cap, in %. The half hours served follow the
 * clock: the current one and the one before are whole, and of the third remains the share the
 * current one has not reached, so that no column drops when a half hour begins.
 * @param {number[]|null|undefined} halfHours oldest first, ending with the half hour of `nowMs`
 * @param {number} nowMs
 */
export function cityWorkShare(halfHours, nowMs) {
  const h = halfHours || [], back = (/** @type {number} */ k) => h[h.length - k] || 0;
  const left = 1 - (nowMs / 1000 % HALF_HOUR) / HALF_HOUR;
  const seconds = back(1) + back(2) + back(3) * left;
  return Math.max(0, Math.min(100, seconds / CITY_WORK_CAP * 100));
}

/** The context, in tokens, that makes a column its tallest: the same for every model. */
export const CITY_CONTEXT_CAP = 300_000;
/** The heights of a hibernated column, in %: without a note, and what the longest note adds. */
const ASLEEP = 4, NOTE_ADDS = 14, LONG_NOTE = 16_000;

/** The height of a column for a context, in %. */
export function cityContextShare(/** @type {number|null|undefined} */ tokens) {
  return Math.max(0, Math.min(100, (tokens || 0) / CITY_CONTEXT_CAP * 100));
}

/** The height of a hibernated column, in %: low, a little taller for a longer handoff note. */
export function citySleepShare(/** @type {number|null|undefined} */ noteChars) {
  return ASLEEP + NOTE_ADDS * Math.min(1, (noteChars || 0) / LONG_NOTE);
}

/**
 * The last context known by a past instant, or null.
 * @param {(number|null)[]|null|undefined} halfHours oldest first, ending with the half hour of `nowMs`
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
 * That context as the height of a column, in %.
 * @param {(number|null)[]|null|undefined} halfHours oldest first, ending with the half hour of `nowMs`
 * @param {number} nowMs @param {number} atMs
 */
export function cityContextAt(halfHours, nowMs, atMs) {
  const tokens = contextTokensAt(halfHours, nowMs, atMs);
  return tokens === null ? null : cityContextShare(tokens);
}

/** The seconds of work in a half hour from which a replayed session counts as working then. */
const CITY_WORKED_S = 300;

/**
 * The work of a session at a past instant of the period: how tall its column stood then, and
 * whether it worked enough in the half hour that ends there.
 * @param {number[]|null|undefined} halfHours oldest first, ending with the half hour of `nowMs`
 * @param {number} nowMs @param {number} atMs
 */
export function cityWorkAt(halfHours, nowMs, atMs) {
  const h = halfHours || [], half = HALF_HOUR * 1000;
  const back = Math.max(0, Math.floor(nowMs / half) - Math.floor((atMs - 1) / half));
  const until = h.slice(0, Math.max(0, h.length - back));
  return { pct: cityWorkShare(until, back ? atMs - 1 : nowMs), works: (until[until.length - 1] || 0) >= CITY_WORKED_S };
}

/**
 * Writes on each session what it was at the replayed instant (`__then`), or takes it off when
 * live. A session is unborn when it started after the instant and its chain had not worked yet.
 * @param {Record<string, any>[]} sessions
 * @param {number|null} atMs the replayed instant; null: live
 * @param {number} nowMs
 */
export function markThen(sessions, atMs, nowMs) {
  for (const s of sessions) {
    if (atMs === null) { delete s.__then; continue; }
    const then = cityWorkAt(s.work_half_hours, nowMs, atMs);
    s.__then = { ...then, context: cityContextAt(s.context_half_hours, nowMs, atMs), tokens: contextTokensAt(s.context_half_hours, nowMs, atMs), unborn: Date.parse(s.started_at) >= atMs && !then.pct && !then.works };
  }
}

/**
 * The `size` cells of a ground, on a six-sided grid, the nearest to the middle first: a larger
 * ground holds the cells of a smaller one.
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

/**
 * On a full ground, the seats of the sessions gone from the period are given back, the first
 * seated first, until `room` seats remain. A session still of the period keeps its own.
 */
function takeBack(/** @type {Map<string, Seat>} */ seats, /** @type {Set<string>} */ present,
  /** @type {number} */ room) {
  for (const name of [...seats.keys()]) {
    if (seats.size <= room) return;
    if (!present.has(name)) seats.delete(name);
  }
}

/** The size of the ground: the one it had, grown when full; or the one `count` sessions open. */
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

/**
 * The sessions in the order they take their cell: oldest chain first, but a launcher before
 * those it launched; with the launcher each one follows. A launcher that is absent, or that
 * would close a loop, is not followed.
 * @param {Citizen[]} ordered
 */
export function families(ordered) {
  const byCode = new Map(ordered.filter((n) => n.code).map((n) => [n.code, n]));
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

/** Sets the rank of each session: 0 launched nobody, 1 leads a team, 2 leads leads. */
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
 * Marks a seat as taken, and the cells around it as belonging to its family, or to none when two
 * families come close.
 * @param {Cell[]} cells @param {Seat} seat @param {number} spacing
 */
function take(cells, seat, spacing) {
  for (const c of cells) {
    const d = Math.hypot(c.x - seat.x, c.z - seat.z);
    if (d < spacing / 2) c.taken = true;
    if (d < spacing * APART) c.team = c.team === undefined || c.team === seat.tree ? seat.tree : null;
  }
}

/** The free cell for a wished spot: in the air of its family if that is not much further. */
function cellFor(/** @type {Cell[]} */ cells, /** @type {{x: number, z: number}} */ wish,
  /** @type {string} */ team, /** @type {number} */ spacing) {
  let clear = null, near = null, clearAt = Infinity, nearAt = Infinity;
  for (const c of cells) {
    if (c.taken) continue;
    const d = Math.hypot(c.x - wish.x, c.z - wish.z);
    if (d < nearAt - 1e-9) { near = c; nearAt = d; }
    if (d < clearAt - 1e-9 && (c.team === undefined || c.team === team)) { clear = c; clearAt = d; }
  }
  // a ground is at most half full: a cell is always free
  return /** @type {Cell} */ (clear && clearAt < nearAt + spacing * DETOUR ? clear : near);
}

/**
 * The spot a session wishes: the next of the spiral of its team, turned until it falls on the
 * ground, or, for one nobody launched, a spot drawn from its name.
 * @param {{x: number, z: number, count: number}|undefined} team where it sits, and who already does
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
  // a spiral wider than the ground: a spot inside it, rather than one more on its edge
  return polar(R * WITHIN * Math.sqrt(drawn(name + '/in')), turn);
}

/**
 * The teams on the ground: where the light of each lies, inside the ground, and who they are.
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

/** Where the team of a lead sits: around its seat, after those already there. */
function teamOf(/** @type {Map<string, Seat>} */ seats, /** @type {string} */ lead) {
  const at = seats.get(lead);
  if (!at) return undefined;
  let count = 1;
  for (const s of seats.values()) if (s.team === lead && s !== at) count++;
  return { x: at.x, z: at.z, count };
}

/**
 * Gives each session of a project its place (`lx`, `lz`) and its rank. Returns the sessions,
 * oldest chain first, the radius of the ground, the teams on it and what to keep for the next
 * time.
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
