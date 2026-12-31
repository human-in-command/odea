export type PlanStatus = 'ready' | 'defer' | 'sync';

export interface PlanDecision {
  status: PlanStatus;
  ask: boolean;
  drop: 'restart' | 'abandon' | null;
  timedOut: boolean;
}

export interface PlanSearchState {
  key: string | null;
  at: number;
  timeouts: number;
}

// #2566: an exceeded deadline abandons that search; the next starts with a
// fresh worker (a tab waking from sleep exceeds the limit without a broken
// worker). Two in a row, or a worker error, fall back to the local search.
export const MAX_CONSECUTIVE_TIMEOUTS = 2;

export const cleared = (): PlanSearchState => ({ key: null, at: 0, timeouts: 0 });

export function nextAsked(asked: PlanSearchState, key: string, now: number, timedOut: boolean): PlanSearchState {
  return { key, at: now, timeouts: timedOut ? asked.timeouts + 1 : asked.timeouts };
}

export function planDecision(
  key: string,
  cached: boolean,
  workerUp: boolean,
  asked: PlanSearchState,
  now: number,
  limit: number,
): PlanDecision {
  if (cached) return { status: 'ready', ask: false, drop: null, timedOut: false };
  if (!workerUp) return { status: 'sync', ask: false, drop: null, timedOut: false };
  if (asked.key !== key) return { status: 'defer', ask: true, drop: 'restart', timedOut: false };
  if (now - asked.at <= limit) return { status: 'defer', ask: false, drop: null, timedOut: false };
  return asked.timeouts + 1 >= MAX_CONSECUTIVE_TIMEOUTS
    ? { status: 'sync', ask: false, drop: 'abandon', timedOut: true }
    : { status: 'defer', ask: true, drop: 'restart', timedOut: true };
}

export const answerApplies = (answerKey: string, asked: PlanSearchState): boolean =>
  asked.key !== null && answerKey === asked.key;
