import { tp } from '../i18n/i18n-pure.ts';
import { formatDateTime } from './formats-pure.ts';
import { translatedRefusal } from './refusal-texts-pure.ts';
import { pollZoneOf } from '../shell/screens-pure.ts';

export const POLL_DELAY_MS = 20000;

export const MEMORY_MAX = 200;

export const clock = { offsetMs: 0 };

export type Json = any;

export interface ReadOptions {
  delayMs?: number;
  signal?: ReadAbortSignal;
}

export function recordServerClock(atHead: string | null | undefined) {
  const srv = atHead ? Date.parse(atHead) : NaN;
  if (Number.isFinite(srv)) clock.offsetMs = srv - Date.now();
}

export function now() { return Date.now() + clock.offsetMs; }

export function createGuard(): { readonly enVol: boolean; passer: (body: () => unknown) => Promise<unknown> | null } {
  let inFlight = false;
  return {
    get enVol() { return inFlight; },
    passer(body) {
      if (inFlight) return null;
      inFlight = true;
      let p: Promise<unknown>;
      try { p = Promise.resolve(body()); }
      catch (e) { inFlight = false; throw e; }
      return p.then((r) => { inFlight = false; return r; },
                    (e) => { inFlight = false; throw e; });
    },
  };
}

export function set(a: () => unknown, b: () => unknown): () => Promise<PromiseSettledResult<unknown>[]> {
  return async () => Promise.allSettled([a(), b()]);
}

export interface ErrorInfo {
  status?: number;
  body?: Record<string, unknown>;
  message?: string;
  why?: string;
  name?: string;
}

export function errorInfo(e: unknown): ErrorInfo {
  if (!e || typeof e !== 'object') return {};
  const obj = e as Record<string, unknown>;
  const body = obj.body && typeof obj.body === 'object' ? obj.body as Record<string, unknown> : undefined;
  return {
    status: typeof obj.status === 'number' ? obj.status : undefined,
    body,
    message: typeof obj.message === 'string' ? obj.message : undefined,
    why: typeof obj.why === 'string' ? obj.why : undefined,
    name: typeof obj.name === 'string' ? obj.name : undefined,
  };
}

export function errorStatus(e: unknown): number | undefined {
  return errorInfo(e).status;
}

export function errorWhy(e: unknown): string {
  const { body, message } = errorInfo(e);
  return (typeof body?.why === 'string' ? body.why : '') || message || '';
}

export function missedTick(e: unknown): boolean {
  const { body } = errorInfo(e);
  return !!(body && body.error === 'delai_poll');
}

export function isAbortError(e: unknown): boolean {
  return Boolean(e && typeof e === 'object' && (e as { name?: unknown }).name === 'AbortError');
}

function createAbortError(): Error {
  const err = new Error('The operation was aborted.');
  err.name = 'AbortError';
  return err;
}

// Structural AbortSignal shape so core-pure.ts typechecks under DOM-free ES2022.
export interface ReadAbortSignal {
  aborted: boolean;
  addEventListener: (type: 'abort', listener: () => void, options?: { once?: boolean }) => void;
  removeEventListener: (type: 'abort', listener: () => void) => void;
}

export interface ReadResponse {
  status: number;
  ok: boolean;
  headers: { get: (name: string) => string | null };
  json: () => Promise<unknown>;
}

export interface ReadInit {
  method: string;
  credentials: string;
  cache: string;
  headers: Record<string, string>;
  body?: string;
  signal?: { aborted: boolean };
}

export interface ReaderTools {
  fetch: (path: string, init: ReadInit) => Promise<ReadResponse>;
  unavailable: (status: number, data: unknown) => boolean;
  actionFailure: (status: number) => unknown;
  awaitResume: (status: number) => Promise<unknown>;
  ApiError: new (status: number, body: unknown) => Error;
  recordDate?: ((date: string | null) => void) | null;
  recordCall?: ((call: Record<string, unknown>) => void) | null;
}

