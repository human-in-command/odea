// @ts-check

// Decision machine for the Circuit plan search: the main thread never searches
// while the worker holds a search for the current session set, and falls back
// to the local search when the worker is absent, failed or too slow.

export type PlanStatus = 'ready' | 'defer' | 'sync';

export interface PlanDecision {
  status: PlanStatus;
  /** a search must be started (or restarted) for this key */
  ask: boolean;
  /** the in-flight search is abandoned (timeout) */
  drop: boolean;
}

export interface PlanSearchState {
  key: string | null;
  at: number;
}

export function planDecision(
  key: string,
  cached: boolean,
  workerUp: boolean,
  asked: PlanSearchState,
  now: number,
  limit: number,
): PlanDecision {
  if (cached) return { status: 'ready', ask: false, drop: false };
  if (!workerUp) return { status: 'sync', ask: false, drop: false };
  if (asked.key !== key) return { status: 'defer', ask: true, drop: false };
  if (now - asked.at > limit) return { status: 'sync', ask: false, drop: true };
  return { status: 'defer', ask: false, drop: false };
}

// Only the answer to the latest ask applies; a stale one is discarded.
export const answerApplies = (answerKey: string, asked: PlanSearchState): boolean =>
  asked.key !== null && answerKey === asked.key;
