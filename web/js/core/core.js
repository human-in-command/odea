/*
 * Odea v2 — the user's interface, core.js:
 * Shared core hub: re-exports DOM/time helpers (`core-dom.js`) and labels/identity helpers
 * (`core-ident.js`), provides model pill/label helpers, SPA navigation, authenticated API
 * calls, reconnection probing, action change signalling, pagination, and error rendering.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { h } from './core-dom.js';
import { tp } from '../i18n/i18n-pure.js';
import { shouldRenavigateSamePath } from './anchor-pure.js';
import { appEl, current, docRef, showLock, threadId } from '../shell/state.js';
import { mergeScopes, actionScope, affectedViews } from './change-pure.js';
import { probeDelay, actionFailure, unavailable, bannerText } from './reconnect-pure.js';
import { createReader, formatApiError, recordServerClock } from './core-pure.js';
import { briefLabel, modelPill } from '../participants/model-pure.js';
import { recordCallFront } from './telemetry.js';
import { loadFilter, withContextParam } from './context-filter-pure.js';
import { keepWindowFrame, linkOpensIn } from './paths-pure.js';

export {
  $, $$, ageS, ago, agoView, appendAll, clear, copyButton, copyNotice, copyText,
  fmtHM, fmtHMS, h, ifText, lifeAgeS, now, parse, plural, recordServerClock, span,
  svgIcon, timeDateWhen, viewText, when,
} from './core-dom.js';

export {
  byRepo, clearTints, DECISION_KIND, doSessionName, editorialSlotColors, ENROLL_STATE,
  hasRepo, HUMAN_TYPE, humanAgent, ident, identText, machineLabel, ORDER_STATE,
  PL_SESSION_STATE, repoHead, SESSION_STATE, sessionAddress, sessionNameEl, sessionState,
  sessionStyle, statePill, statePoint, tag, textPresence, THREAD_STATE, toolLabel,
  toolName,
} from './core-ident.js';

// -- the model of a session, as a short label ---------------------------------------------

/**
 * The short label of a model: its declared `libelle` (catalogue entry), otherwise "Sonnet
 * 5.5" for a Claude identifier, otherwise the last segment. The rule is that of the pill
 * (`model-pure.js::briefLabel`): a model is written the same everywhere.
 * @param {Parameters<typeof briefLabel>[0]} m
 * @returns {string}
 */
export function modelLabel(m) { return briefLabel(m); }

/**
 * THE level / model pill of a session, written the same everywhere (rule: model-pure.js):
 * when Odea's resolved cognitive level is known, shows the translated tier label
 * ("Avancé" / "Advanced") with the raw model + reasoning effort on hover; otherwise falls
 * back to "Sonnet 5.5 · medium" (or the model alone if effort is unknown). Returns null when
 * neither model nor level is known.
 * @param {Parameters<typeof modelPill>[0]} model
 * @param {Parameters<typeof modelPill>[1]} effort
 * @param {Parameters<typeof modelPill>[2]} [level]
 * @returns {HTMLElement | null}
 */
export function modelBadge(model, effort, level = null) {
  const p = modelPill(model, effort, level);
  if (!p) return null;
  if (p.niveau) {
    return h('span', {
      class: 'tag modele ppl-niveau',
      text: p.niveau.label,
      title: p.titre,
      'aria-label': p.titre,
    });
  }
  return h('span', { class: 'tag modele', title: p.titre },
    p.modele, p.effort ? h('span', { class: 'eff', text: ` · ${p.effort}` }) : null);
}

// -- API & navigation ---------------------------------------------------------------------

class ApiError extends Error {
  /**
   * @param {number} status
   * @param {any} body The error body of the server (`why`, `what_to_do`, `error`), or null.
   */
  constructor(status, body) {
    super((body && body.why) || tp('core.error_status', { status }));
    this.status = status;
    this.body = body || {};
  }
}

/**
 * Go to a screen: a real path (`/threads/118`), put in history; app.js listens to
 * "odea:navigation" (and popstate for Back) and renders the screen.
 * @param {string} filePath
 * @param {boolean} [replaceBlock]
 */
