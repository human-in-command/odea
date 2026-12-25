/*
 * Odea v2 — the user's interface, change-pure.js:
 * after an action, the page follows (the user reported that leaving threads did not refresh
 * the page and they had to reload). A single mechanism: `api()` (core.js), after a
 * successful call that changes a state, emits the "odea:change" event with the SCOPE of the
 * action, read here from the route; each view listens to it and rereads itself if
 * `affectedViews` names it. An action no longer calls the refreshes of other views itself.
 *
 * Scope: `{fils, pourtoi, sessions, reseau, fil}`. `fils`: the arrangement of the thread
 * column (mark, participation, state, subject, goal, activity); `pourtoi`: "For You" and its
 * badge; `sessions`: the state or name of a session; `reseau`: the Network view; `fil`: the
 * number of the thread touched, "*" (the open thread, whichever it is: the route does not
 * say), or null. `families` (stream signals only): what changed in that thread, which tells
 * the open thread the routes to read again; absent, it reads them all (`threadRoutes`).
 *
 * Pure logic, no imports (neither DOM nor network): unit tests in
 * tests/front/changement.test.mjs.
 */

// @ts-check

/**
 * The scope of a successful call: which views it may make stale. `fil` is the thread
 * number touched, "*" (the open thread, whichever it is) or null.
 * @typedef {object} ChangeScope
 * @property {boolean} threads
 * @property {boolean} pourtoi
 * @property {boolean} sessions
 * @property {boolean} network
 * @property {number|string|null} thread
 * @property {boolean} [stream]
 * @property {string[]} [families]
 * @property {number[]} [only]
 */

/**
 * A partial scope, completed by `scope()` with the "nothing" defaults.
 * @typedef {object} PartialScope
 * @property {boolean} [threads]
 * @property {boolean} [pourtoi]
 * @property {boolean} [sessions]
 * @property {boolean} [network]
 * @property {number|string|null} [thread]
 * @property {boolean} [stream]
 */

/**
 * The body of a call, as far as `actionScope` reads it (the write carries its thread).
 * @typedef {object} ChangeBody
 * @property {number} [thread_id]
 */

/**
 * The reading context of `affectedViews`.
 * @typedef {object} AffectedContext
 * @property {string|null} [vue]
 * @property {number|null} [filOuvert]
 * @property {number|null} [docFil]
 */

/**
 * The state of the reread gate at one instant.
 * @typedef {object} RereadState
 * @property {number|null} last
 * @property {number} now
 * @property {boolean} inFlight
 * @property {number} [minGapMs]
 */

/**
 * What `createRereadGate` injects: the read, the gap, and the clock/timer.
 * @typedef {object} RereadGateOptions
 * @property {() => Promise<void>|void} run
 * @property {number} [minGapMs]
 * @property {() => number} [now]
 * @property {(fn: () => void, ms: number) => unknown} [setTimer]
 */

/** @type {ChangeScope} */
const RIEN = { threads: false, pourtoi: false, sessions: false, network: false, thread: null };
/** @param {PartialScope} x @returns {ChangeScope} */
const scope = (x) => ({ ...RIEN, ...x });

/**
 * The table of actions: method (or "*"), route pattern, scope. `fil: 1`: the number captured
 * by the pattern. The first matching line wins. Screens that reread themselves and touch no
 * other view (People, machines, connectors, layouts, presets) are not listed.
 */
