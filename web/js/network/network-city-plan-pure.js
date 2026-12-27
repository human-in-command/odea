// @ts-check

import { families, setRanks } from './network-city-places-pure.js';
import { circuitRadius } from './network-circuit-size-pure.js';
import { TIDY, worthTidying } from './network-circuit-tidy-pure.js';
import { KIN_WEIGHT, canonicalNets, centerCloud, crownPlan, kinLength, linesCost, settle } from './network-city-seating-pure.js';
import { CIRCUIT_GROUNDS, CIRCUIT_SPREAD, circuitSeating } from './network-circuit-tracks-pure.js';
import { G5 } from './network-g5-measures-pure.js';
import { drawn, placeOrder, sessionSpacing } from './network-places-pure.js';

const TAU = Math.PI * 2, GOLDEN = Math.PI * (3 - Math.sqrt(5));
const WIDE = 0.87, WITHIN = 0.93;
const APART = 0.74;
const GROWTH = 1.12, TRIES = 240;
const ROOM = 0.86;
export const CIRCUIT_TOWER_GAP = 36;

/**
 * @typedef {import('./network-city-places-pure.js').Citizen} Citizen
 * @typedef {import('./network-city-places-pure.js').Ground} Ground
 * @typedef {import('./network-city-seating-pure.js').At} At
 * @typedef {import('./network-city-seating-pure.js').Net} Net
 */

/** @param {Citizen} n */
const nameOf = (n) => n.chain || n.id;

/** @param {(Citizen & {r?: number})[]} members @param {Net[]} nets @param {boolean} circuit @returns {Map<string, number>|null} */
function towerRadii(members, nets, circuit) {
  if (!circuit) return null;
  /** @type {Map<string, number>} */ const counts = new Map();
  for (const n of canonicalNets(nets)) for (const id of new Set(n.ends)) counts.set(id, (counts.get(id) || 0) + 1);
  return new Map(members.map((m) => [m.id, Number.isFinite(m.r) ? /** @type {number} */ (m.r) : circuitRadius(counts.get(m.id) || 0)]));
}

/**
 * @param {Citizen[]} m @param {Map<Citizen, Citizen>} parent @param {Net[]} nets
 * @param {number} spacing @param {number} apart
 * @param {{crossing?: number, orders?: number, radii?: Map<string, number>, gap?: number}} [search]
 * @returns {{seats: Map<Citizen, At>, size: number}}
 */
function firstSeats(m, parent, nets, spacing, apart, search) {
  const { at, R } = crownPlan(m.map((n) => n.id), new Map([...parent].map(([n, lead]) => [n.id, lead.id])), nets, spacing * apart, search);
  // Keep small project grounds wide enough for their nameplate.
  return { seats: new Map(m.map((n) => [n, /** @type {At} */ (at.get(n.id))])), size: Math.max(R, spacing * WIDE * Math.sqrt(m.length)) };
}

function freeSpot(/** @type {(At & {r?: number})[]} */ taken, /** @type {At} */ at, /** @type {number} */ from,
  /** @type {number} */ R, /** @type {number} */ least, /** @type {number} */ ownR = 0, /** @type {number} */ gap = 0, /** @type {number} */ leadR = 0) {
  const step = gap ? Math.max(least, ownR + leadR + gap) : least;
  for (let k = 1; k < TRIES; k++) {
    const r = step * 0.75 * Math.sqrt(k + 1), a = from + k * GOLDEN;
    const spot = { x: at.x + Math.cos(a) * r, z: at.z + Math.sin(a) * r };
    if (Math.hypot(spot.x, spot.z) <= R
      && taken.every((t) => Math.hypot(t.x - spot.x, t.z - spot.z) >= (gap ? Math.max(least, ownR + (t.r ?? 0) + gap) : least))) return spot;
  }
  return null;
}

/**
 * @template {Citizen} T
 * @param {T[]} members @param {typeof G5 & {nets?: Net[], circuit?: boolean}} [r]
 * @param {Ground} [kept]
 */
