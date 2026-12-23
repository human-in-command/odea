// @ts-check
/*
 * Odea v2 — the user's interface, telemetry-parse-pure.js:
 * the reading of what the browser reports before it is audited: sanitized error texts and
 * file names, the route template of an API path, the `Server-Timing` header, the summary of
 * the long animation frames, and the loop probe's freeze test. Pure (zero DOM, zero network),
 * re-exported by telemetry-pure.js; tested by tests/front/core/telemetry-js-errors.test.mjs.
 */

export const LOOP_STEP_MS = 250;
export const LOOP_FREEZE_THRESHOLD_MS = 120;
const SLEEP_CAP_MS = 30000;
export const JS_ERROR_MAX_MESSAGE_LEN = 500;

const RE_SEG_ID = /^(?:\d+|[td]\d+)$/;
const RE_URL_QUERY = /(https?:\/\/[^\s?#]+)\?[^\s#]*/gi;
const RE_BEARER = /\b(Bearer)\s+[A-Za-z0-9._~+/=-]+/gi;
const RE_SECRET_KV = /\b(token|secret|password|passwd|api[_-]?key|authorization|cookie)\s*([:=])\s*([^\s,;'"&]+)/gi;
const RE_URL_CREDS = /(https?:\/\/)[^@\s/]+@/gi;

/**
 * The `Server-Timing` figures of one call, in ms; null where the header does not give them.
 * @typedef {object} ServerTiming
 * @property {number|null} totalMs
 * @property {number|null} dbWaitMs
 * @property {number|null} dbExecMs
 */


/**
 * The entry of a `long-animation-frame` (Chromium), as far as the freeze summary reads it.
 * @typedef {object} FrameScript
 * @property {number} duration
 * @property {number} [forcedStyleAndLayoutDuration]
 * @property {string} [sourceURL]
 * @property {string} [sourceFunctionName]
 * @property {string} [invoker]
 */

/**
 * @typedef {object} FrameEntry
 * @property {number} startTime
 * @property {number} duration
 * @property {number} [styleAndLayoutStart]
 * @property {FrameScript[]} [scripts]
 */

/**
 * Sanitizes an error message so it stays bounded and never leaks query tokens,
 * bearer headers, URL credentials, or key=value secrets.
 * @param {unknown} raw
 * @param {number} [maxLen]
 * @returns {string}
 */
export function sanitizeErrorText(raw, maxLen = JS_ERROR_MAX_MESSAGE_LEN) {
  let text = String(raw == null ? '' : raw)
    .replace(/[\r\n\t]+/g, ' ')
    .replace(/\s+/g, ' ')
    .trim();
  if (!text) return '';
  text = text.replace(RE_URL_CREDS, '$1');
  text = text.replace(RE_URL_QUERY, '$1');
  text = text.replace(RE_BEARER, '$1 [redacted]');
  text = text.replace(RE_SECRET_KV, '$1$2[redacted]');
  const limit = Number.isFinite(maxLen) && maxLen > 0 ? Math.floor(maxLen) : JS_ERROR_MAX_MESSAGE_LEN;
  if (text.length > limit) {
    text = text.slice(0, limit);
  }
  return text;
}

/**
 * Sanitizes a script filename by removing origin credentials, query strings, and hashes.
 * @param {unknown} raw
 * @returns {string}
 */
export function sanitizeErrorFilename(raw) {
  const s = String(raw || '').trim();
  if (!s) return '';
  let out = s.split('#')[0].split('?')[0];
  out = out.replace(RE_URL_CREDS, '$1');
  try {
    if (/^https?:\/\//i.test(out)) {
      out = new URL(out).pathname || out;
    }
  } catch (e) {
    /* keep stripped path on malformed URL */
  }
  return out.slice(0, 200);
}

/**
 * Extracts a safe, bounded summary string from an unhandledrejection reason.
 * @param {unknown} reason
 * @returns {string}
 */
export function extractRejectionMessage(reason) {
  if (reason == null) return 'Unhandled promise rejection';
  if (typeof reason === 'string') return sanitizeErrorText(reason) || 'Unhandled promise rejection';
  if (typeof reason === 'object') {
    // An error-like object: its `name` and `message` are read only when they are strings.
    const like = /** @type {{name?: unknown, message?: unknown}} */ (reason);
    const name = typeof like.name === 'string' ? like.name.trim() : '';
    const msg = typeof like.message === 'string' ? like.message.trim() : '';
    if (name && msg) return sanitizeErrorText(`${name}: ${msg}`);
    if (msg) return sanitizeErrorText(msg);
    if (name) return sanitizeErrorText(name);
  }
  return sanitizeErrorText(String(reason)) || 'Unhandled promise rejection';
}

/**
 * Formats a `<select>` change gesture for freeze/longtask attribution (bounded, pure).
 * @param {string | null | undefined} label
 * @param {string | null | undefined} optionText
 * @returns {string}
 */
export function formatSelectAction(label, optionText) {
  const cleanLabel = String(label || '').trim().replace(/\s+/g, ' ').slice(0, 28);
  const cleanOpt = String(optionText || '').trim().replace(/\s+/g, ' ').slice(0, 32);
  if (cleanLabel && cleanOpt) return `select « ${cleanLabel}: ${cleanOpt} »`;
  if (cleanLabel) return `select « ${cleanLabel} »`;
  if (cleanOpt) return `select « ${cleanOpt} »`;
  return '';
}

/**
 * Says whether the path is that of telemetry itself (never self-audited).
 * @param {unknown} path
 * @returns {boolean}
 */
export function isTelemetryRoute(path) {
  const p = String(path || '').split('?')[0];
  return p.endsWith('/ui/telemetry') || p.endsWith('/ui/telemetry/reset');
}

/**
 * Normalizes an API path called by the browser into a readable template.
 * @param {unknown} path
 * @returns {string}
 */
export function normalizeFrontRoute(path) {
  const raw = String(path || '/').split('?')[0].trim() || '/';
  const segs = raw.split('/');
  /** @type {string[]} */
  const out = [];
  let previous = '';
  for (const s of segs) {
    if (!s) { out.push(''); continue; }
    if (RE_SEG_ID.test(s)) out.push('{id}');
    else if ((previous === 'enrollments' || previous === 'machines') && s !== 'approve' && s !== 'deny' && s !== 'revoke') {
      out.push('{cible}');
    } else out.push(s);
    previous = s;
  }
  const norm = out.join('/');
  return norm.startsWith('/') ? norm : '/' + norm;
}

/**
 * Reads the HTTP header `Server-Timing: total;dur=12.4, db_wait;dur=0.3, db_exec;dur=2.8`.
 * Returns `{ totalMs, dbWaitMs, dbExecMs }` or `null` if absent / unreadable.
 * @param {unknown} header
 * @returns {ServerTiming|null}
 */
export function readServerTiming(header) {
  if (!header || typeof header !== 'string') return null;
  /** @type {ServerTiming} */
  const out = { totalMs: null, dbWaitMs: null, dbExecMs: null };
  let seen = false;
  for (const part of header.split(',')) {
    const chunkList = part.trim().split(';').map((x) => x.trim());
    const name = chunkList[0];
    if (!name) continue;
    let hard = null;
    for (let i = 1; i < chunkList.length; i++) {
      if (chunkList[i].startsWith('dur=')) {
        const v = Number(chunkList[i].slice(4));
        if (Number.isFinite(v) && v >= 0) hard = v;
      }
    }
    if (hard === null) continue;
    if (name === 'total') { out.totalMs = hard; seen = true; }
    else if (name === 'db_wait') { out.dbWaitMs = hard; seen = true; }
    else if (name === 'db_exec') { out.dbExecMs = hard; seen = true; }
  }
  return seen ? out : null;
}

/**
 * What the "long animation frames" (Chromium) that fell in the window of a freeze say: the
 * loop probe knows it happened, not why. `entrees`: the recent `long-animation-frame`
 * entries. Returns "images 640 ms, mise en page 600 · thread.js:poster 120": the time of the
 * frames covering the window, their share of style and layout, and the longest script. With
 * none: the main thread did not work (page slowed from outside).
 * @param {FrameEntry[]|null|undefined} entryList
 * @param {number} startMs
 * @param {number} endMs
 * @returns {string}
 */
export function imageSummary(entryList, startMs, endMs) {
  const within = (entryList || []).filter((e) => e.startTime < endMs && e.startTime + e.duration > startMs);
  if (!within.length) return 'aucune image longue';
  let total = 0; let page = 0;
  /** @type {FrameScript|null} */
  let worst = null;
  for (const e of within) {
    total += e.duration;
    if (e.styleAndLayoutStart) page += e.startTime + e.duration - e.styleAndLayoutStart;
    for (const s of e.scripts || []) {
      page += s.forcedStyleAndLayoutDuration || 0;
      if (!worst || s.duration > worst.duration) worst = s;
    }
  }
  let said = `images ${Math.round(total)} ms, mise en page ${Math.round(page)}`;
  if (worst) {
    const file = String(worst.sourceURL || '').split('?')[0].split('/').pop();
    const name = worst.sourceFunctionName || worst.invoker || '';
    said += ` · ${[file, name].filter(Boolean).join(':').slice(0, 48)} ${Math.round(worst.duration)}`;
  }
  return said;
}

/**
 * Evaluates one step of the event loop probe. Returns the freeze duration (in ms) or `0` if
 * there is no real UI freeze:
 *  - ignores any hidden tab (`documentCache`);
 *  - ignores system sleep resumptions (`reelMs >= SLEEP_CAP_MS`);
 *  - avoids double counting when `PerformanceObserver('longtask')` has just caught the same
 *    blockage on Chromium.
 */
export function evaluateLoopDrift({
  attenduMs: expectedMs = LOOP_STEP_MS,
  reelMs: actualMs = 0,
  documentCache = false,
  dernierLongtaskMs: lastLongtaskMs = -Infinity,
  maintenantMs: nowMs = 0,
} = {}) {
  if (documentCache) return 0;
  if (!Number.isFinite(actualMs) || actualMs >= SLEEP_CAP_MS) return 0;
  const excess = actualMs - expectedMs;
  if (excess < LOOP_FREEZE_THRESHOLD_MS) return 0;
  if (Number.isFinite(lastLongtaskMs) && (nowMs - lastLongtaskMs) <= actualMs + 80) {
    return 0;
  }
  return Math.round(excess * 10) / 10;
}
