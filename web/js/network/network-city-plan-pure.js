// @ts-check
/*
 * Odea v2 — network-city-plan-pure.js: where the sessions of a project stand in the city:
 * those a session launched make a crown around it (network-city-seating-pure.js). A seat once
 * taken is kept while the page is open: a newcomer takes the nearest free spot to its lead, a departure leaves its
 * spot empty, and a full ground first gives back the spots of those gone, then grows.
 *
 * Pure logic: neither DOM nor network.
 */

import { families, setRanks } from './network-city-places-pure.js';
import { TIDY, worthTidying } from './network-circuit-tidy-pure.js';
import { crownPlan, kinLength, linesCost, settle } from './network-city-seating-pure.js';
import { CIRCUIT_GROUNDS, CIRCUIT_SPREAD, circuitSeating } from './network-circuit-tracks-pure.js';
import { G5 } from './network-g5-measures-pure.js';
import { drawn, placeOrder, sessionSpacing } from './network-places-pure.js';

const TAU = Math.PI * 2, GOLDEN = Math.PI * (3 - Math.sqrt(5));
/** The least radius of a ground, in spacings per √ session, and the share of it that seats people. */
const WIDE = 0.87, WITHIN = 0.93;
/** The least distance between two sessions, in units of the ground. */
const APART = 0.74;
/** How much a full ground grows, and the spots a newcomer tries around its lead. */
const GROWTH = 1.12, TRIES = 240;
/** The room between two sessions of a crown, in spacings. */
const ROOM = 0.86;

/**
 * @typedef {import('./network-city-places-pure.js').Citizen} Citizen
 * @typedef {import('./network-city-places-pure.js').Ground} Ground here `size` is a radius
 * @typedef {import('./network-city-seating-pure.js').At} At
 * @typedef {import('./network-city-seating-pure.js').Net} Net
 */

/** @param {Citizen} n */
const nameOf = (n) => n.chain || n.id;

/**
 * The one choice of places: from the sessions of a project, who launched whom and the threads
 * they share, a place for each and the radius of the ground.
 * @param {Citizen[]} m oldest first @param {Map<Citizen, Citizen>} parent @param {Net[]} nets
 * @param {number} spacing between two sessions @param {number} apart the room of a crown, in spacings
 * @param {{crossing?: number, orders?: number}} [search]
 * @returns {{seats: Map<Citizen, At>, size: number}}
 */
function firstSeats(m, parent, nets, spacing, apart, search) {
  const { at, R } = crownPlan(m.map((n) => n.id), new Map([...parent].map(([n, lead]) => [n.id, lead.id])), nets, spacing * apart, search);
  // a small project keeps a ground wide enough for its plate
  return { seats: new Map(m.map((n) => [n, /** @type {At} */ (at.get(n.id))])), size: Math.max(R, spacing * WIDE * Math.sqrt(m.length)) };
}

/** The nearest free spot to `at` on a ground of radius `R`, or null. */
function freeSpot(/** @type {At[]} */ taken, /** @type {At} */ at, /** @type {number} */ from,
  /** @type {number} */ R, /** @type {number} */ least) {
  for (let k = 1; k < TRIES; k++) {
    const r = least * 0.75 * Math.sqrt(k + 1), a = from + k * GOLDEN;
    const spot = { x: at.x + Math.cos(a) * r, z: at.z + Math.sin(a) * r };
    if (Math.hypot(spot.x, spot.z) <= R && taken.every((t) => Math.hypot(t.x - spot.x, t.z - spot.z) >= least)) return spot;
  }
  return null;
}

/**
 * Gives each session of a project its place (`lx`, `lz`) and its rank. Returns the sessions,
 * oldest chain first, the radius of the ground and what to keep for the next time.
 * @template {Citizen} T
 * @param {T[]} members @param {typeof G5 & {nets?: Net[], circuit?: boolean}} [r] `nets`: the threads they share
 * @param {Ground} [kept]
 */
