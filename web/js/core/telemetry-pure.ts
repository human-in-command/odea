import { tp } from '../i18n/i18n-pure.ts';
import {
  JS_ERROR_MAX_MESSAGE_LEN, LOOP_FREEZE_THRESHOLD_MS, isTelemetryRoute, normalizeFrontRoute,
  sanitizeErrorFilename, sanitizeErrorText,
} from './telemetry-parse-pure.ts';
import type { ServerTiming, FrameEntry } from './telemetry-parse-pure.ts';

export type { FrameEntry, ServerTiming };

export {
  JS_ERROR_MAX_MESSAGE_LEN, LOOP_STEP_MS, evaluateLoopDrift, extractRejectionMessage,
  formatSelectAction, imageSummary, isTelemetryRoute, normalizeFrontRoute, readServerTiming,
  sanitizeErrorFilename, sanitizeErrorText,
} from './telemetry-parse-pure.ts';

export const LONGTASK_THRESHOLD_MS = 60;
const SLOW_CALL_THRESHOLD_MS = 300;
const SLOW_RENDER_THRESHOLD_MS = 80;
export const JS_ERROR_MAX_PER_MINUTE = 10;
export const JS_ERROR_WINDOW_MS = 60000;

const MAX_RECENTS = 60;
const MAX_SEND_QUEUE = 80;
const MAX_ROUTES_CLIENT = 80;
const SAMPLE_WINDOW = 120;

export interface TelemetryEvent {
  genre?: string;
  duree_ms?: number;
  vue?: string;
  cible?: string;
  detail?: string;
  ts: string;
  status?: number;
  kind?: string;
  step?: string;
  view?: string;
  path?: string;
  duration_ms?: number;
  details?: string;
  filename?: string;
  lineno?: number;
  colno?: number;
  serveur_ms?: number;
  db_wait_ms?: number;
  reseau_ms?: number;
}

export interface CallSample {
  method?: string;
  path?: string;
  status?: number;
  durationMs?: unknown;
  cache304?: boolean;
  pollDelay?: boolean;
  serverTiming?: ServerTiming | null;
  view?: string | null;
  ts?: string;
}

export interface RouteStat {
  methode: string;
  route: string;
  requests: number;
  cache304: number;
  delaisPoll: number;
  failures: number;
  durees: number[];
  networkMaxMs: number;
  serverMaxMs: number;
  dbWaitMaxMs: number;
}

export interface ViewStat {
  vue: string;
  rendus: number;
  durees: number[];
}

export interface FrontState {
  freezesTotal: number;
  freezeMaxMs: number;
  slowCallsTotal: number;
  pollDelaysTotal: number;
  slowRendersTotal: number;
  jsErrorsTotal: number;
  recentOnes: TelemetryEvent[];
  sendQueue: TelemetryEvent[];
  byRoute: Map<string, RouteStat>;
  byView: Map<string, ViewStat>;
  jsErrorTimestamps: number[];
  jsErrorSeen: Map<string, number>;
  nowMs: () => number;
}

function normalizeRenderDetail(detail: string): string {
  const clean = detail.trim();
  return clean ? clean.slice(0, 64) : 'montage + peinture rAF';
}

function frontPercentiles(values: unknown[] | null | undefined): { p50Ms: number; p95Ms: number; maxMs: number } {
  const sortBy = Array.from(values || [], Number).filter(Number.isFinite).sort((a, b) => a - b);
  if (!sortBy.length) return { p50Ms: 0, p95Ms: 0, maxMs: 0 };
  const rank = (p: number) => {
    const idx = Math.max(0, Math.min(sortBy.length - 1, Math.ceil(p * sortBy.length) - 1));
    return Math.round(sortBy[idx] * 10) / 10;
  };
  return {
    p50Ms: rank(0.50),
    p95Ms: rank(0.95),
    maxMs: Math.round(sortBy[sortBy.length - 1] * 10) / 10,
  };
}

function pushBounded<T>(tab: T[], val: T, max: number) {
  tab.push(val);
  if (tab.length > max) tab.shift();
}

