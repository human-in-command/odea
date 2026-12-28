import { tn, tp } from '../i18n/i18n-pure.ts';

import type { SessionActivityHistoryResponseJSON as HistoryReply } from '../../../tests/front/types/api.generated.js';

export const TOKENS_CURVE = { minutes: 60, pas: 5 };

export function tokenSeries(hist: HistoryReply | null | undefined, n: number = TOKENS_CURVE.minutes / TOKENS_CURVE.pas): Map<number, number[]> {
    const out: Map<number, number[]> = new Map();
  if (!hist || !Array.isArray(hist.sessions)) return out;
  const t0 = Date.parse(hist.start), stepMs = (hist.step_min || TOKENS_CURVE.pas) * 60000;
  for (const s of hist.sessions) {
        const seriesEntry: number[] = new Array(n).fill(0);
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

export function lastActivity(seriesEntry: readonly number[] | null | undefined, startMs: number, stepMin: number, nowMs: number): { total: number, ageMin: number } | null {
  if (!Array.isArray(seriesEntry) || !Number.isFinite(startMs)) return null;
  let latest = -1, total = 0;
  seriesEntry.forEach((v, i) => { if (v > 0) { latest = i; total += v; } });
  if (latest < 0) return null;
  const end = startMs + (latest + 1) * stepMin * 60000;
  return { total, ageMin: Math.max(0, Math.round((nowMs - end) / 60000)) };
}

export function sessionFactsText(s: { messages?: number, recent?: number, threads?: readonly unknown[] | null, state?: string }, period: string, recentMin: number, drawnThreads: number | null = null): string {
  const nf = drawnThreads != null ? drawnThreads : (s.threads || []).length;
  return tp('net.msgs_on_period', { msgs: tn('net.n_msgs', s.messages || 0), periode: period })
    + (s.recent ? ` (${tp('net.n_in_min', { n: s.recent, min: recentMin })})` : '')
    + ` · ${tn('net.n_threads', nf)}`
    + (s.state === 'ended' ? '' : tp('net.dblclick_thread'));
}

export function curvePath(seriesEntry: readonly number[] | null | undefined, l: number, h: number): { line: string, area: string, end: [number, number] } | null {
  if (!seriesEntry || seriesEntry.length < 2) return null;
  const max = Math.max(...seriesEntry);
  if (!(max > 0)) return null;
    const pts: [number, number][] = seriesEntry.map((v, i) => [+(i * l / (seriesEntry.length - 1)).toFixed(1), +(h - 1 - (h - 2) * v / max).toFixed(1)]);
  const line = 'M' + pts.map((p) => p.join(',')).join('L');
  return { line, area: `${line}L${l},${h}L0,${h}Z`, end: pts[pts.length - 1] };
}
