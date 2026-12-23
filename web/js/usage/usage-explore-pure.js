// @ts-check
/*
 * Odea v2 — usage-explore-pure.js: pure filter/URL state, measure formatting,
 * and unknown/partial handling for the Usage exploration view (#1381).
 * Zero DOM, zero browser globals, zero network.
 */

/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3BillingTier} Apiv3BillingTier */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3CognitiveLevel} Apiv3CognitiveLevel */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3UsageCompare} Apiv3UsageCompare */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3UsageCompareRow} Apiv3UsageCompareRow */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3UsageGroupBy} Apiv3UsageGroupBy */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3UsageMeasureTotals} Apiv3UsageMeasureTotals */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3UsageMetric} Apiv3UsageMetric */
/** @template {keyof import('../../../tests/front/types/api.generated.js').Routes} R @typedef {import('../../../tests/front/types/api.generated.js').Reply<R>} Reply */
/** @typedef {NonNullable<Reply<'GET /api/v3/ui/usage'>['sessions']>[number]} UiUsageSessionItem */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3UsageWindowName} Apiv3UsageWindowName */

/**
 * @typedef {object} ExploreFilterState
 * @property {Apiv3UsageWindowName} window
 * @property {string | null} from
 * @property {string | null} to
 * @property {string | null} sliceFrom
 * @property {string | null} sliceTo
 * @property {Apiv3BillingTier | null} billingTier
 * @property {number | null} toolAccountId
 * @property {string | null} project
 * @property {string | null} tool
 * @property {Apiv3CognitiveLevel | null} level
 * @property {Apiv3UsageMetric} metric
 * @property {Apiv3UsageGroupBy} groupBy
 */

/**
 * @typedef {object} UsageSessionMinuteEvent
 * @property {string} event_kind
 * @property {number | null} [handoff_id]
 * @property {number | null} [target_session_id]
 * @property {number | null} [context_used]
 */

/**
 * @typedef {object} UsageSessionMinuteItem
 * @property {string} minute
 * @property {number} working_seconds
 * @property {string | null} [reasoning]
 * @property {Apiv3UsageMeasureTotals} measures
 * @property {number | null} [hit_rate_pct]
 * @property {number | null} [pause_seconds]
 * @property {UsageSessionMinuteEvent[] | null} [events]
 */

/**
 * True when a session's detail has something to show: rows, or a part that could not be read.
 * @param {UsageSessionMinutesPayload | null | undefined} payload
 * @returns {boolean}
 */
export function hasSessionDetail(payload) {
  return Boolean(payload && (payload.minutes?.length || payload.lineage?.length || payload.unread?.length));
}

/**
 * @typedef {object} UsageSessionMinutesPayload
 * @property {string[]} [unread]
 * @property {number} session_id
 * @property {string | null} [code]
 * @property {string | null} [role]
 * @property {number | null} [thread_id]
 * @property {string | null} [thread_subject]
 * @property {string} tool
 * @property {string | null} [model]
 * @property {Apiv3BillingTier | null} [billing_tier]
 * @property {string | null} [account_label]
 * @property {string} from
 * @property {string} to
 * @property {Apiv3UsageMeasureTotals} totals
 * @property {import('../../../tests/front/types/api.generated.js').Apiv3UsageLineageStep[] | null} [lineage]
 * @property {UsageSessionMinuteItem[] | null} [minutes]
 */

import { currentAppLanguage, translate, tp } from '../i18n/i18n-pure.js';
import { formatHourMinute, formatInteger, formatShortDayTime, formatUsage, parisParts } from '../core/formats-pure.js';
import { sessionLevelInfo } from '../participants/model-pure.js';
import { toolDisplayName } from '../core/tools.js';

/** @type {readonly Apiv3UsageWindowName[]} */
export const EXPLORE_WINDOWS = Object.freeze(['15m', '1h', '5h', '24h', '7d', '30d', '90d', 'all']);

/** @type {readonly Apiv3UsageMetric[]} */
export const EXPLORE_METRICS = Object.freeze(['calls', 'input', 'cache_write', 'cache_read', 'output']);

/** @type {readonly Apiv3BillingTier[]} */
export const EXPLORE_ORIGINS = Object.freeze(['paid', 'free', 'local']);

/** @type {readonly Apiv3UsageGroupBy[]} */
export const EXPLORE_GROUP_BYS = Object.freeze([
  'level', 'billing_tier', 'tool', 'account', 'model', 'project', 'thread', 'session',
]);

