// @ts-check

import { tp } from '../i18n/i18n-pure.js';
import { formatDateTime } from './formats-pure.js';
import { pollZoneOf } from '../shell/screens-pure.js';

export const POLL_DELAY_MS = 20000;

export const MEMORY_MAX = 200;

export const clock = { offsetMs: 0 };

/**
 * @typedef {any} Json
 */

/**
 * @typedef {{ delayMs?: number, signal?: ReadAbortSignal }} ReadOptions
 */

/**
 * @param {string | null | undefined} atHead
 */
export function recordServerClock(atHead) {
  const srv = atHead ? Date.parse(atHead) : NaN;
  if (Number.isFinite(srv)) clock.offsetMs = srv - Date.now();
}

export function now() { return Date.now() + clock.offsetMs; }

/**
 * @returns {{ readonly enVol: boolean, passer: (body: () => unknown) => Promise<unknown> | null }}
 */
export function createGuard() {
  let inFlight = false;
  return {
    get enVol() { return inFlight; },
    passer(body) {
      if (inFlight) return null;
      inFlight = true;
      /** @type {Promise<unknown>} */
      let p;
      try { p = Promise.resolve(body()); }
      catch (e) { inFlight = false; throw e; }
      return p.then((r) => { inFlight = false; return r; },
                    (e) => { inFlight = false; throw e; });
    },
  };
}

/**
 * @param {() => unknown} a
 * @param {() => unknown} b
 * @returns {() => Promise<PromiseSettledResult<unknown>[]>}
 */
export function set(a, b) {
  return async () => Promise.allSettled([a(), b()]);
}

/**
 * @param {{ body?: { error?: unknown } | null } | null | undefined} e
 * @returns {boolean}
 */
export function missedTick(e) {
  return !!(e && e.body && e.body.error === 'delai_poll');
}

/**
 * @param {unknown} e
 * @returns {boolean}
 */
export function isAbortError(e) {
  return Boolean(e && typeof e === 'object' && /** @type {{ name?: unknown }} */ (e).name === 'AbortError');
}

/** @returns {Error} */
function createAbortError() {
  const err = new Error('The operation was aborted.');
  err.name = 'AbortError';
  return err;
}

// Structural AbortSignal shape so core-pure.js typechecks under DOM-free ES2022.
/**
 * @typedef {object} ReadAbortSignal
 * @property {boolean} aborted
 * @property {(type: 'abort', listener: () => void, options?: { once?: boolean }) => void} addEventListener
 * @property {(type: 'abort', listener: () => void) => void} removeEventListener
 */

/**
 * @typedef {object} ReadResponse
 * @property {number} status
 * @property {boolean} ok
 * @property {{ get: (name: string) => string | null }} headers
 * @property {() => Promise<unknown>} json
 */

/**
 * @typedef {object} ReadInit
 * @property {string} method
 * @property {string} credentials
 * @property {string} cache
 * @property {Record<string, string>} headers
 * @property {string} [body]
 * @property {{ aborted: boolean }} [signal]
 */

/**
 * @typedef {object} ReaderTools
 * @property {(path: string, init: ReadInit) => Promise<ReadResponse>} fetch
 * @property {(status: number, data: unknown) => boolean} unavailable
 * @property {(status: number) => unknown} actionFailure
 * @property {(status: number) => Promise<unknown>} awaitResume
 * @property {new (status: number, body: unknown) => Error} ApiError
 * @property {((date: string | null) => void) | null} [recordDate]
 * @property {((call: Record<string, unknown>) => void) | null} [recordCall]
 */

/**
 * @param {{ delayMs?: number, signal?: ReadAbortSignal } | undefined} opts
 * @returns {{
 *   signal: { aborted: boolean } | undefined,
 *   isTimedOut: () => boolean,
 *   isCallerAborted: () => boolean,
 *   cleanup: () => void,
 * }}
 */
