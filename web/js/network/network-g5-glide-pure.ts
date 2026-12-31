import type { Glide, Island, Memory, Places } from './network-g5-measures-pure.ts';

export const GLIDE = { ms: 2000 };

export function membership(island: { m: Array<{ id: string }> }) { return island.m.map((n) => n.id).sort().join(' '); }

export function placesOf(O: Island[]) {
  return {
    islands: new Map(O.map((i) => [i.repo, { x: i.x, z: i.z, R: i.R, fade: i.fade ?? 1 }])),
    sessions: new Map(O.flatMap((i) => i.m.map((n) => [n.id, { lx: n.lx, lz: n.lz }]))),
  };
}

export function planGlide(from: Places, to: Places & { circle: number }, now: number, always: boolean) {
  const moves = (a: object | undefined, b: object) => a && Object.keys(b)
    .some((k) => Math.abs((a as Record<string, number>)[k] - (b as Record<string, number>)[k]) > 0.01);
  const any = [...to.islands].some(([repo, b]) => moves(from.islands.get(repo), b))
    || [...to.sessions].some(([id, b]) => moves(from.sessions.get(id), b))
    || Math.abs((from.circle ?? to.circle) - to.circle) > 0.01;
  return any || always ? { start: now, from, to } : null;
}

const LEAST_MOVE = 0.05;

function destinationsOf(memory: Memory) {
  const { islands, sessions } = memory.glide?.to ?? memory;
  return new Map([...memory.sessions].flatMap(([id, { repo }]) => {
    const seat = sessions.get(id), ground = islands.get(repo || '');
    return seat && ground ? [[id, { x: ground.x + seat.lx, z: ground.z + seat.lz }]] : [];
  }));
}

export interface Travels { moved: number; maxTravel: number }

export function travelsOf(distances: number[]): Travels {
  const far = distances.filter((distance) => distance > LEAST_MOVE);
  return { moved: far.length, maxTravel: Math.max(0, ...far) };
}

export function newlyMoved(was: Memory | null | undefined, now: Memory): Travels {
  const before: ReturnType<typeof destinationsOf> = was ? destinationsOf(was) : new Map();
  return travelsOf([...destinationsOf(now)].map(([id, to]) => {
    const from = before.get(id) ?? to;
    return Math.hypot(to.x - from.x, to.z - from.z);
  }));
}

export function applyGlide(O: Island[], glide: Glide, now: number, ms: number) {
  const t = ms > 0 ? Math.min(1, Math.max(0, (now - glide.start) / ms)) : 1;
  const k = t * t * (3 - 2 * t);
  // Snap at k >= 1 so float drift never misses the exact target.
  const mix = (a: number, b: number) => (k >= 1 ? b : a + (b - a) * k);
  for (const island of O) {
    const a = glide.from.islands.get(island.repo), b = glide.to.islands.get(island.repo);
    for (const n of island.m) {
      const q = glide.to.sessions.get(n.id), p = (glide.from.sessions.get(n.id) || q) as { lx: number; lz: number };
      if (q) { n.lx = mix(p.lx, q.lx); n.lz = mix(p.lz, q.lz); }
    }
    if (!b) continue;
    const c = a || b;
    island.x = mix(c.x, b.x); island.z = mix(c.z, b.z); island.R = mix(c.R, b.R);
    if (island.ghost) island.fade = mix(c.fade as number, b.fade as number);
  }
  return k;
}

export interface Circle { x: number; z: number; R: number }

// Push other islands apart just enough so the bitten circle covers none, keeping them mutually clear.
export function makeRoomForBite<T>(
  bite: T & Circle,
  others: Array<T & Circle>,
  gap = 24,
  passes = 10,
): Array<T & Circle> {
  const moved: Set<T & Circle> = new Set();
  const push = (o: T & Circle, fx: number, fz: number, d: number, need: number) => {
    const ux = d > 1e-6 ? fx / d : 1, uz = d > 1e-6 ? fz / d : 0;
    o.x += ux * (need - d); o.z += uz * (need - d);
    moved.add(o);
  };
  for (let pass = 0; pass < passes; pass++) {
    let any = false;
    for (const o of others) {
      const d = Math.hypot(o.x - bite.x, o.z - bite.z), need = o.R + bite.R + gap;
      if (d < need) { push(o, o.x - bite.x, o.z - bite.z, d, need); any = true; }
    }
    for (let i = 0; i < others.length; i++) {
      for (let j = i + 1; j < others.length; j++) {
        const a = others[i], b = others[j];
        const d = Math.hypot(b.x - a.x, b.z - a.z), need = a.R + b.R + gap;
        if (d < need) {
          const half = (need - d) / 2, ux = d > 1e-6 ? (b.x - a.x) / d : 1, uz = d > 1e-6 ? (b.z - a.z) / d : 0;
          a.x -= ux * half; a.z -= uz * half; b.x += ux * half; b.z += uz * half;
          moved.add(a); moved.add(b); any = true;
        }
      }
    }
    if (!any) break;
  }
  return [...moved];
}
