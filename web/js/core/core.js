
import { h } from './core-dom.js';
import { tp } from '../i18n/i18n-pure.js';
import { shouldRenavigateSamePath } from './anchor-pure.js';
import { appEl, current, docRef, showLock, threadId } from '../shell/state.js';
import { mergeScopes, actionScope, goneDecks, affectedViews, createHiddenStreamTracker } from './change-pure.js';
import { probeDelay, actionFailure, unavailable, bannerText } from './reconnect-pure.js';
import { createReader, formatApiError, recordServerClock } from './core-pure.js';
import { briefLabel, modelPill } from '../participants/model-pure.ts';
import { recordCallFront } from './telemetry.js';
import { loadFilter, withContextParam } from './context-filter-pure.js';
import { keepWindowFrame, linkOpensIn } from './paths-pure.js';

export {
  $, $$, ageS, ago, agoView, appendAll, clear, copyButton, copyNotice, copyText, textNotice,
  fmtHM, fmtHMS, h, ifText, lifeAgeS, now, parse, plural, recordServerClock, span,
  svgIcon, timeDateWhen, viewText, when,
} from './core-dom.js';

export {
  byRepo, clearTints, DECISION_KIND, doSessionName, ENROLL_STATE,
  hasRepo, HUMAN_TYPE, humanAgent, ident, identText, machineLabel, ORDER_STATE,
  PL_SESSION_STATE, repoHead, SESSION_STATE, sessionAddress, sessionNameEl, sessionState,
  sessionStyle, statePill, statePoint, tag, textPresence, THREAD_STATE, toolLabel,
  toolName,
} from './core-ident.js';

/**
 * @param {Parameters<typeof briefLabel>[0]} m
 * @returns {string}
 */
export function modelLabel(m) { return briefLabel(m); }

/**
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

class ApiError extends Error {
  /**
   * @param {number} status
   * @param {any} body
   */
  constructor(status, body) {
    super((body && body.why) || tp('core.error_status', { status }));
    this.status = status;
    this.body = body || {};
  }
}

/**
 * @param {string} filePath
 * @param {boolean} [replaceBlock]
 */
export function navigate(filePath, replaceBlock) {
  // Thread windows only show their own thread; other routes open in a new tab.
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

export const call = createReader({
  // Pure layer cannot name DOM RequestInit.
  fetch: (filePath, query) => fetch(filePath, /** @type {RequestInit} */ (query)),
  unavailable, actionFailure, awaitResume, ApiError,
  recordDate: recordServerClock,
  recordCall: recordCallFront,
});

/** @type {Promise<void> | null} */
let resumption = null;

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
    /** @type {any} */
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

// After the first 401, block authenticated calls until unlock (reopenApi).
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
 * @template {string} M
 * @template {string} P
 * @typedef {P extends `${infer Base}?${string}` ? `${M} ${Base}` : `${M} ${P}`} RouteKey
 */

/**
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
 * @template {string} M
 * @template {string} P
 * @typedef {RouteKey<M, P> extends TypedRoute
 *   ? import('../../../tests/front/types/api.generated.js').Routes[RouteKey<M, P>] : any} ApiReply
 */

/**
 * @template {string} M
 * @template {string} P
 * @param {M} method
 * @param {P} path
 * @param {any} [body]
 * @param {import('./core-pure.js').ReadOptions} [opts]
 * @returns {Promise<ApiReply<M, P>>}
 */
export async function api(method, path, body, opts) {
  if (cutSession) throw localRefusal();
  // Attach active space filter to GETs so the server filters lists.
  const sent = method === 'GET' ? withContextParam(path, loadFilter(globalThis.localStorage)) : path;
  let r;
  try {
    r = await call(method, sent, body, opts);
  } catch (e) {
    if (e.status === 401) cutoff();
    throw e;
  }
  const decks = goneDecks(method, sent, body, r);
  if (decks.length) globalThis.window?.dispatchEvent?.(new CustomEvent('odea:decks-gone', { detail: decks }));
  signal(actionScope(method, sent, body));
  return r;
}

/**
 * @param {string} path
 * @param {File} file
 * @returns {Promise<any>}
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

// Fetch as Blob because <img> tags cannot send X-Odea-Interface.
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

const SIGNAL_MS = 80;
/** @type {import('./change-pure.js').ChangeScope | null} */
let waitingInScope = null;
/** @type {ReturnType<typeof setTimeout> | undefined} */
let signalTimer;

/**
 * @param {import('./change-pure.js').PartialScope | null | undefined} p
 */
export function signal(p) {
  if (!p) return;
  waitingInScope = mergeScopes(waitingInScope, p);
  clearTimeout(signalTimer);
  signalTimer = setTimeout(() => {
    const detail = waitingInScope;
    waitingInScope = null;
    globalThis.window?.dispatchEvent?.(new CustomEvent('odea:change', { detail }));
  }, SIGNAL_MS);
}

const hiddenStream = createHiddenStreamTracker();
/** @type {Map<string, (scope: import('./change-pure.js').ChangeScope) => unknown>} */
const actionListeners = new Map();

/**
 * @param {string} key
 * @param {(scope: import('./change-pure.js').ChangeScope) => unknown} reread
 */
export function afterAction(key, reread) {
  actionListeners.set(key, reread);
  window.addEventListener('odea:change', (ev) => {
    if (appEl.hidden) return;
    const detail = /** @type {import('./change-pure.js').ChangeScope | null | undefined} */ (
      /** @type {CustomEvent} */ (ev).detail);
    // state.js keeps current/threadId/docRef untyped in shell.
    const ref = /** @type {{ fil?: number | null } | null} */ (docRef);
    const ctx = { vue: /** @type {string | null} */ (current),
      filOuvert: /** @type {number | null} */ (threadId), docFil: ref ? ref.fil ?? null : null };
    if (!affectedViews(detail, ctx).has(key)) return;
    if (hiddenStream.recordIfDeferred(key, detail, document.hidden)) return;
    reread(/** @type {import('./change-pure.js').ChangeScope} */ (detail));
  });
}

/** @param {Iterable<string>} coveredKeys */
export function replayUncoveredStreamChanges(coveredKeys) {
  for (const key of hiddenStream.consumeDeferred(coveredKeys)) {
    const reread = actionListeners.get(key);
    if (reread) reread({ threads: false, pourtoi: false, sessions: false, network: false, thread: null, stream: true });
  }
}

/**
 * @param {string} path
 * @param {import('./core-pure.js').ReadOptions} [opts]
 */
export async function all(path, opts) {
  /** @type {any[]} */
  const items = [];
  /** @type {any[]} */
  const unread = [];
  /** @type {string | null} */
  let cursor = null;
  /** @type {number | null} */
  let total = null;
  for (let i = 0; i < 10; i++) {
    const separator = path.includes('?') ? '&' : '?';
    /** @type {any} */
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
