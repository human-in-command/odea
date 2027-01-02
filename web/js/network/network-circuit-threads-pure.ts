export const THREAD_LIFT = 1.3;
export const MESSAGE_LIFT = 1.7;

export interface At { x: number; z: number }

const groundRingTemplates = new Map<string, number[]>();

export function groundRing(at: At, radius: number, y: number, hollow = 0.62, pieces = 24) {
  const key = `${radius}|${y}|${hollow}|${pieces}`;
  let base = groundRingTemplates.get(key);
  if (!base) {
    base = [];
    const inner = radius * hollow;
    const step = (2 * Math.PI) / pieces;
    for (let i = 0; i < pieces; i++) {
      const c0 = Math.cos(i * step), s0 = Math.sin(i * step);
      const c1 = Math.cos((i + 1) * step), s1 = Math.sin((i + 1) * step);
      base.push(
        c0 * radius, y, s0 * radius, c0 * inner, y, s0 * inner, c1 * radius, y, s1 * radius,
        c1 * radius, y, s1 * radius, c0 * inner, y, s0 * inner, c1 * inner, y, s1 * inner,
      );
    }
    if (groundRingTemplates.size >= 32) groundRingTemplates.delete(groundRingTemplates.keys().next().value as string);
    groundRingTemplates.set(key, base);
  }
  const out = new Array<number>(base.length);
  for (let i = 0; i < base.length; i += 3) {
    out[i] = at.x + base[i];
    out[i + 1] = base[i + 1];
    out[i + 2] = at.z + base[i + 2];
  }
  return out;
}

export function distanceToSegment(px: number, py: number, ax: number, ay: number, bx: number, by: number) {
  const dx = bx - ax, dy = by - ay, l = dx * dx + dy * dy;
  const t = l ? Math.max(0, Math.min(1, ((px - ax) * dx + (py - ay) * dy) / l)) : 0;
  return Math.hypot(px - ax - dx * t, py - ay - dy * t);
}

// Name beats geometry so hovering a label opens what is read under the pointer.
export const PICK = { name: 0, column: 1, ring: 2, line: 3 };

export function firstHit<T extends { kind: number; miss: number; depth?: number }>(hits: T[]): T | null {
  return hits.slice().sort((a, b) => a.kind - b.kind || a.miss - b.miss
    || (a.depth || 0) - (b.depth || 0))[0] || null;
}

export function thereAt(
  thread: { state?: string; series?: number[] | null; messages_total?: number | null } | null | undefined,
  cut: number | null,
) {
  const series = thread?.series;
  if (cut === null || !series) return true;
  const first = series.findIndex((n) => n > 0), last = series.reduce((at, n, i) => (n > 0 ? i : at), -1);
  const older = (thread?.messages_total || 0) > series.reduce((a, n) => a + n, 0);
  if (!older && (first < 0 || first > cut)) return false;
  return thread?.state !== 'closed' || last >= cut;
}
