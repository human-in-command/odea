export interface ChangeScope {
  threads: boolean;
  pourtoi: boolean;
  sessions: boolean;
  network: boolean;
  thread: number | string | null;
  stream?: boolean;
  newMessage?: boolean;
  receiptUpdated?: boolean;
  families?: string[];
  only?: number[];
  messageIds?: number[];
  catchUp?: boolean;
}

export interface PartialScope {
  threads?: boolean;
  pourtoi?: boolean;
  sessions?: boolean;
  network?: boolean;
  thread?: number | string | null;
  stream?: boolean;
  newMessage?: boolean;
  receiptUpdated?: boolean;
  families?: string[];
  messageIds?: number[];
  catchUp?: boolean;
}

export interface ChangeBody {
  thread_id?: number;
}

export interface AffectedContext {
  vue?: string | null;
  filOuvert?: number | null;
  docFil?: number | null;
}

export interface RereadState {
  last: number | null;
  now: number;
  inFlight: boolean;
  minGapMs?: number;
}

export interface RereadGateOptions {
  run: () => Promise<void> | void;
  minGapMs?: number;
  now?: () => number;
  setTimer?: (fn: () => void, ms: number) => unknown;
  clearTimer?: (id: unknown) => void;
  isUrgent?: (scope: ChangeScope | null | undefined) => boolean;
  deferred?: () => boolean;
}

const RIEN: ChangeScope = { threads: false, pourtoi: false, sessions: false, network: false, thread: null };
const scope = (x: PartialScope): ChangeScope => ({ ...RIEN, ...x });

