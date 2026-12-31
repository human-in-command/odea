export const THREAD_LIFT = 1.3;
export const MESSAGE_LIFT = 1.7;

export interface At { x: number; z: number }

export function groundRing(at: At, radius: number, y: number, hollow = 0.62, pieces = 24) {
  const out: number[] = [];
  const point = (i: number, r: number) => [
    at.x + Math.cos(i * 2 * Math.PI / pieces) * r, y, at.z + Math.sin(i * 2 * Math.PI / pieces) * r];
  const inner = radius * hollow;
  for (let i = 0; i < pieces; i++) {
    out.push(...point(i, radius), ...point(i, inner), ...point(i + 1, radius),
      ...point(i + 1, radius), ...point(i, inner), ...point(i + 1, inner));
  }
  return out;
}

export function distanceToSegment(px: number, py: number, ax: number, ay: number, bx: number, by: number) {
  const dx = bx - ax, dy = by - ay, l = dx * dx + dy * dy;
  const t = l ? Math.max(0, Math.min(1, ((px - ax) * dx + (py - ay) * dy) / l)) : 0;
  return Math.hypot(px - ax - dx * t, py - ay - dy * t);
}

// Name beats geometry so hovering a label opens what is read under the pointer.
export const PICK = { name: 0, hung: 1, column: 2, ring: 3, line: 4 };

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
