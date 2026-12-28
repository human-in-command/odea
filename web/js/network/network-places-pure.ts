import { G5, cmp, extentOf, footprint, straddle } from './network-g5-measures-pure.ts';

// Fixed nominal context prevents seat jitter as live context fluctuates.
const NOMINAL_PCT = 50;
const ROUNDS = 1500;
const PULL = 0.994;


export type Measures = typeof G5;
export type Seated = { id: string; started?: number | null; chain?: string | null; working?: boolean; lx?: number; lz?: number };
export type Island = { repo: string; R: number; x?: number; z?: number };
export type Placed = { repo: string; R: number; x: number; z: number };

export function sessionSpacing(r: Measures = G5) { return footprint(NOMINAL_PCT) * 2.2 + r.sessionGap; }

export function placeOrder<T extends Seated>(members: T[]) {
  return [...members].sort((a, b) => (a.started || 0) - (b.started || 0)
    || cmp(a.chain || '', b.chain || '') || cmp(a.id, b.id));
}

export function slot(k: number, spacing: number) {
  if (k === 0) return { x: 0, z: 0 };
  const rho = spacing * 0.62 * Math.sqrt(k + 0.5), a = k * 2.39996 + 0.6;
  return { x: Math.cos(a) * rho, z: Math.sin(a) * rho };
}

export function projectRadius(n: number, r: Measures = G5) { return sessionSpacing(r) * 0.7 * Math.sqrt(n); }

export function drawn(name: string) {
  let h = 0x811c9dc5;
  for (let i = 0; i < name.length; i++) h = Math.imul(h ^ name.charCodeAt(i), 0x01000193);
  h = Math.imul(h ^ (h >>> 16), 0x85ebca6b);
  h = Math.imul(h ^ (h >>> 13), 0xc2b2ae35);
  return ((h ^ (h >>> 16)) >>> 0) / 4294967296;
}

function wish(chain: string, n: number, spacing: number) {
  const rho = spacing * 0.62 * Math.sqrt(n * drawn(chain + '/far')), a = drawn(chain) * Math.PI * 2;
  return { x: Math.cos(a) * rho, z: Math.sin(a) * rho };
}

export function seatProject<T extends Seated>(members: T[], r: Measures = G5) {
  const m = placeOrder(members), spacing = sessionSpacing(r);
  const free = m.map((_, i) => slot(i, spacing));
  for (const n of m) {
    const w = wish(n.chain || n.id, m.length, spacing);
    let best = 0, near = Infinity;
    free.forEach((p, i) => {
      const d = Math.hypot(p.x - w.x, p.z - w.z);
      if (d < near) { near = d; best = i; }
    });
    const [p] = free.splice(best, 1);
    n.lx = p.x; n.lz = p.z;
  }
  return { m, R: projectRadius(m.length, r) };
}

export function projectAngle(name: string) { return drawn(name) * Math.PI * 2; }

export function apart(set: Placed[], gap: number, rounds: number) {
  for (let k = 0, moved = true; moved && k < rounds; k++) {
    moved = false;
    for (let i = 0; i < set.length; i++) for (let j = i + 1; j < set.length; j++) {
      const a = set[i], b = set[j];
      let dx = b.x - a.x, dz = b.z - a.z, d = Math.hypot(dx, dz);
      const q = a.R + b.R + gap - d;
      if (q <= 1e-6) continue;
      if (d < 1e-6) { dx = 1; dz = 0; d = 1; }
      const share = b.R * b.R / (a.R * a.R + b.R * b.R), e = q / d;
      a.x -= dx * e * share; a.z -= dz * e * share;
      b.x += dx * e * (1 - share); b.z += dz * e * (1 - share);
      moved = true;
    }
  }
}

function middle(set: Placed[]) {
  if (set.length === 1) return { x: set[0].x, z: set[0].z };
  let x = 0, z = 0;
  for (let t = 1; t < 2000 && set.length; t++) {
    let farthest = set[0], far = -1;
    for (const p of set) {
      const d = Math.hypot(p.x - x, p.z - z) + p.R;
      if (d > far) { far = d; farthest = p; }
    }
    x += (farthest.x - x) / (t + 1); z += (farthest.z - z) / (t + 1);
  }
  return { x, z };
}

export function placeProjects(islands: Island[], r: Measures = G5, lent: Map<string, number> = new Map()) {
  const all = ([...islands] as Placed[]).sort((a, b) => b.R - a.R || cmp(a.repo, b.repo));
  const home = all.filter((p) => !lent.has(p.repo));
  const reach = Math.sqrt(home.reduce((a, p) => a + (p.R + r.islandGap / 2) ** 2, 0));
  for (const p of home) {
    const angle = projectAngle(p.repo);
    p.x = Math.cos(angle) * reach; p.z = Math.sin(angle) * reach;
  }
  apart(home, r.islandGap, 200);
  for (let t = 0; t < ROUNDS; t++) {
    for (const p of home) { p.x *= PULL; p.z *= PULL; }
    apart(home, r.islandGap, 3);
  }
  apart(home, r.islandGap, 400);
  const c = middle(home);
  // + 0 normalizes -0 at center.
  for (const p of home) { p.x = p.x - c.x + 0; p.z = p.z - c.z + 0; }
  const crown = extentOf(home);
  for (const p of all.filter((q) => lent.has(q.repo))) {
    const d = Math.max(0, straddle(crown, p.R, lent.get(p.repo) ?? 0, r)), angle = projectAngle(p.repo);
    p.x = Math.cos(angle) * d; p.z = Math.sin(angle) * d;
  }
}