/** @type {Array.<[string, RegExp, PartialScope]>} */
const ACTIONS = [
  // The mark of a thread: arrangement only.
  ['*', /^\/api\/v3\/ui\/threads\/(\d+)\/pin$/, { threads: true, pourtoi: true }],
  // Participation and life of the thread.
  ['POST', /^\/api\/v3\/ui\/threads\/(\d+)\/(?:leave|join)$/, { threads: true, pourtoi: true, thread: 1 }],
  ['POST', /^\/api\/v3\/admin\/threads\/(\d+)\/(?:close|reopen|rename|goal(?:\/confirm)?)$/,
    { threads: true, pourtoi: true, thread: 1 }],
  // The access of a thread (Libre / Sur invitation): the pill in the list and the one on the
  // page follow.
  ['PUT', /^\/api\/v3\/ui\/threads\/(\d+)\/access$/, { threads: true, thread: 1 }],
  ['POST', /^\/api\/v3\/ui\/threads\/(\d+)\/launch$/,
    { threads: true, pourtoi: true, sessions: true, network: true, thread: 1 }],
  // Inviting, adding, removing: an entry request may fall (For You).
  ['POST', /^\/api\/v3\/ui\/threads\/(\d+)\/participants(?:\/removal)?$/,
    { threads: true, pourtoi: true, network: true, thread: 1 }],
  ['POST', /^\/api\/v3\/ui\/threads\/(\d+)\/open-to-team$/, { threads: true, thread: 1 }],
  // Removing a scheduled wake-up: its line arrives in the thread, the sheet loses the card;
  // the thread column follows (the thread may become cold again).
  ['DELETE', /^\/api\/v3\/ui\/threads\/(\d+)\/wakeups\/\d+$/, { threads: true, thread: 1 }],
  // Scheduling a wake-up from the sheet: its creation line arrives in the thread, the card
  // lists it.
  ['POST', /^\/api\/v3\/ui\/threads\/(\d+)\/wakeups$/, { threads: true, thread: 1 }],
  ['POST', /^\/api\/v3\/ui\/threads$/, { threads: true, pourtoi: true, network: true }],
  // "For You": entry requests, compaction, questions.
  ['POST', /^\/api\/v3\/ui\/join-requests\/\d+\/(?:dismiss|reject)$/, { pourtoi: true }],
  ['POST', /^\/api\/v3\/ui\/actions\/\d+\/close$/, { pourtoi: true }],
  ['POST', /^\/api\/v3\/ui\/(?:answer|question\/[^/]+\/close)$/, { pourtoi: true, thread: '*' }],
  // Enrollment: the decision removes the alert from "For You".
  ['POST', /^\/api\/v3\/admin\/enrollments\/[^/]+\/(?:approve|deny)$/, { pourtoi: true }],
  // Documents and review decks (new contract): the human's list, remarks, proposals, blocks
  // and the documents themselves are reread by the screens; only what writes in the thread or
  // changes the list of threads is listed.
  ['DELETE', /^\/api\/v3\/ui\/threads\/(\d+)\/documents\/\d+$/,
    { threads: true, pourtoi: true, thread: 1 }],
  ['POST', /^\/api\/v3\/ui\/threads\/(\d+)\/(?:documents|decks)\/\d+\/(?:archive|restore)$/,
    { thread: 1 }],
  // Messages: the thread comes from the body (write) or from the route (delete).
  ['POST', /^\/api\/v3\/ui\/message$/, { threads: true, pourtoi: true, thread: 'corps' }],
  ['DELETE', /^\/api\/v3\/threads\/(\d+)\/messages\/\d+$/, { pourtoi: true, thread: 1 }],
  // Attaching a file: its carrier message arrives in the thread.
  ['POST', /^\/api\/v3\/ui\/threads\/(\d+)\/attachments$/, { threads: true, pourtoi: true, thread: 1 }],
  // Deleting a document or an attachment: the thread line (or the erased carrier message)
  // arrives, the Documents list loses the row.
  ['DELETE', /^\/api\/v3\/ui\/threads\/(\d+)\/attachments\/\d+$/,
    { threads: true, pourtoi: true, thread: 1 }],
  // A secret entrusted writes its masked message in the thread.
  ['POST', /^\/api\/v3\/ui\/threads\/(\d+)\/secrets$/, { threads: true, pourtoi: true, thread: 1 }],
  // Revealing or destroying an agent-to-human secret refreshes the thread.
  ['POST', /^\/api\/v3\/ui\/threads\/(\d+)\/secrets\/\d+\/reveal$/, { thread: 1 }],
  ['DELETE', /^\/api\/v3\/ui\/threads\/(\d+)\/secrets\/\d+$/, { thread: 1 }],
  // Sessions: end (one or several), rename, hand off.
  ['POST', /^\/api\/v3\/ui\/sessions\/(?:\d+\/)?(?:terminate|role|handoffs)$/,
    { pourtoi: true, sessions: true, network: true, thread: '*' }],
  // An abandoned handoff, read in "For You".
  ['POST', /^\/api\/v3\/ui\/handoffs\/\d+\/seen$/, { pourtoi: true, sessions: true }],
  ['PUT', /^\/api\/v3\/ui\/network\/color$/, { network: true }],
];

/**
 * The scope of a successful call, or null if it changes nothing a view shows (read, or
 * screen that rereads itself).
 */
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

/** The routes an open thread reads. */
export const THREAD_ROUTES = Object.freeze(['messages', 'thread', 'documents', 'attachments',
  'decks', 'permissions', 'secrets']);

/** The routes each family of change makes stale. `deck` is the documents panel; `session`
 * covers permissions: a request closed elsewhere reaches the screen through no other event. */
/** @type {Readonly<Record<string, string[]>>} */
const FAMILY_ROUTES = Object.freeze({
  message: ['messages', 'thread'],
  permission: ['permissions'],
  secret: ['secrets'],
  deck: ['documents', 'attachments', 'decks'],
  session: ['thread', 'permissions'],
});

/** The routes to read for the families of a scope; none named, or an unknown one: all. */
/** @param {string[]|null|undefined} [families] @returns {Set<string>} */
export function threadRoutes(families) {
  if (!families || !families.length || !families.every((f) => Object.hasOwn(FAMILY_ROUTES, f))) {
    return new Set(THREAD_ROUTES);
  }
  return new Set(families.flatMap((f) => FAMILY_ROUTES[f]));
}

/**
 * The routes that new messages call for beyond those just read (`done`): a system line
 * announces a document, an attachment or a deck; a message with files brings attachments.
 */
/** @param {object[]} added @param {Set<string>} done @returns {string[]} */
export function messageRoutes(added, done) {
  const messages = /** @type {Array<{kind?: unknown, files?: unknown}>} */ (added);
  const wanted = messages.some((m) => m.kind === 'system') ? FAMILY_ROUTES.deck
    : messages.some((m) => Array.isArray(m.files) && m.files.length > 0) ? ['attachments'] : [];
  return wanted.filter((r) => !done.has(r));
}

