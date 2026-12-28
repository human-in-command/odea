import { families, setRanks } from './network-city-places-pure.ts';
import type { Citizen, Ground } from './network-city-places-pure.ts';
import { canonicalNets, crownPlan } from './network-city-seating-pure.ts';
import type { At, Net } from './network-city-seating-pure.ts';
import { G5 } from './network-g5-measures-pure.ts';
import { drawn, placeOrder, sessionSpacing } from './network-places-pure.js';

const TAU = Math.PI * 2, GOLDEN = Math.PI * (3 - Math.sqrt(5));
const WIDE = 0.87, WITHIN = 0.93;
const APART = 0.74;
const GROWTH = 1.12, TRIES = 240;
const ROOM = 0.86;

const nameOf = (n: Citizen) => n.chain || n.id;

function firstSeats(
  m: Citizen[],
  parent: Map<Citizen, Citizen>,
  nets: Net[],
  spacing: number,
): { seats: Map<Citizen, At>; size: number } {
  const { at, R } = crownPlan(m.map((n) => n.id), new Map([...parent].map(([n, lead]) => [n.id, lead.id])), nets, spacing * ROOM);
  // Keep small project grounds wide enough for their nameplate.
  return { seats: new Map(m.map((n) => [n, at.get(n.id) as At])), size: Math.max(R, spacing * WIDE * Math.sqrt(m.length)) };
}

function freeSpot(taken: At[], at: At, from: number, R: number, least: number) {
  for (let k = 1; k < TRIES; k++) {
    const r = least * 0.75 * Math.sqrt(k + 1), a = from + k * GOLDEN;
    const spot = { x: at.x + Math.cos(a) * r, z: at.z + Math.sin(a) * r };
    if (Math.hypot(spot.x, spot.z) <= R
      && taken.every((t) => Math.hypot(t.x - spot.x, t.z - spot.z) >= least)) return spot;
  }
  return null;
}

export function planCity<T extends Citizen>(members: T[], r: typeof G5 & { nets?: Net[] } = G5, kept?: Ground) {
  const m = placeOrder(members), spacing = sessionSpacing(r);
  const { turns, parent } = families(m), nets = canonicalNets(r.nets || []);
  setRanks(m, parent);
  let size = kept?.size || 0;
  const seats: Ground['seats'] = new Map(kept?.seats);
  const put = (n: Citizen, at: At) => seats.set(nameOf(n), { x: at.x, z: at.z, team: nameOf(n), tree: nameOf(n) });
  if (!seats.size) {
    const first = firstSeats(m, parent, nets, spacing);
    size = first.size;
    for (const [n, at] of first.seats) put(n, at);
  }
  const present = new Set(m.map(nameOf)), least = spacing * APART, taken = () => [...seats.values()];
  for (const n of turns) {
    if (seats.has(nameOf(n))) continue;
    const lead = parent.get(n), at = (lead && seats.get(nameOf(lead))) || { x: 0, z: 0 }, from = drawn(nameOf(n)) * TAU;
    let spot = freeSpot(taken(), at, from, size * WITHIN, least);
    if (!spot) {
      for (const name of [...seats.keys()]) if (!present.has(name)) seats.delete(name);
      spot = freeSpot(taken(), at, from, size * WITHIN, least);
    }
    let center = at;
    while (!spot) {
      size *= GROWTH;
      spot = freeSpot(taken(), center, from, size * WITHIN, least);
      if (!spot && center === at && !freeSpot(taken(), at, from, Infinity, least)) center = { x: 0, z: 0 };
    }
    put(n, spot);
  }
  for (const n of m) {
    const seat = seats.get(nameOf(n)) as At;
    n.lx = seat.x; n.lz = seat.z;
    n.head = false;
  }
  const first = [...m].sort((a, b) => (b.rank || 0) - (a.rank || 0)
    || Math.hypot(a.lx || 0, a.lz || 0) - Math.hypot(b.lx || 0, b.lz || 0))[0];
  if (first) first.head = true;
  return { m, R: size, usual: Math.max(size, spacing * WIDE * Math.sqrt(m.length)), kept: { size, seats } as Ground };
}

const LEAST_MOVE = 1;

export function tidyProjects<T extends { id: string; x: number; z: number }>(
  projects: { repo: string; members: Citizen[]; kept: Ground }[],
  nets: Net[],
  towers: T[],
) {
  const sizes: Map<string, number> = new Map();
  const centers: Map<string, { x: number; z: number; R: number }> = new Map();
  const moves = projects.flatMap(({ repo, members, kept }) => {
    const aim = kept.aim, at = kept.at || { x: 0, z: 0 };
    if (!aim) return [];
    const center = aim, shift = { x: center.x - at.x, z: center.z - at.z };
    const moved = members.flatMap((n) => {
      const name = nameOf(n), from = kept.seats.get(name), to = aim.seats.get(name);
      return from && to && Math.max(Math.hypot(to.x - from.x, to.z - from.z), Math.hypot(to.x - from.x + shift.x, to.z - from.z + shift.z)) > LEAST_MOVE
        ? [{ id: n.id, repo, name, from: { x: from.x, z: from.z }, to: { x: to.x, z: to.z }, shift }] : [];
    });
    if (moved.length) {
      sizes.set(repo, aim.R);
      centers.set(repo, { x: center.x, z: center.z, R: aim.R });
    }
    return moved;
  });
  const by = new Map(moves.map((m) => [m.id, { x: m.to.x - m.from.x + m.shift.x, z: m.to.z - m.from.z + m.shift.z }]));
  return { moves, sizes, centers, towers: towers.map((t) => { const d = by.get(t.id); return d ? { ...t, x: t.x + d.x, z: t.z + d.z } : t; }) };
}

// Spread wider than deep to fill a widescreen; FREE reserves human and front-sightline clearance.
const SPREAD = 1.3, ANGLES = 96;
const FREE = [{ x: 0, z: 0, R: 45 }, { x: 0, z: -150, R: 60 }, { x: 0, z: -290, R: 80 }];

export function placeGrounds(
  grounds: { repo: string; R: number; x: number; z: number }[],
  air: number,
  held: Map<string, At>,
) {
  const placed: { x: number; z: number; R: number }[] = FREE.map((f) => ({ ...f, R: f.R - air / 2 }));
  const order = [...grounds].sort((a, b) => b.R - a.R || (a.repo < b.repo ? -1 : a.repo > b.repo ? 1 : 0));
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
