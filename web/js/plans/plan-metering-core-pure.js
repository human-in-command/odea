// @ts-check

/**
 * @typedef {import('../../../tests/front/types/api.js').QuotaWindow} QuotaWindow
 * @typedef {import('./account-quota-pure.js').SubscriptionAccount} QuotaAccount
 * @typedef {import('../../../tests/front/types/api.js').QuotaReadCode} QuotaReadCode
 */

import { tp } from '../i18n/i18n-pure.js';
import { formatDecimal, formatInteger, formatPercent } from '../core/formats-pure.js';
import { QUOTA_LEVEL_THRESHOLDS } from './account-quota-pure.js';

// Same 60 min staleness threshold as the server.
export const STALE_S = 60 * 60;
const FEN_ORDER = ['5h', 'week'];
export const SCOPE_ORDER = ['', 'gemini', 'claude-gpt', 'fable', 'opus', 'sonnet'];
export const DEFAULT_DAILY_REQUEST_LIMIT = 1000;

/** @type {Record<string, number>} */
const WINDOW_LENGTH_RANK = { '5h': 1, jour: 2, day: 2, week: 3, semaine: 3, cycle: 4, month: 4 };

/** @type {Record<string, string>} */
const SCOPE_KEY = {
  '': 'machines.scope_all',
  fable: 'machines.scope_fable',
  gemini: 'machines.scope_gemini',
  'claude-gpt': 'machines.scope_claude_gpt',
  opus: 'machines.scope_opus',
  sonnet: 'machines.scope_sonnet',
};
/** @type {Record<string, string>} */
const SCOPE_SHORT_KEY = {
  gemini: 'forfaits.scope_gemini_short',
  'claude-gpt': 'forfaits.scope_claude_gpt_short',
};

/** @param {string|null|undefined} iso @returns {number|null} */
export function parseIsoTime(iso) {
  if (!iso) return null;
  const t = Date.parse(String(iso).replace(/(\.\d{3})\d+/, '$1'));
  return Number.isNaN(t) ? null : t;
}

/** @param {string|null|undefined} scope @returns {string} */
export function normalizeScope(scope) {
  return String(scope || '').trim().toLowerCase();
}

/** @param {string|null|undefined} scope @param {{short?: boolean}} [opts] @returns {string} */
export function scopeLabel(scope, { short = false } = {}) {
  const sc = normalizeScope(scope);
  if (!sc) return short ? '' : tp(SCOPE_KEY['']);
  if (short && SCOPE_SHORT_KEY[sc]) return tp(SCOPE_SHORT_KEY[sc]);
  if (SCOPE_KEY[sc]) return tp(SCOPE_KEY[sc]);
  return sc.charAt(0).toUpperCase() + sc.slice(1);
}

/** @param {string} scope @returns {number} */
export function scopeRank(scope) {
  const i = SCOPE_ORDER.indexOf(scope);
  return i >= 0 ? i : SCOPE_ORDER.length;
}

/** @param {string} win @returns {number} */
function windowRank(win) {
  const i = FEN_ORDER.indexOf(win);
  return i >= 0 ? i : FEN_ORDER.length;
}

/** @param {QuotaWindow|null} a @param {QuotaWindow|null} b @returns {number} */
export function compareQuotaOrder(a, b) {
  const sa = normalizeScope(a && a.scope), sb = normalizeScope(b && b.scope);
  if (sa !== sb) {
    const r = scopeRank(sa) - scopeRank(sb);
    return r !== 0 ? r : sa.localeCompare(sb);
  }
  const wa = String((a && a.window) || ''), wb = String((b && b.window) || '');
  const wr = windowRank(wa) - windowRank(wb);
  return wr !== 0 ? wr : wa.localeCompare(wb);
}

/** @param {string|null|undefined} win @returns {number} */
export function windowLengthRank(win) {
  return WINDOW_LENGTH_RANK[String(win || '').trim().toLowerCase()] || 0;
}

