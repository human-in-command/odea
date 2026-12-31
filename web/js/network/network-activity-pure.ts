import type { UiOverviewThread as UiThread, UiOverviewLast3 as UiLast3 } from '../../../tests/front/types/api.generated.js';
import { tp } from '../i18n/i18n-pure.ts';
import { initials as baseInitials } from '../core/formats-pure.ts';
import { moment } from './network-strip-pure.ts';

export type Stroke = { code?: string; handle?: string; series?: number[] | null; recent?: number; messages?: number };


type Who = { code?: string, session_id?: number | null, handle?: string };

export function actorSeries(threadList: UiThread[]|null|undefined, buckets: number, who: Who): number[]|null {
  const out = new Array(Math.max(0, buckets | 0)).fill(0);
  let seen = false;
  for (const t of threadList || []) {
    for (const p of strokesOf(t, who)) {
      if (!Array.isArray(p.series)) continue;
      seen = true;
      p.series.forEach((n, i) => { if (i < out.length) out[i] += n || 0; });
    }
  }
  return seen ? out : null;
}

function strokesOf(t: UiThread, who: Who): Stroke[] {
  if (who.code) return (t.sessions || []).filter((p) => p.code === who.code && (!p.session_id || !who.session_id || p.session_id === who.session_id));
  return (t.humans || []).filter((p) => p.handle === who.handle);
}

export function mainThread(threadList: UiThread[]|null|undefined, who: Who): UiThread|null {
  let best = null;
  let key = null;
  for (const t of threadList || []) {
    for (const p of strokesOf(t, who)) {
      const c = [p.recent || 0, p.messages || 0];
      if (!key || c[0] > key[0] || (c[0] === key[0] && c[1] > key[1])) { best = t; key = c; }
    }
  }
  return best;
}

export function lastSlice(series: ArrayLike<unknown>|null|undefined): number {
  const slices = series || [];
  for (let i = slices.length - 1; i >= 0; i--) if (slices[i]) return i;
  return -1;
}

export function actorOrder(a: { recents?: number, occupe?: boolean, derniere?: number|null, messages?: number }, b: { recents?: number, occupe?: boolean, derniere?: number|null, messages?: number }): number {
  return (b.recents || 0) - (a.recents || 0)
    || (b.occupe ? 1 : 0) - (a.occupe ? 1 : 0)
    || (b.derniere ?? -1) - (a.derniere ?? -1)
    || (b.messages || 0) - (a.messages || 0);
}

export function classifyThreads(threadList: UiThread[]|null|undefined, heatOf: (t: UiThread) => number): UiThread[] {
  return (threadList || []).map((t) => ({ t, c: heatOf(t) || 0 }))
    .sort((x, y) => (y.c - x.c) || ((y.t.recent || 0) - (x.t.recent || 0))
      || ((y.t.messages || 0) - (x.t.messages || 0)))
    .map((x) => x.t);
}

// Maps heat [0..1] to the 5-step --scene-chaleur-0..4 ramp.
export function heatLevel(T: number): number {
  if (!Number.isFinite(T)) return 0;
  return Math.round(Math.max(0, Math.min(1, T)) * 4);
}

export function live(threadList: UiThread[]|null|undefined, n: number): Array<{ m: UiLast3, fil: UiThread }> {
  const seenOnes = new Set();
  const out = [];
  for (const thread of threadList || []) {
    for (const m of thread.last3 || []) {
      if (seenOnes.has(m.id)) continue;
      seenOnes.add(m.id);
      out.push({ m, fil: thread, le: moment(m.created_at) });
    }
  }
  return out.sort((a, b) => b.le - a.le).slice(0, Math.max(0, n)).map(({ m, fil: thread }) => ({ m, fil: thread }));
}

const STOP_WORDS = new Set(['de', 'du', 'des', 'la', 'le', 'les', 'l', 'd', 'et', 'à', 'au', 'aux']);

export function initials(name: string): string {
  return baseInitials(name, { stopWords: STOP_WORDS });
}

export function shortAge(s: number|null|undefined): string {
  if (s === null || s === undefined || !Number.isFinite(s)) return '';
  if (s < 60) return '< 1 min';
  if (s < 3600) return `${Math.round(s / 60)} min`;
  if (s < 86400) return `${Math.round(s / 3600)} h`;
  return tp('net.age_days', { n: Math.round(s / 86400) });
}

const rounded: (x: number) => number = (x) => Math.round(x * 10) / 10;

// Shared row scale max; base at height - 1 keeps flat zero lines inside the SVG.
export function pulsePath(series: number[]|null|undefined, max: number, width: number, height: number): string {
  const s = series || [];
  if (!s.length) return '';
  const pts = s.length === 1 ? [s[0], s[0]] : s;
  const base = height - 1;
  return pts.map((v, i) => {
    const x = rounded((i * width) / (pts.length - 1));
    const y = rounded(max > 0 ? base * (1 - Math.min(1, (v || 0) / max)) : base);
    return `${i ? 'L' : 'M'}${x} ${y}`;
  }).join(' ');
}

// Start, 1/3, and 2/3 slices; the right edge is labeled "now".
export function axisMarkers(buckets: number): number[] {
  if (buckets < 1) return [];
  if (buckets < 3) return [0];
  return [0, Math.round(buckets / 3), Math.round((2 * buckets) / 3)];
}