export function navigate(filePath, replaceBlock) {
  // A thread window shows its own thread only: any other screen or thread opens in a new tab.
  if (linkOpensIn(filePath, location.pathname, location.search) === 'tab') {
    window.open(filePath, '_blank', 'noopener');
    return;
  }
  filePath = keepWindowFrame(location.pathname, location.search, filePath);
  const currentPath = location.pathname + location.search + location.hash;
  if (currentPath === filePath) {
    if (!shouldRenavigateSamePath(currentPath, filePath)) return;
    dispatchEvent(new Event('odea:navigation'));
    return;
  }
  history[replaceBlock ? 'replaceState' : 'pushState'](null, '', filePath);
  dispatchEvent(new Event('odea:navigation'));
}

/**
 * call(): reading a response, its retries and, on a weak network, merging identical GETs in
 * flight and the timeout of poll reads, conditional revalidation (memorized ETag, 304
 * replayed from memory). The mechanics live in core-pure.js, tested without DOM; the resume
 * banner (probe, below) stays here.
 */
export const call = createReader({
  // The pure layer cannot name DOM types: its init has the same fields as a `RequestInit`.
  fetch: (filePath, query) => fetch(filePath, /** @type {RequestInit} */ (query)),
  unavailable, actionFailure, awaitResume, ApiError,
  recordDate: recordServerClock,
  recordCall: recordCallFront,
});

// -- reconnection -------------------------------------------------------------------------

/** @type {Promise<void> | null} */
let resumption = null;

/** Odea is unavailable and the interface is waiting for it to return. */
export function inResumption() { return resumption !== null; }

/**
 * @param {number} status
 * @returns {Promise<void>}
 */
function awaitResume(status) {
  if (!resumption) resumption = probe(status);
  return resumption;
}

/** @param {number} status */
async function probe(status) {
  const banner = h('div', { id: 'bandeau-reprise', class: 'resume-banner', role: 'status',
    text: bannerText(status) });
  document.body.appendChild(banner);
  for (let n = 0; ; n++) {
    await new Promise((r) => setTimeout(r, probeDelay(n)));
    let s = 0;
    /** @type {any} */ // the health answer: only `unavailable()` reads it
    let d = null;
    try {
      const r = await fetch('/api/v3/health', { cache: 'no-store' });
      s = r.status;
      try { d = await r.json(); } catch (e) { d = null; }
    } catch (e) { s = 0; }
    if (!unavailable(s, d)) break;
  }
  banner.remove();
  resumption = null;
  window.dispatchEvent(new CustomEvent('odea:reprise'));
}

// Expired session: after the first 401, no authenticated call leaves anymore until unlocking
// (showApp -> reopenApi).
let cutSession = false;
let riseSession = false;
export function reopenApi() { cutSession = false; riseSession = true; }
function cutoff() {
  cutSession = true;
  if (riseSession) showLock(tp('core.session_ended_lock'));
}
function localRefusal() {
  return new ApiError(401, { error: 'interface_locked', why: tp('core.session_ended'),
    what_to_do: tp('core.enter_code') });
}

/**
 * The generated route key of a call: `'GET /api/v3/ui/people'` for the method and the path
 * (its query string left out). A path built at run time is only a `string`: no key.
 * @template {string} M
 * @template {string} P
 * @typedef {P extends `${infer Base}?${string}` ? `${M} ${Base}` : `${M} ${P}`} RouteKey
 */

