import { recordNetworkTelemetry } from '../core/telemetry.ts';
import { createNetworkOpenTracker } from './network-open-telemetry-pure.ts';
import type { NetworkOpenStep } from './network-open-telemetry-pure.ts';

const tracker = createNetworkOpenTracker({
  setTimeout: (fn, ms) => setTimeout(fn, ms),
  clearTimeout: (id) => {
    if (typeof id === 'number') clearTimeout(id);
  },
  nowMs: () => (typeof performance !== 'undefined' && performance.now ? performance.now() : Date.now()),
  onEvent: (ev) => {
    recordNetworkTelemetry({
      kind: ev.kind,
      step: ev.step,
      durationMs: ev.durationMs,
      detail: ev.details,
    });
  },
});

document.addEventListener('visibilitychange', () => {
  tracker.setHidden(document.hidden);
});

export function beginNetworkOpen() {
  tracker.open({ hidden: document.hidden });
}

export function markNetworkOpenStep(step: NetworkOpenStep) {
  return tracker.stepTo(step);
}

export function leaveNetworkOpen() {
  tracker.leave();
}

export function reportWebglContext(kind: 'webgl_context_lost' | 'webgl_context_restored') {
  recordNetworkTelemetry({ kind, detail: kind });
}
