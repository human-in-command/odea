import { recordNetworkTelemetry } from '../core/telemetry.ts';
import { createNetworkOpenTracker } from './network-open-telemetry-pure.js';

/** @typedef {import('./network-open-telemetry-pure.js').NetworkOpenStep} NetworkOpenStep */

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

/**
 * @param {NetworkOpenStep} step
 */
export function markNetworkOpenStep(step) {
  return tracker.stepTo(step);
}

export function leaveNetworkOpen() {
  tracker.leave();
}

/**
 * @param {'webgl_context_lost' | 'webgl_context_restored'} kind
 */
export function reportWebglContext(kind) {
  recordNetworkTelemetry({ kind, detail: kind });
}
