// @ts-check
/*
 * Odea v2 — the user's interface, telemetry-pure.js:
 * light auditor of main thread freezes (`longtask` and event loop drift), of API call waits
 * (client vs server `Server-Timing` vs SQLite wait) and of screen renderings.
 *
 * 100% pure (zero DOM, zero network), tested by tests/front/core/telemetry-freeze-and-timing.test.mjs.
 * The reading of the raw reports lives in telemetry-parse-pure.js, re-exported here.
 */

import { tp } from '../i18n/i18n-pure.js';
import {
  JS_ERROR_MAX_MESSAGE_LEN, LOOP_FREEZE_THRESHOLD_MS, isTelemetryRoute, normalizeFrontRoute,
  sanitizeErrorFilename, sanitizeErrorText,
} from './telemetry-parse-pure.js';

/** @typedef {import('./telemetry-parse-pure.js').ServerTiming} ServerTiming */
/** @typedef {import('./telemetry-parse-pure.js').FrameEntry} FrameEntry */

export {
  JS_ERROR_MAX_MESSAGE_LEN, LOOP_STEP_MS, evaluateLoopDrift, extractRejectionMessage,
  formatSelectAction, imageSummary, isTelemetryRoute, normalizeFrontRoute, readServerTiming,
  sanitizeErrorFilename, sanitizeErrorText,
} from './telemetry-parse-pure.js';

export const LONGTASK_THRESHOLD_MS = 60;
const SLOW_CALL_THRESHOLD_MS = 300;
const SLOW_RENDER_THRESHOLD_MS = 80;
export const JS_ERROR_MAX_PER_MINUTE = 10;
export const JS_ERROR_WINDOW_MS = 60000;

const MAX_RECENTS = 60;
const MAX_SEND_QUEUE = 80;
const MAX_ROUTES_CLIENT = 80;
const SAMPLE_WINDOW = 120;

/**
 * One event of the audit, as the server stores it. The fields are those of its kind: a call
 * has its server timing, a JS error its file and position.
 * @typedef {object} TelemetryEvent
 * @property {string} genre
 * @property {number} [duree_ms]
 * @property {string} vue
 * @property {string} cible
 * @property {string} detail
 * @property {string} ts
 * @property {number} [status]
 * @property {string} [kind]
 * @property {string} [filename]
 * @property {number} [lineno]
 * @property {number} [colno]
 * @property {number} [serveur_ms]
 * @property {number} [db_wait_ms]
 * @property {number} [reseau_ms]
 */


/**
 * One API call as the browser reports it (`noterAppel`).
 * @typedef {object} CallSample
 * @property {string} [method]
 * @property {string} [path]
 * @property {number} [status]
 * @property {unknown} [dureeMs]
 * @property {boolean} [cache304]
 * @property {boolean} [delaiPoll]
 * @property {ServerTiming|null} [serverTiming]
 * @property {string|null} [vue]
 * @property {string} [ts]
 */


/**
 * The per-route counters of the current tab.
 * @typedef {object} RouteStat
 * @property {string} methode
 * @property {string} route
 * @property {number} appels
 * @property {number} cache304
 * @property {number} delaisPoll
 * @property {number} erreurs
 * @property {number[]} durees
 * @property {number} reseauMaxMs
 * @property {number} serveurMaxMs
 * @property {number} dbWaitMaxMs
 */

/**
 * The per-view counters of the current tab.
 * @typedef {object} ViewStat
 * @property {string} vue
 * @property {number} rendus
 * @property {number[]} durees
 */

/**
 * Everything the collector keeps for the current tab.
 * @typedef {object} FrontState
 * @property {number} freezesTotal
 * @property {number} freezeMaxMs
 * @property {number} slowCallsTotal
 * @property {number} pollDelaysTotal
 * @property {number} slowRendersTotal
 * @property {number} jsErrorsTotal
 * @property {TelemetryEvent[]} recentOnes
 * @property {TelemetryEvent[]} sendQueue
 * @property {Map<string, RouteStat>} byRoute
 * @property {Map<string, ViewStat>} byView
 * @property {number[]} jsErrorTimestamps
 * @property {Map<string, number>} jsErrorSeen
 * @property {() => number} nowMs
 */