/** @type {readonly Apiv3CognitiveLevel[]} */
export const EXPLORE_LEVELS = Object.freeze(['basic', 'standard', 'advanced', 'expert', 'max']);

const LEVEL_RANK_BY_KEY = { basic: 10, standard: 20, advanced: 30, expert: 40, max: 50 };

/** @type {Record<Apiv3UsageMetric, { labelKey: string, tipKey: string }>} */
export const MEASURE_META = {
  calls: { labelKey: 'usage_explore.metric_calls', tipKey: 'usage_explore.metric_calls_tip' },
  input: { labelKey: 'usage_explore.metric_input', tipKey: 'usage_explore.metric_input_tip' },
  cache_write: { labelKey: 'usage_explore.metric_cache_write', tipKey: 'usage_explore.metric_cache_write_tip' },
  cache_read: { labelKey: 'usage_explore.metric_cache_read', tipKey: 'usage_explore.metric_cache_read_tip' },
  output: { labelKey: 'usage_explore.metric_output', tipKey: 'usage_explore.metric_output_tip' },
};

/** Default exploration filter state. */
/** @returns {ExploreFilterState} */
export function defaultExploreFilter() {
  return {
    window: '24h',
    from: null,
    to: null,
    sliceFrom: null,
    sliceTo: null,
    billingTier: null,
    toolAccountId: null,
    project: null,
    tool: null,
    level: null,
    metric: 'calls',
    groupBy: 'level',
  };
}

/** @param {string | null} raw @returns {string | null} */
function cleanIsoParam(raw) {
  const s = (raw || '').trim();
  if (!s) return null;
  const ms = Date.parse(s);
  return Number.isFinite(ms) ? s : null;
}

/** @template {string} T @param {string | null} raw @param {readonly T[]} allowed @param {T} fallback @returns {T} */
function oneOf(raw, allowed, fallback) {
  const s = (raw || '').trim().toLowerCase();
  const hit = allowed.find((v) => v === s);
  return hit || fallback;
}

/** @template {string} T @param {string | null} raw @param {readonly T[]} allowed @returns {T | null} */
function nullableOneOf(raw, allowed) {
  const s = (raw || '').trim().toLowerCase();
  if (!s || s === 'all') return null;
  return allowed.find((v) => v === s) || null;
}

/** @param {string} search @returns {Map<string, string>} */
function parseQueryMap(search) {
  /** @type {Map<string, string>} */
  const map = new Map();
  const raw = (search && search.startsWith('?') ? search.slice(1) : (search || '')).trim();
  if (!raw) return map;
  for (const part of raw.split('&')) {
    if (!part) continue;
    const eq = part.indexOf('=');
    const k = decodeURIComponent((eq >= 0 ? part.slice(0, eq) : part).replace(/\+/g, ' '));
    const v = eq >= 0 ? decodeURIComponent(part.slice(eq + 1).replace(/\+/g, ' ')) : '';
    map.set(k, v);
  }
  return map;
}

/** Parses URL search parameters into a validated ExploreFilterState. */
/** @param {string} search @returns {ExploreFilterState} */
export function parseExploreUrlSearch(search) {
  const base = defaultExploreFilter();
  const q = parseQueryMap(search);

  const from = cleanIsoParam(q.get('from') ?? null);
  const to = cleanIsoParam(q.get('to') ?? null);
  if (from && to && Date.parse(from) < Date.parse(to)) {
    base.window = 'custom';
    base.from = from;
    base.to = to;
  } else {
    base.window = oneOf(q.get('window') ?? null, EXPLORE_WINDOWS, '24h');
  }

  const sf = cleanIsoParam(q.get('slice_from') ?? null);
  const st = cleanIsoParam(q.get('slice_to') ?? null);
  if (sf && st && Date.parse(sf) < Date.parse(st)) {
    base.sliceFrom = sf;
    base.sliceTo = st;
  }

  base.billingTier = nullableOneOf(q.get('billing_tier') ?? null, EXPLORE_ORIGINS);
  const rawAcc = (q.get('tool_account_id') || '').trim();
  if (/^\d+$/.test(rawAcc) && Number(rawAcc) > 0) {
    base.toolAccountId = Number(rawAcc);
  }
  const proj = (q.get('project') || '').trim();
  if (proj) base.project = proj;
  const tl = (q.get('tool') || '').trim().toLowerCase();
  if (tl) base.tool = tl;
  base.level = nullableOneOf(q.get('level') ?? null, EXPLORE_LEVELS);
  base.metric = oneOf(q.get('metric') ?? null, EXPLORE_METRICS, 'calls');
  base.groupBy = oneOf(q.get('group_by') ?? null, EXPLORE_GROUP_BYS, 'level');
  return base;
}

