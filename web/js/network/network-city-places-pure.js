// @ts-check
/*
 * Odea v2 — network-city-places-pure.js: where the sessions of a project stand in the city, and
 * how wide their columns are. Sessions stand around the session that launched them: the ones
 * that launched nothing in rings around it, the ones that lead a team of their own further out,
 * with their team. A place depends on who is present and who launched whom, never on activity,
 * context or the order of arrival. Ground is reserved in steps, and each session or team aims at
 * a spot drawn from its name, so that an arrival or a departure only moves close neighbors.
 *
 * Pure logic: neither DOM nor network.
 */

import { G5, cmp } from './network-g5-measures-pure.js';
import { drawn, placeOrder, sessionSpacing } from './network-places-pure.js';

/** The width of a column by rank, as a share of the usual one: leads nobody, a team, teams. */
export const CITY_WIDTHS = [0.75, 1, 1.35];
/** The work that makes a column its tallest, in seconds. */
export const CITY_WORK_CAP = 45 * 60;
/** From one reserved radius to the next. */
const STEP = 1.3;
/** The places of the first ring around a lead; the ring k has k times as many. */
const RING = 6;

/**
 * @typedef {{id: string, code?: string|null, launcher?: string|null, started?: number|null,
 *   chain?: string|null, lx?: number, lz?: number, rank?: number}} Citizen
 * @typedef {{node: Citizen, x: number, z: number}} Spot
 * @typedef {{node: Citizen, R: number, spots: Spot[]}} Team
 * @typedef {{team: Team, x: number, z: number}} Put
 */

/**
 * The work of the last hour as a share of the cap, in %: the last two half hours served.
 * @param {number[]|null|undefined} halfHours oldest first
 */
export function cityWorkShare(halfHours) {
  const seconds = (halfHours || []).slice(-2).reduce((a, b) => a + (b || 0), 0);
  return Math.max(0, Math.min(100, seconds / CITY_WORK_CAP * 100));
}

/** The reserved radius that holds `radius`. @param {number} radius @param {number} unit */
function reserved(radius, unit) {
  if (radius <= unit) return unit;
  return unit * STEP ** Math.ceil(Math.log(radius / unit) / Math.log(STEP) - 1e-9);
}

/** @param {Citizen} n */
const nameOf = (n) => n.chain || n.id;

/**
 * Who launched whom among the sessions of one project: id of a lead -> its sessions, oldest
 * chain first. A launcher that is absent, or that would close a loop, is not followed.
 * @param {Citizen[]} ordered
 */
function families(ordered) {
  const byCode = new Map(ordered.filter((n) => n.code).map((n) => [n.code, n]));
  /** @type {Map<string, Citizen>} */ const parent = new Map();
  for (const n of ordered) {
    const lead = n.launcher ? byCode.get(n.launcher) : undefined;
    let up = lead;
    while (up && up !== n) up = parent.get(up.id);
    if (lead && !up) parent.set(n.id, lead);
  }
  /** @type {Map<string, Citizen[]>} */ const children = new Map();
  for (const n of ordered) {
    const lead = parent.get(n.id);
    if (!lead) continue;
    if (!children.has(lead.id)) children.set(lead.id, []);
    children.get(lead.id)?.push(n);
  }
  return { roots: ordered.filter((n) => !parent.has(n.id)), children };
}

/**
 * The rings around a lead: the fewest that leave a free place, and each session on the free
 * place nearest to the spot its name draws.
 * @param {Citizen[]} leaves @param {number} spacing
 */
function crown(leaves, spacing) {
  let rings = 0, free = /** @type {{x: number, z: number}[]} */ ([]);
  while (leaves.length && free.length <= leaves.length) {
    rings++;
    for (let i = 0; i < RING * rings; i++) {
      const a = i / (RING * rings) * Math.PI * 2;
      free.push({ x: Math.cos(a) * rings * spacing, z: Math.sin(a) * rings * spacing });
    }
  }
  const spots = leaves.map((node) => {
    const rho = rings * spacing * Math.sqrt(drawn(nameOf(node) + '/far')), a = drawn(nameOf(node)) * Math.PI * 2;
    const wx = Math.cos(a) * rho, wz = Math.sin(a) * rho;
    let best = 0, near = Infinity;
    free.forEach((p, i) => {
      const d = Math.hypot(p.x - wx, p.z - wz);
      if (d < near) { near = d; best = i; }
    });
    const [p] = free.splice(best, 1);
    return { node, x: p.x, z: p.z };
  });
  return { spots, R: rings * spacing + spacing / 2 };
}

