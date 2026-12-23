/*
 * Odea v2 — the user's interface, sse.js:
 * browser singleton wiring optional /api/v3/ui/events SSE into the unified
 * polling registry (`poll.js`) and the `odea:change` signal (`core.js`).
 */

import { signal } from './core.js';
import { setSseConnected } from './poll.js';
import { createSseClient, DEFAULT_SSE_URL } from './sse-pure.js';

const client = createSseClient({
  url: DEFAULT_SSE_URL,
  createEventSource: (/** @type {string} */ url) => (typeof EventSource === 'function' ? new EventSource(url) : null),
  setSseConnected,
  // Marked as coming from the stream: a view may rate-limit these, never the user's own actions.
  dispatchChange: (/** @type {import('./sse-pure.js').SseScope} */ scope) => signal({ ...scope, stream: true }),
  // A heartbeat's values: the views that hold them apply them without reading.
  dispatchValues: (/** @type {import('./session-values-pure.js').PushedSession[]} */ sessions) => window.dispatchEvent(
    new CustomEvent('odea:values', { detail: sessions })),
});

export const startSse = client.start;
export const stopSse = client.stop;
