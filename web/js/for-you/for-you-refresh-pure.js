// @ts-check

import { REREAD_MIN_GAP_MS, rereadDecision } from '../core/change-pure.ts';

/**
 * @typedef {import('../core/change-pure.ts').ChangeScope} ChangeScope
 * @typedef {boolean | 'geste' | null | undefined} Navigation
 */

/**
 * @typedef {object} CoalescerDeps
 * @property {(navigation: Navigation, options: unknown, ready: unknown) => Promise<void>} run
 * @property {() => boolean} [hidden]
 * @property {() => number} [now]
 * @property {(fn: () => void, ms: number) => unknown} [setTimer]
 * @property {(id: unknown) => void} [clearTimer]
 * @property {number} [minGapMs]
 */

/**
 * Single-flight coalescer for For You refreshes across polling, navigation, actions, and SSE.
 * @param {CoalescerDeps} deps
 */
export function createForYouRefreshCoalescer({
  run,
  hidden = () => false,
  now = () => Date.now(),
  setTimer = (fn, ms) => setTimeout(fn, ms),
  clearTimer = (id) => clearTimeout(/** @type {any} */ (id)),
  minGapMs = REREAD_MIN_GAP_MS,
}) {
  /** @type {{ inFlight: Promise<void> | null, lastStartedAt: number | null, pendingTrailing: { navigation: Navigation, options: unknown } | null, trailingPromise: Promise<void> | null, resolveTrailing: (() => void) | null, streamTimer: unknown }} */
  const s = {
    inFlight: null,
    lastStartedAt: null,
    pendingTrailing: null,
    trailingPromise: null,
    resolveTrailing: null,
    streamTimer: null,
  };

  function clearStreamTimer() {
    if (s.streamTimer === null) return;
    clearTimer(s.streamTimer);
    s.streamTimer = null;
  }

  /**
   * @param {Navigation} navigation
   * @param {unknown} options
   * @param {unknown} ready
   * @returns {Promise<void>}
   */
  function startFetch(navigation, options, ready) {
    s.lastStartedAt = now();
    const p = Promise.resolve(run(navigation, options, ready)).finally(() => {
      if (s.inFlight !== p) return;
      s.inFlight = null;
      const next = s.pendingTrailing;
      const done = s.resolveTrailing;
      s.pendingTrailing = null;
      s.trailingPromise = null;
      s.resolveTrailing = null;
      if (!next) return;
      if (hidden()) { if (done) done(); return; }
      const nextRun = startFetch(next.navigation, next.options, undefined);
      if (done) nextRun.then(done, done);
    });
    s.inFlight = p;
    return p;
  }

  /**
   * @param {Navigation} [navigation]
   * @param {unknown} [options]
   * @param {unknown} [ready]
   * @returns {Promise<void>}
   */
  function request(navigation, options, ready) {
    if (hidden()) return Promise.resolve();
    if (s.inFlight) {
      if (navigation !== 'geste') return s.trailingPromise || s.inFlight;
      s.pendingTrailing = {
        navigation: 'geste',
        options: options !== undefined ? options : s.pendingTrailing?.options,
      };
      if (!s.trailingPromise) {
        s.trailingPromise = new Promise((resolve) => { s.resolveTrailing = resolve; });
      }
      return s.trailingPromise;
    }
    clearStreamTimer();
    return startFetch(navigation, options, ready);
  }

  /**
   * @param {ChangeScope | null | undefined} scope
   * @returns {Promise<void> | undefined}
   */
  function requestFromChange(scope) {
    if (hidden()) return undefined;
    if (!(scope && scope.stream)) return request('geste');
    const d = rereadDecision({ last: s.lastStartedAt, now: now(), inFlight: s.inFlight !== null, minGapMs });
    if (d.run) return request('geste');
    if (s.streamTimer !== null) return undefined;
    s.streamTimer = setTimer(() => { s.streamTimer = null; requestFromChange(scope); }, d.delayMs);
    return undefined;
  }

  function reset() {
    clearStreamTimer();
    s.inFlight = null;
    s.lastStartedAt = null;
    s.pendingTrailing = null;
    const done = s.resolveTrailing;
    s.trailingPromise = null;
    s.resolveTrailing = null;
    if (done) done();
  }

  return {
    request,
    requestFromChange,
    reset,
    state: () => ({
      inFlight: s.inFlight !== null,
      hasTrailing: s.pendingTrailing !== null,
      hasStreamTimer: s.streamTimer !== null,
      lastStartedAt: s.lastStartedAt,
    }),
  };
}
