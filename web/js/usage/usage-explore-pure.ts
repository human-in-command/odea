
export type Apiv3BillingTier = import('../../../tests/front/types/api.generated.js').Apiv3BillingTier;
export type Apiv3CognitiveLevel = import('../../../tests/front/types/api.generated.js').Apiv3CognitiveLevel;
export type Apiv3UsageCompare = import('../../../tests/front/types/api.generated.js').Apiv3UsageCompare;
export type Apiv3UsageCompareRow = import('../../../tests/front/types/api.generated.js').Apiv3UsageCompareRow;
export type Apiv3UsageGroupBy = import('../../../tests/front/types/api.generated.js').Apiv3UsageGroupBy;
export type Apiv3UsageMeasureTotals = import('../../../tests/front/types/api.generated.js').Apiv3UsageMeasureTotals;
export type Apiv3UsageMetric = import('../../../tests/front/types/api.generated.js').Apiv3UsageMetric;
export type Reply<R extends keyof import('../../../tests/front/types/api.generated.js').Routes> = import('../../../tests/front/types/api.generated.js').Reply<R>;
export type UiUsageSessionItem = NonNullable<Reply<'GET /api/v3/ui/usage'>['sessions']>[number];
export type Apiv3UsageWindowName = import('../../../tests/front/types/api.generated.js').Apiv3UsageWindowName;

export type ExploreFilterState = {
  window: Apiv3UsageWindowName;
  from: string | null;
  to: string | null;
  sliceFrom: string | null;
  sliceTo: string | null;
  billingTier: Apiv3BillingTier | null;
  toolAccountId: number | null;
  project: string | null;
  tool: string | null;
  level: Apiv3CognitiveLevel | null;
  metric: Apiv3UsageMetric;
  groupBy: Apiv3UsageGroupBy;
};

export type UsageSessionMinuteEvent = {
  event_kind: string;
  handoff_id?: number | null;
  target_session_id?: number | null;
  context_used?: number | null;
};

export type UsageSessionMinuteItem = {
  minute: string;
  working_seconds: number;
  reasoning?: string | null;
  measures: Apiv3UsageMeasureTotals;
  hit_rate_pct?: number | null;
  pause_seconds?: number | null;
  events?: UsageSessionMinuteEvent[] | null;
};

export function hasSessionDetail(payload: UsageSessionMinutesPayload | null | undefined): boolean {
  return Boolean(payload && (payload.minutes?.length || payload.lineage?.length || payload.unread?.length));
}

export type UsageSessionMinutesPayload = {
  unread?: string[];
  session_id: number;
  code?: string | null;
  role?: string | null;
  thread_id?: number | null;
  thread_subject?: string | null;
  tool: string;
  model?: string | null;
  billing_tier?: Apiv3BillingTier | null;
  account_label?: string | null;
  from: string;
  to: string;
  totals: Apiv3UsageMeasureTotals;
  lineage?: import('../../../tests/front/types/api.generated.js').Apiv3UsageLineageStep[] | null;
  minutes?: UsageSessionMinuteItem[] | null;
};

import { currentAppLanguage, translate, tp } from '../i18n/i18n-pure.ts';
import { formatHourMinute, formatInteger, formatShortDayTime, formatUsage, instanceParts } from '../core/formats-pure.ts';
import { sessionLevelInfo } from '../participants/model-pure.ts';
import { toolDisplayName } from '../core/tools.ts';

export const EXPLORE_WINDOWS: readonly Apiv3UsageWindowName[] = Object.freeze(['15m', '1h', '5h', '24h', '7d', '30d', '90d', 'all']);

export const EXPLORE_METRICS: readonly Apiv3UsageMetric[] = Object.freeze(['calls', 'input', 'cache_write', 'cache_read', 'output']);

export const EXPLORE_ORIGINS: readonly Apiv3BillingTier[] = Object.freeze(['paid', 'free', 'local']);

export const EXPLORE_GROUP_BYS: readonly Apiv3UsageGroupBy[] = Object.freeze([
  'level', 'billing_tier', 'tool', 'account', 'model', 'project', 'thread', 'session',
]);

export const EXPLORE_LEVELS: readonly Apiv3CognitiveLevel[] = Object.freeze(['basic', 'standard', 'advanced', 'expert', 'max']);