export const QUOTA_READ_CODES = Object.freeze({
  unmeasured: Object.freeze({ short: 'forfaits.cause_quota_unmeasured_short', detail: 'forfaits.cause_quota_unmeasured' }),
  no_endpoint: Object.freeze({ short: 'forfaits.cause_quota_endpoint_short', detail: 'forfaits.cause_quota_endpoint' }),
  no_recent_rate_limit: Object.freeze({ short: 'forfaits.cause_codex_no_recent_short', detail: 'forfaits.cause_codex_no_recent' }),
  no_machine: Object.freeze({ short: 'forfaits.cause_no_machine_short', detail: 'srv.no_machine_reads_account' }),
  rate_limited: Object.freeze({ short: 'forfaits.cause_rate_limited_short', detail: 'forfaits.cause_rate_limited' }),
  auth_failed: Object.freeze({ short: 'forfaits.cause_auth_failed_short', detail: 'forfaits.cause_auth_failed' }),
  read_failed: Object.freeze({ short: 'forfaits.cause_unknown_short', detail: 'forfaits.cause_unknown' }),
});

/** @param {string|null|undefined} code @returns {QuotaReadCode|null} */
export function normalizeQuotaReadCode(code) {
  const k = String(code || '').trim().toLowerCase();
  return Object.hasOwn(QUOTA_READ_CODES, k) ? /** @type {QuotaReadCode} */ (k) : null;
}

/** @param {string|null|undefined} code @param {{short?: boolean}} [opts] @returns {string|null} */
export function localizeCause(code, { short = false } = {}) {
  const raw = String(code || '').trim();
  if (!raw) return null;
  const norm = normalizeQuotaReadCode(raw);
  const entry = norm ? QUOTA_READ_CODES[norm] : QUOTA_READ_CODES.read_failed;
  return tp(short ? entry.short : entry.detail);
}

/** @param {string|null|undefined} code @returns {string|null} */
export function shortCause(code) {
  return localizeCause(code, { short: true });
}

/** @param {QuotaAccount|null} c @param {boolean} [stale] @returns {QuotaReadCode|null} */
export function accountCause(c, stale = false) {
  if (!c) return null;
  const ql = c.quota_readable;
  if (ql && ql.state === 'no') {
    const code = normalizeQuotaReadCode(ql.code);
    if (code) return code;
    if (ql.reason) return 'read_failed';
  }
  const hasError = (/** @type {{error_code?: string|null, error?: string|null}} */ p) => !!(p && (normalizeQuotaReadCode(p.error_code) || p.error));
  const machines = (c.machines || []).filter((p) => (stale ? hasError(p) : true));
  if (!machines.length || !machines.every(hasError)) return null;
  const recent = machines.reduce((a, b) =>
    (String(b.seen_at || '') > String(a.seen_at || '') ? b : a));
  return normalizeQuotaReadCode(recent.error_code) || 'read_failed';
}

/** @param {QuotaWindow|null} q @returns {boolean} */
export function isRequestQuota(q) {
  if (!q || q.unit === 'amount') return false;
  if (q.unit === 'requests') return true;
  if (q.limit != null && Number.isFinite(Number(q.limit)) && Number(q.limit) > 0) return true;
  const w = String(q.window || '').trim().toLowerCase();
  return w === 'day' || w === 'jour';
}

/** @param {QuotaWindow|null} q @returns {number|null} */
export function quotaPercent(q) {
  if (!q || q.unit === 'amount') return null;
  if (q.utilization != null && Number.isFinite(Number(q.utilization))) {
    return Math.round(Number(q.utilization) * 10) / 10;
  }
  const used = Number(q.used);
  const limit = Number(q.limit);
  if (Number.isFinite(used) && Number.isFinite(limit) && limit > 0) {
    return Math.round(Math.max(0, Math.min(100, (used / limit) * 100)) * 10) / 10;
  }
  return null;
}

/** @param {QuotaWindow|null} q @param {number} [defaultLimit] @returns {{used: number, limit: number}|null} */
export function quotaRequestCount(q, defaultLimit = DEFAULT_DAILY_REQUEST_LIMIT) {
  if (!q || !isRequestQuota(q)) return null;
  const explicitLimit = q.limit != null && Number.isFinite(Number(q.limit)) && Number(q.limit) > 0
    ? Number(q.limit) : null;
  const w = String(q.window || '').trim().toLowerCase();
  const limit = explicitLimit ?? ((w === 'day' || w === 'jour') && defaultLimit > 0 ? defaultLimit : null);
  if (limit == null) return null;
  if (q.used != null && Number.isFinite(Number(q.used))) {
    return { used: Math.max(0, Math.round(Number(q.used))), limit };
  }
  const pct = Number(q.utilization);
  if (!Number.isFinite(pct)) return null;
  const used = Math.max(0, Math.min(limit, Math.round((pct * limit) / 100)));
  return { used, limit };
}

