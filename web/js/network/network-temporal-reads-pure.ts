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
    human: m.author_human, readers: m.reader_codes || [],
    ...(m.author_session_id ? { authorNumber: m.author_session_id } : {}),
    ...(m.reader_session_ids ? { readerNumbers: m.reader_session_ids } : {}) })).filter((m) => Number.isFinite(m.atMs));
}

type Told = { session_id?: number; code: string; handoff_session_ids?: number[]; handoff_codes?: string[] | null };

export function sessionsMerged<S extends Told>(current: S[], older: S[]): S[] {
  const numbers = new Set(current.flatMap((s) => [s.session_id, ...(s.handoff_session_ids || [])]).filter(Boolean));
  const codes = new Set(current.flatMap((s) => [...(s.session_id ? [] : [s.code]), ...(s.handoff_session_ids ? [] : s.handoff_codes || [])]));
  return [...current, ...older.filter((s) => !numbers.has(s.session_id) && !codes.has(s.code))];
}