/** @param {string} detail @returns {string} */
function normalizeRenderDetail(detail) {
  const clean = detail.trim();
  return clean ? clean.slice(0, 64) : 'montage + peinture rAF';
}

/**
 * Computes p50, p95 and max of a numeric list.
 * @param {unknown[]|null|undefined} values
 * @returns {{p50Ms: number, p95Ms: number, maxMs: number}}
 */
function frontPercentiles(values) {
  const sortBy = Array.from(values || [], Number).filter(Number.isFinite).sort((a, b) => a - b);
  if (!sortBy.length) return { p50Ms: 0, p95Ms: 0, maxMs: 0 };
  /** @param {number} p */
  const rank = (p) => {
    const idx = Math.max(0, Math.min(sortBy.length - 1, Math.ceil(p * sortBy.length) - 1));
    return Math.round(sortBy[idx] * 10) / 10;
  };
  return {
    p50Ms: rank(0.50),
    p95Ms: rank(0.95),
    maxMs: Math.round(sortBy[sortBy.length - 1] * 10) / 10,
  };
}

/**
 * Appends `val` to a window of at most `max` values, dropping the oldest.
 * @template T
 * @param {T[]} tab
 * @param {T} val
 * @param {number} max
 */
function pushBounded(tab, val, max) {
  tab.push(val);
  if (tab.length > max) tab.shift();
}

/**
 * A fresh collector state for the current tab.
 * @param {() => number} nowMs
 * @returns {FrontState}
 */
function newFrontState(nowMs) {
  return {
    freezesTotal: 0,
    freezeMaxMs: 0,
    slowCallsTotal: 0,
    pollDelaysTotal: 0,
    slowRendersTotal: 0,
    jsErrorsTotal: 0,
    recentOnes: [],      // latest notable events (most recent first)
    sendQueue: [],       // events to send up to the server
    byRoute: new Map(),
    byView: new Map(),
    jsErrorTimestamps: [],
    jsErrorSeen: new Map(),
    nowMs,
  };
}

/**
 * Keeps an event as notable: in the recent list, and in the queue sent to the server.
 * @param {FrontState} st
 * @param {TelemetryEvent} ev
 */
function addNotable(st, ev) {
  st.recentOnes.unshift(ev);
  if (st.recentOnes.length > MAX_RECENTS) st.recentOnes.pop();
  if (st.sendQueue.length >= MAX_SEND_QUEUE) st.sendQueue.shift();
  st.sendQueue.push(ev);
}

/**
 * Records a main thread freeze (long task or loop drift) when it reaches its threshold.
 * @param {FrontState} st
 * @param {string} kind
 * @param {unknown} durationMs
 * @param {string|null|undefined} view
 * @param {string|null|undefined} detail
 * @param {string|null|undefined} ts
 * @returns {TelemetryEvent|null}
 */
function recordFreeze(st, kind, durationMs, view, detail, ts) {
  const d = Math.round(Number(durationMs || 0) * 10) / 10;
  const threshold = kind === 'freeze_longtask' ? LONGTASK_THRESHOLD_MS : LOOP_FREEZE_THRESHOLD_MS;
  if (!Number.isFinite(d) || d < threshold) return null;
  st.freezesTotal++;
  if (d > st.freezeMaxMs) st.freezeMaxMs = d;
  /** @type {TelemetryEvent} */
  const ev = {
    genre: kind,
    duree_ms: d,
    vue: String(view || '—'),
    cible: kind === 'freeze_longtask' ? 'main-thread (longtask)' : 'boucle UI (timer)',
    detail: String(detail || ''),
    ts: ts || new Date().toISOString(),
  };
  addNotable(st, ev);
  return ev;
}

/**
 * The counters of one route, created on its first call; the oldest route leaves when the
 * table is full.
 * @param {FrontState} st
 * @param {string} key
 * @param {string} method
 * @param {string} route
 * @returns {RouteStat}
 */
function routeStatFor(st, key, method, route) {
  const known = st.byRoute.get(key);
  if (known) return known;
  if (st.byRoute.size >= MAX_ROUTES_CLIENT) {
    const oldest = st.byRoute.keys().next().value;
    if (oldest !== undefined) st.byRoute.delete(oldest);
  }
  /** @type {RouteStat} */
  const stat = {
    methode: String(method).toUpperCase(),
    route,
    appels: 0,
    cache304: 0,
    delaisPoll: 0,
    erreurs: 0,
    durees: [],
    reseauMaxMs: 0,
    serveurMaxMs: 0,
    dbWaitMaxMs: 0,
  };
  st.byRoute.set(key, stat);
  return stat;
}