/** Serializes an ExploreFilterState to URLSearchParams (omitting default values). */
/** @param {ExploreFilterState} filter @param {boolean} [includeAll] @returns {URLSearchParams} */
function serializeExploreParams(filter, includeAll = false) {
  const p = new URLSearchParams();
  if (filter.window === 'custom' && filter.from && filter.to) {
    p.set('from', filter.from);
    p.set('to', filter.to);
  } else if (includeAll || filter.window !== '24h') {
    p.set('window', filter.window === 'custom' ? '24h' : filter.window);
  }
  if (filter.sliceFrom && filter.sliceTo) {
    p.set('slice_from', filter.sliceFrom);
    p.set('slice_to', filter.sliceTo);
  }
  if (filter.billingTier) p.set('billing_tier', filter.billingTier);
  if (filter.toolAccountId && filter.toolAccountId > 0) p.set('tool_account_id', String(filter.toolAccountId));
  if (filter.project) p.set('project', filter.project);
  if (filter.tool) p.set('tool', filter.tool);
  if (filter.level) p.set('level', filter.level);
  if (includeAll || filter.metric !== 'calls') p.set('metric', filter.metric);
  if (includeAll || filter.groupBy !== 'level') p.set('group_by', filter.groupBy);
  return p;
}

/** Builds the `GET /api/v3/ui/usage` API URL for the active filter state. */
/** @param {ExploreFilterState} filter @param {{ includeSubscriptions?: boolean }} [options] @returns {string} */
export function buildExploreApiUrl(filter, options) {
  const p = serializeExploreParams(filter, true);
  if (options && options.includeSubscriptions === false) {
    p.set('include_subscriptions', 'false');
  }
  const qs = p.toString();
  return qs ? `/api/v3/ui/usage?${qs}` : '/api/v3/ui/usage';
}

/** Server `usageMinutesMaxSpan` (6 hours in ms). */
const USAGE_MINUTES_MAX_SPAN_MS = 6 * 60 * 60 * 1000;

/**
 * Builds the `GET /api/v3/usage/sessions/:id/minutes` API URL for the active filter state.
 * Omits `from`/`to` when unset (leaving the server default on non-custom windows without a slice),
 * and bounds any explicit range to at most `USAGE_MINUTES_MAX_SPAN_MS` (6h, ending at `to`).
 * @param {number} sessionId
 * @param {ExploreFilterState} filter
 * @returns {string}
 */
export function buildExploreMinutesUrl(sessionId, filter) {
  const hasSlice = Boolean(filter.sliceFrom && filter.sliceTo);
  const rawFrom = cleanIsoParam(hasSlice ? filter.sliceFrom : filter.from);
  const rawTo = cleanIsoParam(hasSlice ? filter.sliceTo : filter.to);
  const p = new URLSearchParams();
  if (rawFrom && rawTo) {
    const fromMs = Date.parse(rawFrom);
    const toMs = Date.parse(rawTo);
    if (fromMs < toMs) {
      const boundedFrom = toMs - fromMs > USAGE_MINUTES_MAX_SPAN_MS
        ? new Date(toMs - USAGE_MINUTES_MAX_SPAN_MS).toISOString()
        : rawFrom;
      p.set('from', boundedFrom);
      p.set('to', rawTo);
    }
  } else if (rawFrom) {
    p.set('from', rawFrom);
  } else if (rawTo) {
    p.set('to', rawTo);
  }
  const qs = p.toString();
  return `/api/v3/usage/sessions/${sessionId}/minutes${qs ? `?${qs}` : ''}`;
}

/** Builds the browser URL path preserving pathname and hash while updating search params. */
/** @param {string} pathname @param {ExploreFilterState} filter @param {string} [hash] @returns {string} */
export function buildExploreUrlPath(pathname, filter, hash = '') {
  const qs = serializeExploreParams(filter, false).toString();
  return `${pathname || '/usage'}${qs ? `?${qs}` : ''}${hash || ''}`;
}

/** Returns a copy of `filter` with any active time slice cleared. */
/** @param {ExploreFilterState} filter @returns {ExploreFilterState} */
export function clearExploreSlice(filter) {
  return { ...filter, sliceFrom: null, sliceTo: null };
}

