export type LiveEvents = import('../../../tests/front/types/api.generated.js').DomainLiveEvents;

export type LiveFrame = { [T in keyof LiveEvents]: { type: T; payload: LiveEvents[T] } }[keyof LiveEvents];

export type PushedSession = import('../../../tests/front/types/api.generated.js').DomainLiveSessionValue;

export interface SseScope {
  threads: boolean;
  pourtoi: boolean;
  sessions: boolean;
  network: boolean;
  thread: number | string | null;
  newMessage?: boolean;
  receiptUpdated?: boolean;
  families?: string[];
  only?: number[];
  messageIds?: number[];
  projectColor?: LiveEvents['project.color_changed'];
}

export interface SseEventSourceLike {
  addEventListener: (type: string, listener: (ev: { data?: string }) => void) => void;
  close: () => void;
  readyState?: number;
}

export interface SseClientDeps {
  url?: string;
  createEventSource?: (url: string) => SseEventSourceLike | null;
  setSseConnected?: (b: boolean) => void;
  dispatchChange?: (s: SseScope) => void;
  dispatchValues?: (v: PushedSession[]) => void;
  onRawChange?: (rawData: string) => void;
  onCatchUp?: () => void;
  onStreamClosed?: () => void;
}

export interface SseClientState {
  connected: boolean;
  disabled: boolean;
  everOpened: boolean;
  active: boolean;
}

export interface SseClient {
  start: () => boolean;
  stop: () => void;
  state: () => SseClientState;
}

export const DEFAULT_SSE_URL = '/api/v3/ui/events';

export const BROAD_SCOPE: SseScope = Object.freeze({
  threads: true,
  pourtoi: true,
  sessions: true,
  network: true,
  thread: '*',
});

const MESSAGE_EVENTS = new Set(['message_created', 'message.created', 'request_created',
  'request_status_changed', 'request.withdrawn', 'reaction_changed', 'receipt.updated',
  'thread_state_changed', 'participant_added', 'participant.joined', 'participant.left', 'participant.removed',
  'wakeup_scheduled', 'wakeup_withdrawn', 'wakeup.stopped']);

const UNSEEN_BY_FOR_YOU = new Set([
  'reaction_changed',
  'receipt.updated',
  'breadcrumb',
  'breadcrumb.created',
  'secret.entrusted',
  'secret.consumed',
  'secret.destroyed',
  'credit.resumed',
  'config.updated',
  'delivery.claimed',
  'delivery.resumed',
  'handoff.note_reminder',
  'action.requested',
  'action.created',
]);

const SESSION_EVENTS = new Set(['session.activity', 'session.presence', 'session.metrics']);

// Events that bring a new message or request to a thread: never rate-limited on the open thread (#2544).
const NEW_MESSAGE_EVENTS = new Set(['message_created', 'message.created', 'request_created']);

function eventFamilies(type: string, payload: object): string[] | null {
  if (MESSAGE_EVENTS.has(type)) return 'kind' in payload && payload.kind === 'system' ? ['message', 'deck'] : ['message'];
  if (type.startsWith('secret.')) return ['secret'];
  if (type.startsWith('permission.')) return ['permission'];
  if (type.startsWith('deck.')) return ['message', 'deck'];
  if (SESSION_EVENTS.has(type) && !('thread_id' in payload)) return ['session'];
  return null;
}

const HEARTBEAT_EVENTS = new Set(['session.activity', 'session.metrics']);

export function pushedValues(rawData: string | undefined | null): PushedSession[] | null {
  let frame;
  try {
    frame = JSON.parse(rawData || '');
  } catch {
    return null;
  }
  if (!frame || !HEARTBEAT_EVENTS.has(frame.type)) return null;
  const sessions = frame.payload && frame.payload.sessions;
  return Array.isArray(sessions) ? sessions : null;
}

