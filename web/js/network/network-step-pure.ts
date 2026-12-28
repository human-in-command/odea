import { markThen } from './network-city-places-pure.ts';
import { columnHead } from './network-g5-measures-pure.ts';

const REST_MS = 250, REST_IMAGES = 10;

export function barRests(images: number, ms: number) {
  return images >= REST_IMAGES && ms >= REST_MS;
}

export function stepHeights<S>(
  visuals: Iterable<{ n: { sess?: S | null; __g5?: { y: number }; y?: number; fy?: number | null }; grp?: { position: { y: number } } }>,
  valueOf: (sess: S) => number,
  measures: Parameters<typeof columnHead>[1],
) {
  for (const v of visuals) {
    const n = v.n;
    if (!n.sess || !n.__g5 || !Number.isFinite(n.fy)) continue;
    const y = columnHead(valueOf(n.sess), measures).y;
    n.__g5.y = n.y = n.fy = y;
    v.grp!.position.y = y;
  }
}

export function canStep({ built, ov, cut, city, dragging }: {built: unknown, ov: unknown, cut: number|null, city: boolean, dragging: boolean}) {
  return !!ov && built === ov && cut !== null && city && !dragging;
}

export function stepValues<
  S extends Parameters<typeof markThen>[0][number],
  T,
>({ sessions, threads }: { sessions: S[]; threads: T[] }, atMs: number, nowMs: number, heat: { thread: (t: T) => number; live: (t: T) => number }) {
  markThen(sessions, atMs, nowMs);
  for (const t of threads) { (t as T & { __temp?: number; __viv?: number }).__temp = heat.thread(t); (t as T & { __temp?: number; __viv?: number }).__viv = heat.live(t); }
}
