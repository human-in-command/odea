// @ts-check

import { tn, tp } from '../i18n/i18n-pure.js';

/** @typedef {import('../../../tests/front/types/api.generated.js').SessionActivityHistoryResponseJSON} HistoryReply */

export const TOKENS_CURVE = { minutes: 60, pas: 5 };

/**
 * @param {HistoryReply | null | undefined} hist
 * @param {number} [n]
 * @returns {Map<number, number[]>}
 */
export function tokenSeries(hist, n = TOKENS_CURVE.minutes / TOKENS_CURVE.pas) {
  /** @type {Map<number, number[]>} */
  const out = new Map();
  if (!hist || !Array.isArray(hist.sessions)) return out;
  const t0 = Date.parse(hist.start), stepMs = (hist.step_min || TOKENS_CURVE.pas) * 60000;
  for (const s of hist.sessions) {
    /** @type {number[]} */
    const seriesEntry = new Array(n).fill(0);
    for (const t of s.slices || []) {
      const i = Math.floor((Date.parse(t.start) - t0) / stepMs);
      if (i >= 0 && i < n && Number.isFinite(t.output)) seriesEntry[i] += t.output;
    }
    out.set(s.id, seriesEntry);
  }
  return out;
}

// Queried only when a session produced nothing over the last hour.
export const DAY_CURVE = { minutes: 1440, pas: 30 };

/**
 * @param {readonly number[] | null | undefined} seriesEntry
 * @param {number} startMs
 * @param {number} stepMin
 * @param {number} nowMs
 * @returns {{ total: number, ageMin: number } | null}
 */
export function lastActivity(seriesEntry, startMs, stepMin, nowMs) {
  if (!Array.isArray(seriesEntry) || !Number.isFinite(startMs)) return null;
  let latest = -1, total = 0;
  seriesEntry.forEach((v, i) => { if (v > 0) { latest = i; total += v; } });
  if (latest < 0) return null;
  const end = startMs + (latest + 1) * stepMin * 60000;
  return { total, ageMin: Math.max(0, Math.round((nowMs - end) / 60000)) };
}

/**
 * @param {{ messages?: number, recent?: number, threads?: readonly unknown[] | null, state?: string }} s
 * @param {string} period
 * @param {number} recentMin
 * @param {number | null} [drawnThreads]
 * @returns {string}
 */
export function sessionFactsText(s, period, recentMin, drawnThreads = null) {
  const nf = drawnThreads != null ? drawnThreads : (s.threads || []).length;
  return tp('net.msgs_on_period', { msgs: tn('net.n_msgs', s.messages || 0), periode: period })
    + (s.recent ? ` (${tp('net.n_in_min', { n: s.recent, min: recentMin })})` : '')
    + ` · ${tn('net.n_threads', nf)}`
    + (s.state === 'ended' ? '' : tp('net.dblclick_thread'));
}

/**
 * @param {readonly number[] | null | undefined} seriesEntry
 * @param {number} l
 * @param {number} h
 * @returns {{ line: string, area: string, end: [number, number] } | null}
 */
export function curvePath(seriesEntry, l, h) {
  if (!seriesEntry || seriesEntry.length < 2) return null;
  const max = Math.max(...seriesEntry);
  if (!(max > 0)) return null;
  /** @type {[number, number][]} */
  const pts = seriesEntry.map((v, i) => [+(i * l / (seriesEntry.length - 1)).toFixed(1), +(h - 1 - (h - 2) * v / max).toFixed(1)]);
  const line = 'M' + pts.map((p) => p.join(',')).join('L');
  return { line, area: `${line}L${l},${h}L0,${h}Z`, end: pts[pts.length - 1] };
}
