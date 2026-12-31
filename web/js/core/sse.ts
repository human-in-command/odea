import { signal } from './core.ts';
import { setSseConnected } from './poll.ts';
import { DEFAULT_SSE_URL } from './sse-pure.ts';
import type { SseScope } from './sse-pure.ts';
import type { PushedSession } from './session-values-pure.ts';
import { accountKeyOfUser, createSharedSseClient } from './sse-shared-pure.ts';
import type { SseAccountUser, SseBroadcastChannelLike, SseLockManagerLike } from './sse-shared-pure.ts';
import { shownLive } from './names-hidden.ts';
import { appEl, showLock } from '../shell/state.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { COLOR_EVENT } from '../projects/project-catalog.ts';

function createTabId(): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID();
  }
  return `tab-${Date.now()}-${Math.random().toString(36).slice(2, 10)}`;
}

const client = createSharedSseClient({
  tabId: createTabId(),
  url: DEFAULT_SSE_URL,
  createEventSource: (url: string) => (typeof EventSource === 'function' ? new EventSource(url) : null),
  createBroadcastChannel: typeof BroadcastChannel === 'function'
    ? (name: string) => new BroadcastChannel(name) as unknown as SseBroadcastChannelLike
    : undefined,
  locks: typeof navigator !== 'undefined' && navigator.locks && typeof navigator.locks.request === 'function'
    ? (navigator.locks as unknown as SseLockManagerLike)
    : null,
  createAbortHandle: typeof AbortController === 'function'
    ? () => {
      const controller = new AbortController();
      return { signal: controller.signal, abort: () => controller.abort() };
    }
    : undefined,
  setSseConnected,
  // Stream-originated signals may be rate-limited by views (unlike user actions).
  dispatchChange: (scope: SseScope) => {
    const painted = scope.projectColor && shownLive(scope.projectColor);
    if (painted) window.dispatchEvent(new CustomEvent(COLOR_EVENT, { detail: { ...painted, color: null } }));
    signal({ ...scope, stream: true });
  },
  dispatchValues: (sessions: PushedSession[]) => {
    const detail = shownLive(sessions);
    if (detail) window.dispatchEvent(new CustomEvent('odea:values', { detail }));
  },
  onRemoteSignOut: () => {
    if (appEl && !appEl.hidden) showLock(tp('core.session_ended_lock'));
  },
});

if (typeof window !== 'undefined' && typeof window.addEventListener === 'function') {
  window.addEventListener('pagehide', () => client.stop());
  window.addEventListener('pageshow', (ev) => {
    if ((ev as PageTransitionEvent).persisted && appEl && !appEl.hidden) client.start();
  });
}

export const startSse = client.start;
export const stopSse = client.stop;
export const signOutSse = client.signOut;
export const setSseAccount = (user: SseAccountUser | null | undefined): void => {
  client.setAccount(accountKeyOfUser(user));
};
