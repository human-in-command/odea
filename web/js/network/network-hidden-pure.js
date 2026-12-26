// @ts-check

/**
 * @typedef {object} NetworkHiddenState
 * @property {boolean} pending a load was deferred while in the background
 * @property {number|null} lastFetchAt start of the last load that actually fetched
 */

/** @returns {NetworkHiddenState} */
export function createNetworkHiddenState() {
  return { pending: false, lastFetchAt: null };
}

/** @param {boolean} docHidden @param {boolean} appHidden @returns {boolean} */
export function networkIsBackground(docHidden, appHidden) {
  return Boolean(docHidden || appHidden);
}

/**
 * @param {NetworkHiddenState} state @param {boolean} isBackground @param {number} nowMs
 * @returns {'load'|'defer'}
 */
export function planNetworkLoad(state, isBackground, nowMs) {
  if (isBackground) {
    state.pending = true;
    return 'defer';
  }
  state.pending = false;
  state.lastFetchAt = nowMs;
  return 'load';
}

/**
 * @param {NetworkHiddenState} state
 * @param {{isBackground: boolean, networkActive: boolean, visibleAtMs: number}} input
 * @returns {boolean}
 */
export function takeNetworkCatchUp(state, { isBackground, networkActive, visibleAtMs }) {
  if (isBackground) return false;
  const alreadyStarted = state.lastFetchAt !== null && state.lastFetchAt >= visibleAtMs;
  const fire = state.pending && networkActive && !alreadyStarted;
  state.pending = false;
  return fire;
}
