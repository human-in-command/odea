// @ts-check

/** @typedef {import('../../../tests/front/types/api.js').WarmHibernateSettings} WarmHibernateSettings */
/** @typedef {NonNullable<WarmHibernateSettings>} WarmHibernateRecord */
/** @typedef {import('./session-row-pure.js').SessionMetrics} SessionMetrics */

/**
 * @typedef {{hibernated?: boolean, state?: string|null, handoff?: {state?: string}|null}} HibernationProbe
 */

/**
 * @typedef {{warm_hibernate_idle_minutes: number, warm_hibernate_context_min: number, warm_hibernate_fallback_requests?: number, warm_hibernate_fallback_tokens?: number}} WarmHibernatePayload
 */

import { tp } from '../i18n/i18n-pure.js';
import { LIMITS } from '../core/limits-pure.ts';

// The server's bounds, read from the generated limits module.
export const WARM_HIBERNATE_BOUNDS = Object.freeze({
  idleMinutes: Object.freeze({ min: LIMITS.warmHibernateMinIdleMinutes, max: LIMITS.warmHibernateMaxIdleMinutes, default: LIMITS.warmHibernateDefaultIdleMinutes }),
  contextMin: Object.freeze({ min: LIMITS.warmHibernateMinContextMin, max: LIMITS.warmHibernateMaxContextMin, default: LIMITS.warmHibernateDefaultContextMin }),
  fallbackRequests: Object.freeze({ min: LIMITS.warmHibernateMinFallbackRequests, max: LIMITS.warmHibernateMaxFallbackRequests, default: LIMITS.warmHibernateDefaultFallbackRequests }),
  fallbackTokens: Object.freeze({ min: LIMITS.warmHibernateMinFallbackTokens, max: LIMITS.warmHibernateMaxFallbackTokens, default: LIMITS.warmHibernateDefaultFallbackTokens }),
});

// Hide hibernated badge when will_not_answer: subscription status takes precedence (#895).
/**
 * @param {HibernationProbe|null|undefined} s
 * @returns {boolean}
 */
export function showsHibernatedBadge(s) {
  return isHibernatedSession(s) && !(s && s.state === 'will_not_answer');
}

/**
 * @param {HibernationProbe|null|undefined} s
 * @returns {boolean}
 */
export function isHibernatedSession(s) {
  if (!s || typeof s !== 'object') return false;
  if (s.hibernated === true) return true;
  return Boolean(s.handoff && s.handoff.state === 'hibernated');
}

// Hibernated process is stopped: pre-sleep context is stale, draw as unmeasured (#1039).
/**
 * @param {(HibernationProbe & {metrics?: SessionMetrics|null})|null|undefined} s
 * @returns {SessionMetrics|null}
 */
export function liveContextMetrics(s) {
  if (!s || typeof s !== 'object') return null;
  if (isHibernatedSession(s) || s.state === 'hibernated') return null;
  return s.metrics || null;
}

// Ground truth: hibernated sessions never enter open even if ended_at is absent.
/**
 * @template {HibernationProbe & {ended_at?: string|null}} T
 * @param {T[]|null|undefined} sessions
 * @returns {{open: T[], hibernated: T[], ended: T[]}}
 */
export function splitSessionTabs(sessions) {
  /** @type {T[]} */ const open = [];
  /** @type {T[]} */ const hibernated = [];
  /** @type {T[]} */ const ended = [];
  for (const s of sessions || []) {
    if (!s) continue;
    if (isHibernatedSession(s)) hibernated.push(s);
    else if (s.ended_at) ended.push(s);
    else open.push(s);
  }
  return { open, hibernated, ended };
}

/** @param {unknown} v @param {number} fallback @returns {number} */
function positiveIntOr(v, fallback) {
  const n = Number(v);
  return Number.isInteger(n) && n > 0 ? n : fallback;
}

/** @param {unknown} v @returns {number|null} */
function nullablePositiveInt(v) {
  if (v == null || v === '') return null;
  const n = Number(v);
  return Number.isInteger(n) && n > 0 ? n : null;
}

/** @param {WarmHibernateSettings|null} setting @returns {{enabled: boolean, idleMinutes: number, contextMin: number, fallbackRequests: number|null, fallbackTokens: number|null, effectiveFallbackRequests: number, effectiveFallbackTokens: number}} */
export function warmHibernateState(setting) {
  /** @type {Partial<WarmHibernateRecord>} */
  const r = setting || {};
  const idleMinutes = positiveIntOr(r.warm_hibernate_idle_minutes, WARM_HIBERNATE_BOUNDS.idleMinutes.default);
  const contextMin = positiveIntOr(r.warm_hibernate_context_min, WARM_HIBERNATE_BOUNDS.contextMin.default);
  const fallbackRequests = nullablePositiveInt(r.warm_hibernate_fallback_requests);
  const fallbackTokens = nullablePositiveInt(r.warm_hibernate_fallback_tokens);
  return {
    enabled: Boolean(r.warm_hibernate_enabled),
    idleMinutes,
    contextMin,
    fallbackRequests,
    fallbackTokens,
    effectiveFallbackRequests: fallbackRequests ?? WARM_HIBERNATE_BOUNDS.fallbackRequests.default,
    effectiveFallbackTokens: fallbackTokens ?? WARM_HIBERNATE_BOUNDS.fallbackTokens.default,
  };
}