const LEVEL_RANK_BY_KEY = { basic: 10, standard: 20, advanced: 30, expert: 40, max: 50 };

export const MEASURE_META: Record<Apiv3UsageMetric, { labelKey: string, tipKey: string }> = {
  calls: { labelKey: 'usage_explore.metric_calls', tipKey: 'usage_explore.metric_calls_tip' },
  input: { labelKey: 'usage_explore.metric_input', tipKey: 'usage_explore.metric_input_tip' },
  cache_write: { labelKey: 'usage_explore.metric_cache_write', tipKey: 'usage_explore.metric_cache_write_tip' },
  cache_read: { labelKey: 'usage_explore.metric_cache_read', tipKey: 'usage_explore.metric_cache_read_tip' },
  output: { labelKey: 'usage_explore.metric_output', tipKey: 'usage_explore.metric_output_tip' },
};

export function defaultExploreFilter(): ExploreFilterState {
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

function cleanIsoParam(raw: string | null): string | null {
  const s = (raw || '').trim();
  if (!s) return null;
  const ms = Date.parse(s);
  return Number.isFinite(ms) ? s : null;
}

function oneOf<T extends string>(raw: string | null, allowed: readonly T[], fallback: T): T {
  const s = (raw || '').trim().toLowerCase();
  const hit = allowed.find((v) => v === s);
  return hit || fallback;
}

function nullableOneOf<T extends string>(raw: string | null, allowed: readonly T[]): T | null {
  const s = (raw || '').trim().toLowerCase();
  if (!s || s === 'all') return null;
  return allowed.find((v) => v === s) || null;
}

function parseQueryMap(search: string): Map<string, string> {
  const map: Map<string, string> = new Map();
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

export function parseExploreUrlSearch(search: string): ExploreFilterState {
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

function serializeExploreParams(filter: ExploreFilterState, includeAll: boolean = false): URLSearchParams {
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

export function buildExploreApiUrl(filter: ExploreFilterState, options?: { includeSubscriptions?: boolean }): string {
  const p = serializeExploreParams(filter, true);
  if (options && options.includeSubscriptions === false) {
    p.set('include_subscriptions', 'false');
  }
  const qs = p.toString();
  return qs ? `/api/v3/ui/usage?${qs}` : '/api/v3/ui/usage';
}

// Matches server usageMinutesMaxSpan (6 h).
const USAGE_MINUTES_MAX_SPAN_MS = 6 * 60 * 60 * 1000;

export function buildExploreMinutesUrl(sessionId: number, filter: ExploreFilterState): string {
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

export function buildExploreUrlPath(pathname: string, filter: ExploreFilterState, hash: string = ''): string {
  const qs = serializeExploreParams(filter, false).toString();
  return `${pathname || '/usage'}${qs ? `?${qs}` : ''}${hash || ''}`;
}

export function clearExploreSlice(filter: ExploreFilterState): ExploreFilterState {
  return { ...filter, sliceFrom: null, sliceTo: null };
}

export function hasActiveExploreFilters(filter: ExploreFilterState): boolean {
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

export function measureFieldValue(measures: Apiv3UsageMeasureTotals | null | undefined, metric: Apiv3UsageMetric | 'total_input'): { value: number | null, partial: boolean } {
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

/** Strict ground truth: keep null as unknown, never coerce to 0. */
export function formatMeasureDisplay(value: number | null | undefined, partial: boolean, metric: Apiv3UsageMetric | 'total_input', languageCode?: string): { text: string, unknown: boolean, partial: boolean } {
  const lang = languageCode || currentAppLanguage();
  if (value == null || !Number.isFinite(value)) {
    return { text: translate(lang, 'usage_explore.unknown'), unknown: true, partial };
  }
  const formatted = metric === 'calls' ? formatInteger(value, lang) : formatUsage(value, lang);
  const text = partial ? translate(lang, 'usage_explore.partial_value', { val: formatted }) : formatted;
  return { text, unknown: false, partial };
}

export function formatMetricScalar(value: number | null | undefined, metric: Apiv3UsageMetric, languageCode?: string): string {
  const lang = languageCode || currentAppLanguage();
  if (value == null || !Number.isFinite(value)) return translate(lang, 'usage_explore.unknown');
  if (metric === 'calls') {
    const rounded = value >= 10 || Number.isInteger(value) ? Math.round(value) : Number(value.toFixed(1));
    return formatInteger(rounded, lang);
  }
  return formatUsage(value, lang);
}

export function formatStepDuration(stepS: number, languageCode?: string): string {
  const lang = languageCode || currentAppLanguage();
  if (!(stepS > 0)) return translate(lang, 'usage_explore.step_m', { n: 1 });
  if (stepS < 60) return translate(lang, 'usage_explore.step_s', { n: Math.round(stepS) });
  if (stepS < 3600) return translate(lang, 'usage_explore.step_m', { n: Math.round(stepS / 60) });
  return translate(lang, 'usage_explore.step_h', { n: Math.round(stepS / 3600) });
}

export function formatSliceSpan(fromIso: string, toIso: string, languageCode?: string): { from: string, to: string } {
  const lang = languageCode || currentAppLanguage();
  const f = new Date(fromIso);
  const t = new Date(toIso);
  if (Number.isNaN(f.getTime()) || Number.isNaN(t.getTime())) return { from: '—', to: '—' };
  const fp = instanceParts(f);
  const tp = instanceParts(t);
  const sameDay = fp.year === tp.year && fp.month === tp.month && fp.day === tp.day;
  return {
    from: formatShortDayTime(f, lang),
    to: sameDay ? formatHourMinute(t, lang) : formatShortDayTime(t, lang),
  };
}

export function originLabel(tier: Apiv3BillingTier | string | null | undefined, languageCode?: string): string {
  const lang = languageCode || currentAppLanguage();
  if (tier === 'paid' || tier === 'free' || tier === 'local') {
    return translate(lang, `usage_explore.origin_${tier}`);
  }
  return translate(lang, 'usage_explore.compare_unknown');
}

export function groupByLabel(groupBy: Apiv3UsageGroupBy, languageCode?: string): string {
  const lang = languageCode || currentAppLanguage();
  return translate(lang, `usage_explore.group_${groupBy}`);
}

export function exploreLevelLabel(level: string | null | undefined, languageCode?: string): string {
  const lang = languageCode || currentAppLanguage();
  if (!level) return '';
  const clean = String(level).trim().toLowerCase();
  if (Object.hasOwn(LEVEL_RANK_BY_KEY, clean)) {
    const rank = LEVEL_RANK_BY_KEY[(clean as keyof typeof LEVEL_RANK_BY_KEY)];
    return translate(lang, `tier.${rank}.label`);
  }
  const info = sessionLevelInfo(clean);
  return info ? info.label : clean;
}

export function compareRowDisplayLabel(row: Apiv3UsageCompareRow, groupBy: Apiv3UsageGroupBy, languageCode?: string): string {
  const lang = languageCode || currentAppLanguage();
  if (row.key === 'unknown' || row.key === '?') return translate(lang, 'usage_explore.compare_unknown');
  if (row.key === 'unassigned') return translate(lang, 'usage_explore.compare_unassigned');
  if (groupBy === 'thread' && row.key === 'none') return translate(lang, 'usage_explore.session_no_thread');
  if (groupBy === 'billing_tier') return originLabel(row.key, lang);
  if (groupBy === 'level') return exploreLevelLabel(row.key, lang) || row.label;
  if (groupBy === 'tool') return toolDisplayName(row.key) || row.label;
  return row.label || row.key;
}

type LineageStepRef = { session_id: number, code?: string | null, relay?: number };

export function lineageSharedCode(steps: LineageStepRef[]): string {
  const first = steps[0]?.code || '';
  return steps.length > 1 && steps.every((step) => step.code === first) ? first : '';
}

export function lineageStepRef(step: LineageStepRef, steps: LineageStepRef[]): string {
  if (!step.code) return `#${step.session_id}`;
  const shared = steps.filter((other) => other.code === step.code).length > 1;
  return shared && step.relay ? tp('usage_explore.lineage_relay', { n: step.relay }) : `#${step.code}`;
}

export function sessionPrimaryTitle(session: UiUsageSessionItem, languageCode?: string): string {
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

export function toParisDateTimeInput(input: string | number | null | undefined): string {
  if (input == null) return '';
  const d = new Date(input);
  if (Number.isNaN(d.getTime())) return '';
  const p = instanceParts(d);
  return `${p.year}-${p.month}-${p.day}T${p.hour}:${p.minute}`;
}

function sumExploreSessionsMetric(sessions: UiUsageSessionItem[] | null | undefined, metric: Apiv3UsageMetric | 'total_input'): { value: number | null, partial: boolean } {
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

export function verifyCompareSessionsInvariant(compare: Apiv3UsageCompare | null | undefined, sessions: UiUsageSessionItem[] | null | undefined): { matches: boolean, sessionCount: number, mismatches: string[] } {
  const list = Array.isArray(sessions) ? sessions : [];
  if (!compare) return { matches: false, sessionCount: list.length, mismatches: ['missing_compare'] };
  const mismatches: string[] = [];
  if (compare.sessions !== list.length) {
    mismatches.push(`sessions:${list.length}!=${compare.sessions}`);
  }
  const fields: readonly (Apiv3UsageMetric | 'total_input')[] = ['calls', 'input', 'cache_write', 'cache_read', 'output', 'total_input'];
  for (const f of fields) {
    const sSum = sumExploreSessionsMetric(list, f);
    const cTot = measureFieldValue(compare.total, f);
    if (sSum.value !== cTot.value || sSum.partial !== cTot.partial) {
      mismatches.push(`${f}:${sSum.value}/${sSum.partial}!=${cTot.value}/${cTot.partial}`);
    }
  }
  return { matches: mismatches.length === 0, sessionCount: list.length, mismatches };
}

export function nextFilterFromCompareRow(filter: ExploreFilterState, row: Apiv3UsageCompareRow, groupBy: Apiv3UsageGroupBy): ExploreFilterState {
  if (groupBy === 'billing_tier' && (row.key === 'paid' || row.key === 'free' || row.key === 'local')) {
    return { ...filter, billingTier: filter.billingTier === row.key ? null : (row.key as Apiv3BillingTier) };
  }
  if (groupBy === 'level') return { ...filter, level: filter.level === row.key ? null : (row.key as Apiv3CognitiveLevel) };
  if (groupBy === 'tool') return { ...filter, tool: filter.tool === row.key ? null : row.key };
  if (groupBy === 'project') return { ...filter, project: filter.project === row.key ? null : row.key };
  if (groupBy === 'account' && row.tool_account_id != null) {
    return { ...filter, toolAccountId: filter.toolAccountId === row.tool_account_id ? null : row.tool_account_id };
  }
  return { ...filter };
}

export function isCompareRowFiltered(row: Apiv3UsageCompareRow, groupBy: Apiv3UsageGroupBy, filter: ExploreFilterState): boolean {
  if (groupBy === 'billing_tier') return filter.billingTier === row.key;
  if (groupBy === 'level') return filter.level === row.key;
  if (groupBy === 'tool') return filter.tool === row.key;
  if (groupBy === 'project') return filter.project === row.key;
  if (groupBy === 'account') return row.tool_account_id != null && filter.toolAccountId === row.tool_account_id;
  return false;
}

export function canFilterCompareRow(row: Apiv3UsageCompareRow, groupBy: Apiv3UsageGroupBy): boolean {
  if (row.key === 'unknown' || row.key === 'unassigned' || row.key === '?' || row.key === 'none') return false;
  if (groupBy === 'billing_tier') return row.key === 'paid' || row.key === 'free' || row.key === 'local';
  if (groupBy === 'level') return EXPLORE_LEVELS.includes((row.key as import('../../../tests/front/types/api.generated.js').Apiv3CognitiveLevel));
  if (groupBy === 'tool' || groupBy === 'project') return true;
  if (groupBy === 'account') return row.tool_account_id != null && row.tool_account_id > 0;
  return false;
}

export function formatPauseSeconds(sec: number | null | undefined): string {
  if (sec == null || !(sec > 0)) return '';
  if (sec < 60) return tp('usage_explore.step_s', { n: Math.round(sec) });
  if (sec < 3600) return tp('usage_explore.step_m', { n: Math.round(sec / 60) });
  return tp('usage_explore.step_h', { n: Math.round(sec / 3600) });
}

export function countedSince(window: string, since: string | null | undefined, measuredSince: string | null | undefined): Date | null {
  if ((window !== '30d' && window !== '90d') || !since || !measuredSince) return null;
  const measured = new Date(measuredSince);
  return measured.getTime() > new Date(since).getTime() ? measured : null;
}