function wireReadSignals(opts: { delayMs?: number; signal?: ReadAbortSignal } | undefined): {
  signal: { aborted: boolean } | undefined;
  isTimedOut: () => boolean;
  isCallerAborted: () => boolean;
  cleanup: () => void;
} {
  const extSignal = opts && opts.signal ? opts.signal : null;
  const delayMs = opts && opts.delayMs ? opts.delayMs : 0;
  let timedOut = false;
  let callerAborted = Boolean(extSignal && extSignal.aborted);
  let ctrl: AbortController | null = null;
  let timer: ReturnType<typeof setTimeout> | null = null;
  let onExtAbort: (() => void) | null = null;

  if (delayMs && extSignal) {
    ctrl = new AbortController();
    onExtAbort = () => { callerAborted = true; if (ctrl) ctrl.abort(); };
    extSignal.addEventListener('abort', onExtAbort, { once: true });
    timer = setTimeout(() => { timedOut = true; if (ctrl) ctrl.abort(); }, delayMs);
  } else if (delayMs) {
    ctrl = new AbortController();
    timer = setTimeout(() => { timedOut = true; if (ctrl) ctrl.abort(); }, delayMs);
  }

  return {
    signal: ctrl ? ctrl.signal : (extSignal || undefined),
    isTimedOut: () => timedOut,
    isCallerAborted: () => callerAborted || Boolean(extSignal && extSignal.aborted),
    cleanup: () => {
      if (timer !== null) clearTimeout(timer);
      if (extSignal && onExtAbort) extSignal.removeEventListener('abort', onExtAbort);
    },
  };
}

// Checkboxes without a value attribute report .value === 'on' vs defaultValue '', so check .checked.
export function touchedField(i: { type?: string; checked?: boolean; defaultChecked?: boolean; value?: string; defaultValue?: string }): boolean {
  if (i.type === 'checkbox' || i.type === 'radio') return i.checked !== i.defaultChecked;
  return i.value !== i.defaultValue;
}

function rememberRead(memory: Map<string, { etag: string | null; data: unknown }>, path: string, etag: string | null, data: unknown) {
  memory.delete(path);
  memory.set(path, { etag, data });
  while (memory.size > MEMORY_MAX) {
    const oldest = memory.keys().next();
    if (oldest.done) break;
    memory.delete(oldest.value);
  }
}

function readInit(method: string, body: unknown, retained: { etag: string | null } | null | undefined, signal: { aborted: boolean } | undefined): ReadInit {
  const query: ReadInit = { method, credentials: 'same-origin', cache: 'no-store',
    headers: { 'X-Odea-Interface': '1' } };
  if (retained && retained.etag) query.headers['If-None-Match'] = retained.etag;
  if (body !== undefined) {
    query.headers['Content-Type'] = 'application/json';
    query.body = JSON.stringify(body);
  }
  if (signal) query.signal = signal;
  return query;
}

export function createReader(tools: ReaderTools): (method: string, path: string, body?: unknown, opts?: ReadOptions) => Promise<Json> {
  const { fetch, unavailable, actionFailure, awaitResume, ApiError, recordDate, recordCall } = tools;
  const inFlight = new Map<string, Promise<Json>>();
  const memory = new Map<string, { etag: string | null; data: unknown }>();

  async function read(method: string, path: string, body?: unknown, opts?: ReadOptions): Promise<Json> {
    const extSignal = opts && opts.signal ? opts.signal : null;
    if (extSignal && extSignal.aborted) throw createAbortError();
    const t0 = (typeof performance !== 'undefined' && performance.now) ? performance.now() : Date.now();
    const nowPerf = () => ((typeof performance !== 'undefined' && performance.now) ? performance.now() : Date.now()) - t0;
    // Return cached object identity on 304 so views comparing signatures skip redraws.
    const retained = (method === 'GET' && body === undefined) ? memory.get(path) : null;
    const sig = wireReadSignals(opts);
    const query = readInit(method, body, retained, sig.signal);
    let res: ReadResponse | null = null;
    let data: Json = null;
    let serverTiming: string | null = null;
    try {
      try { res = await fetch(path, query); } catch (e) {
        if (sig.isCallerAborted()) {
          throw isAbortError(e) ? e : createAbortError();
        }
        if (sig.isTimedOut() && isAbortError(e)) {
          if (recordCall) recordCall({ method, path, status: 0, durationMs: nowPerf(), pollTimeout: true });
          throw new ApiError(0, { error: 'delai_poll', why: tp('net.timeout_why'),
            what_to_do: 'Le prochain battement relira.' });
        }
        res = null;
      }
      if (sig.isCallerAborted()) throw createAbortError();
      if (res && res.headers && typeof res.headers.get === 'function') {
        serverTiming = res.headers.get('server-timing');
      }
      if (res && res.status === 304 && retained) data = retained.data;
      else if (res) { try { data = await res.json(); } catch (e) { data = null; } }
      if (sig.isCallerAborted()) throw createAbortError();
      // Read server Date header on both 200 and 304.
      if (res && recordDate && res.headers && typeof res.headers.get === 'function') {
        recordDate(res.headers.get('date'));
      }
    } finally {
      sig.cleanup();
    }
    const status = res ? res.status : 0;
    const durationMs = nowPerf();
    if (recordCall) {
      recordCall({
        method, path, status, durationMs: durationMs,
        cache304: status === 304 && !!retained,
        pollTimeout: false,
        rawServerTiming: serverTiming,
      });
    }
    // 304 is not an error; check before !res.ok.
    if (status === 304 && retained) return data;
    if (unavailable(status, data)) {
      // Replay GETs after outage; never replay mutations.
      const resumption = awaitResume(status);
      if (method === 'GET') {
        await resumption;
        if (sig.isCallerAborted()) throw createAbortError();
        return read(method, path, body, opts);
      }
      throw new ApiError(status, actionFailure(status));
    }
    if (!res || !res.ok) throw new ApiError(status, data);
    if (method === 'GET' && body === undefined && data !== null) {
      rememberRead(memory, path, res.headers.get('etag'), data);
    }
    return data;
  }

  // Include delayMs in key so poll reads never coalesce with un-timed GETs; skip caller-aborted signals.
  return function call(method: string, path: string, body?: unknown, opts?: ReadOptions): Promise<Json> {
    if (method === 'GET' && body === undefined && !(opts && opts.signal)) {
      const key = path + '\n' + ((opts && opts.delayMs) || 0);
      const already = inFlight.get(key);
      if (already) return already;
      const p = read(method, path, body, opts);
      inFlight.set(key, p);
      const fate = () => { if (inFlight.get(key) === p) inFlight.delete(key); };
      p.then(fate, fate);
      return p;
    }
    return read(method, path, body, opts);
  };
}

