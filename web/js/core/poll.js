
import { inResumption } from './core.js';
import { createPollRegistry } from './poll-pure.js';

const registry = createPollRegistry({
  setInterval: (fn, ms) => setInterval(fn, ms),
  clearInterval: (id) => clearInterval(/** @type {number} */ (id)),
  isHidden: () => typeof document !== 'undefined' && !!document.hidden,
  isResuming: () => inResumption(),
});

export const registerPoll = registry.register;
export const unregisterPoll = registry.unregister;
export const setSseConnected = registry.setSseConnected;
export const isSseConnected = registry.isSseConnected;
