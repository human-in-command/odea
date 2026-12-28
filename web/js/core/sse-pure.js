// @ts-check

// @ts-check

/** @typedef {import('../../../tests/front/types/api.generated.js').DomainLiveEvents} LiveEvents */

/**
 * @typedef {{ [T in keyof LiveEvents]: { type: T, payload: LiveEvents[T] } }[keyof LiveEvents]} LiveFrame
 */

/**
 * @typedef {import('../../../tests/front/types/api.generated.js').DomainLiveSessionValue} PushedSession
 *
 * @typedef {object} SseScope
 * @property {boolean} threads
 * @property {boolean} pourtoi
 * @property {boolean} sessions
 * @property {boolean} network
 * @property {number|string|null} thread
 * @property {boolean} [newMessage]
 * @property {boolean} [receiptUpdated]
 * @property {string[]} [families]
 * @property {number[]} [only]
 * @property {number[]} [messageIds]
 *
 * @typedef {object} SseEventSourceLike
 * @property {(type: string, listener: (ev: {data?: string}) => void) => void} addEventListener
 * @property {() => void} close
 * @property {number} [readyState]
 */

/**
 * @typedef {object} SseClientDeps
 * @property {string} [url]
 * @property {((url: string) => (SseEventSourceLike|null))} [createEventSource]
 * @property {((b: boolean) => void)} [setSseConnected]
 * @property {((s: SseScope) => void)} [dispatchChange]
 * @property {((v: PushedSession[]) => void)} [dispatchValues]
 *
 * @typedef {object} SseClientState
 * @property {boolean} connected
 * @property {boolean} disabled
 * @property {boolean} everOpened
 * @property {boolean} active
 *
 * @typedef {object} SseClient
 * @property {() => boolean} start
 * @property {() => void} stop
 * @property {() => SseClientState} state
 */

export const DEFAULT_SSE_URL = '/api/v3/ui/events';

/** @type {SseScope} */
const BROAD_SCOPE = Object.freeze({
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

/**
 * @param {string} type
 * @param {object} payload
 * @returns {string[]|null}
 */
function eventFamilies(type, payload) {
  if (MESSAGE_EVENTS.has(type)) return 'kind' in payload && payload.kind === 'system' ? ['message', 'deck'] : ['message'];
  if (type.startsWith('secret.')) return ['secret'];
  if (type.startsWith('permission.')) return ['permission'];
  if (type.startsWith('deck.')) return ['message', 'deck'];
  if (SESSION_EVENTS.has(type) && !('thread_id' in payload)) return ['session'];
  return null;
}

const HEARTBEAT_EVENTS = new Set(['session.activity', 'session.metrics']);

/**
 * @param {string | undefined | null} rawData
 * @returns {PushedSession[]|null}
 */
export function pushedValues(rawData) {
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

export function parseChangeScope(/** @type {string | undefined | null} */ rawData) {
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

  const frame = /** @type {Partial<LiveFrame>} */ (parsed);
  const type = typeof frame.type === 'string' ? frame.type : '';
  const payload = frame.payload && typeof frame.payload === 'object' ? frame.payload : {};
  const rawId = 'thread_id' in payload ? payload.thread_id : null;
  const threadId = typeof rawId === 'number' && Number.isInteger(rawId) && rawId > 0 ? rawId : null;
  const rawMessageId = 'message_id' in payload ? payload.message_id : null;
  const messageId = typeof rawMessageId === 'number' && Number.isInteger(rawMessageId) && rawMessageId > 0 ? rawMessageId : null;
  const families = eventFamilies(type, payload);
  /** @param {SseScope} scope @returns {SseScope} */
  const withFamilies = (scope) => {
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

/** @param {SseClientDeps} [deps] @returns {SseClient} */
export function createSseClient(deps = {}) {
  const url = deps.url || DEFAULT_SSE_URL;
  const createEventSource = typeof deps.createEventSource === 'function' ? deps.createEventSource : null;
  const setSseConnected = typeof deps.setSseConnected === 'function' ? deps.setSseConnected : () => {};
  const dispatchChange = typeof deps.dispatchChange === 'function' ? deps.dispatchChange : () => {};
  const dispatchValues = typeof deps.dispatchValues === 'function' ? deps.dispatchValues : () => {};

  /** @type {SseEventSourceLike|null} */
  let source = null;
  let everOpened = false;
  let connected = false;
  let disabled = false;

  /**
   * @param {boolean} [skipCatchUp]
   */
  function markConnected(skipCatchUp = false) {
    // A reconnect after a drop may have missed frames: reread everything, once (#2544).
    const wasReconnect = everOpened && !connected;
    everOpened = true;
    if (!connected) {
      connected = true;
      setSseConnected(true);
    }
    if (wasReconnect && !skipCatchUp) dispatchChange({ ...BROAD_SCOPE });
  }

  /** @param {{data?: string}|null|undefined} ev */
  function handleChange(ev) {
    markConnected(true);
    const data = ev && typeof ev.data === 'string' ? ev.data : '';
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
    }
  }

  function start() {
    if (disabled || !createEventSource) return false;
    if (source) {
      // A CLOSED stream (sleeping mobile tab) never reconnects on its own: rebuild it (#2544).
      if (source.readyState !== 2) return false;
      try { source.close(); } catch {}
      source = null;
    }
    /** @type {SseEventSourceLike|null} */
    let es;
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

  function state() {
    return {
      connected,
      disabled,
      everOpened,
      active: source !== null,
    };
  }

  return { start, stop, state };
}
