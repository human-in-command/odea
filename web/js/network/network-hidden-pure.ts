
export interface NetworkHiddenState {
  pending: boolean;
  lastFetchAt: number | null;
}

export function createNetworkHiddenState(): NetworkHiddenState {
  return { pending: false, lastFetchAt: null };
}

export function networkIsBackground(docHidden: boolean, appHidden: boolean): boolean {
  return Boolean(docHidden || appHidden);
}

export function planNetworkLoad(state: NetworkHiddenState, isBackground: boolean, nowMs: number): 'load'|'defer' {
  if (isBackground) {
    state.pending = true;
    return 'defer';
  }
  state.pending = false;
  state.lastFetchAt = nowMs;
  return 'load';
}

export function takeNetworkCatchUp(state: NetworkHiddenState, { isBackground, networkActive, visibleAtMs }: {isBackground: boolean, networkActive: boolean, visibleAtMs: number}): boolean {
  if (isBackground) return false;
  const alreadyStarted = state.lastFetchAt !== null && state.lastFetchAt >= visibleAtMs;
  const fire = state.pending && networkActive && !alreadyStarted;
  state.pending = false;
  return fire;
}

export const RETURN_VEIL_STATES = (['idle', 'armed', 'veiled'] as const);
export const RETURN_VEIL_TIMEOUT_MS = 2500;

export type ReturnVeilState = (typeof RETURN_VEIL_STATES)[number];
export type ReturnVeilEvent = 'leave'|'return'|'updated'|'no_refresh'|'failed'|'blocked'|'timeout';
export interface ReturnVeilGuard {
  hasScene: boolean;
  blocked: boolean;
}

export function nextReturnVeilState(
  state: ReturnVeilState,
  event: ReturnVeilEvent,
  guard: ReturnVeilGuard = { hasScene: true, blocked: false },
): ReturnVeilState {
  if (event === 'leave') {
    return guard.hasScene && !guard.blocked ? 'armed' : 'idle';
  }
  if (event === 'return') {
    if (!guard.hasScene || guard.blocked) return 'idle';
    return state === 'idle' ? 'idle' : 'veiled';
  }
  if (event === 'blocked' || event === 'updated') {
    return 'idle';
  }
  return state === 'veiled' ? 'idle' : state;
}

export function createReturnVeil({ setTimeout, clearTimeout, onChange }: {
  setTimeout: (fn: () => void, ms: number) => unknown;
  clearTimeout: (id: unknown) => void;
  onChange: (state: ReturnVeilState) => void;
}) {
  let state: ReturnVeilState = 'idle';
  let timer: unknown = null;

  const disarm = () => {
    if (timer !== null) {
      clearTimeout(timer);
      timer = null;
    }
  };

  function send(event: ReturnVeilEvent, guard?: ReturnVeilGuard): ReturnVeilState {
    const next = nextReturnVeilState(state, event, guard);
    if (next === state) return state;
    state = next;
    disarm();
    if (state === 'veiled') {
      timer = setTimeout(() => send('timeout'), RETURN_VEIL_TIMEOUT_MS);
    }
    onChange(state);
    return state;
  }

  return { send, state: () => state };
}