export function planCity(members, r = G5, kept) {
  const m = placeOrder(members), spacing = sessionSpacing(r), apart = r.circuit ? CIRCUIT_SPREAD : ROOM;
  const { turns, parent } = families(m);
  setRanks(m, parent);
  let size = kept?.size || 0;
  /** @type {Ground['seats']} */ const seats = new Map(kept?.seats);
  const put = (/** @type {Citizen} */ n, /** @type {At} */ at) => seats.set(nameOf(n), { x: at.x, z: at.z, team: nameOf(n), tree: nameOf(n) });
  if (!seats.size) {
    const first = firstSeats(m, parent, r.nets || [], spacing, apart, r.circuit ? circuitSeating(parent.size) : undefined);
    size = first.size;
    for (const [n, at] of first.seats) put(n, at);
  }
  const present = new Set(m.map(nameOf)), least = spacing * APART * apart / ROOM;
  for (const n of turns) {
    if (seats.has(nameOf(n))) continue;
    const lead = parent.get(n), at = (lead && seats.get(nameOf(lead))) || { x: 0, z: 0 }, from = drawn(nameOf(n)) * TAU;
    let spot = freeSpot([...seats.values()], at, from, size * WITHIN, least);
    if (!spot) {
      for (const name of [...seats.keys()]) if (!present.has(name)) seats.delete(name);
      spot = freeSpot([...seats.values()], at, from, size * WITHIN, least);
    }
    while (!spot) { size *= GROWTH; spot = freeSpot([...seats.values()], { x: 0, z: 0 }, from, size * WITHIN, least); }
    put(n, spot);
  }
  for (const n of m) {
    const seat = /** @type {At} */ (seats.get(nameOf(n)));
    n.lx = seat.x; n.lz = seat.z;
    n.head = false;
  }
  const first = [...m].sort((a, b) => (b.rank || 0) - (a.rank || 0)
    || Math.hypot(a.lx || 0, a.lz || 0) - Math.hypot(b.lx || 0, b.lz || 0))[0];
  if (first) first.head = true;
  return { m, R: size, usual: Math.max(size * ROOM / apart, spacing * WIDE * Math.sqrt(m.length)), kept: /** @type {Ground} */ ({ size, seats }) };
}

/**
 * @template {Citizen} T
 * @param {T[]} members @param {typeof G5 & {nets?: Net[], circuit?: boolean}} r
 * @param {Ground} [kept]
 * @returns {Ground|null}
 */
export function tidyCity(members, r, kept) {
  const { m, R: size, kept: now } = planCity(members, r, kept), nets = r.nets || [];
  const apart = r.circuit ? CIRCUIT_SPREAD : ROOM, { parent } = families(m);
  const crossing = r.circuit ? circuitSeating(parent.size).crossing : undefined;
  const from = new Map(m.map((n) => [n.id, /** @type {At} */ ({ x: n.lx, z: n.lz })]));
  const paired = new Set(nets.filter((n) => n.ends.length === 2).map((n) => String([...n.ends].sort())));
  const kin = [...parent].flatMap(([n, lead]) => (paired.has(String([n.id, lead.id].sort())) ? [] : [/** @type {[string, string]} */ ([n.id, lead.id])]));
  const to = settle(from, nets, { R: size, least: sessionSpacing(r) * apart * 0.94, travel: TIDY.TRAVEL, crossing, kin });
  let travelled = 0;
  for (const [id, at] of to) {
    const was = /** @type {At} */ (from.get(id));
    travelled += Math.hypot(at.x - was.x, at.z - was.z);
  }
  const cost = (/** @type {Map<string, At>} */ at) => linesCost(at, nets, crossing) + kinLength(at, kin);
  if (!worthTidying(cost(from), cost(to), travelled)) return null;
  const seats = new Map(now.seats);
  for (const n of m) {
    const at = /** @type {At} */ (to.get(n.id));
    seats.set(nameOf(n), { x: at.x, z: at.z, team: nameOf(n), tree: nameOf(n) });
  }
  return { size: now.size, seats };
}

/**
 * @template {{id: string, x: number, z: number}} T
 * @param {{repo: string, members: Citizen[], kept: Ground}[]} projects @param {Net[]} nets
 * @param {T[]} towers
 */
export function tidyProjects(projects, nets, towers) {
  const rule = { ...G5, nets, circuit: true };
  const moves = projects.flatMap(({ repo, members, kept }) => {
    const tidy = tidyCity(members, rule, kept);
    if (!tidy) return [];
    const was = planCity(members, rule, kept).kept.seats;
    return members.flatMap((n) => {
      const name = nameOf(n), from = was.get(name), to = tidy.seats.get(name);
      return from && to && (from.x !== to.x || from.z !== to.z) ? [{ id: n.id, repo, name, from: { x: from.x, z: from.z }, to: { x: to.x, z: to.z } }] : [];
    });
  });
  const by = new Map(moves.map((m) => [m.id, { x: m.to.x - m.from.x, z: m.to.z - m.from.z }]));
  return { moves, towers: towers.map((t) => { const d = by.get(t.id); return d ? { ...t, x: t.x + d.x, z: t.z + d.z } : t; }) };
}

