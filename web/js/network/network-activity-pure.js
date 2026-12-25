// @ts-check

import { tp } from '../i18n/i18n-pure.js';
import { initials as baseInitials } from '../core/formats-pure.js';
import { moment } from './network-strip-pure.js';

/** @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewThread} UiThread */
/** @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewLast3} UiLast3 */
/**
 * @typedef {{ code?: string, handle?: string, series?: number[] | null, recent?: number, messages?: number }} Stroke
 */

/**
 * @param {UiThread[]|null|undefined} threadList
 * @param {number} buckets
 * @param {{ code?: string, handle?: string }} who
 * @returns {number[]|null}
 */
export function actorSeries(threadList, buckets, who) {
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

/**
 * @param {UiThread} t
 * @param {{ code?: string, handle?: string }} who
 * @returns {Stroke[]}
 */
function strokesOf(t, who) {
  if (who.code) return (t.sessions || []).filter((p) => p.code === who.code);
  return (t.humans || []).filter((p) => p.handle === who.handle);
}

/**
 * @param {UiThread[]|null|undefined} threadList
 * @param {{ code?: string, handle?: string }} who
 * @returns {UiThread|null}
 */
export function mainThread(threadList, who) {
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

/**
 * @param {ArrayLike<unknown>|null|undefined} series
 * @returns {number}
 */
export function lastSlice(series) {
  const slices = series || [];
  for (let i = slices.length - 1; i >= 0; i--) if (slices[i]) return i;
  return -1;
}

/**
 * @param {{ recents?: number, occupe?: boolean, derniere?: number|null, messages?: number }} a
 * @param {{ recents?: number, occupe?: boolean, derniere?: number|null, messages?: number }} b
 * @returns {number}
 */
export function actorOrder(a, b) {
  return (b.recents || 0) - (a.recents || 0)
    || (b.occupe ? 1 : 0) - (a.occupe ? 1 : 0)
    || (b.derniere ?? -1) - (a.derniere ?? -1)
    || (b.messages || 0) - (a.messages || 0);
}

/**
 * @param {UiThread[]|null|undefined} threadList
 * @param {(t: UiThread) => number} heatOf
 * @returns {UiThread[]}
 */
export function classifyThreads(threadList, heatOf) {
  return (threadList || []).map((t) => ({ t, c: heatOf(t) || 0 }))
    .sort((x, y) => (y.c - x.c) || ((y.t.recent || 0) - (x.t.recent || 0))
      || ((y.t.messages || 0) - (x.t.messages || 0)))
    .map((x) => x.t);
}

// Maps heat [0..1] to the 5-step --scene-chaleur-0..4 ramp.
/**
 * @param {number} T
 * @returns {number}
 */
export function heatLevel(T) {
  if (!Number.isFinite(T)) return 0;
  return Math.round(Math.max(0, Math.min(1, T)) * 4);
}

/**
 * @param {UiThread[]|null|undefined} threadList
 * @param {number} n
 * @returns {Array<{ m: UiLast3, fil: UiThread }>}
 */
export function live(threadList, n) {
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

/**
 * @param {string} name
 * @returns {string}
 */
export function initials(name) {
  return baseInitials(name, { stopWords: STOP_WORDS });
}

/**
 * @param {number|null|undefined} s
 * @returns {string}
 */
export function shortAge(s) {
  if (s === null || s === undefined || !Number.isFinite(s)) return '';
  if (s < 60) return '< 1 min';
  if (s < 3600) return `${Math.round(s / 60)} min`;
  if (s < 86400) return `${Math.round(s / 3600)} h`;
  return tp('net.age_days', { n: Math.round(s / 86400) });
}

/** @type {(x: number) => number} */
const rounded = (x) => Math.round(x * 10) / 10;

// Shared row scale max; base at height - 1 keeps flat zero lines inside the SVG.
/**
 * @param {number[]|null|undefined} series
 * @param {number} max
 * @param {number} width
 * @param {number} height
 * @returns {string}
 */
export function pulsePath(series, max, width, height) {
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
/**
 * @param {number} buckets
 * @returns {number[]}
 */
export function axisMarkers(buckets) {
  if (buckets < 1) return [];
  if (buckets < 3) return [0];
  return [0, Math.round(buckets / 3), Math.round((2 * buckets) / 3)];
}