/**
 * Records a call the client aborted because of a poll (`delaisPoll`).
 * @param {FrontState} st
 * @param {string} key
 * @param {number} d
 * @param {string|null|undefined} view
 * @param {string|undefined} ts
 * @returns {TelemetryEvent}
 */
function recordPollDelay(st, key, d, view, ts) {
  st.pollDelaysTotal++;
  /** @type {TelemetryEvent} */
  const ev = {
    genre: 'delai_poll',
    duree_ms: d,
    vue: String(view || '—'),
    cible: key,
    detail: tp('tel.poll_aborted'),
    status: 0,
    ts: ts || new Date().toISOString(),
  };
  addNotable(st, ev);
  return ev;
}

/**
 * Records a call at or over the slow threshold, with its server timing when there is one.
 * @param {FrontState} st
 * @param {{key: string, d: number, view: string|null|undefined, ts: string|undefined, status: number, srv: number|null, dbW: number|null, resMs: number|null}} call
 * @returns {TelemetryEvent}
 */
function recordSlowCall(st, { key, d, view, ts, status, srv, dbW, resMs }) {
  st.slowCallsTotal++;
  /** @type {TelemetryEvent} */
  const ev = {
    genre: 'appel_lent',
    duree_ms: d,
    vue: String(view || '—'),
    cible: key,
    detail: srv != null
      ? tp('tel.timing_detail', { srv, db: dbW ?? 0, res: resMs ?? 0 })
      : `statut ${status}`,
    status,
    ts: ts || new Date().toISOString(),
  };
  if (srv != null) ev.serveur_ms = srv;
  if (dbW != null) ev.db_wait_ms = dbW;
  if (resMs != null) ev.reseau_ms = resMs;
  addNotable(st, ev);
  return ev;
}

/**
 * Records one API call: its counters per route, its server timing, and the notable events
 * (a poll delay, or a call at the slow threshold). The calls of telemetry itself are not audited.
 * @param {FrontState} st
 * @param {CallSample} [sample]
 * @returns {TelemetryEvent|null}
 */
function recordCall(st, {
  method = 'GET',
  path = '/',
  status = 0,
  dureeMs: durationMs = 0,
  cache304 = false,
  delaiPoll: pollDelay = false,
  serverTiming = null,
  vue: view = '—',
  ts = '',
} = {}) {
  if (isTelemetryRoute(path)) return null;
  const route = normalizeFrontRoute(path);
  const key = `${String(method).toUpperCase()} ${route}`;
  const stat = routeStatFor(st, key, method, route);
  const d = Math.max(0, Math.round(Number(durationMs || 0) * 10) / 10);
  stat.appels++;
  if (cache304) stat.cache304++;
  if (pollDelay) stat.delaisPoll++;
  if (!pollDelay && (status === 0 || status >= 500)) stat.erreurs++;
  pushBounded(stat.durees, d, SAMPLE_WINDOW);

  const srv = serverTiming && serverTiming.totalMs != null
    ? Math.round(serverTiming.totalMs * 10) / 10 : null;
  const dbW = serverTiming && serverTiming.dbWaitMs != null
    ? Math.round(serverTiming.dbWaitMs * 10) / 10 : null;
  const resMs = srv != null ? Math.max(0, Math.round((d - srv) * 10) / 10) : null;
  if (srv != null && srv > stat.serveurMaxMs) stat.serveurMaxMs = srv;
  if (dbW != null && dbW > stat.dbWaitMaxMs) stat.dbWaitMaxMs = dbW;
  if (resMs != null && resMs > stat.reseauMaxMs) stat.reseauMaxMs = resMs;

  if (pollDelay) return recordPollDelay(st, key, d, view, ts);
  if (d >= SLOW_CALL_THRESHOLD_MS) {
    return recordSlowCall(st, { key, d, view, ts, status, srv, dbW, resMs });
  }
  return null;
}