/**
 * The routes whose answer `api()` types from `api.generated.d.ts` today: the calls of the core,
 * of the app shell and of "For You". A folder adds the keys of its own routes here when it types its calls
 * (until then the answer stays `any`, so no other folder sees its errors move).
 * @typedef {'GET /api/v3/ui/version' | 'GET /api/v3/admin/enrollments' | 'GET /api/v3/machines'
 *   | 'GET /api/v3/ui/catalog' | 'GET /api/v3/ui/overview' | 'GET /api/v3/ui/sessions'
 *   | 'GET /api/v3/ui/launch' | 'GET /api/v3/ui/settings/auto-handoff'
 *   | 'POST /api/v3/ui/sessions/terminate' | 'POST /api/v3/ui/sessions/handoffs'
 *   | 'PUT /api/v3/ui/settings/auto-handoff' | 'GET /api/v3/ui/for-you'
 *   | 'GET /api/v3/ui/silent-sessions' | 'POST /api/v3/ui/answer'
 *   | 'POST /api/v3/ui/machines/choices' | 'POST /api/v3/ui/message'
 *   | 'POST /api/v3/ui/reconnects' | 'POST /api/v3/ui/remind' | 'GET /api/v3/ui/availabilities'
 *   | 'GET /api/v3/ui/spaces' | 'GET /api/v3/ui/logins'
 *   | 'GET /api/v3/ui/recent' | 'GET /api/v3/ui/documents' | 'GET /api/v3/ui/auth-factors'
 *   | 'GET /api/v3/admin/overview' | 'GET /api/v3/admin/machines'
 *   | 'GET /api/v3/admin/telemetry/functional' | 'POST /api/v3/ui/account/code'
 *   | 'POST /api/v3/ui/passkeys/options' | 'POST /api/v3/ui/passkeys/register'} TypedRoute
 */

/**
 * The answer of `api(method, path)`: the generated type of the route when the path is a
 * literal of `TypedRoute`; otherwise `any`, on purpose: a built path (an id in it) has no key,
 * and the callers of the other folders are typed with their own folder.
 * @template {string} M
 * @template {string} P
 * @typedef {RouteKey<M, P> extends TypedRoute
 *   ? import('../../../tests/front/types/api.generated.js').Routes[RouteKey<M, P>] : any} ApiReply
 */

/**
 * Authenticated call: a 401 brings back to the code screen. A successful call that changes a
 * state signals the change. `opts`: the options of `call` (`{delayMs}`, the timeout of a
 * poll). The answer has the generated type of the route (`ApiReply`).
 * @template {string} M
 * @template {string} P
 * @param {M} method
 * @param {P} path
 * @param {any} [body] the JSON body of the route (any shape; typed with the routes' request types later)
 * @param {import('./core-pure.js').ReadOptions} [opts]
 * @returns {Promise<ApiReply<M, P>>}
 */
export async function api(method, path, body, opts) {
  if (cutSession) throw localRefusal();
  // The Work / Personal filter travels with every read: the server filters its lists.
  const sent = method === 'GET' ? withContextParam(path, loadFilter(globalThis.localStorage)) : path;
  let r;
  try {
    r = await call(method, sent, body, opts);
  } catch (e) {
    if (e.status === 401) cutoff();
    throw e;
  }
  signal(actionScope(method, sent, body));
  return r;
}

/**
 * A raw-body file (an attachment, one file per request, without multipart). Like api(): a
 * 401 brings back to the code screen, a success signals the action. Returns the response
 * JSON.
 * @param {string} path
 * @param {File} file
 * @returns {Promise<any>} the JSON the server answers (its shape depends on the route)
 */
export async function sendFile(path, file) {
  if (cutSession) throw localRefusal();
  /** @type {Response} */
  let res;
  try {
    res = await fetch(path, { method: 'POST', credentials: 'same-origin', cache: 'no-store',
      headers: { 'X-Odea-Interface': '1',
        'Content-Type': file.type || 'application/octet-stream' }, body: file });
  } catch (e) {
    throw new ApiError(0, { error: 'reseau', why: tp('core.agora_unresponsive'),
      what_to_do: tp('core.check_network') });
  }
  let data = null;
  try { data = await res.json(); } catch (e) { data = null; }
  if (!res.ok) {
    if (res.status === 401) cutoff();
    throw new ApiError(res.status, data);
  }
  signal(actionScope('POST', path, undefined));
  return data;
}

/**
 * The bytes of an authenticated resource (an attachment), as a Blob: an `<img>` tag does not
 * send the interface header.
 */
/**
 * @param {string} path
 * @returns {Promise<Blob>}
 */
