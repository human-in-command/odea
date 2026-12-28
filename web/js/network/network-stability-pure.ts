export type Segment = { x1: number, y1: number, x2: number, y2: number, ends: string[] };
export type Place = { lx: number, lz: number };
export type Shape = { rootCount: number, streamCount: number };

export const CROSSING_COST = 120;
// Hysteresis threshold prevents settled sessions from shifting for minor layout gains.
export const IMPROVEMENT_THRESHOLD = 0.25;

function side(ax: number, ay: number, bx: number, by: number, cx: number, cy: number): number {
  return Math.sign((bx - ax) * (cy - ay) - (by - ay) * (cx - ax));
}

export function segmentsCross(a: Segment, b: Segment): boolean {
  if (a.ends.some((e) => b.ends.includes(e))) return false;
  if (Math.max(a.x1, a.x2) < Math.min(b.x1, b.x2) || Math.max(b.x1, b.x2) < Math.min(a.x1, a.x2)) return false;
  if (Math.max(a.y1, a.y2) < Math.min(b.y1, b.y2) || Math.max(b.y1, b.y2) < Math.min(a.y1, a.y2)) return false;
  return side(a.x1, a.y1, a.x2, a.y2, b.x1, b.y1) !== side(a.x1, a.y1, a.x2, a.y2, b.x2, b.y2)
    && side(b.x1, b.y1, b.x2, b.y2, a.x1, a.y1) !== side(b.x1, b.y1, b.x2, b.y2, a.x2, a.y2);
}

export function measureLines(lines: Segment[]): { crosses: number, length: number } {
  let crosses = 0, length = 0;
  for (let i = 0; i < lines.length; i++) {
    length += Math.hypot(lines[i].x2 - lines[i].x1, lines[i].y2 - lines[i].y1);
    for (let j = i + 1; j < lines.length; j++) if (segmentsCross(lines[i], lines[j])) crosses++;
  }
  return { crosses, length };
}

export function layoutCost(measure: { crosses: number, length: number }): number {
  return measure.crosses * CROSSING_COST + measure.length;
}

export function improvement(oldCost: number, newCost: number): number {
  return oldCost > 0 ? (oldCost - newCost) / oldCost : 0;
}

export function decideGlide({ previous, next, oldCost, newCost, forceCold = false }: { previous: Shape|null, next: Shape, oldCost: number, newCost: number, forceCold?: boolean }): { glide: boolean, reason: 'cold'|'topology'|'improvement'|'stationary' } {
  if (!previous || forceCold) return { glide: true, reason: 'cold' };
  if (previous.rootCount !== next.rootCount || previous.streamCount !== next.streamCount) return { glide: true, reason: 'topology' };
  if (improvement(oldCost, newCost) >= IMPROVEMENT_THRESHOLD) return { glide: true, reason: 'improvement' };
  return { glide: false, reason: 'stationary' };
}

export function anchoredPlaces(previous: Map<number, Place>, next: Map<number, Place>, glide: boolean): Map<number, Place> {
  if (glide) return new Map(next);
    const out: Map<number, Place> = new Map();
  for (const [id, place] of next) out.set(id, previous.get(id) || place);
  return out;
}

export function displacement(previous: Map<number, Place>, next: Map<number, Place>): { maxDisplacement: number, moved: number } {
  let maxDisplacement = 0, moved = 0;
  for (const [id, place] of next) {
    const was = previous.get(id);
    if (!was) continue;
    const d = Math.hypot(place.lx - was.lx, place.lz - was.lz);
    if (d > maxDisplacement) maxDisplacement = d;
    if (d > 1) moved++;
  }
  return { maxDisplacement, moved };
}
