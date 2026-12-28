import { REREAD_MIN_GAP_MS, rereadDecision } from '../core/change-pure.ts';

export type ChangeScope = import('../core/change-pure.ts').ChangeScope;
export type Navigation = boolean | 'geste' | null | undefined;

export type CoalescerDeps = {
  run: (navigation: Navigation, options: unknown, ready: unknown) => Promise<void>;
  hidden?: () => boolean;
  now?: () => number;
  setTimer?: (fn: () => void, ms: number) => unknown;
  clearTimer?: (id: unknown) => void;
  minGapMs?: number;
};

/** Single-flight coalescer for For You refreshes across polling, navigation, actions, and SSE. */
export function createForYouRefreshCoalescer({
  run,
  hidden = () => false,
  now = () => Date.now(),
  setTimer = (fn, ms) => setTimeout(fn, ms),
  clearTimer = (id) => clearTimeout((id as any)),
  minGapMs = REREAD_MIN_GAP_MS,
}: CoalescerDeps) {
  const s: { inFlight: Promise<void> | null, lastStartedAt: number | null, pendingTrailing: { navigation: Navigation, options: unknown } | null, trailingPromise: Promise<void> | null, resolveTrailing: (() => void) | null, streamTimer: unknown } = {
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

  function startFetch(navigation: Navigation, options: unknown, ready: unknown): Promise<void> {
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

  function request(navigation?: Navigation, options?: unknown, ready?: unknown): Promise<void> {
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

  function requestFromChange(scope: ChangeScope | null | undefined): Promise<void> | undefined {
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