/** True when any facet, slice, or non-default range is active. */
/** @param {ExploreFilterState} filter @returns {boolean} */
export function hasActiveExploreFilters(filter) {
  return Boolean(
    filter.window !== '24h' ||
    filter.sliceFrom ||
    filter.billingTier ||
    filter.toolAccountId ||
    filter.project ||
    filter.tool ||
    filter.level,
  );
}

/** Reads the canonical value and partiality flag for one metric (or `total_input`). */
/**
 * @param {Apiv3UsageMeasureTotals | null | undefined} measures
 * @param {Apiv3UsageMetric | 'total_input'} metric
 * @returns {{ value: number | null, partial: boolean }}
 */
export function measureFieldValue(measures, metric) {
  if (!measures) return { value: null, partial: false };
  switch (metric) {
    case 'calls':
      return { value: measures.calls ?? null, partial: Boolean(measures.calls_partial) };
    case 'input':
      return { value: measures.input ?? null, partial: Boolean(measures.input_partial) };
    case 'cache_write':
      return { value: measures.cache_write ?? null, partial: Boolean(measures.cache_write_partial) };
    case 'cache_read':
      return { value: measures.cache_read ?? null, partial: Boolean(measures.cache_read_partial) };
    case 'output':
      return { value: measures.output ?? null, partial: Boolean(measures.output_partial) };
    case 'total_input':
      return { value: measures.total_input ?? null, partial: Boolean(measures.total_input_partial) };
    default:
      return { value: null, partial: false };
  }
}

/** Formats a numeric measure value, keeping `null` strictly as "unknown" (never "0"). */
/**
 * @param {number | null | undefined} value
 * @param {boolean} partial
 * @param {Apiv3UsageMetric | 'total_input'} metric
 * @param {string} [languageCode]
 * @returns {{ text: string, unknown: boolean, partial: boolean }}
 */
export function formatMeasureDisplay(value, partial, metric, languageCode) {
  const lang = languageCode || currentAppLanguage();
  if (value == null || !Number.isFinite(value)) {
    return { text: translate(lang, 'usage_explore.unknown'), unknown: true, partial };
  }
  const formatted = metric === 'calls' ? formatInteger(value, lang) : formatUsage(value, lang);
  const text = partial ? translate(lang, 'usage_explore.partial_value', { val: formatted }) : formatted;
  return { text, unknown: false, partial };
}

/** Formats a bare metric axis/median number (`null` -> `'—'`). */
/** @param {number | null | undefined} value @param {Apiv3UsageMetric} metric @param {string} [languageCode] @returns {string} */
export function formatMetricScalar(value, metric, languageCode) {
  const lang = languageCode || currentAppLanguage();
  if (value == null || !Number.isFinite(value)) return translate(lang, 'usage_explore.unknown');
  if (metric === 'calls') {
    const rounded = value >= 10 || Number.isInteger(value) ? Math.round(value) : Number(value.toFixed(1));
    return formatInteger(rounded, lang);
  }
  return formatUsage(value, lang);
}

/** Formats a rhythm interval step duration (`step_s`) concisely. */
/** @param {number} stepS @param {string} [languageCode] @returns {string} */
export function formatStepDuration(stepS, languageCode) {
  const lang = languageCode || currentAppLanguage();
  if (!(stepS > 0)) return translate(lang, 'usage_explore.step_m', { n: 1 });
  if (stepS < 60) return translate(lang, 'usage_explore.step_s', { n: Math.round(stepS) });
  if (stepS < 3600) return translate(lang, 'usage_explore.step_m', { n: Math.round(stepS / 60) });
  return translate(lang, 'usage_explore.step_h', { n: Math.round(stepS / 3600) });
}

/** Formats a time slice range concisely in Paris time. */
/** @param {string} fromIso @param {string} toIso @param {string} [languageCode] @returns {{ from: string, to: string }} */
export function formatSliceSpan(fromIso, toIso, languageCode) {
  const lang = languageCode || currentAppLanguage();
  const f = new Date(fromIso);
  const t = new Date(toIso);
  if (Number.isNaN(f.getTime()) || Number.isNaN(t.getTime())) return { from: '—', to: '—' };
  const fp = parisParts(f);
  const tp = parisParts(t);
  const sameDay = fp.year === tp.year && fp.month === tp.month && fp.day === tp.day;
  return {
    from: formatShortDayTime(f, lang),
    to: sameDay ? formatHourMinute(t, lang) : formatShortDayTime(t, lang),
  };
}

