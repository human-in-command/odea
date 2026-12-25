// @ts-check
/*
 * Odea v2 — the user's interface, sse-pure.js:
 * optional Server-Sent Events client for /api/v3/ui/events with silent fallback
 * to classic polling when the backend does not expose the SSE endpoint.
 *
 * Pure logic (no DOM, no global EventSource required), tested by
 * `node --test tests/front/sse.test.mjs`.
 */

// @ts-check

/** @typedef {import('../../../tests/front/types/api.generated.js').DomainLiveEvents} LiveEvents */

/**
 * One `odea.change` frame: a live event name and the payload that goes with it.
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
 * @property {string[]} [families]
 * @property {number[]} [only] the sessions this change is about: a view showing none of
 *   them does not reread.
 *
 * @typedef {object} SseEventSourceLike
 * @property {(type: string, listener: (ev: {data?: string}) => void) => void} addEventListener
 * @property {() => void} close
 *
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

/** The events that change the messages of a thread or its sheet. */
const MESSAGE_EVENTS = new Set(['message_created', 'message.created', 'request_created',
  'request_status_changed', 'request.withdrawn', 'reaction_changed', 'receipt.updated',
  'thread_state_changed', 'participant_added', 'participant.left', 'participant.removed',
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

/** Session events that write no line in a thread. */
const SESSION_EVENTS = new Set(['session.activity', 'session.presence', 'session.metrics']);

/**
 * What an event changes in a thread (`threadRoutes` of change-pure.js), or null when the
 * type is not listed: the open thread then reads all its routes.
 * @param {string} type
 * @param {object} payload
 * @returns {string[]|null}
 */
function eventFamilies(type, payload) {
  // Documents and decks are announced as messages of kind `system`.
  if (MESSAGE_EVENTS.has(type)) return 'kind' in payload && payload.kind === 'system' ? ['message', 'deck'] : ['message'];
  if (type.startsWith('secret.')) return ['secret'];
  if (type.startsWith('permission.')) return ['permission'];
  // A filed deck writes its line too.
  if (type.startsWith('deck.')) return ['message', 'deck'];
  if (SESSION_EVENTS.has(type) && !('thread_id' in payload)) return ['session'];
  return null;
}

/** The pushes a connector sends on every tick. */
const HEARTBEAT_EVENTS = new Set(['session.activity', 'session.metrics']);

/**
 * The values a heartbeat carries, or null: another event, or an older server that sends
 * none. An empty list (a team channel) is a heartbeat with nothing to apply.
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

/**
 * Converts a raw SSE `odea.change` JSON data frame into an `odea:change`
 * scope object compatible with `change-pure.js` (`affectedViews`).
 */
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
  const families = eventFamilies(type, payload);
  /** @param {SseScope} scope @returns {SseScope} */
  const withFamilies = (scope) => {
    const seen = UNSEEN_BY_FOR_YOU.has(type) ? { ...scope, pourtoi: false } : scope;
    return families ? { ...seen, families } : seen;
  };

  // A heartbeat brings its values with it: "For You", the thread list and the open thread
  // apply them instead of reading; the working marks and the other views still follow.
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
  return withFamilies({ ...BROAD_SCOPE });
}

/**
 * Creates a resilient optional SSE client:
 * - When `/api/v3/ui/events` opens, calls `setSseConnected(true)` and forwards
 *   every `odea.change` event through `dispatchChange(scope)`.
 * - If the very first connection attempt fails (e.g. 404 on a server without SSE),
 *   closes the EventSource immediately and disables further reconnect attempts so
 *   polling continues silently with zero console spam.
 * - If a previously opened stream drops temporarily, calls `setSseConnected(false)`
 *   so full polling resumes while the browser's EventSource reconnects automatically.
 */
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

  function markConnected() {
    everOpened = true;
    if (!connected) {
      connected = true;
      setSseConnected(true);
    }
  }

  /** @param {{data?: string}|null|undefined} ev */
  function handleChange(ev) {
    markConnected();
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
        try { source.close(); } catch { /* ignore close failure */ }
        source = null;
      }
    }
  }

  function start() {
    if (disabled || source || !createEventSource) return false;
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
    es.addEventListener('open', markConnected);
    es.addEventListener('connected', markConnected);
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