/**
 * Whether a disc of radius `R` at `(x, z)` keeps `gap` from those already put.
 * @param {Put[]} put @param {number} x @param {number} z @param {number} R @param {number} gap
 */
function isFree(put, x, z, R, gap) {
  return put.every((p) => Math.hypot(p.x - x, p.z - z) >= p.team.R + R + gap - 1e-6);
}

/**
 * Puts each team, oldest first, at the free spot nearest to the one `wish` gives it, keeping
 * `clear` from the center.
 * @param {Team[]} teams @param {(t: Team) => {x: number, z: number}} wish
 * @param {number} clear @param {number} spacing @param {number} gap
 */
function putTeams(teams, wish, clear, spacing, gap) {
  /** @type {Put[]} */ const put = [];
  for (const team of teams) {
    const w = wish(team);
    let spot = null;
    for (let k = 0; !spot; k++) {
      const turns = k ? 8 * k : 1;
      for (let i = 0; i < turns && !spot; i++) {
        const a = i / turns * Math.PI * 2;
        const x = w.x + Math.cos(a) * k * spacing / 2, z = w.z + Math.sin(a) * k * spacing / 2;
        if ((!clear || Math.hypot(x, z) >= clear + team.R) && isFree(put, x, z, team.R, gap)) spot = { x, z };
      }
    }
    put.push({ team, ...spot });
  }
  return put;
}

/** How far the farthest team reaches from the center. @param {Put[]} put */
const reach = (put) => put.reduce((a, p) => Math.max(a, Math.hypot(p.x, p.z) + p.team.R), 0);

/** @param {Put[]} put */
const spread = (put) => put.flatMap((p) => p.team.spots.map((s) => ({ node: s.node, x: p.x + s.x, z: p.z + s.z })));

/**
 * A lead, its rings and the teams of those it launched who lead in turn.
 * @param {Citizen} node @param {Map<string, Citizen[]>} children @param {number} spacing
 * @returns {Team}
 */
function teamOf(node, children, spacing) {
  const mine = children.get(node.id) || [];
  node.rank = mine.some((c) => children.has(c.id)) ? 2 : mine.length ? 1 : 0;
  const leaves = mine.filter((c) => !children.has(c.id));
  for (const leaf of leaves) leaf.rank = 0;
  const ring = crown(leaves, spacing), gap = spacing / 2;
  const own = Math.max(ring.R, spacing / 2);
  const teams = mine.filter((c) => children.has(c.id)).map((c) => teamOf(c, children, spacing));
  const put = putTeams(teams, (t) => {
    const a = drawn(nameOf(t.node)) * Math.PI * 2, far = own + gap + t.R;
    return { x: Math.cos(a) * far, z: Math.sin(a) * far };
  }, own + gap, spacing, gap);
  return {
    node,
    R: put.length ? reserved(Math.max(own, reach(put)), spacing / 2) : own,
    spots: [{ node, x: 0, z: 0 }, ...ring.spots, ...spread(put)],
  };
}

/**
 * Gives each session of a project its place (`lx`, `lz`) and its rank, and returns the
 * sessions, oldest chain first, with the reserved radius of the project.
 * @template {Citizen} T
 * @param {T[]} members @param {typeof G5} [r]
 */
export function seatCity(members, r = G5) {
  const m = placeOrder(members), spacing = sessionSpacing(r), gap = spacing / 2;
  const { roots, children } = families(m);
  const teams = roots.map((n) => teamOf(n, children, spacing));
  const ground = reserved(1.25 * Math.sqrt(teams.reduce((a, t) => a + (t.R + gap / 2) ** 2, 0)), spacing);
  const put = putTeams(teams.sort((a, b) => b.R - a.R || cmp(a.node.id, b.node.id)), (t) => {
    const name = nameOf(t.node), a = drawn(name) * Math.PI * 2;
    const rho = Math.max(0, ground - t.R) * Math.sqrt(drawn(name + '/far'));
    return { x: Math.cos(a) * rho, z: Math.sin(a) * rho };
  }, 0, spacing, gap);
  for (const s of spread(put)) { s.node.lx = s.x; s.node.lz = s.z; }
  return { m, R: reserved(reach(put), spacing) };
}