/** Localized Origin label for `paid` | `free` | `local`. */
/** @param {Apiv3BillingTier | string | null | undefined} tier @param {string} [languageCode] @returns {string} */
export function originLabel(tier, languageCode) {
  const lang = languageCode || currentAppLanguage();
  if (tier === 'paid' || tier === 'free' || tier === 'local') {
    return translate(lang, `usage_explore.origin_${tier}`);
  }
  return translate(lang, 'usage_explore.compare_unknown');
}

/** Localized group-by dimension label. */
/** @param {Apiv3UsageGroupBy} groupBy @param {string} [languageCode] @returns {string} */
export function groupByLabel(groupBy, languageCode) {
  const lang = languageCode || currentAppLanguage();
  return translate(lang, `usage_explore.group_${groupBy}`);
}

/** Localized level label for a cognitive level slug. */
/** @param {string | null | undefined} level @param {string} [languageCode] @returns {string} */
export function exploreLevelLabel(level, languageCode) {
  const lang = languageCode || currentAppLanguage();
  if (!level) return '';
  const clean = String(level).trim().toLowerCase();
  if (Object.hasOwn(LEVEL_RANK_BY_KEY, clean)) {
    const rank = LEVEL_RANK_BY_KEY[/** @type {keyof typeof LEVEL_RANK_BY_KEY} */ (clean)];
    return translate(lang, `tier.${rank}.label`);
  }
  const info = sessionLevelInfo(clean);
  return info ? info.label : clean;
}

/** Localizes a Compare row label consistently across all `group_by` dimensions. */
/** @param {Apiv3UsageCompareRow} row @param {Apiv3UsageGroupBy} groupBy @param {string} [languageCode] @returns {string} */
export function compareRowDisplayLabel(row, groupBy, languageCode) {
  const lang = languageCode || currentAppLanguage();
  if (row.key === 'unknown' || row.key === '?') return translate(lang, 'usage_explore.compare_unknown');
  if (row.key === 'unassigned') return translate(lang, 'usage_explore.compare_unassigned');
  if (groupBy === 'thread' && row.key === 'none') return translate(lang, 'usage_explore.session_no_thread');
  if (groupBy === 'billing_tier') return originLabel(row.key, lang);
  if (groupBy === 'level') return exploreLevelLabel(row.key, lang) || row.label;
  if (groupBy === 'tool') return toolDisplayName(row.key) || row.label;
  return row.label || row.key;
}

/** Primary title for a Notable session: role and thread first, never twenty generic tool names. */
/** @param {UiUsageSessionItem} session @param {string} [languageCode] @returns {string} */
export function sessionPrimaryTitle(session, languageCode) {
  const lang = languageCode || currentAppLanguage();
  const role = (session.role || '').trim();
  if (role) return role;
  const threadSubj = (session.thread_subject || '').trim();
  if (threadSubj) return threadSubj;
  const repoTool = [session.repository, toolDisplayName(session.tool)].filter(Boolean).join(' · ');
  if (repoTool) return repoTool;
  if (session.agent) return session.agent;
  return translate(lang, 'ss.session_n', { id: session.id });
}

/** Formats an ISO timestamp or ms to `YYYY-MM-DDTHH:mm` in Paris time for datetime-local inputs. */
/** @param {string | number | null | undefined} input @returns {string} */
export function toParisDateTimeInput(input) {
  if (input == null) return '';
  const d = new Date(input);
  if (Number.isNaN(d.getTime())) return '';
  const p = parisParts(d);
  return `${p.year}-${p.month}-${p.day}T${p.hour}:${p.minute}`;
}

/** Sum of session measures across `sessions` for one metric, preserving partiality and `null`. */
/**
 * @param {UiUsageSessionItem[] | null | undefined} sessions
 * @param {Apiv3UsageMetric | 'total_input'} metric
 * @returns {{ value: number | null, partial: boolean }}
 */
function sumExploreSessionsMetric(sessions, metric) {
  const list = Array.isArray(sessions) ? sessions : [];
  if (!list.length) return { value: null, partial: false };
  let sum = 0;
  let knownCount = 0;
  let unknownCount = 0;
  let anyPartial = false;
  for (const s of list) {
    const f = measureFieldValue(s.measures, metric);
    if (f.value != null && Number.isFinite(f.value)) {
      sum += f.value;
      knownCount += 1;
    } else {
      unknownCount += 1;
    }
    if (f.partial) anyPartial = true;
  }
  if (knownCount === 0) return { value: null, partial: anyPartial };
  return { value: sum, partial: anyPartial || unknownCount > 0 };
}

