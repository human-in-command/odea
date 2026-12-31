import { refKey } from '../sessions/session-relays-pure.ts';

const HOUR = 60 * 60 * 1000;
const BLOCK_H = 3;
// Server caps message-history reads at 24h.
const MAX_H = 24;
const STALE_MS = 60 * 1000;

export type Calls = Map<string, number[]>;
export interface Block { to: number; calls: Calls }

export const blockOf = (at: number) => Math.floor(at / (BLOCK_H * HOUR)) * BLOCK_H * HOUR;

export function pastRead(
  held: Block | undefined,
  at: number,
  now: number,
  lifetimeMin: number,
): { start: number; until: number; hours: number } | null {
  if (held && (at <= held.to || now - held.to < STALE_MS)) return null;
  const start = blockOf(at), lead = Math.ceil(lifetimeMin / 60);
  return { start, until: Math.min(start + BLOCK_H * HOUR, now), hours: Math.min(MAX_H, BLOCK_H + lead) };
}

export function callsOf(
  context: { since: string; step_s: number; sessions: Array<{ session_id?: number; session_code: string; slots: number[] | null }> | null } | null | undefined,
): Calls {
  const calls: Calls = new Map();
  if (!context) return calls;
  const since = Date.parse(context.since), step = context.step_s * 1000;
  for (const s of context.sessions || []) {
    const times = (s.slots || []).map((slot) => since + slot * step);
    const key = refKey(s.session_id, s.session_code);
    calls.set(key, [...(calls.get(key) || []), ...times]);
  }
  return calls;
}

// Uses step start timestamp so cache never reads warmer than it was.
export function lastCall(calls: Calls, codes: Array<string | null | undefined>, at: number): number | null {
  let last = null;
  for (const code of codes) {
    for (const t of (code && calls.get(code)) || []) {
      if (t <= at && (last === null || t > last)) last = t;
    }
  }
  return last;
}

export function readStillCurrent(started: { mode: string; reach: number }, now: { mode: string; reach: number }): boolean {
  return started.mode === now.mode && started.reach === now.reach;
}
