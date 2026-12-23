// @ts-check
/*
 * Odea v2 — network-city-streets-pure.js: what lies on the ground of the city between the
 * columns. A street runs from each live launcher to each session it launched, bent a little
 * towards the outside of the island, as wide as the work it serves. A lead stands on a
 * six-sided base, filled while someone of its team works. All in flat lists of triangles and
 * lines, so that each list is drawn at once.
 *
 * Pure logic: neither DOM nor network.
 */

import { CITY_WIDTHS } from './network-city-places-pure.js';
import { G5 } from './network-g5-measures-pure.js';
import { sessionSpacing } from './network-places-pure.js';

/**
 * Street widths, as shares of the spacing of two cells: at work, for one working session, and
 * what each further √ of them adds; at rest, to a session and to a lead.
 */
export const STREET = { working: 0.14, more: 0.06, idle: 0.03, idleToLead: 0.05 };
/** The radius of a base, in column radii: under a lead, under a lead of leads. */
export const BASES = [0, 1.9, 2.1];
/** How far above the ground: bases over streets, both over the island disc. */
const LIFT = { street: 0.8, base: 1.1 };
/** The straight pieces of a street, and how far it bends, as a share of its length. */
const PIECES = 8, BEND = 0.035;

/**
 * @typedef {{id: string, code?: string|null, launcher?: string|null, repo: string,
 *   travaille?: boolean}} Launched
 * @typedef {{x: number, z: number}} At
 * @typedef {{id: string, from: string, repo: string, working: boolean, width: number,
 *   triangles: number[]}} Street
 * @typedef {{repo: string, filled: boolean, triangles: number[], lines: number[]}} Base
 */

/**
 * Who launched whom among those present: session -> its launcher.
 * @param {Launched[]} sessions
 */
function launchers(sessions) {
  const byCode = new Map(sessions.filter((s) => s.code).map((s) => [s.code, s]));
  /** @type {Map<Launched, Launched>} */ const lead = new Map();
  for (const s of sessions) {
    const by = s.launcher ? byCode.get(s.launcher) : undefined;
    if (by && by !== s) lead.set(s, by);
  }
  return lead;
}

/**
 * For each session, how many work at or below it.
 * @param {Launched[]} sessions @param {Map<Launched, Launched>} lead
 */
function served(sessions, lead) {
  /** @type {Map<Launched, number>} */ const count = new Map();
  for (const s of sessions.filter((x) => x.travaille)) {
    const seen = new Set();
    for (let up = /** @type {Launched|undefined} */ (s); up && !seen.has(up); up = lead.get(up)) {
      seen.add(up);
      count.set(up, (count.get(up) || 0) + 1);
    }
  }
  return count;
}

/**
 * The triangles of a street from `a` to `b`, bent away from `center`.
 * @param {At} a @param {At} b @param {At} center @param {number} width
 */
function ribbon(a, b, center, width) {
  const dx = b.x - a.x, dz = b.z - a.z, d = Math.hypot(dx, dz) || 1;
  const nx = -dz / d, nz = dx / d;
  const out = ((a.x + b.x) / 2 - center.x) * nx + ((a.z + b.z) / 2 - center.z) * nz < 0 ? -1 : 1;
  const cx = (a.x + b.x) / 2 + nx * out * d * BEND * 2, cz = (a.z + b.z) / 2 + nz * out * d * BEND * 2;
  const sides = Array.from({ length: PIECES + 1 }, (_, i) => {
    const t = i / PIECES, u = 1 - t;
    const x = u * u * a.x + 2 * u * t * cx + t * t * b.x, z = u * u * a.z + 2 * u * t * cz + t * t * b.z;
    const tx = u * (cx - a.x) + t * (b.x - cx), tz = u * (cz - a.z) + t * (b.z - cz), l = Math.hypot(tx, tz) || 1;
    const sx = -tz / l * width / 2, sz = tx / l * width / 2;
    return [[x + sx, z + sz], [x - sx, z - sz]];
  });
  return sides.slice(1).flatMap((next, i) => {
    const corners = [...sides[i], ...next];
    return [0, 1, 2, 2, 1, 3].flatMap((k) => [corners[k][0], LIFT.street, corners[k][1]]);
  });
}

/**
 * The streets to draw, one for each session whose launcher and itself have a place.
 * @param {Launched[]} sessions @param {Map<string, At>} places by session id
 * @param {Map<string, At>} centers of the islands, by project
 * @returns {Street[]}
 */
export function cityStreets(sessions, places, centers = new Map()) {
  const lead = launchers(sessions), count = served(sessions, lead), leads = new Set(lead.values());
  const spacing = sessionSpacing();
  return sessions.flatMap((s) => {
    const by = lead.get(s), from = by && places.get(by.id), to = places.get(s.id);
    if (!from || !to) return [];
    const n = count.get(s) || 0;
    const share = n ? STREET.working + STREET.more * (Math.sqrt(n) - 1) : leads.has(s) ? STREET.idleToLead : STREET.idle;
    const width = share * spacing;
    return [{ id: s.id, from: by.id, repo: s.repo, working: n > 0, width,
      triangles: ribbon(from, to, centers.get(s.repo) || { x: 0, z: 0 }, width) }];
  });
}

/**
 * The bases of the leads, gathered by project and by whether someone of the team works; a lead
 * not `seen` (filtered away) has none.
 * @param {Launched[]} sessions @param {Map<string, At & {rank?: number}>} places by session id
 * @param {(id: string) => boolean} [seen]
 * @returns {Base[]}
 */
export function cityBases(sessions, places, seen = () => true) {
  const lead = launchers(sessions), count = served(sessions, lead);
  /** @type {Map<string, Base>} */ const groups = new Map();
  for (const s of new Set(lead.values())) {
    const at = places.get(s.id), rank = at?.rank || 1;
    if (!at || !seen(s.id)) continue;
    const filled = (count.get(s) || 0) > 0, key = `${s.repo}|${filled}`;
    let g = groups.get(key);
    if (!g) groups.set(key, g = { repo: s.repo, filled, triangles: [], lines: [] });
    const radius = G5.rayonColonne * CITY_WIDTHS[rank] * BASES[rank];
    const corner = (/** @type {number} */ i) => [at.x + Math.cos(i * Math.PI / 3) * radius, LIFT.base,
      at.z + Math.sin(i * Math.PI / 3) * radius];
    for (let i = 0; i < 6; i++) {
      g.lines.push(...corner(i), ...corner(i + 1));
      if (filled) g.triangles.push(at.x, LIFT.base, at.z, ...corner(i + 1), ...corner(i));
    }
  }
  return [...groups.values()];
}