function newFrontState(nowMs: () => number): FrontState {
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

function addNotable(st: FrontState, ev: TelemetryEvent) {
  st.recentOnes.unshift(ev);
  if (st.recentOnes.length > MAX_RECENTS) st.recentOnes.pop();
  if (st.sendQueue.length >= MAX_SEND_QUEUE) st.sendQueue.shift();
  st.sendQueue.push(ev);
}

function recordFreeze(st: FrontState, kind: string, durationMs: unknown, view: string | null | undefined, detail: string | null | undefined, ts: string | null | undefined): TelemetryEvent | null {
  const d = Math.round(Number(durationMs || 0) * 10) / 10;
  const threshold = kind === 'freeze_longtask' ? LONGTASK_THRESHOLD_MS : LOOP_FREEZE_THRESHOLD_MS;
  if (!Number.isFinite(d) || d < threshold) return null;
  st.freezesTotal++;
  if (d > st.freezeMaxMs) st.freezeMaxMs = d;
  const ev: TelemetryEvent = {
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

function routeStatFor(st: FrontState, key: string, method: string, route: string): RouteStat {
  const known = st.byRoute.get(key);
  if (known) return known;
  if (st.byRoute.size >= MAX_ROUTES_CLIENT) {
    const oldest = st.byRoute.keys().next().value;
    if (oldest !== undefined) st.byRoute.delete(oldest);
  }
  const stat: RouteStat = {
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

function recordPollDelay(st: FrontState, key: string, d: number, view: string | null | undefined, ts: string | undefined): TelemetryEvent {
  st.pollDelaysTotal++;
  const ev: TelemetryEvent = {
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

function recordSlowCall(st: FrontState, { key, d, view, ts, status, srv, dbW, resMs }: { key: string; d: number; view: string | null | undefined; ts: string | undefined; status: number; srv: number | null; dbW: number | null; resMs: number | null }): TelemetryEvent {
  st.slowCallsTotal++;
  const ev: TelemetryEvent = {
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

function recordCall(st: FrontState, {
  method = 'GET',
  path = '/',
  status = 0,
  durationMs = 0,
  cache304 = false,
  pollDelay = false,
  serverTiming = null,
  view = '—',
  ts = '',
}: CallSample = {}): TelemetryEvent | null {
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

function recordRender(st: FrontState, view: string | null | undefined, durationMs: unknown, ts: string | null | undefined, detail = ''): TelemetryEvent | null {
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
    const ev: TelemetryEvent = {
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

function pruneJsErrors(st: FrontState, cutoff: number) {
  while (st.jsErrorTimestamps.length > 0 && st.jsErrorTimestamps[0] <= cutoff) {
    st.jsErrorTimestamps.shift();
  }
  for (const [k, seenAt] of st.jsErrorSeen.entries()) {
    if (seenAt <= cutoff) st.jsErrorSeen.delete(k);
  }
}

export interface JsErrorEvent {
  kind?: string;
  message?: string;
  filename?: string;
  lineno?: number;
  colno?: number;
  view?: string;
  ts?: string;
  nowMs?: number;
}

function recordJSError(st: FrontState, {
  kind = 'js_error',
  message = '',
  filename = '',
  lineno = 0,
  colno = 0,
  view = '—',
  ts = '',
  nowMs: nowOverride,
}: JsErrorEvent = {}): TelemetryEvent | null {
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

  const ev: TelemetryEvent = {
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

export interface NetworkTelemetrySample {
  kind: string;
  step?: string;
  durationMs?: number;
  detail?: string;
  ts?: string;
  nowMs?: number;
}

function recordNetworkEvent(st: FrontState, { kind, step = '', durationMs, detail = '', ts = '', nowMs: nowOverride }: NetworkTelemetrySample): TelemetryEvent {
  const now = typeof nowOverride === 'number' && Number.isFinite(nowOverride) ? nowOverride : st.nowMs();
  const ev: TelemetryEvent = {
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

function takeBatchToSend(st: FrontState, max = 25): TelemetryEvent[] {
  if (!st.sendQueue.length) return [];
  return st.sendQueue.splice(0, max);
}

function resetLocal(st: FrontState) {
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

function summarizeRoutes(byRoute: Map<string, RouteStat>) {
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

function summarizeViews(byView: Map<string, ViewStat>) {
  return Array.from(byView.values()).map((v) => {
    const p = frontPercentiles(v.durees);
    return { vue: v.vue, rendus: v.rendus, p50Ms: p.p50Ms, p95Ms: p.p95Ms, maxMs: p.maxMs };
  }).sort((a, b) => (b.maxMs - a.maxMs) || (b.p95Ms - a.p95Ms));
}

function localSummary(st: FrontState) {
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

export function createFrontCollector({ nowMs = () => Date.now() }: { nowMs?: () => number } = {}) {
  const st = newFrontState(nowMs);
  return {
    noterFreeze: (kind: string, durationMs: unknown, view?: string | null, detail?: string | null, ts?: string | null) =>
      recordFreeze(st, kind, durationMs, view, detail, ts),
    noteCall: (sample?: CallSample) => recordCall(st, sample),
    noteRender: (view: string | null | undefined, durationMs: unknown, ts?: string | null, detail?: string) =>
      recordRender(st, view, durationMs, ts, detail),
    recordJSError: (event?: JsErrorEvent) => recordJSError(st, event),
    recordNetworkEvent: (sample: NetworkTelemetrySample) => recordNetworkEvent(st, sample),
    takeBatch: (max?: number) => takeBatchToSend(st, max),
    reinitialiserLocal: () => resetLocal(st),
    bilanLocal: () => localSummary(st),
  };
}
