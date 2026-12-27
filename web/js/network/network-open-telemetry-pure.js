// @ts-check

export const NETWORK_OPEN_STALL_MS = 5000;

export const NETWORK_OPEN_STEPS = /** @type {const} */ ([
  'opened',
  'data_received',
  'library_ready',
  'scene_created',
  'first_image',
  'first_tracks',
]);

/** @typedef {(typeof NETWORK_OPEN_STEPS)[number]} NetworkOpenStep */
/** @typedef {'network_open' | 'network_open_stalled'} NetworkOpenEventKind */
/** @typedef {{ kind: NetworkOpenEventKind, step: NetworkOpenStep, durationMs: number, details: string }} NetworkOpenEvent */

/** @type {Readonly<Record<NetworkOpenStep, number>>} */
const STEP_RANK = {
  opened: 0,
  data_received: 1,
  library_ready: 2,
  scene_created: 3,
  first_image: 4,
  first_tracks: 5,
};

/**
 * @param {string} value
 * @returns {value is NetworkOpenStep}
 */
function isNetworkOpenStep(value) {
  return Object.prototype.hasOwnProperty.call(STEP_RANK, value);
}

/**
 * @param {Partial<Record<NetworkOpenStep, number>>} stepTimings
 * @param {NetworkOpenStep} fallbackStep
 * @returns {string}
 */
function formatOpenDetails(stepTimings, fallbackStep) {
  /** @type {string[]} */
  const parts = [];
  for (const s of NETWORK_OPEN_STEPS) {
    const ms = stepTimings[s];
    if (ms !== undefined) parts.push(`${s}=${ms}ms`);
  }
  return parts.length ? parts.join(' ') : fallbackStep;
}

/**
 * @param {number | null} visibleSinceMs
 * @param {number} now
 * @param {number} fallback
 * @returns {number}
 */
function elapsedSinceVisible(visibleSinceMs, now, fallback) {
  return visibleSinceMs !== null ? Math.max(0, Math.round((now - visibleSinceMs) * 10) / 10) : fallback;
}

/**
 * @param {{
 *   setTimeout: (fn: () => void, ms: number) => unknown,
 *   clearTimeout: (id: unknown) => void,
 *   nowMs: () => number,
 *   onEvent?: (ev: NetworkOpenEvent) => void,
 * }} deps
 */
export function createNetworkOpenTracker({ setTimeout, clearTimeout, nowMs, onEvent }) {
  let active = false;
  let completed = false;
  /** @type {NetworkOpenStep} */
  let step = 'opened';
  let hidden = false;
  /** @type {number | null} */
  let visibleSinceMs = null;
  /** @type {unknown} */
  let timer = null;
  /** @type {Partial<Record<NetworkOpenStep, number>>} */
  let stepTimings = {};

  function disarm() {
    if (timer !== null) {
      clearTimeout(timer);
      timer = null;
    }
  }

  /** @param {NetworkOpenEvent} ev */
  function emit(ev) {
    if (onEvent) onEvent(ev);
    return ev;
  }

  function onStallTimeout() {
    timer = null;
    if (!active || completed || hidden) return null;
    active = false;
    completed = true;
    const elapsed = elapsedSinceVisible(visibleSinceMs, nowMs(), NETWORK_OPEN_STALL_MS);
    visibleSinceMs = null;
    return emit({
      kind: 'network_open_stalled',
      step,
      durationMs: elapsed,
      details: formatOpenDetails(stepTimings, step),
    });
  }

  function armVisibleClock() {
    disarm();
    visibleSinceMs = nowMs();
    timer = setTimeout(onStallTimeout, NETWORK_OPEN_STALL_MS);
  }

  /** @param {{ hidden?: boolean }} [opts] */
  function open({ hidden: isHidden = false } = {}) {
    if (active || completed) return;
    active = true;
    step = 'opened';
    stepTimings = {};
    hidden = !!isHidden;
    if (hidden) {
      disarm();
      visibleSinceMs = null;
    } else {
      armVisibleClock();
    }
  }

  /**
   * @param {NetworkOpenStep} nextStep
   * @returns {NetworkOpenEvent | null}
   */
  function stepTo(nextStep) {
    if (!active || completed || !isNetworkOpenStep(nextStep)) return null;
    if (STEP_RANK[nextStep] > STEP_RANK[step]) {
      step = nextStep;
    }
    if (visibleSinceMs !== null && stepTimings[nextStep] === undefined) {
      stepTimings[nextStep] = elapsedSinceVisible(visibleSinceMs, nowMs(), 0);
    }
    if (nextStep === 'first_image' || nextStep === 'first_tracks') {
      disarm();
      active = false;
      completed = true;
      const elapsed = elapsedSinceVisible(visibleSinceMs, nowMs(), 0);
      visibleSinceMs = null;
      return emit({
        kind: 'network_open',
        step,
        durationMs: elapsed,
        details: formatOpenDetails(stepTimings, step),
      });
    }
    return null;
  }

  /** @param {boolean} isHidden */
  function setHidden(isHidden) {
    const nextHidden = !!isHidden;
    if (nextHidden === hidden) return;
    hidden = nextHidden;
    if (!active || completed) return;
    if (hidden) {
      disarm();
      visibleSinceMs = null;
    } else {
      stepTimings = {};
      armVisibleClock();
    }
  }

  function leave() {
    disarm();
    active = false;
    completed = false;
    visibleSinceMs = null;
    stepTimings = {};
  }

  function state() {
    return { active, completed, step, hidden, visibleSinceMs };
  }

  return { open, stepTo, setHidden, leave, state };
}
