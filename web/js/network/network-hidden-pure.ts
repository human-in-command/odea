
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
