import type { Span } from './network-temporal-history-pure.ts';
import type { Message } from './network-temporal-pure.ts';
import { axisOf } from './network-temporal-pure.ts';

const HOUR_MS = 3600000;
const READ_HOURS = 24;
export const FRESH_MS = 60000;
export const WEEK_FRESH_MS = 300000;
const ACTIVITY_REACH_MIN = 7 * 24 * 60;


function hoursFor(ms: number): number {
  return Math.min(READ_HOURS, Math.max(1, Math.ceil(ms / HOUR_MS)));
}

export function nextSlice(held: Span | null, freshAtMs: number, fromMs: number, nowMs: number): { until: number | null, hours: number } | null {
  if (!held) return { until: null, hours: hoursFor(nowMs - fromMs) };
  if (nowMs - freshAtMs >= FRESH_MS) return { until: null, hours: hoursFor(nowMs - held.to) };
  if (held.from > fromMs) return { until: held.from, hours: hoursFor(held.from - fromMs) };
  return null;
}

export function activityAsked(hours: number, nowMs: number): { since: number, step: number } {
  const { startMs, stepMs } = axisOf(hours, nowMs);
  return { since: Math.min(ACTIVITY_REACH_MIN, Math.ceil((nowMs - startMs) / 60000)), step: stepMs / 60000 };
}

export function messagesRead(list: import('../../../tests/front/types/api.generated.js').UiHistoryMessage[] | null | undefined): Message[] {
  return (list || []).map((m) => ({ id: m.id, atMs: Date.parse(m.at), thread: m.thread_id, author: m.author_code,
    human: m.author_human, readers: m.reader_codes || [] })).filter((m) => Number.isFinite(m.atMs));
}

export function sessionsMerged<S extends { code: string; handoff_codes?: string[] | null }>(current: S[], older: S[]): S[] {
  const known = new Set(current.flatMap((s) => [s.code, ...(s.handoff_codes || [])]));
  return [...current, ...older.filter((s) => !known.has(s.code))];
}
