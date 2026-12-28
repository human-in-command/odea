// @ts-check

/**
 * @typedef {object} ChangeScope
 * @property {boolean} threads
 * @property {boolean} pourtoi
 * @property {boolean} sessions
 * @property {boolean} network
 * @property {number|string|null} thread
 * @property {boolean} [stream]
 * @property {boolean} [newMessage]
 * @property {boolean} [receiptUpdated]
 * @property {string[]} [families]
 * @property {number[]} [only]
 * @property {number[]} [messageIds]
 * @property {boolean} [catchUp]
 */

/**
 * @typedef {object} PartialScope
 * @property {boolean} [threads]
 * @property {boolean} [pourtoi]
 * @property {boolean} [sessions]
 * @property {boolean} [network]
 * @property {number|string|null} [thread]
 * @property {boolean} [stream]
 * @property {boolean} [newMessage]
 * @property {boolean} [receiptUpdated]
 * @property {string[]} [families]
 * @property {number[]} [messageIds]
 * @property {boolean} [catchUp]
 */

/**
 * @typedef {object} ChangeBody
 * @property {number} [thread_id]
 */

/**
 * @typedef {object} AffectedContext
 * @property {string|null} [vue]
 * @property {number|null} [filOuvert]
 * @property {number|null} [docFil]
 */

/**
 * @typedef {object} RereadState
 * @property {number|null} last
 * @property {number} now
 * @property {boolean} inFlight
 * @property {number} [minGapMs]
 */

/**
 * @typedef {object} RereadGateOptions
 * @property {() => Promise<void>|void} run
 * @property {number} [minGapMs]
 * @property {() => number} [now]
 * @property {(fn: () => void, ms: number) => unknown} [setTimer]
 * @property {(id: unknown) => void} [clearTimer]
 * @property {(scope: ChangeScope|null|undefined) => boolean} [isUrgent]
 * @property {() => boolean} [deferred]
 */

/** @type {ChangeScope} */
const RIEN = { threads: false, pourtoi: false, sessions: false, network: false, thread: null };
/** @param {PartialScope} x @returns {ChangeScope} */
const scope = (x) => ({ ...RIEN, ...x });