export async function readFile(path) {
  if (cutSession) throw localRefusal();
  /** @type {Response} */
  let res;
  try {
    res = await fetch(path, { credentials: 'same-origin', cache: 'no-store',
      headers: { 'X-Odea-Interface': '1' } });
  } catch (e) {
    throw new ApiError(0, { error: 'reseau', why: tp('core.agora_unresponsive'),
      what_to_do: tp('core.retry_shortly') });
  }
  if (!res.ok) {
    /** @type {unknown} */
    let data = null;
    try { data = await res.json(); } catch (e) { data = null; }
    if (res.status === 401) cutoff();
    throw new ApiError(res.status, data);
  }
  return res.blob();
}

// -- after an action ----------------------------------------------------------------------

const SIGNAL_MS = 80;
/** @type {import('./change-pure.js').ChangeScope | null} */
let waitingInScope = null;
/** @type {ReturnType<typeof setTimeout> | undefined} */
let signalTimer;

/**
 * Signals a change of scope `p` (null: nothing). For an action that does not go through the
 * API (following a thread, stored in this browser).
 * @param {import('./change-pure.js').PartialScope | null | undefined} p
 */
export function signal(p) {
  if (!p) return;
  waitingInScope = mergeScopes(waitingInScope, p);
  clearTimeout(signalTimer);
  signalTimer = setTimeout(() => {
    const detail = waitingInScope;
    waitingInScope = null;
    window.dispatchEvent(new CustomEvent('odea:change', { detail }));
  }, SIGNAL_MS);
}

/**
 * Wires the view `key` ('liste', 'fil', 'pourtoi', 'sessions', 'reseau', 'document') to the
 * signal: `reread(scope)` when an action touches it, according to the screen of the moment.
 * To be called at module load of the view.
 * @param {string} key
 * @param {(scope: import('./change-pure.js').ChangeScope) => unknown} reread
 */
export function afterAction(key, reread) {
  window.addEventListener('odea:change', (ev) => {
    if (appEl.hidden) return;
    // state.js keeps these three untyped for now (shell folder)
    const ref = /** @type {{ fil?: number | null } | null} */ (docRef);
    const ctx = { vue: /** @type {string | null} */ (current),
      filOuvert: /** @type {number | null} */ (threadId), docFil: ref ? ref.fil ?? null : null };
    if (affectedViews(/** @type {CustomEvent} */ (ev).detail, ctx).has(key)) reread(/** @type {CustomEvent} */ (ev).detail);
  });
}

/**
 * All pages of a paginated list (10 at most: lists are short). `opts`: the options of `api`
 * (`{delayMs}`, the timeout of a poll). `total` is the first page's; null when the server
 * gave none. `unread` is the union of the pages' `unread` parts, each once.
 * @param {string} path
 * @param {import('./core-pure.js').ReadOptions} [opts]
 */
export async function all(path, opts) {
  /** @type {any[]} */ // the items of any list route: typed by the caller's folder
  const items = [];
  /** @type {any[]} */ // unread parts of any list route, merged once per code
  const unread = [];
  /** @type {string | null} */
  let cursor = null;
  /** @type {number | null} */
  let total = null;
  for (let i = 0; i < 10; i++) {
    const separator = path.includes('?') ? '&' : '?';
    /** @type {any} */ // a page of any list route: its folder types it
    const page = await api('GET', path + separator + 'limit=200' +
                           (cursor ? '&after=' + encodeURIComponent(cursor) : ''), undefined, opts);
    if (i === 0 && typeof page.total === 'number') total = page.total;
    items.push(...page.items);
    if (Array.isArray(page.unread)) {
      for (const part of page.unread) if (!unread.includes(part)) unread.push(part);
    }
    if (!page.has_more || !page.next_cursor) return { items, page, total, complete: true, unread };
    cursor = page.next_cursor;
  }
  return { items, page: null, total, complete: false, unread };
}

/**
 * @param {Parameters<typeof formatApiError>[0]} e
 * @returns {HTMLElement}
 */
export function errorBox(e) {
  const { why, whatToDo } = formatApiError(e);
  const box = h('div', { class: 'error-line', role: 'alert', text: why });
  if (whatToDo) box.appendChild(h('div', { class: 'faint', text: whatToDo }));
  return box;
}