/** How much wider than deep the city spreads, so that it fills a screen. */
const SPREAD = 1.3, ANGLES = 96;
/**
 * What stays free for the human: the ground under them, and what stands behind them on screen,
 * seen from the front: their height over the tangent of the angle of view.
 */
const FREE = [{ x: 0, z: 0, R: 45 }, { x: 0, z: -150, R: 60 }, { x: 0, z: -290, R: 80 }];

/**
 * Places the grounds around the human: the two largest on each side, each of the others in the
 * nearest room left. Those already `held` do not move.
 * @param {{repo: string, R: number, x: number, z: number}[]} grounds @param {number} air between two
 * @param {Map<string, At>} held
 * @param {typeof FREE} [free] what stays empty
 */
export function placeGrounds(grounds, air, held, free = FREE) {
  /** @type {{x: number, z: number, R: number}[]} */ const placed = free.map((f) => ({ ...f, R: f.R - air / 2 }));
  const order = [...grounds].sort((a, b) => b.R - a.R || (a.repo < b.repo ? -1 : 1));
  for (const g of order) {
    const at = held.get(g.repo);
    if (at) { g.x = at.x; g.z = at.z; placed.push(g); }
  }
  order.forEach((g, rank) => {
    if (held.has(g.repo)) return;
    let least = Infinity;
    for (let k = 0; k < ANGLES; k++) {
      const a = k / ANGLES * TAU, ux = Math.cos(a), uz = Math.sin(a);
      if (rank < 2 && Math.abs(ux - (rank ? 1 : -1)) > 0.05) continue;
      let d = 0;
      for (let again = true, tries = 0; again && tries < 60; tries++) {
        again = false;
        for (const o of placed) {
          const need = o.R + g.R + air, along = o.x * ux + o.z * uz, off2 = o.x * o.x + o.z * o.z - along * along;
          if (off2 >= need * need || (d - along) ** 2 + off2 >= need * need - 1e-6) continue;
          const out = along + Math.sqrt(need * need - off2);
          if (out > d + 1e-6) { d = out; again = true; }
        }
      }
      const x = ux * d, z = uz * d, cost = Math.max(Math.abs(x) + g.R, SPREAD * (Math.abs(z) + g.R)) + 0.2 * Math.hypot(x, SPREAD * z);
      if (cost < least - 1e-6) { least = cost; g.x = x; g.z = z; }
    }
    placed.push(g);
  });
}

/**
 * @param {{repo: string, R: number, usual?: number, x: number, z: number}[]} grounds `usual`: its radius in the city
 * @param {number} air @param {Map<string, At>} held
 */
export function placeCircuitGrounds(grounds, air, held) {
  const { clear, behind, plate } = CIRCUIT_GROUNDS;
  const usual = grounds.map((g) => ({ repo: g.repo, R: g.usual || g.R, x: 0, z: 0 }));
  placeGrounds(usual, air, new Map());
  const before = new Map(usual.map((g) => [g.repo, g]));
  /** @type {{x: number, z: number, R: number}[]} */
  const placed = [{ x: 0, z: -40, R: clear - air / 2 }, { x: 0, z: -280, R: behind }, { x: 0, z: -480, R: behind }];
  for (const g of [...grounds].sort((a, b) => b.R - a.R || (a.repo < b.repo ? -1 : 1))) {
    const kept = held.get(g.repo), side = /** @type {At} */ (before.get(g.repo)), wide = Math.max(g.R, plate);
    if (kept) { g.x = kept.x; g.z = kept.z; placed.push({ x: g.x, z: g.z, R: wide }); continue; }
    let least = Infinity;
    for (let k = -20; k <= 20; k++) {
      const a = Math.atan2(side.z, side.x) + k * 0.045, ux = Math.cos(a), uz = Math.sin(a);
      let d = 0;
      while (placed.some((p) => Math.hypot(ux * d - p.x, uz * d - p.z) < p.R + wide + air)) d += 6;
      const cost = Math.hypot(ux * d, SPREAD * uz * d) + Math.abs(k) * 22;
      if (cost < least) { least = cost; g.x = ux * d; g.z = uz * d; }
    }
    placed.push({ x: g.x, z: g.z, R: wide });
  }
}
