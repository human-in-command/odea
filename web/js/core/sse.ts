import { signal } from './core.ts';
import { setSseConnected } from './poll.ts';
import { createSseClient, DEFAULT_SSE_URL } from './sse-pure.ts';
import type { SseScope } from './sse-pure.ts';
import type { PushedSession } from './session-values-pure.ts';

const client = createSseClient({
  url: DEFAULT_SSE_URL,
  createEventSource: (url: string) => (typeof EventSource === 'function' ? new EventSource(url) : null),
  setSseConnected,
  // Stream-originated signals may be rate-limited by views (unlike user actions).
  dispatchChange: (scope: SseScope) => signal({ ...scope, stream: true }),
  dispatchValues: (sessions: PushedSession[]) => window.dispatchEvent(
    new CustomEvent('odea:values', { detail: sessions })),
});

export const startSse = client.start;
export const stopSse = client.stop;