export function parseChangeScope(rawData: string | undefined | null) {
  if (!rawData || typeof rawData !== 'string') {
    return { ...BROAD_SCOPE };
  }
  let parsed;
  try {
    parsed = JSON.parse(rawData);
  } catch {
    return { ...BROAD_SCOPE };
  }
  if (!parsed || typeof parsed !== 'object') {
    return { ...BROAD_SCOPE };
  }

  const frame = parsed as Partial<LiveFrame>;
  if (frame.type === 'project.color_changed' && frame.payload) return { ...BROAD_SCOPE, projectColor: frame.payload };
  const type = typeof frame.type === 'string' ? frame.type : '';
  const payload = frame.payload && typeof frame.payload === 'object' ? frame.payload : {};
  const rawId = 'thread_id' in payload ? payload.thread_id : null;
  const threadId = typeof rawId === 'number' && Number.isInteger(rawId) && rawId > 0 ? rawId : null;
  const rawMessageId = 'message_id' in payload ? payload.message_id : null;
  const messageId = typeof rawMessageId === 'number' && Number.isInteger(rawMessageId) && rawMessageId > 0 ? rawMessageId : null;
  const families = eventFamilies(type, payload);
  const withFamilies = (scope: SseScope): SseScope => {
    const seen = UNSEEN_BY_FOR_YOU.has(type) ? { ...scope, pourtoi: false } : scope;
    const withReceipt = type === 'receipt.updated' ? { ...seen, receiptUpdated: true } : seen;
    const withMessageIds = (type === 'message_created' || type === 'participant.joined') && messageId !== null
      ? { ...withReceipt, messageIds: [messageId] }
      : withReceipt;
    return families ? { ...withMessageIds, families } : withMessageIds;
  };

  // Heartbeat values are applied in-place, so skip For You and thread list/view reloads.
  if (pushedValues(rawData)) {
    return { threads: false, pourtoi: false, sessions: true, network: true, thread: null };
  }
  const sessionId = 'session_id' in payload ? payload.session_id : null;
  if ((type === 'session.presence' || type === 'delivery.claimed') && typeof sessionId === 'number') {
    return withFamilies({ ...BROAD_SCOPE, only: [sessionId] });
  }
  if (threadId !== null) {
    return withFamilies({
      threads: true,
      pourtoi: true,
      sessions: type.startsWith('session.') || type.startsWith('handoff.'),
      network: true,
      thread: threadId,
      ...(NEW_MESSAGE_EVENTS.has(type) ? { newMessage: true } : {}),
    });
  }
  if (type === 'session.activity' || type === 'session.presence') {
    return withFamilies({ ...BROAD_SCOPE });
  }
  if (type.startsWith('session.') || type.startsWith('handoff.')) {
    return withFamilies({
      threads: false,
      pourtoi: true,
      sessions: true,
      network: true,
      thread: '*',
    });
  }
  const wide = withFamilies({ ...BROAD_SCOPE });
  return NEW_MESSAGE_EVENTS.has(type) ? { ...wide, newMessage: true } : wide;
}

export function createSseClient(deps: SseClientDeps = {}): SseClient {
  const url = deps.url || DEFAULT_SSE_URL;
  const createEventSource = typeof deps.createEventSource === 'function' ? deps.createEventSource : null;
  const setSseConnected = typeof deps.setSseConnected === 'function' ? deps.setSseConnected : () => {};
  const dispatchChange = typeof deps.dispatchChange === 'function' ? deps.dispatchChange : () => {};
  const dispatchValues = typeof deps.dispatchValues === 'function' ? deps.dispatchValues : () => {};
  const onRawChange = typeof deps.onRawChange === 'function' ? deps.onRawChange : () => {};
  const onCatchUp = typeof deps.onCatchUp === 'function' ? deps.onCatchUp : () => {};
  const onStreamClosed = typeof deps.onStreamClosed === 'function' ? deps.onStreamClosed : () => {};

  let source: SseEventSourceLike | null = null;
  let everOpened = false;
  let connected = false;
  let disabled = false;

  function markConnected(skipCatchUp = false) {
    // A reconnect after a drop may have missed frames: reread everything, once (#2544).
    const wasReconnect = everOpened && !connected;
    everOpened = true;
    if (!connected) {
      connected = true;
      setSseConnected(true);
    }
    if (wasReconnect && !skipCatchUp) {
      dispatchChange({ ...BROAD_SCOPE });
      onCatchUp();
    }
  }

  function handleChange(ev: { data?: string } | null | undefined) {
    markConnected(true);
    const data = ev && typeof ev.data === 'string' ? ev.data : '';
    onRawChange(data);
    const values = pushedValues(data);
    if (values && values.length) dispatchValues(values);
    dispatchChange(parseChangeScope(data));
  }

  function handleError() {
    if (connected) {
      connected = false;
    }
    setSseConnected(false);

    if (!everOpened) {
      disabled = true;
      if (source) {
        try { source.close(); } catch {}
        source = null;
      }
      return;
    }
    if (source && source.readyState === 2) {
      onStreamClosed();
    }
  }

  function start(): boolean {
    if (disabled || !createEventSource) return false;
    if (source) {
      // A CLOSED stream (sleeping mobile tab) never reconnects on its own: rebuild it (#2544).
      if (source.readyState !== 2) return false;
      try { source.close(); } catch {}
      source = null;
    }
    let es: SseEventSourceLike | null;
    try {
      es = createEventSource(url);
    } catch {
      disabled = true;
      setSseConnected(false);
      return false;
    }
    if (!es) {
      disabled = true;
      setSseConnected(false);
      return false;
    }
    source = es;
    es.addEventListener('open', () => markConnected());
    es.addEventListener('connected', () => markConnected());
    es.addEventListener('odea.change', handleChange);
    es.addEventListener('error', handleError);
    return true;
  }

  function stop() {
    if (source) {
      try { source.close(); } catch { /* ignore close failure */ }
      source = null;
    }
    connected = false;
    setSseConnected(false);
  }

  function state(): SseClientState {
    return {
      connected,
      disabled,
      everOpened,
      active: source !== null,
    };
  }

  return { start, stop, state };
}
