import { linesOf } from './network-circuit-seating-pure.ts';
import type { At, Disc, Net } from './network-circuit-layout-pure.ts';

const TAU = Math.PI * 2, SPOKES = 24, CROSSING = 150, GAIN = 1e-6;
const SEAT = { outward: 2, middle: 0.1, lead: 0.5 };
const MEND = { towers: 2, least: 200, travel: 0.5, part: 0.25, reach: 120 };

export interface Seated { nets: Net[]; known: Map<string, At>; leads: Map<string, string> }
export interface MendGround { ids: string[]; hidden: Disc[]; within: Disc }

function seatCost(id: string, placed: Disc[], radius: number, { nets, known, leads }: Seated) {
  const lines = linesOf(new Map([...known, [id, { x: 0, z: 0 }]]), nets, CROSSING);
  const index = lines.index.get(id) as number, own = lines.netsOf[index], lead = known.get(leads.get(id) || '');
  const middle = { x: 0, z: 0 };
  for (const disc of placed) { middle.x += disc.x / placed.length; middle.z += disc.z / placed.length; }
  const rim = Math.max(...placed.map((disc) => Math.hypot(disc.x - middle.x, disc.z - middle.z) + disc.r));
  return (at: At) => {
    lines.px[index] = at.x;
    lines.pz[index] = at.z;
    own.forEach(lines.trace);
    const reach = Math.hypot(at.x - middle.x, at.z - middle.z) + radius;
    return (own.length ? lines.costOf(own) : 0) + SEAT.outward * Math.max(0, reach - rim) + SEAT.middle * reach
      + (lead ? SEAT.lead * Math.hypot(lead.x - at.x, lead.z - at.z) : 0);
  };
}

function cheapestSeat(placed: Disc[], radius: number, gap: number, costOf: (at: At) => number, within: Disc[] = []) {
  let best: At | null = null, least = Infinity;
  for (const disc of placed) for (let k = 0; k < SPOKES; k++) {
    const reach = disc.r + radius + gap, turn = k / SPOKES * TAU;
    const at = { x: disc.x + Math.cos(turn) * reach, z: disc.z + Math.sin(turn) * reach };
    if (within.some((ground) => Math.hypot(at.x - ground.x, at.z - ground.z) + radius > ground.r + GAIN)) continue;
    if (placed.some((other) => Math.hypot(other.x - at.x, other.z - at.z) < other.r + radius + gap - GAIN)) continue;
    const cost = costOf(at);
    if (cost < least - GAIN) { least = cost; best = at; }
  }
  return best && { at: best, cost: least };
}

export function newcomerSeat(id: string, placed: Disc[], radius: number, gap: number, seated: Seated): At | null {
  if (!placed.length) return null;
  return cheapestSeat(placed, radius, gap, seatCost(id, placed, radius, seated))?.at ?? null;
}

export function mendSeats(groundsOf: (known: Map<string, At>) => MendGround[], radii: Map<string, number>, gap: number, seated: Seated): Map<string, At> {
  const known = new Map(seated.known), moved: Map<string, At> = new Map();
  const radiusOf = (id: string) => radii.get(id) as number;
  const bestMove = () => {
    let best: { id: string; at: At; gain: number } | null = null;
    for (const { ids, hidden, within } of groundsOf(known)) for (const id of ids) {
      const from = known.get(id), others = ids.filter((other) => other !== id && known.has(other));
      if (!from || !others.length || moved.has(id)) continue;
      const placed = [...hidden, ...others.map((other) => ({ ...known.get(other) as At, r: radiusOf(other) }))];
      const costOf = seatCost(id, placed, radiusOf(id), { ...seated, known }), now = costOf(from);
      if (now < MEND.least) continue;
      const found = cheapestSeat(placed, radiusOf(id), gap, costOf, [within, { ...from, r: MEND.reach + radiusOf(id) }]);
      if (!found) continue;
      const gain = now - found.cost - MEND.travel * Math.hypot(found.at.x - from.x, found.at.z - from.z);
      if (gain >= Math.max(MEND.least, MEND.part * now) && gain > (best?.gain ?? 0) + GAIN) best = { id, at: found.at, gain };
    }
    return best;
  };
  while (moved.size < MEND.towers) {
    const best = bestMove();
    if (!best) break;
    known.set(best.id, best.at);
    moved.set(best.id, best.at);
  }
  return moved;
}
