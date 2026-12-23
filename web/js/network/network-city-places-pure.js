// @ts-check
/*
 * Odea v2 — network-city-places-pure.js: where the sessions of a project stand in the city, and
 * how wide and tall their columns are. Each project has one ground of cells, whose number grows
 * in steps. From the oldest chain to the newest, a launcher first, each session takes the free
 * cell nearest to the spot it wishes: beside the session that launched it, or else a spot near
 * the middle drawn from its name. A place never reads activity or context. A newcomer chooses last, so a first
 * launch or an arrival moves nobody until the ground takes a step.
 *
 * Pure logic: neither DOM nor network.
 */

import { G5 } from './network-g5-measures-pure.js';
import { drawn, placeOrder, sessionSpacing } from './network-places-pure.js';

/** The width of a column by rank, as a share of the usual one: leads nobody, a team, teams. */
export const CITY_WIDTHS = [1.4, 2, 2.5];
/** The height of the tallest column of the city, taller than in the other renderings. */
export const CITY_HEIGHT = 200;
/** The work that makes a column its tallest, in seconds. */
export const CITY_WORK_CAP = 45 * 60;
const HALF_HOUR = 30 * 60;
/** Cells a ground holds for each session, and from one size of ground to the next. */
const AIR = 3, STEP = 1.3;
/** A launched session wishes to stand this far from its launcher, in cell spacings: from, to more. */
const NEAR = 0.8, SPREAD = 3.6;
/** How far from the middle a session without launcher may wish to stand, in cell spacings. */
const ROOTS = 6;
/** How wide, in radians, a session two launches deep fans out, away from the one above its launcher. */
const FAN = 2.1;

/**
 * @typedef {{id: string, code?: string|null, launcher?: string|null, started?: number|null,
 *   chain?: string|null, lx?: number, lz?: number, rank?: number}} Citizen
 * @typedef {{x: number, z: number, who: Citizen|null}} Cell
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
    s.__then = { ...then, unborn: Date.parse(s.started_at) >= atMs && !then.pct && !then.works };
  }
}

/**
 * The cells of the ground of `n` sessions, on a six-sided grid, the nearest to the middle
 * first, and the radius of that ground.
 * @param {number} n @param {number} spacing
 */
function ground(n, spacing) {
  let size = 7;
  while (size < n * AIR) size = Math.ceil(size * STEP);
  const m = Math.ceil(Math.sqrt(size)) + 3;
  /** @type {Cell[]} */ const cells = [];
  for (let i = -m; i <= m; i++) for (let j = -m; j <= m; j++) {
    cells.push({ x: spacing * (i + (j & 1) / 2), z: spacing * Math.sqrt(3) / 2 * j, who: null });
  }
  cells.sort((a, b) => Math.hypot(a.x, a.z) - Math.hypot(b.x, b.z) || a.x - b.x || a.z - b.z);
  cells.length = size;
  const last = cells[cells.length - 1];
  return { cells, R: Math.hypot(last.x, last.z) + spacing / 2 };
}

/** @param {Citizen} n */
const nameOf = (n) => n.chain || n.id;

/**
 * The sessions in the order they take their cell: oldest chain first, but a launcher before
 * those it launched; with the launcher each one follows. A launcher that is absent, or that
 * would close a loop, is not followed.
 * @param {Citizen[]} ordered
 */
function families(ordered) {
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
function setRanks(m, parent) {
  for (const n of m) n.rank = 0;
  for (const lead of parent.values()) lead.rank = 1;
  for (const lead of parent.values()) {
    const above = parent.get(lead);
    if (above) above.rank = 2;
  }
}

/**
 * Gives each session of a project its place (`lx`, `lz`) and its rank, and returns the
 * sessions, oldest chain first, with the radius of the ground of the project.
 * @template {Citizen} T
 * @param {T[]} members @param {typeof G5} [r]
 */
export function seatCity(members, r = G5) {
  const m = placeOrder(members), spacing = sessionSpacing(r);
  const { cells, R } = ground(m.length, spacing);
  const { turns, parent } = families(m);
  setRanks(m, parent);
  /** @type {Map<Citizen, Cell>} */ const seats = new Map();
  for (const n of turns) {
    const lead = parent.get(n), by = lead && seats.get(lead);
    const above = lead && parent.get(lead), from = above && seats.get(above);
    const turned = drawn(nameOf(n)), far = drawn(nameOf(n) + '/far');
    // a team turns its back on the one above its lead, so that neighbor teams stay apart
    const a = by && from ? Math.atan2(by.z - from.z, by.x - from.x) + (turned - 0.5) * FAN : turned * Math.PI * 2;
    // the middle does not follow the size of the ground: a step leaves it where it was
    const rho = by ? spacing * (NEAR + SPREAD * far) : spacing * ROOTS * Math.sqrt(far);
    const wx = (by ? by.x : 0) + Math.cos(a) * rho, wz = (by ? by.z : 0) + Math.sin(a) * rho;
    let best = cells[0], cost = Infinity;
    for (const c of cells) {
      if (c.who) continue;
      const d = Math.hypot(c.x - wx, c.z - wz);
      if (d < cost - 1e-9) { cost = d; best = c; }
    }
    best.who = n;
    seats.set(n, best);
    n.lx = best.x; n.lz = best.z;
  }
  return { m, R };
}
