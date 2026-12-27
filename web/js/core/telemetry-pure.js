// @ts-check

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
 * @typedef {object} TelemetryEvent
 * @property {string} [genre]
 * @property {number} [duree_ms]
 * @property {string} [vue]
 * @property {string} [cible]
 * @property {string} [detail]
 * @property {string} ts
 * @property {number} [status]
 * @property {string} [kind]
 * @property {string} [step]
 * @property {string} [view]
 * @property {string} [path]
 * @property {number} [duration_ms]
 * @property {string} [details]
 * @property {string} [filename]
 * @property {number} [lineno]
 * @property {number} [colno]
 * @property {number} [serveur_ms]
 * @property {number} [db_wait_ms]
 * @property {number} [reseau_ms]
 */

/**
 * @typedef {object} CallSample
 * @property {string} [method]
 * @property {string} [path]
 * @property {number} [status]
 * @property {unknown} [durationMs]
 * @property {boolean} [cache304]
 * @property {boolean} [pollDelay]
 * @property {ServerTiming|null} [serverTiming]
 * @property {string|null} [view]
 * @property {string} [ts]
 */

/**
 * @typedef {object} RouteStat
 * @property {string} methode
 * @property {string} route
 * @property {number} requests
 * @property {number} cache304
 * @property {number} delaisPoll
 * @property {number} failures
 * @property {number[]} durees
 * @property {number} networkMaxMs
 * @property {number} serverMaxMs
 * @property {number} dbWaitMaxMs
 */

/**
 * @typedef {object} ViewStat
 * @property {string} vue
 * @property {number} rendus
 * @property {number[]} durees
 */

/**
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
    recentOnes: [],
    sendQueue: [],
    byRoute: new Map(),
    byView: new Map(),
    jsErrorTimestamps: [],
    jsErrorSeen: new Map(),
    nowMs,
  };
}

/**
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
    requests: 0,
    cache304: 0,
    delaisPoll: 0,
    failures: 0,
    durees: [],
    networkMaxMs: 0,
    serverMaxMs: 0,
    dbWaitMaxMs: 0,
  };
  st.byRoute.set(key, stat);
  return stat;
}

/**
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
 * @param {FrontState} st
 * @param {CallSample} [sample]
 * @returns {TelemetryEvent|null}
 */
function recordCall(st, {
  method = 'GET',
  path = '/',
  status = 0,
  durationMs = 0,
  cache304 = false,
  pollDelay = false,
  serverTiming = null,
  view = '—',
  ts = '',
} = {}) {
  if (isTelemetryRoute(path)) return null;
  const route = normalizeFrontRoute(path);
  const key = `${String(method).toUpperCase()} ${route}`;
  const stat = routeStatFor(st, key, method, route);
  const d = Math.max(0, Math.round(Number(durationMs || 0) * 10) / 10);
  stat.requests++;
  if (cache304) stat.cache304++;
  if (pollDelay) stat.delaisPoll++;
  if (!pollDelay && (status === 0 || status >= 500)) stat.failures++;
  pushBounded(stat.durees, d, SAMPLE_WINDOW);

  const srv = serverTiming && serverTiming.totalMs != null
    ? Math.round(serverTiming.totalMs * 10) / 10 : null;
  const dbW = serverTiming && serverTiming.dbWaitMs != null
    ? Math.round(serverTiming.dbWaitMs * 10) / 10 : null;
  const resMs = srv != null ? Math.max(0, Math.round((d - srv) * 10) / 10) : null;
  if (srv != null && srv > stat.serverMaxMs) stat.serverMaxMs = srv;
  if (dbW != null && dbW > stat.dbWaitMaxMs) stat.dbWaitMaxMs = dbW;
  if (resMs != null && resMs > stat.networkMaxMs) stat.networkMaxMs = resMs;

  if (pollDelay) return recordPollDelay(st, key, d, view, ts);
  if (d >= SLOW_CALL_THRESHOLD_MS) {
    return recordSlowCall(st, { key, d, view, ts, status, srv, dbW, resMs });
  }
  return null;
}

