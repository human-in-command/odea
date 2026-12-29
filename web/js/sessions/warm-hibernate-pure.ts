import type { Routes } from '../../../tests/front/types/api.generated.js';
import type { SessionMetrics } from './session-row-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { LIMITS } from '../core/limits-pure.ts';

export type WarmHibernateSettings = Routes['GET /api/v3/ui/settings/auto-handoff'];
export type { SessionMetrics };

export type WarmHibernateRecord = NonNullable<WarmHibernateSettings>;

export type HibernationProbe = {hibernated?: boolean, state?: string|null, handoff?: {state?: string}|null};

export type WarmHibernatePayload = {warm_hibernate_idle_minutes: number, warm_hibernate_context_min: number, warm_hibernate_fallback_requests?: number, warm_hibernate_fallback_tokens?: number};

// The server's bounds, read from the generated limits module.
export const WARM_HIBERNATE_BOUNDS = Object.freeze({
  idleMinutes: Object.freeze({ min: LIMITS.warmHibernateMinIdleMinutes, max: LIMITS.warmHibernateMaxIdleMinutes, default: LIMITS.warmHibernateDefaultIdleMinutes }),
  contextMin: Object.freeze({ min: LIMITS.warmHibernateMinContextMin, max: LIMITS.warmHibernateMaxContextMin, default: LIMITS.warmHibernateDefaultContextMin }),
  fallbackRequests: Object.freeze({ min: LIMITS.warmHibernateMinFallbackRequests, max: LIMITS.warmHibernateMaxFallbackRequests, default: LIMITS.warmHibernateDefaultFallbackRequests }),
  fallbackTokens: Object.freeze({ min: LIMITS.warmHibernateMinFallbackTokens, max: LIMITS.warmHibernateMaxFallbackTokens, default: LIMITS.warmHibernateDefaultFallbackTokens }),
});

// Hide hibernated badge when will_not_answer: subscription status takes precedence (#895).
export function showsHibernatedBadge(s: HibernationProbe|null|undefined): boolean {
  return isHibernatedSession(s) && !(s && s.state === 'will_not_answer');
}

export function isHibernatedSession(s: HibernationProbe|null|undefined): boolean {
  if (!s || typeof s !== 'object') return false;
  if (s.hibernated === true) return true;
  return Boolean(s.handoff && s.handoff.state === 'hibernated');
}

// Hibernated process is stopped: pre-sleep context is stale, draw as unmeasured (#1039).
export function liveContextMetrics(s: (HibernationProbe & {metrics?: SessionMetrics|null})|null|undefined): SessionMetrics|null {
  if (!s || typeof s !== 'object') return null;
  if (isHibernatedSession(s) || s.state === 'hibernated') return null;
  return s.metrics || null;
}

// Ground truth: hibernated sessions never enter open even if ended_at is absent.
export function splitSessionTabs<T extends HibernationProbe & {ended_at?: string|null}>(sessions: T[]|null|undefined): {open: T[], hibernated: T[], ended: T[]} {
  const open: T[] = [];
  const hibernated: T[] = [];
  const ended: T[] = [];
  for (const s of sessions || []) {
    if (!s) continue;
    if (isHibernatedSession(s)) hibernated.push(s);
    else if (s.ended_at) ended.push(s);
    else open.push(s);
  }
  return { open, hibernated, ended };
}

function positiveIntOr(v: unknown, fallback: number): number {
  const n = Number(v);
  return Number.isInteger(n) && n > 0 ? n : fallback;
}

function nullablePositiveInt(v: unknown): number|null {
  if (v == null || v === '') return null;
  const n = Number(v);
  return Number.isInteger(n) && n > 0 ? n : null;
}

export function warmHibernateState(setting: WarmHibernateSettings|null): {enabled: boolean, idleMinutes: number, contextMin: number, fallbackRequests: number|null, fallbackTokens: number|null, effectiveFallbackRequests: number, effectiveFallbackTokens: number} {
  const r: Partial<WarmHibernateRecord> = setting || {};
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

function parseStrictInt(raw: unknown): number|null {
  if (typeof raw === 'number') return Number.isInteger(raw) ? raw : null;
  const s = String(raw ?? '').trim().replace(/[\s\u00a0\u202f_]/g, '');
  if (!/^-?\d+$/.test(s)) return null;
  const n = Number(s);
  return Number.isSafeInteger(n) ? n : null;
}

function isBlank(raw: unknown): boolean {
  return raw == null || String(raw).trim() === '';
}

function formatNum(n: number): string {
  return String(n).replace(/\B(?=(\d{3})+(?!\d))/g, '\u202f');
}

// Blank fallbackRequests/fallbackTokens omit fields to keep server defaults.
export function validateWarmHibernateForm(draft: {idleMinutes?: string|number, contextMin?: string|number, fallbackRequests?: string|number|null, fallbackTokens?: string|number|null} = {}): {ok: true, payload: WarmHibernatePayload}|{ok: false, field: string, error: string} {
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

  const payload: WarmHibernatePayload = {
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

export function warmHibernatePayloadDiff(currentSetting: WarmHibernateSettings|null, validatedPayload: WarmHibernatePayload|null|undefined): Partial<WarmHibernatePayload>|null {
  if (!validatedPayload) return null;
  const cur = warmHibernateState(currentSetting);
  const diff: Partial<WarmHibernatePayload> = {};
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

export function hibernatedBadge(s: HibernationProbe|null|undefined): {text: string, tip: string, wakeNote: string}|null {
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
