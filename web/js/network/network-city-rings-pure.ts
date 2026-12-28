export const RING = { wrote: 17, silent: 9 };
const APART = 44, RISE = 36;
// Only move a ring when another session wrote CLEARLY times more.
const CLEARLY = 1.5;

export interface At { x: number; z: number }
export interface Point { x: number; y: number; z: number }
export interface Ring { on: string; level: number; x: number; z: number }

export function towerOfRing(ends: string[], wrote: Map<string, number>, last?: string) {
  const said = (id: string) => wrote.get(id) || 0;
  const most = [...ends].sort((a, b) => said(b) - said(a) || (a < b ? -1 : 1))[0];
  return last && ends.includes(last) && said(most) <= CLEARLY * said(last) ? last : most;
}

export function placeRings(
  threads: { id: string; ends: string[]; wrote: Map<string, number> }[],
  towers: (At & { id: string })[],
  kept: Map<string, Ring> = new Map(),
): Map<string, Ring> {
  const place = new Map(towers.map((t) => [t.id, t]));
  const out: Map<string, Ring> = new Map();
  const asked = threads.flatMap(({ id, ends, wrote }) => {
    const on = towerOfRing(ends.filter((e) => place.has(e)), wrote, kept.get(id)?.on), tower = place.get(on);
    return tower ? [{ id, on, x: tower.x, z: tower.z, last: kept.get(id)?.on === on ? kept.get(id)?.level : undefined }] : [];
  });
  asked.sort((a, b) => (a.last ?? Infinity) - (b.last ?? Infinity) || (a.id < b.id ? -1 : 1));
  for (const { id, on, x, z, last } of asked) {
    const free = (level: number) => [...out.values()].every((o) => o.level !== level || Math.hypot(o.x - x, o.z - z) >= APART);
    let level = last ?? 0;
    if (!free(level)) for (level = 0; !free(level); level++);
    out.set(id, { on, level, x, z });
  }
  return out;
}

// Ring height.
export const riseOf = (ring: Ring) => ring.level * RISE;

const PIECES = 32;

export function archOf(a: Point, b: Point): Point[] {
  const out = 0.45, fall = 0.6; // cubic Bezier handle fractions: horizontal departure, vertical fall
  return Array.from({ length: PIECES + 1 }, (_, i) => {
    const t = i / PIECES, u = 1 - t, k0 = u * u * u, k1 = 3 * u * u * t, k2 = 3 * u * t * t, k3 = t * t * t;
    const mix = (p: number, q: number) => k0 * p + k1 * (p + (q - p) * out) + (k2 + k3) * q;
    return { x: mix(a.x, b.x), y: (k0 + k1) * a.y + k2 * (b.y + (a.y - b.y) * fall) + k3 * b.y, z: mix(a.z, b.z) };
  });
}

export function crossedRibbon(points: Point[], half: number) {
  const out: number[] = [];
  const a = points[0], b = points[points.length - 1], d = Math.hypot(b.x - a.x, b.z - a.z);
  const side = d > 1e-3 ? { x: -(b.z - a.z) / d * half, z: (b.x - a.x) / d * half } : { x: half, z: 0 };
  // Near-vertical wire has no horizontal span; rotate second ribbon horizontally instead.
  const other = d > half * 8 ? [0, half, 0] : [side.z, 0, -side.x];
  for (let i = 1; i < points.length; i++) {
    const p = points[i - 1], q = points[i];
    for (const [x, y, z] of [[side.x, 0, side.z], other]) {
      const p0 = [p.x + x, p.y + y, p.z + z], p1 = [p.x - x, p.y - y, p.z - z], q0 = [q.x + x, q.y + y, q.z + z], q1 = [q.x - x, q.y - y, q.z - z];
      out.push(...p0, ...p1, ...q0, ...q0, ...p1, ...q1);
    }
  }
  return out;
}