/**
 * Records one screen rendering; a slow one is a notable event.
 * @param {FrontState} st
 * @param {string|null|undefined} view
 * @param {unknown} durationMs
 * @param {string|null|undefined} ts
 * @param {string} [detail]
 * @returns {TelemetryEvent|null}
 */
function recordRender(st, view, durationMs, ts, detail = '') {
  const name = String(view || '—');
  const d = Math.max(0, Math.round(Number(durationMs || 0) * 10) / 10);
  let stat = st.byView.get(name);
  if (!stat) {
    stat = { vue: name, rendus: 0, durees: [] };
    st.byView.set(name, stat);
  }
  stat.rendus++;
  pushBounded(stat.durees, d, SAMPLE_WINDOW);
  if (d >= SLOW_RENDER_THRESHOLD_MS) {
    st.slowRendersTotal++;
    /** @type {TelemetryEvent} */
    const ev = {
      genre: 'rendu_lent',
      duree_ms: d,
      vue: name,
      cible: `vue:${name}`,
      detail: normalizeRenderDetail(detail),
      ts: ts || new Date().toISOString(),
    };
    addNotable(st, ev);
    return ev;
  }
  return null;
}

/**
 * Forgets the JS errors older than the window, from the rate count and from the dedup table.
 * @param {FrontState} st
 * @param {number} cutoff
 */
function pruneJsErrors(st, cutoff) {
  while (st.jsErrorTimestamps.length > 0 && st.jsErrorTimestamps[0] <= cutoff) {
    st.jsErrorTimestamps.shift();
  }
  for (const [k, seenAt] of st.jsErrorSeen.entries()) {
    if (seenAt <= cutoff) st.jsErrorSeen.delete(k);
  }
}

/**
 * A JS error as the page reports it.
 * @typedef {object} JsErrorEvent
 * @property {string} [kind]
 * @property {string} [message]
 * @property {string} [filename]
 * @property {number} [lineno]
 * @property {number} [colno]
 * @property {string} [view]
 * @property {string} [ts]
 * @property {number} [nowMs]
 */

/**
 * Records a JS error: sanitized, rate limited per minute, and deduplicated within the window.
 * @param {FrontState} st
 * @param {JsErrorEvent} [event]
 * @returns {TelemetryEvent|null}
 */
function recordJSError(st, {
  kind = 'js_error',
  message = '',
  filename = '',
  lineno = 0,
  colno = 0,
  view = '—',
  ts = '',
  nowMs: nowOverride,
} = {}) {
  const now = typeof nowOverride === 'number' && Number.isFinite(nowOverride) ? nowOverride : st.nowMs();
  pruneJsErrors(st, now - JS_ERROR_WINDOW_MS);

  if (st.jsErrorTimestamps.length >= JS_ERROR_MAX_PER_MINUTE) {
    return null;
  }

  const normKind = kind === 'js_unhandled_rejection' ? 'js_unhandled_rejection' : 'js_error';
  const safeMsg = sanitizeErrorText(message, JS_ERROR_MAX_MESSAGE_LEN)
    || (normKind === 'js_unhandled_rejection' ? 'Unhandled promise rejection' : 'Script error');
  const safeFile = sanitizeErrorFilename(filename);
  const line = Number.isFinite(Number(lineno)) && Number(lineno) >= 0 ? Math.floor(Number(lineno)) : 0;
  const col = Number.isFinite(Number(colno)) && Number(colno) >= 0 ? Math.floor(Number(colno)) : 0;

  const dedupKey = `${normKind}|${safeMsg}|${safeFile}|${line}|${col}`;
  if (st.jsErrorSeen.has(dedupKey)) {
    return null;
  }

  st.jsErrorTimestamps.push(now);
  st.jsErrorSeen.set(dedupKey, now);
  st.jsErrorsTotal++;

  /** @type {TelemetryEvent} */
  const ev = {
    genre: normKind,
    kind: normKind,
    vue: String(view || '—'),
    cible: safeFile ? `${safeFile}:${line}:${col}` : normKind,
    detail: safeMsg,
    filename: safeFile,
    lineno: line,
    colno: col,
    ts: ts || new Date(now).toISOString(),
  };
  addNotable(st, ev);
  return ev;
}