const ACTIONS: Array<[string, RegExp, PartialScope]> = [
  ['*', /^\/api\/v3\/ui\/threads\/(\d+)\/pin$/, { threads: true, pourtoi: true }],
  ['POST', /^\/api\/v3\/ui\/threads\/(\d+)\/(?:leave|join)$/, { threads: true, pourtoi: true, thread: 1 }],
  ['POST', /^\/api\/v3\/admin\/threads\/(\d+)\/(?:close|reopen|rename|goal(?:\/confirm)?)$/,
    { threads: true, pourtoi: true, thread: 1 }],
  ['PUT', /^\/api\/v3\/ui\/threads\/(\d+)\/access$/, { threads: true, thread: 1 }],
  ['PUT', /^\/api\/v3\/ui\/threads\/(\d+)\/steps$/, { threads: true, thread: 1 }],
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

export function actionScope(methodName: string | null | undefined, filePath: string | null | undefined, body: ChangeBody | null | undefined): ChangeScope | null {
  const m = String(methodName || 'GET').toUpperCase();
  if (m === 'GET' || m === 'HEAD') return null;
  const route = String(filePath || '').split('?')[0];
  for (const [meth, reason, x] of ACTIONS) {
    if (meth !== '*' && meth !== m) continue;
    const r = reason.exec(route);
    if (!r) continue;
    let thread: number | string | null = x.thread === undefined ? null : x.thread;
    if (thread === 1) thread = Number(r[1]);
    else if (thread === 'corps') {
      const id = body ? body.thread_id : undefined;
      thread = typeof id === 'number' && Number.isInteger(id) ? id : '*';
    }
    return scope({ ...x, thread });
  }
  return null;
}

export interface GoneDeck {
  id: number;
  thread?: number;
}

export function goneDecks(method: string, filePath: string, body: unknown, reply: unknown): GoneDeck[] {
  if (method !== 'POST') return [];
  const route = String(filePath).split('?')[0];
  const sent = /^\/api\/v3\/ui\/threads\/(\d+)\/decks\/(\d+)\/feedback$/.exec(route);
  if (sent) return [{ id: Number(sent[2]), thread: Number(sent[1]) }];
  if (route !== '/api/v3/ui/documents/file') return [];
  const { ids = [] } = ((body || {}) as { ids?: number[] });
  const { newer, unknown } = ((reply || {}) as { newer?: number[] | null; unknown?: number[] | null });
  const stayed = new Set([...(newer || []), ...(unknown || [])]);
  return ids.filter((id) => !stayed.has(id)).map((id) => ({ id }));
}

export const THREAD_ROUTES = Object.freeze(['messages', 'thread', 'documents', 'attachments',
  'decks', 'permissions', 'secrets']);

const FAMILY_ROUTES: Readonly<Record<string, string[]>> = Object.freeze({
  message: ['messages', 'thread'],
  permission: ['permissions'],
  secret: ['secrets'],
  deck: ['documents', 'attachments', 'decks'],
  session: ['thread', 'permissions'],
});

export function threadRoutes(families?: string[] | null): Set<string> {
  if (!families || !families.length || !families.every((f) => Object.hasOwn(FAMILY_ROUTES, f))) {
    return new Set(THREAD_ROUTES);
  }
  return new Set(families.flatMap((f) => FAMILY_ROUTES[f]));
}

export function messageRoutes(added: object[], done: Set<string>): string[] {
  const messages = added as Array<{ kind?: unknown; files?: unknown }>;
  const wanted = messages.some((m) => m.kind === 'system') ? FAMILY_ROUTES.deck
    : messages.some((m) => Array.isArray(m.files) && m.files.length > 0) ? ['attachments'] : [];
  return wanted.filter((r) => !done.has(r));
}

export function createRouteReader(read: (routes: Set<string>, acted: boolean) => Promise<void> | void) {
  const pending = (new Set<string>());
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
  return function request(routes: Iterable<string>, byUser = false): Promise<void> | null {
    const wanted = [...routes];
    // Empty routes must not carry byUser over to a later read.
    if (!wanted.length) return null;
    for (const r of wanted) pending.add(r);
    acted = acted || byUser;
    return running ? null : drain();
  };
}

export function mergeScopes(first: PartialScope | null | undefined, second: PartialScope | null | undefined): ChangeScope | null {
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

export function affectedViews(p: ChangeScope | null | undefined, { vue: view, filOuvert: openThread = null, docFil: threadDoc = null }: AffectedContext = {}): Set<string> {
  const v = new Set<string>();
  if (!p) return v;
  if (p.pourtoi) v.add('pourtoi');
  const keyStroke = (id: number | null) => p.thread !== null && id !== null && (p.thread === '*' || p.thread === id);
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

export function rereadDecision({ last, now, inFlight, minGapMs = REREAD_MIN_GAP_MS }: RereadState): { run: boolean; delayMs: number } {
  const gapLeft = last === null || last === undefined ? 0 : Math.max(0, last + minGapMs - now);
  if (inFlight) return { run: false, delayMs: Math.max(gapLeft, REREAD_BUSY_RETRY_MS) };
  if (gapLeft > 0) return { run: false, delayMs: gapLeft };
  return { run: true, delayMs: 0 };
}

export function shouldDeferStreamChange(scope: ChangeScope | null | undefined, hidden: boolean): boolean {
  return Boolean(hidden && scope && scope.stream);
}

export function createHiddenStreamTracker(): { recordIfDeferred: (key: string, scope: ChangeScope | null | undefined, hidden: boolean) => boolean; consumeDeferred: (coveredKeys?: Iterable<string>) => string[]; hasDeferred: () => boolean; clear: () => void } {
  const deferredKeys = new Set<string>();

  function recordIfDeferred(key: string, scope: ChangeScope | null | undefined, hidden: boolean): boolean {
    if (!shouldDeferStreamChange(scope, hidden)) return false;
    deferredKeys.add(key);
    return true;
  }

  function consumeDeferred(coveredKeys: Iterable<string> = []): string[] {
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

export function createRereadGate({ run, minGapMs = REREAD_MIN_GAP_MS, now = () => Date.now(),
  setTimer = (fn, ms) => setTimeout(fn, ms), clearTimer = (id) => clearTimeout(id as ReturnType<typeof setTimeout>),
  isUrgent = () => false, deferred = () => false }: RereadGateOptions): { request: (s: ChangeScope | null | undefined) => Promise<void> | undefined; noteExternalRun: () => void; hasDeferred: () => boolean } {
  let last: number | null = null;
  let inFlight = false;
  let waiting = false;
  let timerId: unknown = null;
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
  function request(scope: ChangeScope | null | undefined) {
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