export function planCity(members, r = G5, kept) {
  const m = placeOrder(members), spacing = sessionSpacing(r), apart = r.circuit ? CIRCUIT_SPREAD : ROOM;
  const { turns, parent } = families(m), nets = canonicalNets(r.nets || []);
  setRanks(m, parent);
  const radii = towerRadii(m, nets, !!r.circuit), gap = radii ? CIRCUIT_TOWER_GAP : 0;
  let size = kept?.size || 0;
  /** @type {Ground['seats']} */ const seats = new Map(kept?.seats);
  const put = (/** @type {Citizen} */ n, /** @type {At} */ at) => seats.set(nameOf(n), { x: at.x, z: at.z, team: nameOf(n), tree: nameOf(n) });
  if (!seats.size) {
    const base = r.circuit ? circuitSeating(parent.size) : {};
    const first = firstSeats(m, parent, nets, spacing, apart, { ...base, ...(radii && { radii, gap }) });
    size = first.size;
    for (const [n, at] of first.seats) put(n, at);
  }
  const present = new Set(m.map(nameOf)), least = r.circuit ? spacing * apart * 0.94 : spacing * APART * apart / ROOM;
  const byName = new Map(m.map((n) => [nameOf(n), n])), baseR = radii ? circuitRadius(0) : 0;
  const takenWithRadii = () => [...seats].map(([name, s]) => {
    const who = byName.get(name);
    return { ...s, r: radii && who ? (radii.get(who.id) ?? baseR) : baseR };
  });
  for (const n of turns) {
    if (seats.has(nameOf(n))) continue;
    const lead = parent.get(n), at = (lead && seats.get(nameOf(lead))) || { x: 0, z: 0 }, from = drawn(nameOf(n)) * TAU;
    const ownR = radii ? (radii.get(n.id) ?? baseR) : 0, leadR = radii && lead ? (radii.get(lead.id) ?? baseR) : ownR;
    let spot = freeSpot(takenWithRadii(), at, from, size * WITHIN, least, ownR, gap, leadR);
    if (!spot) {
      for (const name of [...seats.keys()]) if (!present.has(name)) seats.delete(name);
      spot = freeSpot(takenWithRadii(), at, from, size * WITHIN, least, ownR, gap, leadR);
    }
    let center = at;
    while (!spot) {
      size *= GROWTH;
      spot = freeSpot(takenWithRadii(), center, from, size * WITHIN, least, ownR, gap, leadR);
      if (!spot && center === at && !freeSpot(takenWithRadii(), at, from, Infinity, least, ownR, gap, leadR)) center = { x: 0, z: 0 };
    }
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

const ROTATIONS = 36;

/** @param {Map<string, At>} target @param {Map<string, At>} from */
function alignRotation(target, from) {
  let bestAngle = 0, bestTravel = Infinity;
  for (let k = 0; k < ROTATIONS; k++) {
    const a = k / ROTATIONS * TAU, cos = Math.cos(a), sin = Math.sin(a);
    let travel = 0;
    for (const [id, p] of target) {
      const was = from.get(id);
      if (was) travel += Math.hypot(p.x * cos - p.z * sin - was.x, p.x * sin + p.z * cos - was.z);
    }
    if (travel < bestTravel - 1e-6) { bestTravel = travel; bestAngle = a; }
  }
  const cos = Math.cos(bestAngle), sin = Math.sin(bestAngle);
  /** @type {Map<string, At>} */ const rotated = new Map();
  for (const [id, p] of target) rotated.set(id, { x: p.x * cos - p.z * sin, z: p.x * sin + p.z * cos });
  return { at: rotated, travelled: bestTravel };
}

/**
 * @template {Citizen} T
 * @param {T[]} members @param {typeof G5 & {nets?: Net[], circuit?: boolean}} r
 * @param {Ground} [kept]
 * @returns {Ground|null}
 */
export function tidyCity(members, r, kept) {
  const { m, R: size, kept: now } = planCity(members, r, kept), nets = canonicalNets(r.nets || []);
  const spacing = sessionSpacing(r), apart = r.circuit ? CIRCUIT_SPREAD : ROOM, { parent } = families(m);
  const crossing = r.circuit ? circuitSeating(parent.size).crossing : undefined;
  const radii = towerRadii(m, nets, !!r.circuit), gap = radii ? CIRCUIT_TOWER_GAP : 0;
  const present = new Set(m.map(nameOf));
  const hadAbsent = [...now.seats.keys()].some((name) => !present.has(name));
  const from = new Map(m.map((n) => [n.id, /** @type {At} */ ({ x: n.lx, z: n.lz })]));
  const kin = [...parent].map(([n, lead]) => /** @type {[string, string]} */ ([n.id, lead.id]));
  const base = r.circuit ? circuitSeating(parent.size) : {};
  const canonical = firstSeats(m, parent, nets, spacing, apart, { ...base, ...(radii && { radii, gap }) });
  const canonicalAt = new Map([...canonical.seats].map(([n, p]) => [n.id, p]));
  const settledCan = settle(canonicalAt, nets, { R: canonical.size, least: spacing * apart * 0.94, travel: 0, crossing, kin,
    ...(radii && { radii, gap }) });
  const radiusOf = (/** @type {string} */ id) => Math.max(spacing * apart * 0.45, Math.max(spacing * apart / 2, (radii?.get(id) ?? 0) + gap / 2));
  const cost = (/** @type {Map<string, At>} */ at) => linesCost(at, nets, crossing) + kinLength(at, kin, KIN_WEIGHT);
  const target = cost(settledCan) < cost(canonicalAt) ? centerCloud(settledCan, radiusOf) : { at: canonicalAt, R: canonical.size };
  const targetSize = Math.max(spacing * apart * 0.6, target.R, spacing * WIDE * Math.sqrt(m.length));
  const aligned = alignRotation(target.at, from);
  const fromCentered = centerCloud(from, radiusOf);
  const offCenter = Math.hypot(fromCentered.center.x, fromCentered.center.z) > spacing * 0.5;
  const sizeMismatch = Math.abs(now.size - targetSize) > Math.max(spacing * 0.5, targetSize * 0.1);
  let chosen = aligned.at, nextSize = targetSize, travelled = aligned.travelled;
  const forceCanonical = m.length > 3 && (hadAbsent || offCenter || sizeMismatch);
  if (!forceCanonical) {
    const settledFrom = settle(from, nets, { R: size, least: spacing * apart * 0.94, travel: TIDY.TRAVEL, crossing, kin,
      ...(radii && { radii, gap }) });
    let swapTravel = 0;
    for (const [id, at] of settledFrom) {
      const was = /** @type {At} */ (from.get(id));
      swapTravel += Math.hypot(at.x - was.x, at.z - was.z);
    }
    const centeredFrom = centerCloud(settledFrom, radiusOf);
    const swapSize = Math.min(now.size, Math.max(spacing * apart * 0.6, centeredFrom.R, spacing * WIDE * Math.sqrt(m.length)));
    if (cost(centeredFrom.at) + swapTravel * TIDY.TRAVEL <= cost(aligned.at) + aligned.travelled * TIDY.TRAVEL) {
      chosen = centeredFrom.at; nextSize = swapSize; travelled = swapTravel;
    }
  }
  const drift = m.reduce((sum, n) => {
    const a = /** @type {At} */ (from.get(n.id)), b = /** @type {At} */ (chosen.get(n.id));
    return sum + Math.hypot(a.x - b.x, a.z - b.z);
  }, 0);
  if (drift < 1e-3 && !hadAbsent && Math.abs(now.size - nextSize) < 1e-3) return null;
  if (!forceCanonical && !worthTidying(cost(from), cost(chosen), travelled)) return null;
  /** @type {Ground['seats']} */ const seats = new Map();
  for (const n of m) {
    const at = /** @type {At} */ (chosen.get(n.id));
    seats.set(nameOf(n), { x: at.x, z: at.z, team: nameOf(n), tree: nameOf(n) });
  }
  return { size: nextSize, seats };
}

/**
 * @template {{id: string, x: number, z: number}} T
 * @param {{repo: string, members: Citizen[], kept: Ground}[]} projects @param {Net[]} nets
 * @param {T[]} towers
 */
export function tidyProjects(projects, nets, towers) {
  const rule = { ...G5, nets, circuit: true };
  /** @type {Map<string, number>} */ const sizes = new Map();
  /** @type {Map<string, Set<string>>} */ const present = new Map();
  const moves = projects.flatMap(({ repo, members, kept }) => {
    const tidy = tidyCity(members, rule, kept);
    if (!tidy) return [];
    sizes.set(repo, tidy.size);
    present.set(repo, new Set(tidy.seats.keys()));
    const was = planCity(members, rule, kept).kept.seats;
    return members.flatMap((n) => {
      const name = nameOf(n), from = was.get(name), to = tidy.seats.get(name);
      return from && to && (from.x !== to.x || from.z !== to.z) ? [{ id: n.id, repo, name, from: { x: from.x, z: from.z }, to: { x: to.x, z: to.z } }] : [];
    });
  });
  const by = new Map(moves.map((m) => [m.id, { x: m.to.x - m.from.x, z: m.to.z - m.from.z }]));
  return { moves, sizes, present, towers: towers.map((t) => { const d = by.get(t.id); return d ? { ...t, x: t.x + d.x, z: t.z + d.z } : t; }) };
}

// Spread wider than deep to fill a widescreen; FREE reserves human and front-sightline clearance.
const SPREAD = 1.3, ANGLES = 96;
const FREE = [{ x: 0, z: 0, R: 45 }, { x: 0, z: -150, R: 60 }, { x: 0, z: -290, R: 80 }];

/**
 * @param {{repo: string, R: number, x: number, z: number}[]} grounds @param {number} air
 * @param {Map<string, At>} held
 * @param {typeof FREE} [free]
 */
export function placeGrounds(grounds, air, held, free = FREE, quantize = false) {
  /** @type {{x: number, z: number, R: number}[]} */ const placed = free.map((f) => ({ ...f, R: f.R - air / 2 }));
  const keyR = (/** @type {number} */ r) => (quantize ? Math.round(r / 40) : r);
  const order = [...grounds].sort((a, b) => keyR(b.R) - keyR(a.R) || (a.repo < b.repo ? -1 : a.repo > b.repo ? 1 : 0));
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
  placeGrounds(usual, air, new Map(), FREE, true);
  const before = new Map(usual.map((g) => [g.repo, g]));
  /** @type {{x: number, z: number, R: number}[]} */
  const placed = [{ x: 0, z: -40, R: clear - air / 2 }, { x: 0, z: -280, R: behind }, { x: 0, z: -480, R: behind }];
  /** @type {{x: number, z: number, R: number}[]} */
  const real = [];
  for (const g of [...grounds].sort((a, b) => Math.round(b.R / 40) - Math.round(a.R / 40) || (a.repo < b.repo ? -1 : a.repo > b.repo ? 1 : 0))) {
    const kept = held.get(g.repo), side = /** @type {At} */ (before.get(g.repo)), wide = Math.max(g.R, plate);
    if (kept) {
      g.x = kept.x; g.z = kept.z;
      const entry = { x: g.x, z: g.z, R: wide };
      placed.push(entry);
      real.push(entry);
      continue;
    }
    let least = Infinity;
    for (let k = -20; k <= 20; k++) {
      const a = Math.atan2(side.z, side.x) + k * 0.045, ux = Math.cos(a), uz = Math.sin(a);
      let d = 0;
      while (placed.some((p) => Math.hypot(ux * d - p.x, uz * d - p.z) < p.R + wide + air)) d += 6;
      const cx = ux * d, cz = uz * d;
      const sightlineOverlap = real.reduce((s, p) => (Math.abs(p.z - cz) > 20 ? s + Math.max(0, p.R + wide - Math.abs(cx - p.x)) : s), 0);
      const cost = Math.hypot(cx, SPREAD * cz) + Math.abs(k) * 22 + sightlineOverlap * 6;
      if (cost < least) { least = cost; g.x = cx; g.z = cz; }
    }
    const entry = { x: g.x, z: g.z, R: wide };
    placed.push(entry);
    real.push(entry);
  }
}