/** Verifies the invariant `sum(sessions) == compare.total` across all canonical metrics. */
/**
 * @param {Apiv3UsageCompare | null | undefined} compare
 * @param {UiUsageSessionItem[] | null | undefined} sessions
 * @returns {{ matches: boolean, sessionCount: number, mismatches: string[] }}
 */
export function verifyCompareSessionsInvariant(compare, sessions) {
  const list = Array.isArray(sessions) ? sessions : [];
  if (!compare) return { matches: false, sessionCount: list.length, mismatches: ['missing_compare'] };
  /** @type {string[]} */
  const mismatches = [];
  if (compare.sessions !== list.length) {
    mismatches.push(`sessions:${list.length}!=${compare.sessions}`);
  }
  /** @type {readonly (Apiv3UsageMetric | 'total_input')[]} */
  const fields = ['calls', 'input', 'cache_write', 'cache_read', 'output', 'total_input'];
  for (const f of fields) {
    const sSum = sumExploreSessionsMetric(list, f);
    const cTot = measureFieldValue(compare.total, f);
    if (sSum.value !== cTot.value || sSum.partial !== cTot.partial) {
      mismatches.push(`${f}:${sSum.value}/${sSum.partial}!=${cTot.value}/${cTot.partial}`);
    }
  }
  return { matches: mismatches.length === 0, sessionCount: list.length, mismatches };
}

/** @param {ExploreFilterState} filter @param {Apiv3UsageCompareRow} row @param {Apiv3UsageGroupBy} groupBy @returns {ExploreFilterState} */
export function nextFilterFromCompareRow(filter, row, groupBy) {
  if (groupBy === 'billing_tier' && (row.key === 'paid' || row.key === 'free' || row.key === 'local')) {
    return { ...filter, billingTier: filter.billingTier === row.key ? null : /** @type {Apiv3BillingTier} */ (row.key) };
  }
  if (groupBy === 'level') return { ...filter, level: filter.level === row.key ? null : /** @type {Apiv3CognitiveLevel} */ (row.key) };
  if (groupBy === 'tool') return { ...filter, tool: filter.tool === row.key ? null : row.key };
  if (groupBy === 'project') return { ...filter, project: filter.project === row.key ? null : row.key };
  if (groupBy === 'account' && row.tool_account_id != null) {
    return { ...filter, toolAccountId: filter.toolAccountId === row.tool_account_id ? null : row.tool_account_id };
  }
  return { ...filter };
}

/** @param {Apiv3UsageCompareRow} row @param {Apiv3UsageGroupBy} groupBy @param {ExploreFilterState} filter @returns {boolean} */
export function isCompareRowFiltered(row, groupBy, filter) {
  if (groupBy === 'billing_tier') return filter.billingTier === row.key;
  if (groupBy === 'level') return filter.level === row.key;
  if (groupBy === 'tool') return filter.tool === row.key;
  if (groupBy === 'project') return filter.project === row.key;
  if (groupBy === 'account') return row.tool_account_id != null && filter.toolAccountId === row.tool_account_id;
  return false;
}

/** @param {Apiv3UsageCompareRow} row @param {Apiv3UsageGroupBy} groupBy @returns {boolean} */
export function canFilterCompareRow(row, groupBy) {
  if (row.key === 'unknown' || row.key === 'unassigned' || row.key === '?' || row.key === 'none') return false;
  if (groupBy === 'billing_tier') return row.key === 'paid' || row.key === 'free' || row.key === 'local';
  if (groupBy === 'level') return EXPLORE_LEVELS.includes(/** @type {import('../../../tests/front/types/api.generated.js').Apiv3CognitiveLevel} */ (row.key));
  if (groupBy === 'tool' || groupBy === 'project') return true;
  if (groupBy === 'account') return row.tool_account_id != null && row.tool_account_id > 0;
  return false;
}

/** @param {number | null | undefined} sec @returns {string} */
export function formatPauseSeconds(sec) {
  if (sec == null || !(sec > 0)) return '';
  if (sec < 60) return tp('usage_explore.step_s', { n: Math.round(sec) });
  if (sec < 3600) return tp('usage_explore.step_m', { n: Math.round(sec / 60) });
  return tp('usage_explore.step_h', { n: Math.round(sec / 3600) });
}