// The "Threads" poll only rereads the list column, so typing in the open thread must not stop it.
export function pollZone(view: string) {
  return pollZoneOf(view);
}

export function createRaceTokens(): { readonly seq: number; nouveau: (target?: unknown) => (currentItem?: unknown) => boolean } {
  let seq = 0;
  return {
    get seq() { return seq; },
    nouveau(target?: unknown) {
      const mySeq = ++seq;
      const toTarget = arguments.length > 0;
      return (currentItem?: unknown) => mySeq !== seq || (toTarget && currentItem !== target);
    },
  };
}

// What a return to the tab or a recovery from downtime refreshes, besides SSE and For You (#2544).
// The open thread is followed even when the view is busy (focus in the composer),
// unlike the screen reload, which waits for the view to be free.
export function resumeTargets(view: string | null | undefined): { openThread: boolean; screen: boolean } {
  if (!view || view === 'pourtoi') return { openThread: false, screen: false };
  return { openThread: view === 'threads', screen: true };
}

export function instanceDateTime(iso: string | null | undefined): string {
  if (!iso) return '—';
  const d = new Date(String(iso).replace(/(\.\d{3})\d+/, '$1'));
  if (isNaN(d.getTime())) return '—';
  return formatDateTime(d);
}

// Server sends string; object form kept for legacy callers.
export function blockedText(s: { delivery_blocked?: string | { reason?: string } | null } | null | undefined): string | null {
  const b = s && s.delivery_blocked;
  const reason = b && typeof b === 'object' ? b.reason : undefined;
  return reason ? tp('net.delivery_blocked', { raison: reason }) : null;
}

export function defaultOrganization<O extends { my_role?: string }>(orgs: O[] | null | undefined): O | null {
  const rank: Record<string, number> = { owner: 3, admin: 2, member: 1, guest: 0 };
  let better: O | null = null;
  for (const o of orgs || []) {
    if (!better || (rank[o.my_role ?? ''] ?? -1) > (rank[better.my_role ?? ''] ?? -1)) better = o;
  }
  return better;
}

export function formatApiError(e: unknown, fallbackWhy?: string): { why: string; whatToDo: string } {
  const info = errorInfo(e);
  const b = info.body || {};
  const rawWhy = typeof b.why === 'string' ? b.why.trim() : '';
  const rawHint = typeof b.what_to_do === 'string' ? b.what_to_do.trim() : '';
  if (b.error === 'session_waking') {
    return { why: tp('core.err_session_waking_why'), whatToDo: tp('core.err_session_waking_hint') };
  }
  const isSessionEnded = b.error === 'session_ended'
    || (info.status === 409 && /^Session .+ has ended\.?$/i.test(rawWhy));
  if (isSessionEnded) {
    const liveMatch = rawHint.match(/^Live sessions of this agent:\s*(.+?)\.?$/i);
    const whatToDo = liveMatch
      ? tp('core.err_session_ended_live', { sessions: liveMatch[1].trim() })
      : tp('core.err_session_ended_hint');
    return { why: tp('core.err_session_ended_why'), whatToDo };
  }
  const translated = translatedRefusal(typeof b.error === 'string' ? b.error : undefined, rawWhy, rawHint);
  if (translated) return translated;
  return {
    why: rawWhy || info.message || fallbackWhy || tp('core.error_dot'),
    whatToDo: rawHint,
  };
}
