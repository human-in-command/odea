import { inResumption } from './core.ts';
import { createPollRegistry } from './poll-pure.ts';

const registry = createPollRegistry({
  setInterval: (fn, ms) => setInterval(fn, ms),
  clearInterval: (id) => clearInterval(id as number),
  isHidden: () => typeof document !== 'undefined' && !!document.hidden,
  isResuming: () => inResumption(),
});

export const registerPoll = registry.register;
export const unregisterPoll = registry.unregister;
export const setSseConnected = registry.setSseConnected;
export const isSseConnected = registry.isSseConnected;