/** @param {QuotaWindow|null} q @param {{style?: string, defaultLimit?: number}} [opts] @returns {{main: string, count: string|null, detail: string|null, pct: number|null}} */
export function quotaDisplay(q, { style = 'compact', defaultLimit = DEFAULT_DAILY_REQUEST_LIMIT } = {}) {
  if (!q) return { main: '—', count: null, detail: null, pct: null };
  if (q.unit === 'amount') {
    const v = Number(q.utilization);
    return { main: Number.isFinite(v) ? formatDecimal(v, 1) : '—', count: null, detail: null, pct: null };
  }
  const pct = quotaPercent(q);
  const req = quotaRequestCount(q, defaultLimit);
  const count = req ? `${formatInteger(req.used)} / ${formatInteger(req.limit)}` : null;
  const detail = count ? tp('forfaits.requests_count_detail', { count }) : null;
  if (pct == null) return { main: '—', count, detail, pct: null };
  let main;
  if (style === 'full') {
    main = formatPercent(pct, 1);
  } else {
    const rounded = pct >= 10 || Math.abs(pct - Math.round(pct)) < 0.05
      ? Math.round(pct) : Math.round(pct * 10) / 10;
    main = style === 'tight' ? `${formatDecimal(rounded, 1)}%` : formatPercent(rounded, 1);
  }
  return { main, count, detail, pct };
}

/** @param {QuotaWindow|null} q @returns {number} */
export function quotaOrderValue(q) {
  if (!q) return -1;
  if (q.unit === 'amount') return Number(q.utilization ?? -1);
  const pct = quotaPercent(q);
  return pct != null ? pct : -1;
}

/** @param {QuotaWindow} q @param {QuotaWindow|null} cur @returns {boolean} */
export function prevails(q, cur) {
  if (!cur) return true;
  const a = String(q.measured_at || ''), b = String(cur.measured_at || '');
  if (a !== b) return a > b;
  return quotaOrderValue(q) > quotaOrderValue(cur);
}

// Keep last real value when a measure fails now.
/** @param {QuotaAccount[]} cs @returns {QuotaWindow[]} */
export function measureLast(cs) {
  const byKey = new Map();
  for (const c of cs) for (const q of c.quotas || []) {
    const key = `${normalizeScope(q.scope)}\0${q.window}`;
    const cur = byKey.get(key);
    if (prevails(q, cur)) byKey.set(key, q);
  }
  return [...byKey.values()].sort(compareQuotaOrder);
}

const GONE_S = 6 * 3600;

/** @param {QuotaWindow[]|null} qs @returns {{scope: string, quotas: QuotaWindow[]}[]} */
export function groupByScope(qs) {
  const byScope = new Map();
  for (const q of [...(qs || [])].sort(compareQuotaOrder)) {
    const sc = normalizeScope(q.scope);
    if (!byScope.has(sc)) byScope.set(sc, []);
    byScope.get(sc).push(q);
  }
  return [...byScope.entries()].map(([scope, quotas]) => ({ scope, quotas }));
}

/** @param {QuotaWindow|null} q @param {number|null} [nowMs] @returns {boolean} */
export function isQuotaWindowReset(q, nowMs) {
  return nowMs != null && !!q && !!q.resets_at && (parseIsoTime(q.resets_at) ?? Infinity) <= nowMs;
}