/**
 * Takes up to `max` events out of the queue to send to the server.
 * @param {FrontState} st
 * @param {number} [max]
 * @returns {TelemetryEvent[]}
 */
function takeBatchToSend(st, max = 25) {
  if (!st.sendQueue.length) return [];
  return st.sendQueue.splice(0, max);
}

/**
 * Empties every counter and list of the current tab.
 * @param {FrontState} st
 */
function resetLocal(st) {
  st.freezesTotal = 0;
  st.freezeMaxMs = 0;
  st.slowCallsTotal = 0;
  st.pollDelaysTotal = 0;
  st.slowRendersTotal = 0;
  st.jsErrorsTotal = 0;
  st.recentOnes.length = 0;
  st.sendQueue.length = 0;
  st.jsErrorTimestamps.length = 0;
  st.jsErrorSeen.clear();
  st.byRoute.clear();
  st.byView.clear();
}

/**
 * The routes, the slowest first, with their percentiles.
 * @param {Map<string, RouteStat>} byRoute
 */
function summarizeRoutes(byRoute) {
  return Array.from(byRoute.values()).map((r) => {
    const p = frontPercentiles(r.durees);
    return {
      methode: r.methode,
      route: r.route,
      appels: r.appels,
      cache304: r.cache304,
      delaisPoll: r.delaisPoll,
      erreurs: r.erreurs,
      p50Ms: p.p50Ms,
      p95Ms: p.p95Ms,
      maxMs: p.maxMs,
      serveurMaxMs: r.serveurMaxMs,
      dbWaitMaxMs: r.dbWaitMaxMs,
      reseauMaxMs: r.reseauMaxMs,
    };
  }).sort((a, b) => (b.p95Ms - a.p95Ms) || (b.maxMs - a.maxMs) || (b.appels - a.appels));
}

/**
 * The views, the slowest first, with their percentiles.
 * @param {Map<string, ViewStat>} byView
 */
function summarizeViews(byView) {
  return Array.from(byView.values()).map((v) => {
    const p = frontPercentiles(v.durees);
    return { vue: v.vue, rendus: v.rendus, p50Ms: p.p50Ms, p95Ms: p.p95Ms, maxMs: p.maxMs };
  }).sort((a, b) => (b.maxMs - a.maxMs) || (b.p95Ms - a.p95Ms));
}

/**
 * The local report of the current tab: totals, the routes, the views, the recent events.
 * @param {FrontState} st
 */
function localSummary(st) {
  const routes = summarizeRoutes(st.byRoute);
  const views = summarizeViews(st.byView);
  return {
    freezesTotal: st.freezesTotal,
    freezeMaxMs: st.freezeMaxMs,
    appelsLentsTotal: st.slowCallsTotal,
    delaisPollTotal: st.pollDelaysTotal,
    rendusLentsTotal: st.slowRendersTotal,
    jsErrorsTotal: st.jsErrorsTotal,
    routes: routes.slice(0, 25),
    vues: views,
    recents: st.recentOnes.slice(0, 30),
  };
}

/**
 * Builds the in-memory collector of the current tab.
 * @param {{nowMs?: () => number}} [deps]
 */
export function createFrontCollector({ nowMs = () => Date.now() } = {}) {
  const st = newFrontState(nowMs);
  return {
    noterFreeze: (
      /** @type {string} */ kind,
      /** @type {unknown} */ durationMs,
      /** @type {string|null|undefined} */ view,
      /** @type {string|null|undefined} */ detail,
      /** @type {string|null|undefined} */ ts,
    ) => recordFreeze(st, kind, durationMs, view, detail, ts),
    noterAppel: (/** @type {CallSample|undefined} */ sample) => recordCall(st, sample),
    noterRendu: (
      /** @type {string|null|undefined} */ view,
      /** @type {unknown} */ durationMs,
      /** @type {string|null|undefined} */ ts,
      /** @type {string|undefined} */ detail,
    ) => recordRender(st, view, durationMs, ts, detail),
    recordJSError: (/** @type {JsErrorEvent|undefined} */ event) => recordJSError(st, event),
    prendreLotAEnvoyer: (/** @type {number|undefined} */ max) => takeBatchToSend(st, max),
    reinitialiserLocal: () => resetLocal(st),
    bilanLocal: () => localSummary(st),
  };
}
