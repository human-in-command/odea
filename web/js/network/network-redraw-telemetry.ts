import { recordNetworkTelemetry } from '../core/telemetry.ts';
import { current } from '../shell/state.ts';
import { rendered } from './network-renders.ts';
import {
  createNetworkRedrawTracker,
} from './network-redraw-telemetry-pure.ts';
import type {
  NetworkRedrawCause,
  NetworkRedrawStep,
  NetworkRedrawView,
} from './network-redraw-telemetry-pure.ts';

const causeStack: NetworkRedrawCause[] = [];
let pendingTabReturn = false;
let suppressCameraReframe = 0;

function nowMs(): number {
  return typeof performance !== 'undefined' && performance.now ? performance.now() : Date.now();
}

const tracker = createNetworkRedrawTracker({
  setTimeout: (fn, ms) => setTimeout(fn, ms),
  clearTimeout: (id) => {
    if (typeof id === 'number') clearTimeout(id);
  },
  nowMs,
  onEvent: (ev) => {
    if (current !== 'reseau' || (typeof document !== 'undefined' && document.hidden)) return;
    recordNetworkTelemetry({
      kind: ev.kind,
      step: ev.step,
      durationMs: ev.durationMs,
      detail: ev.detail,
    });
  },
});

if (typeof document !== 'undefined') {
  document.addEventListener('visibilitychange', () => {
    if (document.hidden) {
      pendingTabReturn = false;
      tracker.setHidden(true);
    } else if (current === 'reseau') {
      tracker.enter({ hidden: false });
    }
  });
}

export function currentNetworkRedrawView(): NetworkRedrawView {
  return rendered().partition ? 'partition' : 'circuit';
}

export function enterNetworkRedraw(): void {
  tracker.enter({ hidden: typeof document !== 'undefined' ? document.hidden : false });
}

export function leaveNetworkRedraw(): void {
  pendingTabReturn = false;
  tracker.leave();
}

export function noteNetworkTabReturn(): void {
  if (current === 'reseau' && typeof document !== 'undefined' && !document.hidden) {
    pendingTabReturn = true;
  }
}

export function consumeNetworkTabReturn(): void {
  pendingTabReturn = false;
}

export function activeRedrawCause(fallback: NetworkRedrawCause = 'live_overview'): NetworkRedrawCause {
  if (causeStack.length) return causeStack[causeStack.length - 1];
  if (pendingTabReturn) return 'tab_return';
  return fallback;
}

export function withRedrawCause<T>(cause: NetworkRedrawCause, fn: () => T): T {
  causeStack.push(cause);
  try {
    return fn();
  } finally {
    causeStack.pop();
  }
}

export function withoutCameraReframeTelemetry<T>(fn: () => T): T {
  suppressCameraReframe += 1;
  try {
    return fn();
  } finally {
    suppressCameraReframe -= 1;
  }
}

export function isCameraReframeSuppressed(): boolean {
  return suppressCameraReframe > 0;
}

export function redrawNowMs(): number {
  return nowMs();
}

export function recordNetworkRedraw({
  step,
  cause,
  view,
  moved = 0,
  placed,
  maxTravel,
  nodes = 0,
  durationMs = 0,
}: {
  step: NetworkRedrawStep;
  cause?: NetworkRedrawCause;
  view?: NetworkRedrawView;
  moved?: number;
  placed?: number;
  maxTravel?: number;
  nodes?: number;
  durationMs?: number;
}) {
  const isNetworkScreen = current === 'reseau';
  const isHidden = typeof document !== 'undefined' ? document.hidden : false;
  if (!isNetworkScreen || isHidden) {
    if (!isNetworkScreen) tracker.leave();
    else tracker.setHidden(true);
    return null;
  }
  tracker.enter({ hidden: false });
  return tracker.record({
    step,
    cause: cause ?? activeRedrawCause(),
    view: view ?? currentNetworkRedrawView(),
    moved,
    placed,
    maxTravel,
    nodes,
    durationMs,
  });
}
