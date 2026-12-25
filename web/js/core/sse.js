
import { signal } from './core.js';
import { setSseConnected } from './poll.js';
import { createSseClient, DEFAULT_SSE_URL } from './sse-pure.js';

const client = createSseClient({
  url: DEFAULT_SSE_URL,
  createEventSource: (/** @type {string} */ url) => (typeof EventSource === 'function' ? new EventSource(url) : null),
  setSseConnected,
  // Stream-originated signals may be rate-limited by views (unlike user actions).
  dispatchChange: (/** @type {import('./sse-pure.js').SseScope} */ scope) => signal({ ...scope, stream: true }),
  dispatchValues: (/** @type {import('./session-values-pure.js').PushedSession[]} */ sessions) => window.dispatchEvent(
    new CustomEvent('odea:values', { detail: sessions })),
});

export const startSse = client.start;
export const stopSse = client.stop;