/** @type {Array.<[string, RegExp, PartialScope]>} */
const ACTIONS = [
  ['*', /^\/api\/v3\/ui\/threads\/(\d+)\/pin$/, { threads: true, pourtoi: true }],
  ['POST', /^\/api\/v3\/ui\/threads\/(\d+)\/(?:leave|join)$/, { threads: true, pourtoi: true, thread: 1 }],
  ['POST', /^\/api\/v3\/admin\/threads\/(\d+)\/(?:close|reopen|rename|goal(?:\/confirm)?)$/,
    { threads: true, pourtoi: true, thread: 1 }],
  ['PUT', /^\/api\/v3\/ui\/threads\/(\d+)\/access$/, { threads: true, thread: 1 }],
  ['POST', /^\/api\/v3\/ui\/threads\/(\d+)\/launch$/,
    { threads: true, pourtoi: true, sessions: true, network: true, thread: 1 }],
  ['POST', /^\/api\/v3\/ui\/threads\/(\d+)\/participants(?:\/removal)?$/,
    { threads: true, pourtoi: true, network: true, thread: 1 }],
  ['POST', /^\/api\/v3\/ui\/threads\/(\d+)\/open-to-team$/, { threads: true, thread: 1 }],
  ['DELETE', /^\/api\/v3\/ui\/threads\/(\d+)\/wakeups\/\d+$/, { threads: true, thread: 1 }],
  ['POST', /^\/api\/v3\/ui\/threads\/(\d+)\/wakeups$/, { threads: true, thread: 1 }],
  ['POST', /^\/api\/v3\/ui\/threads$/, { threads: true, pourtoi: true, network: true }],
  ['POST', /^\/api\/v3\/ui\/join-requests\/\d+\/(?:dismiss|reject)$/, { pourtoi: true }],
  ['POST', /^\/api\/v3\/ui\/actions\/\d+\/close$/, { pourtoi: true }],
  ['POST', /^\/api\/v3\/ui\/(?:answer|question\/[^/]+\/close)$/, { pourtoi: true, thread: '*' }],
  ['POST', /^\/api\/v3\/ui\/(?:remind|documents\/(?:file|unfile))$/, { pourtoi: true }],
  ['POST', /^\/api\/v3\/ui\/threads\/\d+\/decks\/\d+\/feedback$/, { pourtoi: true }],
  ['POST', /^\/api\/v3\/admin\/enrollments\/[^/]+\/(?:approve|deny)$/, { pourtoi: true }],
  ['DELETE', /^\/api\/v3\/ui\/threads\/(\d+)\/documents\/\d+$/,
    { threads: true, pourtoi: true, thread: 1 }],
  ['POST', /^\/api\/v3\/ui\/threads\/(\d+)\/(?:documents|decks)\/\d+\/(?:archive|restore)$/,
    { thread: 1 }],
  ['POST', /^\/api\/v3\/ui\/message$/, { threads: true, pourtoi: true, thread: 'corps' }],
  ['DELETE', /^\/api\/v3\/threads\/(\d+)\/messages\/\d+$/, { pourtoi: true, thread: 1 }],
  ['POST', /^\/api\/v3\/ui\/threads\/(\d+)\/attachments$/, { threads: true, pourtoi: true, thread: 1 }],
  ['DELETE', /^\/api\/v3\/ui\/threads\/(\d+)\/attachments\/\d+$/,
    { threads: true, pourtoi: true, thread: 1 }],
  ['POST', /^\/api\/v3\/ui\/threads\/(\d+)\/secrets$/, { threads: true, pourtoi: true, thread: 1 }],
  ['POST', /^\/api\/v3\/ui\/threads\/(\d+)\/secrets\/\d+\/reveal$/, { thread: 1 }],
  ['DELETE', /^\/api\/v3\/ui\/threads\/(\d+)\/secrets\/\d+$/, { thread: 1 }],
  ['POST', /^\/api\/v3\/ui\/sessions\/(?:\d+\/)?(?:terminate|role|handoffs)$/,
    { pourtoi: true, sessions: true, network: true, thread: '*' }],
  ['POST', /^\/api\/v3\/ui\/handoffs\/\d+\/seen$/, { pourtoi: true, sessions: true }],
  ['PUT', /^\/api\/v3\/ui\/network\/color$/, { network: true }],
];

/** @param {string|null|undefined} methodName @param {string|null|undefined} filePath @param {ChangeBody|null|undefined} body @returns {ChangeScope|null} */
export function actionScope(methodName, filePath, body) {
  const m = String(methodName || 'GET').toUpperCase();
  if (m === 'GET' || m === 'HEAD') return null;
  const route = String(filePath || '').split('?')[0];
  for (const [meth, reason, x] of ACTIONS) {
    if (meth !== '*' && meth !== m) continue;
    const r = reason.exec(route);
    if (!r) continue;
    /** @type {number|string|null} */
    let thread = x.thread === undefined ? null : x.thread;
    if (thread === 1) thread = Number(r[1]);
    else if (thread === 'corps') {
      const id = body ? body.thread_id : undefined;
      thread = typeof id === 'number' && Number.isInteger(id) ? id : '*';
    }
    return scope({ ...x, thread });
  }
  return null;
}

/** @typedef {{id: number, thread?: number}} GoneDeck */

/**
 * @param {string} method @param {string} filePath @param {unknown} body @param {unknown} reply
 * @returns {GoneDeck[]}
 */
export function goneDecks(method, filePath, body, reply) {
  if (method !== 'POST') return [];
  const route = String(filePath).split('?')[0];
  const sent = /^\/api\/v3\/ui\/threads\/(\d+)\/decks\/(\d+)\/feedback$/.exec(route);
  if (sent) return [{ id: Number(sent[2]), thread: Number(sent[1]) }];
  if (route !== '/api/v3/ui/documents/file') return [];
  const { ids = [] } = /** @type {{ids?: number[]}} */ (body || {});
  const { newer, unknown } = /** @type {{newer?: number[]|null, unknown?: number[]|null}} */ (reply || {});
  const stayed = new Set([...(newer || []), ...(unknown || [])]);
  return ids.filter((id) => !stayed.has(id)).map((id) => ({ id }));
}

export const THREAD_ROUTES = Object.freeze(['messages', 'thread', 'documents', 'attachments',
  'decks', 'permissions', 'secrets']);