/**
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
 * @typedef {object} NetworkTelemetrySample
 * @property {string} kind
 * @property {string} [step]
 * @property {number} [durationMs]
 * @property {string} [detail]
 * @property {string} [ts]
 * @property {number} [nowMs]
 */

/**
 * @param {FrontState} st
 * @param {NetworkTelemetrySample} sample
 * @returns {TelemetryEvent}
 */
function recordNetworkEvent(st, { kind, step = '', durationMs, detail = '', ts = '', nowMs: nowOverride }) {
  const now = typeof nowOverride === 'number' && Number.isFinite(nowOverride) ? nowOverride : st.nowMs();
  /** @type {TelemetryEvent} */
  const ev = {
    kind,
    view: 'reseau',
    path: kind.startsWith('webgl_') ? 'webgl' : 'network-3d',
    details: String(detail || step || kind),
    ts: ts || new Date(now).toISOString(),
  };
  if (step) ev.step = step;
  if (typeof durationMs === 'number' && Number.isFinite(durationMs)) {
    ev.duration_ms = Math.max(0, Math.round(durationMs * 10) / 10);
  }
  addNotable(st, ev);
  return ev;
}

/**
 * @param {FrontState} st
 * @param {number} [max]
 * @returns {TelemetryEvent[]}
 */
function takeBatchToSend(st, max = 25) {
  if (!st.sendQueue.length) return [];
  return st.sendQueue.splice(0, max);
}

/**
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
 * @param {Map<string, RouteStat>} byRoute
 */
function summarizeRoutes(byRoute) {
  return Array.from(byRoute.values()).map((r) => {
    const p = frontPercentiles(r.durees);
    return {
      methode: r.methode,
      route: r.route,
      requests: r.requests,
      cache304: r.cache304,
      delaisPoll: r.delaisPoll,
      failures: r.failures,
      p50Ms: p.p50Ms,
      p95Ms: p.p95Ms,
      maxMs: p.maxMs,
      serverMaxMs: r.serverMaxMs,
      dbWaitMaxMs: r.dbWaitMaxMs,
      networkMaxMs: r.networkMaxMs,
    };
  }).sort((a, b) => (b.p95Ms - a.p95Ms) || (b.maxMs - a.maxMs) || (b.requests - a.requests));
}

/**
 * @param {Map<string, ViewStat>} byView
 */
function summarizeViews(byView) {
  return Array.from(byView.values()).map((v) => {
    const p = frontPercentiles(v.durees);
    return { vue: v.vue, rendus: v.rendus, p50Ms: p.p50Ms, p95Ms: p.p95Ms, maxMs: p.maxMs };
  }).sort((a, b) => (b.maxMs - a.maxMs) || (b.p95Ms - a.p95Ms));
}

/**
 * @param {FrontState} st
 */
function localSummary(st) {
  const routes = summarizeRoutes(st.byRoute);
  const views = summarizeViews(st.byView);
  return {
    freezesTotal: st.freezesTotal,
    freezeMaxMs: st.freezeMaxMs,
    slowCallsTotal: st.slowCallsTotal,
    delaisPollTotal: st.pollDelaysTotal,
    rendusLentsTotal: st.slowRendersTotal,
    jsErrorsTotal: st.jsErrorsTotal,
    routes: routes.slice(0, 25),
    views: views,
    recents: st.recentOnes.slice(0, 30),
  };
}

/**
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
    noteCall: (/** @type {CallSample|undefined} */ sample) => recordCall(st, sample),
    noteRender: (
      /** @type {string|null|undefined} */ view,
      /** @type {unknown} */ durationMs,
      /** @type {string|null|undefined} */ ts,
      /** @type {string|undefined} */ detail,
    ) => recordRender(st, view, durationMs, ts, detail),
    recordJSError: (/** @type {JsErrorEvent|undefined} */ event) => recordJSError(st, event),
    recordNetworkEvent: (/** @type {NetworkTelemetrySample} */ sample) => recordNetworkEvent(st, sample),
    takeBatch: (/** @type {number|undefined} */ max) => takeBatchToSend(st, max),
    reinitialiserLocal: () => resetLocal(st),
    bilanLocal: () => localSummary(st),
  };
}
