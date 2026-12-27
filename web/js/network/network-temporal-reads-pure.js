// @ts-check

import { axisOf } from './network-temporal-pure.js';

const HOUR_MS = 3600000;
const READ_HOURS = 24;
export const FRESH_MS = 60000;
export const WEEK_FRESH_MS = 300000;
const ACTIVITY_REACH_MIN = 7 * 24 * 60;

/** @typedef {import('./network-temporal-history-pure.js').Span} Span */
/** @typedef {import('./network-temporal-pure.js').Message} Message */

/**
 * @param {number} ms
 * @returns {number}
 */
function hoursFor(ms) {
  return Math.min(READ_HOURS, Math.max(1, Math.ceil(ms / HOUR_MS)));
}

/**
 * @param {Span | null} held the stretch already read
 * @param {number} freshAtMs when its end was last read, on the clock of the screen: a late server must not look stale for ever
 * @param {number} fromMs the start of the period looked at
 * @param {number} nowMs
 * @returns {{ until: number | null, hours: number } | null} the next read: what is new first, then what is older
 */
export function nextSlice(held, freshAtMs, fromMs, nowMs) {
  if (!held) return { until: null, hours: hoursFor(nowMs - fromMs) };
  if (nowMs - freshAtMs >= FRESH_MS) return { until: null, hours: hoursFor(nowMs - held.to) };
  if (held.from > fromMs) return { until: held.from, hours: hoursFor(held.from - fromMs) };
  return null;
}

/**
 * @param {number} hours
 * @param {number} nowMs
 * @returns {{ since: number, step: number }} the activity asked for, in minutes: the period and its steps
 */
export function activityAsked(hours, nowMs) {
  const { startMs, stepMs } = axisOf(hours, nowMs);
  return { since: Math.min(ACTIVITY_REACH_MIN, Math.ceil((nowMs - startMs) / 60000)), step: stepMs / 60000 };
}

/**
 * @param {import('../../../tests/front/types/api.generated.js').UiHistoryMessage[] | null | undefined} list
 * @returns {Message[]}
 */
export function messagesRead(list) {
  return (list || []).map((m) => ({ id: m.id, atMs: Date.parse(m.at), thread: m.thread_id, author: m.author_code,
    human: m.author_human, readers: m.reader_codes || [] })).filter((m) => Number.isFinite(m.atMs));
}

/**
 * @template {{ code: string, handoff_codes: string[] | null }} S
 * @param {S[]} current the sessions of the screen, always the freshest
 * @param {S[]} older those of a longer period
 * @returns {S[]} both, without the older ones already told by a current lineage
 */
export function sessionsMerged(current, older) {
  const known = new Set(current.flatMap((s) => [s.code, ...(s.handoff_codes || [])]));
  return [...current, ...older.filter((s) => !known.has(s.code))];
}