/** @type {Readonly<Record<string, string[]>>} */
const FAMILY_ROUTES = Object.freeze({
  message: ['messages', 'thread'],
  permission: ['permissions'],
  secret: ['secrets'],
  deck: ['documents', 'attachments', 'decks'],
  session: ['thread', 'permissions'],
});

/** @param {string[]|null|undefined} [families] @returns {Set<string>} */
export function threadRoutes(families) {
  if (!families || !families.length || !families.every((f) => Object.hasOwn(FAMILY_ROUTES, f))) {
    return new Set(THREAD_ROUTES);
  }
  return new Set(families.flatMap((f) => FAMILY_ROUTES[f]));
}

/** @param {object[]} added @param {Set<string>} done @returns {string[]} */
export function messageRoutes(added, done) {
  const messages = /** @type {Array<{kind?: unknown, files?: unknown}>} */ (added);
  const wanted = messages.some((m) => m.kind === 'system') ? FAMILY_ROUTES.deck
    : messages.some((m) => Array.isArray(m.files) && m.files.length > 0) ? ['attachments'] : [];
  return wanted.filter((r) => !done.has(r));
}

/** @param {(routes: Set<string>, acted: boolean) => Promise<void>|void} read */
export function createRouteReader(read) {
  const pending = /** @type {Set<string>} */ (new Set());
  let acted = false;
  let running = false;
  async function drain() {
    running = true;
    try {
      while (pending.size) {
        const routes = new Set(pending);
        const byUser = acted;
        pending.clear();
        acted = false;
        await read(routes, byUser);
      }
    } finally { running = false; }
  }
  /** @param {Iterable<string>} routes @param {boolean} [byUser] @returns {Promise<void>|null} */
  return function request(routes, byUser = false) {
    const wanted = [...routes];
    // Empty routes must not carry byUser over to a later read.
    if (!wanted.length) return null;
    for (const r of wanted) pending.add(r);
    acted = acted || byUser;
    return running ? null : drain();
  };
}

/** @param {PartialScope|null|undefined} first @param {PartialScope|null|undefined} second @returns {ChangeScope|null} */
export function mergeScopes(first, second) {
  if (!first) return second ? scope(second) : null;
  if (!second) return scope(first);
  const a = scope(first);
  const b = scope(second);
  const thread = a.thread === null ? b.thread : b.thread === null || b.thread === a.thread ? a.thread : '*';
  // Missing families/only on any relevant side forces a full reload of all routes/views.
  const named = [a, b].filter((s) => s.thread !== null);
  const families = named.length && named.every((s) => s.families)
    ? [...new Set(named.flatMap((s) => s.families || []))] : null;
  const acting = [a, b].filter((s) => s.pourtoi || s.thread !== null);
  const only = acting.length && acting.every((s) => s.only)
    ? [...new Set(acting.flatMap((s) => s.only || []))] : null;
  const messageIds = [...new Set([...(a.messageIds || []), ...(b.messageIds || [])])];
  return { ...(families ? { families } : {}), ...(only ? { only } : {}),
    ...(messageIds.length ? { messageIds } : {}), threads: a.threads || b.threads, pourtoi: a.pourtoi || b.pourtoi,
    sessions: a.sessions || b.sessions, network: a.network || b.network, thread,
    ...(a.stream && b.stream ? { stream: true } : {}),
    ...(a.newMessage || b.newMessage ? { newMessage: true } : {}),
    ...(a.receiptUpdated || b.receiptUpdated ? { receiptUpdated: true } : {}),
    ...(a.catchUp || b.catchUp ? { catchUp: true } : {}) };
}

/** @param {ChangeScope|null|undefined} p @param {AffectedContext} [ctx] @returns {Set<string>} */
export function affectedViews(p, { vue: view, filOuvert: openThread = null, docFil: threadDoc = null } = {}) {
  const v = new Set();
  if (!p) return v;
  if (p.pourtoi) v.add('pourtoi');
  const keyStroke = (/** @type {number|null} */ id) => p.thread !== null && id !== null && (p.thread === '*' || p.thread === id);
  if (view === 'threads') {
    if (p.threads) v.add('liste');
    if (keyStroke(openThread)) v.add('fil');
  }
  if (view === 'sessions' && p.sessions) v.add('sessions');
  if (view === 'consommation' && p.sessions) v.add('consommation');
  if (view === 'reseau' && (p.network || p.sessions)) v.add('reseau');
  // Document layer is open inside threads view when docFil is set.
  if ((view === 'document' || view === 'threads') && keyStroke(threadDoc)) v.add('document');
  return v;
}