/**
 * Reads routes with one read in flight. A route asked for meanwhile is kept and read right
 * after, so a change is not lost. Returns the promise of the run started, or null when the
 * routes joined the run in progress.
 */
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
    // Nothing to read: the flag must not pass to a later read.
    if (!wanted.length) return null;
    for (const r of wanted) pending.add(r);
    acted = acted || byUser;
    return running ? null : drain();
  };
}

/**
 * Two scopes in one (actions close together: adding several participants, a batch of
 * sessions). Two different threads: "*".
 */
/** @param {PartialScope|null|undefined} first @param {PartialScope|null|undefined} second @returns {ChangeScope|null} */
export function mergeScopes(first, second) {
  if (!first) return second ? scope(second) : null;
  if (!second) return scope(first);
  const a = scope(first);
  const b = scope(second);
  const thread = a.thread === null ? b.thread : b.thread === null || b.thread === a.thread ? a.thread : '*';
  // A side that touches a thread without naming families asks for all of its routes.
  const named = [a, b].filter((s) => s.thread !== null);
  const families = named.length && named.every((s) => s.families)
    ? [...new Set(named.flatMap((s) => s.families || []))] : null;
  // Likewise for the sessions named: a side that may change "For You" or the open thread
  // without naming any concerns every view.
  const acting = [a, b].filter((s) => s.pourtoi || s.thread !== null);
  const only = acting.length && acting.every((s) => s.only)
    ? [...new Set(acting.flatMap((s) => s.only || []))] : null;
  return { ...(families ? { families } : {}), ...(only ? { only } : {}), threads: a.threads || b.threads, pourtoi: a.pourtoi || b.pourtoi,
    sessions: a.sessions || b.sessions, network: a.network || b.network, thread,
    // `stream`: the signal comes from the `ui/events` stream only (no action of the user in it)
    ...(a.stream && b.stream ? { stream: true } : {}) };
}

/**
 * The views to reread for a scope, according to the screen: `vue` (the displayed view, keys
 * of app.js), `filOuvert` (the thread of #fils/<id>), `docFil` (the thread of the open
 * document: its former page, or the layer of its thread). "For You" is always reread: its
 * badge lives in the tab, on every screen. A hidden view is not reread: going to it rereads
 * it. Returns a Set of 'pourtoi', 'liste', 'fil', 'sessions', 'reseau', 'document'.
 */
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
  // The open document lives in the layer of its thread: when it is open (threads view,
  // docFil set by app.js), an action that touches the thread rereads its remarks.
  if ((view === 'document' || view === 'threads') && keyStroke(threadDoc)) v.add('document');
  return v;
}

/**
 * The refresh of a view after a change signal (`odea:change`, fed by the
 * `ui/events` stream): at most one read in flight, and at least `minGapMs` between the starts
 * of two reads. During a burst of session activity this turns one read per event into one
 * read every few seconds, still showing the latest state.
 * `last`: start of the previous read (null: none yet); `inFlight`: a read has not returned.
 * Returns `{ run: true }` to read now, else `{ run: false, delayMs }`: ask again after it.
 */
export const REREAD_MIN_GAP_MS = 5000;
export const REREAD_BUSY_RETRY_MS = 500;

/** @param {RereadState} input @returns {{run: boolean, delayMs: number}} */
export function rereadDecision({ last, now, inFlight, minGapMs = REREAD_MIN_GAP_MS }) {
  const gapLeft = last === null || last === undefined ? 0 : Math.max(0, last + minGapMs - now);
  if (inFlight) return { run: false, delayMs: Math.max(gapLeft, REREAD_BUSY_RETRY_MS) };
  if (gapLeft > 0) return { run: false, delayMs: gapLeft };
  return { run: true, delayMs: 0 };
}


/**
 * A gate for the rereads a view does after `odea:change`. `request(scope)`: a user's own
 * action (no `scope.stream`) reads at once; the stream's signals go through `rereadDecision`
 * (one read in flight, at least `minGapMs` between starts, one read waiting its turn, which
 * fetches the latest state). `run()` returns the promise of the read.
 */
/** @param {RereadGateOptions} input @returns {{request: (s: ChangeScope|null|undefined) => Promise<void>|undefined}} */
export function createRereadGate({ run, minGapMs = REREAD_MIN_GAP_MS, now = () => Date.now(),
  setTimer = (fn, ms) => setTimeout(fn, ms) }) {
  /** @type {number|null} */
  let last = null;
  let inFlight = false;
  let waiting = false;
  async function start() {
    last = now();
    inFlight = true;
    try { await run(); } finally { inFlight = false; }
  }
  /** @param {ChangeScope|null|undefined} scope */
  function request(scope) {
    if (!(scope && scope.stream)) return start();
    const d = rereadDecision({ last, now: now(), inFlight, minGapMs });
    if (d.run) return start();
    if (waiting) return undefined;
    waiting = true;
    setTimer(() => { waiting = false; request(scope); }, d.delayMs);
    return undefined;
  }
  return { request };
}
