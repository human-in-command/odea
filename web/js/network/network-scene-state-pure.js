// @ts-check

/**
 * @typedef {object} RebuildState
 * @property {unknown} sig
 * @property {unknown} nodesSig
 * @property {boolean} pendingPeriod
 */

/**
 * @returns {RebuildState}
 */
export function rebuildState() {
  return { sig: undefined, nodesSig: undefined, pendingPeriod: false };
}

/**
 * Defer rebuild mid-drag without consuming nodesSig/periodChanged so the next rebuild reframes.
 * @param {RebuildState} state
 * @param {{ signature: unknown, nodesSig: unknown, glissement: boolean, framed: boolean, periodChanged: boolean }} input
 */
export function decide(state, { signature: fingerprint, nodesSig, glissement: swipe, framed, periodChanged }) {
  const period = !!(state.pendingPeriod || periodChanged);
  if (fingerprint !== state.sig && !swipe) {
    return {
      state: { sig: fingerprint, nodesSig, pendingPeriod: false },
      reconstruire: true,
      recadrer: !!framed && (period || nodesSig !== state.nodesSig),
      period: period,
    };
  }
  return {
    state: { sig: state.sig, nodesSig: state.nodesSig,
            pendingPeriod: swipe && fingerprint !== state.sig ? period : false },
    reconstruire: false,
    recadrer: false,
    period: false,
  };
}

/**
 * Guard timer fires end() if pointerup/cancel/blur is missed during a drag.
 * @param {{ garde: number, minuterie: { clearTimeout: (t: number | null) => void, setTimeout: (fn: () => void, ms: number) => number }, surFin?: () => void }} options
 */
export function createSwipe({ garde: guard, minuterie: timer, surFin: onEnd }) {
  let isActive = false;
  /** @type {number|null} */
  let t = null;
  const end = () => {
    if (!isActive) return;
    isActive = false;
    timer.clearTimeout(t);
    t = null;
    if (onEnd) onEnd();
  };
  return {
    active: () => isActive,
    debut() {
      isActive = true;
      timer.clearTimeout(t);
      t = timer.setTimeout(end, guard);
    },
    fin: end,
  };
}

/**
 * Self-suspending rAF loop that idles at 0 Hz off-screen or when tab is hidden.
 * @param {{ planifier: (fn: (t: number) => void) => number, cancel?: (id: number) => void, horlogeMs: () => number, doitTourner: () => boolean, pas: (t: number, dt: number) => void }} options
 */
export function createSceneLoop({ planifier: schedule, cancel, horlogeMs: clockMs, doitTourner: mustRun, pas }) {
  let id = 0;
  let lastT = 0;
  /** @param {number} t */
  function tick(t) {
    id = 0;
    if (!mustRun()) return;
    const dt = Math.min(100, Math.max(0, t - lastT));
    lastT = t;
    pas(t, dt);
    if (mustRun() && id === 0) id = schedule(tick) || 1;
  }
  return {
    get active() { return id !== 0; },
    reveiller() {
      if (id !== 0 || !mustRun()) return false;
      lastT = clockMs();
      id = schedule(tick) || 1;
      return true;
    },
    arreter() {
      if (id === 0) return;
      if (cancel) cancel(id);
      id = 0;
    },
  };
}
