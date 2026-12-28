export const NETWORK_OPEN_STALL_MS = 5000;

export const NETWORK_OPEN_STEPS = ([
  'opened',
  'data_received',
  'library_ready',
  'scene_created',
  'first_image',
  'first_tracks',
] as const);

export type NetworkOpenStep = (typeof NETWORK_OPEN_STEPS)[number];
export type NetworkOpenEventKind = 'network_open' | 'network_open_stalled';
export type NetworkOpenEvent = { kind: NetworkOpenEventKind, step: NetworkOpenStep, durationMs: number, details: string };

const STEP_RANK: Readonly<Record<NetworkOpenStep, number>> = {
  opened: 0,
  data_received: 1,
  library_ready: 2,
  scene_created: 3,
  first_image: 4,
  first_tracks: 5,
};

function isNetworkOpenStep(value: string): value is NetworkOpenStep {
  return Object.prototype.hasOwnProperty.call(STEP_RANK, value);
}

function formatOpenDetails(stepTimings: Partial<Record<NetworkOpenStep, number>>, fallbackStep: NetworkOpenStep): string {
    const parts: string[] = [];
  for (const s of NETWORK_OPEN_STEPS) {
    const ms = stepTimings[s];
    if (ms !== undefined) parts.push(`${s}=${ms}ms`);
  }
  return parts.length ? parts.join(' ') : fallbackStep;
}

function elapsedSinceVisible(visibleSinceMs: number | null, now: number, fallback: number): number {
  return visibleSinceMs !== null ? Math.max(0, Math.round((now - visibleSinceMs) * 10) / 10) : fallback;
}

export function createNetworkOpenTracker({ setTimeout, clearTimeout, nowMs, onEvent }: { setTimeout: (fn: () => void, ms: number) => unknown, clearTimeout: (id: unknown) => void, nowMs: () => number, onEvent?: (ev: NetworkOpenEvent) => void, }) {
  let active = false;
  let completed = false;
    let step: NetworkOpenStep = 'opened';
  let hidden = false;
    let visibleSinceMs: number | null = null;
    let timer: unknown = null;
    let stepTimings: Partial<Record<NetworkOpenStep, number>> = {};

  function disarm() {
    if (timer !== null) {
      clearTimeout(timer);
      timer = null;
    }
  }

    function emit(ev: NetworkOpenEvent) {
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

    function open({ hidden: isHidden = false }: { hidden?: boolean } = {}) {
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

    function stepTo(nextStep: NetworkOpenStep): NetworkOpenEvent | null {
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

    function setHidden(isHidden: boolean) {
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