/** @param {unknown} raw @returns {number|null} */
function parseStrictInt(raw) {
  if (typeof raw === 'number') return Number.isInteger(raw) ? raw : null;
  const s = String(raw ?? '').trim().replace(/[\s\u00a0\u202f_]/g, '');
  if (!/^-?\d+$/.test(s)) return null;
  const n = Number(s);
  return Number.isSafeInteger(n) ? n : null;
}

/** @param {unknown} raw @returns {boolean} */
function isBlank(raw) {
  return raw == null || String(raw).trim() === '';
}

/** @param {number} n @returns {string} */
function formatNum(n) {
  return String(n).replace(/\B(?=(\d{3})+(?!\d))/g, '\u202f');
}

// Blank fallbackRequests/fallbackTokens omit fields to keep server defaults.
/** @param {{idleMinutes?: string|number, contextMin?: string|number, fallbackRequests?: string|number|null, fallbackTokens?: string|number|null}} [draft] @returns {{ok: true, payload: WarmHibernatePayload}|{ok: false, field: string, error: string}} */
export function validateWarmHibernateForm(draft = {}) {
  const b = WARM_HIBERNATE_BOUNDS;
  const idle = parseStrictInt(draft.idleMinutes);
  if (idle == null) {
    return { ok: false, field: 'idleMinutes', error: tp('wh.err_integer') };
  }
  if (idle < b.idleMinutes.min || idle > b.idleMinutes.max) {
    return {
      ok: false,
      field: 'idleMinutes',
      error: tp('wh.err_idle_range', { min: b.idleMinutes.min, max: b.idleMinutes.max }),
    };
  }

  const ctx = parseStrictInt(draft.contextMin);
  if (ctx == null) {
    return { ok: false, field: 'contextMin', error: tp('wh.err_integer') };
  }
  if (ctx < b.contextMin.min || ctx > b.contextMin.max) {
    return {
      ok: false,
      field: 'contextMin',
      error: tp('wh.err_context_range', { min: formatNum(b.contextMin.min), max: formatNum(b.contextMin.max) }),
    };
  }

  /** @type {WarmHibernatePayload} */
  const payload = {
    warm_hibernate_idle_minutes: idle,
    warm_hibernate_context_min: ctx,
  };

  if (!isBlank(draft.fallbackRequests)) {
    const reqs = parseStrictInt(draft.fallbackRequests);
    if (reqs == null) {
      return { ok: false, field: 'fallbackRequests', error: tp('wh.err_integer') };
    }
    if (reqs < b.fallbackRequests.min || reqs > b.fallbackRequests.max) {
      return {
        ok: false,
        field: 'fallbackRequests',
        error: tp('wh.err_fallback_requests_range', {
          min: formatNum(b.fallbackRequests.min),
          max: formatNum(b.fallbackRequests.max),
        }),
      };
    }
    payload.warm_hibernate_fallback_requests = reqs;
  }

  if (!isBlank(draft.fallbackTokens)) {
    const toks = parseStrictInt(draft.fallbackTokens);
    if (toks == null) {
      return { ok: false, field: 'fallbackTokens', error: tp('wh.err_integer') };
    }
    if (toks < b.fallbackTokens.min || toks > b.fallbackTokens.max) {
      return {
        ok: false,
        field: 'fallbackTokens',
        error: tp('wh.err_fallback_tokens_range', {
          min: formatNum(b.fallbackTokens.min),
          max: formatNum(b.fallbackTokens.max),
        }),
      };
    }
    payload.warm_hibernate_fallback_tokens = toks;
  }

  return { ok: true, payload };
}

/** @param {WarmHibernateSettings|null} currentSetting @param {WarmHibernatePayload|null|undefined} validatedPayload @returns {Partial<WarmHibernatePayload>|null} */
export function warmHibernatePayloadDiff(currentSetting, validatedPayload) {
  if (!validatedPayload) return null;
  const cur = warmHibernateState(currentSetting);
  /** @type {Partial<WarmHibernatePayload>} */
  const diff = {};
  if (validatedPayload.warm_hibernate_idle_minutes !== cur.idleMinutes) {
    diff.warm_hibernate_idle_minutes = validatedPayload.warm_hibernate_idle_minutes;
  }
  if (validatedPayload.warm_hibernate_context_min !== cur.contextMin) {
    diff.warm_hibernate_context_min = validatedPayload.warm_hibernate_context_min;
  }
  if (
    validatedPayload.warm_hibernate_fallback_requests != null &&
    validatedPayload.warm_hibernate_fallback_requests !== cur.fallbackRequests
  ) {
    diff.warm_hibernate_fallback_requests = validatedPayload.warm_hibernate_fallback_requests;
  }
  if (
    validatedPayload.warm_hibernate_fallback_tokens != null &&
    validatedPayload.warm_hibernate_fallback_tokens !== cur.fallbackTokens
  ) {
    diff.warm_hibernate_fallback_tokens = validatedPayload.warm_hibernate_fallback_tokens;
  }
  return Object.keys(diff).length ? diff : null;
}

/** @param {HibernationProbe|null|undefined} s @returns {{text: string, tip: string, wakeNote: string}|null} */
export function hibernatedBadge(s) {
  if (!isHibernatedSession(s)) return null;
  return {
    text: tp('wh.badge'),
    tip: tp('wh.wake_tip'),
    wakeNote: tp('wh.wake_short'),
  };
}

// Pre-sleep context is stale while hibernated; show handoff-note state instead (#1039).
export function hibernatedContextView() {
  return { nom: tp('ss.gauge_ctx'), texte: tp('wh.only_handoff_note'), niveau: 'hibernee',
    part: 0, titre: tp('wh.wake_tip') };
}