export const REREAD_MIN_GAP_MS = 5000;
export const REREAD_BUSY_RETRY_MS = 500;

/** @param {RereadState} input @returns {{run: boolean, delayMs: number}} */
export function rereadDecision({ last, now, inFlight, minGapMs = REREAD_MIN_GAP_MS }) {
  const gapLeft = last === null || last === undefined ? 0 : Math.max(0, last + minGapMs - now);
  if (inFlight) return { run: false, delayMs: Math.max(gapLeft, REREAD_BUSY_RETRY_MS) };
  if (gapLeft > 0) return { run: false, delayMs: gapLeft };
  return { run: true, delayMs: 0 };
}

/** @param {ChangeScope|null|undefined} scope @param {boolean} hidden @returns {boolean} */
export function shouldDeferStreamChange(scope, hidden) {
  return Boolean(hidden && scope && scope.stream);
}

/** @returns {{ recordIfDeferred: (key: string, scope: ChangeScope|null|undefined, hidden: boolean) => boolean, consumeDeferred: (coveredKeys?: Iterable<string>) => string[], hasDeferred: () => boolean, clear: () => void }} */
export function createHiddenStreamTracker() {
  /** @type {Set<string>} */
  const deferredKeys = new Set();

  /** @param {string} key @param {ChangeScope|null|undefined} scope @param {boolean} hidden @returns {boolean} */
  function recordIfDeferred(key, scope, hidden) {
    if (!shouldDeferStreamChange(scope, hidden)) return false;
    deferredKeys.add(key);
    return true;
  }

  /** @param {Iterable<string>} [coveredKeys] @returns {string[]} */
  function consumeDeferred(coveredKeys = []) {
    const covered = new Set(coveredKeys);
    const uncovered = [...deferredKeys].filter((k) => !covered.has(k));
    deferredKeys.clear();
    return uncovered;
  }

  function hasDeferred() {
    return deferredKeys.size > 0;
  }

  function clear() {
    deferredKeys.clear();
  }

  return { recordIfDeferred, consumeDeferred, hasDeferred, clear };
}

/** @param {RereadGateOptions} input @returns {{ request: (s: ChangeScope|null|undefined) => Promise<void>|undefined, noteExternalRun: () => void, hasDeferred: () => boolean }} */
export function createRereadGate({ run, minGapMs = REREAD_MIN_GAP_MS, now = () => Date.now(),
  setTimer = (fn, ms) => setTimeout(fn, ms), clearTimer = (id) => clearTimeout(/** @type {any} */ (id)),
  isUrgent = () => false, deferred = () => false }) {
  /** @type {number|null} */
  let last = null;
  let inFlight = false;
  let waiting = false;
  /** @type {unknown} */
  let timerId = null;
  let deferredPending = false;
  function cancelTimer() {
    if (timerId !== null) {
      clearTimer(timerId);
      timerId = null;
    }
    waiting = false;
  }
  async function start() {
    cancelTimer();
    deferredPending = false;
    last = now();
    inFlight = true;
    try { await run(); } finally { inFlight = false; }
  }
  /** @param {ChangeScope|null|undefined} scope */
  function request(scope) {
    if (!(scope && scope.stream)) return start();
    // A deferred gate (hidden tab) reads nothing and keeps the pending flag (#2544, #2708).
    if (deferred()) {
      cancelTimer();
      deferredPending = true;
      return undefined;
    }
    // An urgent scope (a new message on the open thread) skips the storm gap (#2544);
    // a read in flight still blocks so requests never run concurrently.
    const d = rereadDecision({ last, now: now(), inFlight, minGapMs: isUrgent(scope) ? 0 : minGapMs });
    if (d.run) return start();
    if (waiting) return undefined;
    waiting = true;
    timerId = setTimer(() => { timerId = null; waiting = false; request(scope); }, d.delayMs);
    return undefined;
  }
  function noteExternalRun() {
    cancelTimer();
    deferredPending = false;
    last = now();
  }
  function hasDeferred() {
    return deferredPending;
  }
  return { request, noteExternalRun, hasDeferred };
}