// Dropped when reset already elapsed to avoid a stale 100% pin.
/** @param {QuotaAccount[]} cs @param {number|null} [nowMs] @returns {{quotas: QuotaWindow[], shown: QuotaWindow[], groups: {scope: string, quotas: QuotaWindow[]}[], fresh: QuotaWindow|null}} */
export function shownWindows(cs, nowMs = null) {
  const allOnes = measureLast(cs);
  const tMax = Math.max(...allOnes.map((q) => parseIsoTime(q.measured_at) ?? -Infinity));
  const quotas = allOnes.filter((q) => {
    if (nowMs != null && isQuotaWindowReset(q, nowMs)) return false;
    const t = parseIsoTime(q.measured_at);
    return t == null || (tMax - t) / 1000 <= GONE_S;
  });
  if (!quotas.length) return { quotas, shown: [], groups: [], fresh: null };
  const groups = groupByScope(quotas).map(({ scope, quotas }) => {
    const main = quotas.filter((q) => FEN_ORDER.includes(q.window));
    return { scope, quotas: main.length ? main : [quotas[0]] };
  });
  const shown = groups.flatMap((g) => g.quotas);
  const fresh = shown.reduce((a, b) =>
    String(b.measured_at || '') > String(a.measured_at || '') ? b : a);
  return { quotas, shown, groups, fresh };
}

/** @param {QuotaAccount[]} cs @param {number|null} [nowMs] @returns {string} */
export function mainScope(cs, nowMs = null) {
  const { groups } = shownWindows(cs, nowMs);
  if (!groups.length) return '';
  const explicit = (cs || []).map((c) => c && c.primary_scope).find((s) => s != null && String(s).trim() !== '');
  if (explicit != null) {
    const norm = normalizeScope(explicit);
    if (groups.some((g) => normalizeScope(g.scope) === norm)) return norm;
  }
  return groups[0].scope;
}

export const QUOTA_ABSENT_CODES = new Set(['no_endpoint', 'no_recent_rate_limit', 'unmeasured']);

/** @param {string|null|undefined} code @returns {boolean} */
export function isNoRecentRateLimit(code) {
  return String(code || '').trim().toLowerCase() === 'no_recent_rate_limit';
}

/** @param {QuotaAccount[]} cs @param {number} now @returns {{ageS: number|null, stale: boolean, causeCode: QuotaReadCode|null, cause: string|null, causeDetail: string|null, quotaUnreadable: boolean, degrade: boolean, lastObserved: boolean}} */
export function blockState(cs, now) {
  const { fresh } = shownWindows(cs, now);
  if (!fresh) return { ageS: null, stale: false, causeCode: null, cause: null, causeDetail: null, quotaUnreadable: false, degrade: false, lastObserved: false };
  const t = parseIsoTime(fresh.measured_at);
  const ageS = t == null ? null : (now - t) / 1000;
  const stale = ageS != null && ageS > STALE_S;
  const carrier = cs.find((c) => (c.quotas || []).includes(fresh));
  const causeCode = carrier ? accountCause(carrier, stale) : null;
  const qr = carrier && carrier.quota_readable;
  const quotaUnreadable = !!(qr && qr.state === 'no' && causeCode != null
    && (causeCode === normalizeQuotaReadCode(qr.code) || (!qr.code && qr.reason)));
  const noRecent = isNoRecentRateLimit(causeCode);
  // Codex "no recent session" is neutral muted, not a failure (#518).
  const cause = noRecent ? null : shortCause(causeCode);
  const causeDetail = noRecent ? null : (causeCode ? localizeCause(causeCode) : null);
  return { ageS, stale, causeCode, cause, causeDetail, quotaUnreadable,
    degrade: stale || (!noRecent && (cause != null || causeDetail != null)),
    lastObserved: noRecent };
}

export const LEVEL_THRESHOLDS = QUOTA_LEVEL_THRESHOLDS;

/** @param {number|null} pct @param {boolean} [stale] @param {{darkOrange: number, orange: number}} [threshold] @returns {string} */
export function quotaTier(pct, stale = false, threshold = LEVEL_THRESHOLDS) {
  if (stale) return 'stale';
  if (pct == null || !Number.isFinite(pct)) return 'open';
  if (pct >= 100) return 'blocked';
  if (pct >= threshold.darkOrange) return 'warn';
  if (pct >= threshold.orange) return 'warm';
  return 'open';
}

/** @param {QuotaWindow|null} q @param {boolean} [stale] @param {number|null} [nowMs] @returns {string} */
export function levelTier(q, stale = false, nowMs = null) {
  if (nowMs != null && isQuotaWindowReset(q, nowMs)) return 'stale';
  if (stale) return 'stale';
  if (!q || q.unit === 'amount') return 'open';
  return quotaTier(quotaPercent(q), false);
}