function wireReadSignals(opts) {
  const extSignal = opts && opts.signal ? opts.signal : null;
  const delayMs = opts && opts.delayMs ? opts.delayMs : 0;
  let timedOut = false;
  let callerAborted = Boolean(extSignal && extSignal.aborted);
  /** @type {AbortController | null} */
  let ctrl = null;
  /** @type {ReturnType<typeof setTimeout> | null} */
  let timer = null;
  /** @type {(() => void) | null} */
  let onExtAbort = null;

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
/**
 * @param {{ type?: string, checked?: boolean, defaultChecked?: boolean, value?: string,
 *   defaultValue?: string }} i
 * @returns {boolean}
 */
export function touchedField(i) {
  if (i.type === 'checkbox' || i.type === 'radio') return i.checked !== i.defaultChecked;
  return i.value !== i.defaultValue;
}

/**
 * @param {Map<string, { etag: string | null, data: unknown }>} memory
 * @param {string} path
 * @param {string | null} etag
 * @param {unknown} data
 */
function rememberRead(memory, path, etag, data) {
  memory.delete(path);
  memory.set(path, { etag, data });
  while (memory.size > MEMORY_MAX) {
    const oldest = memory.keys().next();
    if (oldest.done) break;
    memory.delete(oldest.value);
  }
}

/**
 * @param {string} method
 * @param {unknown} body
 * @param {{ etag: string | null } | null | undefined} retained
 * @param {{ aborted: boolean } | undefined} signal
 * @returns {ReadInit}
 */
function readInit(method, body, retained, signal) {
  /** @type {ReadInit} */
  const query = { method, credentials: 'same-origin', cache: 'no-store',
    headers: { 'X-Odea-Interface': '1' } };
  if (retained && retained.etag) query.headers['If-None-Match'] = retained.etag;
  if (body !== undefined) {
    query.headers['Content-Type'] = 'application/json';
    query.body = JSON.stringify(body);
  }
  if (signal) query.signal = signal;
  return query;
}

/**
 * @param {ReaderTools} tools
 * @returns {(method: string, path: string, body?: unknown, opts?: ReadOptions) => Promise<Json>}
 */
export function createReader(tools) {
  const { fetch, unavailable, actionFailure, awaitResume, ApiError, recordDate, recordCall } = tools;
  /** @type {Map<string, Promise<Json>>} */
  const inFlight = new Map();
  /** @type {Map<string, { etag: string | null, data: unknown }>} */
  const memory = new Map();

  /**
   * @param {string} method
   * @param {string} path
   * @param {unknown} body
   * @param {ReadOptions} [opts]
   * @returns {Promise<Json>}
   */
  async function read(method, path, body, opts) {
    const extSignal = opts && opts.signal ? opts.signal : null;
    if (extSignal && extSignal.aborted) throw createAbortError();
    const t0 = (typeof performance !== 'undefined' && performance.now) ? performance.now() : Date.now();
    const nowPerf = () => ((typeof performance !== 'undefined' && performance.now) ? performance.now() : Date.now()) - t0;
    // Return cached object identity on 304 so views comparing signatures skip redraws.
    const retained = (method === 'GET' && body === undefined) ? memory.get(path) : null;
    const sig = wireReadSignals(opts);
    const query = readInit(method, body, retained, sig.signal);
    /** @type {ReadResponse | null} */
    let res = null;
    /** @type {Json} */
    let data = null;
    /** @type {string | null} */
    let serverTiming = null;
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
  /**
   * @param {string} method
   * @param {string} path
   * @param {unknown} [body]
   * @param {ReadOptions} [opts]
   * @returns {Promise<Json>}
   */
  return function call(method, path, body, opts) {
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
/**
 * @param {string} view
 */
export function pollZone(view) {
  return pollZoneOf(view);
}

/**
 * @returns {{ readonly seq: number, nouveau: (target?: unknown) => (currentItem?: unknown) => boolean }}
 */
export function createRaceTokens() {
  let seq = 0;
  return {
    get seq() { return seq; },
    nouveau(target) {
      const mySeq = ++seq;
      const toTarget = arguments.length > 0;
      return (currentItem) => mySeq !== seq || (toTarget && currentItem !== target);
    },
  };
}

// What a return to the tab or a recovery from downtime refreshes, besides SSE and For You (#2544).
// The open thread is followed even when the view is busy (focus in the composer),
// unlike the screen reload, which waits for the view to be free.
/**
 * @param {string | null | undefined} view
 * @returns {{ openThread: boolean, screen: boolean }}
 */
export function resumeTargets(view) {
  if (!view || view === 'pourtoi') return { openThread: false, screen: false };
  return { openThread: view === 'threads', screen: true };
}

/**
 * @param {string | null | undefined} iso
 * @returns {string}
 */
export function parisDateTime(iso) {
  if (!iso) return '—';
  const d = new Date(String(iso).replace(/(\.\d{3})\d+/, '$1'));
  if (isNaN(d.getTime())) return '—';
  return formatDateTime(d);
}

// Server sends string; object form kept for legacy callers.
/**
 * @param {{ delivery_blocked?: string | { reason?: string } | null } | null | undefined} s
 * @returns {string | null}
 */
export function blockedText(s) {
  const b = s && s.delivery_blocked;
  const reason = b && typeof b === 'object' ? b.reason : undefined;
  return reason ? tp('net.delivery_blocked', { raison: reason }) : null;
}

/**
 * @template {{ my_role?: string }} O
 * @param {O[] | null | undefined} orgs
 * @returns {O | null}
 */
export function defaultOrganization(orgs) {
  /** @type {Record<string, number>} */
  const rank = { owner: 3, admin: 2, member: 1, guest: 0 };
  /** @type {O | null} */
  let better = null;
  for (const o of orgs || []) {
    if (!better || (rank[o.my_role ?? ''] ?? -1) > (rank[better.my_role ?? ''] ?? -1)) better = o;
  }
  return better;
}

/**
 * @param {{ body?: Record<string, unknown> | null, status?: number, message?: string } | null | undefined} e
 * @param {string} [fallbackWhy]
 * @returns {{ why: string, whatToDo: string }}
 */
export function formatApiError(e, fallbackWhy) {
  const b = (e && e.body) || {};
  const rawWhy = typeof b.why === 'string' ? b.why.trim() : '';
  const rawHint = typeof b.what_to_do === 'string' ? b.what_to_do.trim() : '';
  if (b.error === 'session_waking') {
    return { why: tp('core.err_session_waking_why'), whatToDo: tp('core.err_session_waking_hint') };
  }
  const isSessionEnded = b.error === 'session_ended'
    || (e && e.status === 409 && /^Session .+ has ended\.?$/i.test(rawWhy));
  if (isSessionEnded) {
    const liveMatch = rawHint.match(/^Live sessions of this agent:\s*(.+?)\.?$/i);
    const whatToDo = liveMatch
      ? tp('core.err_session_ended_live', { sessions: liveMatch[1].trim() })
      : tp('core.err_session_ended_hint');
    return { why: tp('core.err_session_ended_why'), whatToDo };
  }
  return {
    why: rawWhy || (e && e.message) || fallbackWhy || tp('core.error_dot'),
    whatToDo: rawHint,
  };
}