/** @param {QuotaWindow|null} shortWin @param {boolean} [stale] @returns {boolean} */
export function isShortWindowTension(shortWin, stale = false) {
  if (!shortWin || stale) return false;
  const tier = levelTier(shortWin, false);
  return tier === 'warn' || tier === 'blocked';
}

/**
 * @param {Array.<number|null>} points
 * @param {number} from
 * @param {number} to
 * @returns {number[][]}
 */
export function runsOf(points, from, to) {
  const out = [];
  /** @type {number[]|null} */
  let cur = null;
  for (let k = from; k < to; k++) {
    if (points[k] == null) { cur = null; continue; }
    if (!cur) { cur = []; out.push(cur); }
    cur.push(k);
  }
  return out;
}

/**
 * @param {Array.<{scope: string, points: Array.<number|null>, total?: number, peak?: number}>|null|undefined} curves
 * @returns {Array.<{scope: string, cls: string, peak: number, scale: number, points: Array.<number|null>, ratios: Array.<number|null>}>}
 */
export function stackedScopeCurves(curves) {
  if (!Array.isArray(curves) || !curves.length) return [];
  return curves.map((c, i) => {
    const peak = typeof c.peak === 'number' && Number.isFinite(c.peak) && c.peak > 0 ? c.peak : 0;
    const scale = peak || 1;
    const points = Array.isArray(c.points) ? c.points : [];
    return {
      scope: c.scope,
      cls: i % 2 ? 'b' : 'a',
      peak,
      scale,
      points,
      ratios: points.map((v) => (v == null || !Number.isFinite(v) ? null : v / scale)),
    };
  });
}

/**
 * @param {Array.<{scope: string, points: Array.<number|null>, total?: number, peak?: number}>|null|undefined} curves
 * @param {{step?: number, days?: number, width?: number, height?: number}} [opts]
 * @returns {Array.<{scope: string, label: string, cls: string, peak: number, peakText: string, aria: string, hours: number, segments: Array.<{lineD: string, areaD: string}>, isolatedPoints: Array.<{cx: string, cy: string}>, endPoint: {cx: string, cy: string}|null}>}
 */
export function scopeCurveModels(curves, { step = 4, days = 7, width = 168, height = 28 } = {}) {
  return stackedScopeCurves(curves).map((c) => {
    const label = c.scope ? scopeLabel(c.scope, { short: true }) : tp('forfaits.scope_general_short');
    const peakFmt = formatPercent(c.peak, 1);
    const aria = `${label} — ${tp('forfaits.curve_aria', { pas: step, n: days, pic: peakFmt })}`;
    const n = c.ratios.length;
    const X = (/** @type {number} */ k) => (n > 1 ? width * k / (n - 1) : width);
    const Y = (/** @type {number} */ r) => (height - 3) * (1 - r) + 1.5;
    const line = (/** @type {number[]} */ run) =>
      run.map((k, j) => `${j ? 'L' : 'M'}${X(k).toFixed(1)} ${Y(/** @type {number} */ (c.ratios[k])).toFixed(1)}`).join('');
    const runs = runsOf(c.ratios, 0, n);
    const lastRun = runs.length ? runs[runs.length - 1] : null;
    const end = lastRun ? lastRun[lastRun.length - 1] : null;
    const segments = [];
    const isolatedPoints = [];
    for (const run of runs) {
      if (run.length < 2) {
        if (run[0] !== end) {
          isolatedPoints.push({
            cx: X(run[0]).toFixed(1),
            cy: Y(/** @type {number} */ (c.ratios[run[0]])).toFixed(1),
          });
        }
        continue;
      }
      const lineD = line(run);
      const x0 = X(run[0]).toFixed(1);
      const x1 = X(run[run.length - 1]).toFixed(1);
      segments.push({
        lineD,
        areaD: `${lineD}L${x1} ${height - 1}L${x0} ${height - 1}Z`,
      });
    }
    const endPoint = end != null
      ? { cx: X(end).toFixed(1), cy: Y(/** @type {number} */ (c.ratios[end])).toFixed(1) }
      : null;
    return {
      scope: c.scope,
      label,
      cls: c.cls,
      peak: c.peak,
      peakText: tp('forfaits.credit_peak', { pic: peakFmt, pas: step }),
      aria,
      hours: c.points.length * step || width,
      segments,
      isolatedPoints,
      endPoint,
    };
  });
}
