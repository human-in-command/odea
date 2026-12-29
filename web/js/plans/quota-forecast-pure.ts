export type QuotaAccount = import('../../../tests/front/types/api.generated.js').UiQuotaAccountItem;
export type QuotaWindow = import('./plan-metering-core-pure.ts').QuotaWindow;

export type QuotaForecast = {
  verdict: string;
  full_at: string|null;
  full_earliest: string|null;
  full_latest: string|null;
  recent_pace?: number;
  points?: Array<[number, number, number, number]>;
};

export type ForecastEntry = {
  tool_account_id: number;
  scope: string;
  window: string;
  readings: Array<[number, number]>;
  gaps: Array<[number, number]>;
  starts_at: string|null;
  forecast: QuotaForecast|null;
};

export type ForecastData = {quotas?: ForecastEntry[]};

import { tp } from '../i18n/i18n-pure.ts';
import { formatDateTime, formatDayMonth, formatDecimal, formatHourMinute, formatPercent, formatShortDayTime,
  instanceDayKey } from '../core/formats-pure.ts';
import { BUCKETS_WEEK, normalizeScope } from './plan-metering.ts';

const HOUR = 3600e3;
const RANK: Record<string, number> = { full: 4, runs_out: 3, likely_runs_out: 2, likely_holds: 1, holds: 0, unknown: 0 };
const WINDOW_NAME: Record<string, string> = { semaine: 'week', jour: 'day' };

export function forecastOf(data: ForecastData|null|undefined, accountId: number|null|undefined, scope: string|null|undefined, window: string|null|undefined): ForecastEntry|null {
  const name = (w: string): string => WINDOW_NAME[w] || w;
  return ((data && data.quotas) || []).find((q) => q.tool_account_id === accountId
    && normalizeScope(q.scope) === normalizeScope(scope ?? '') && name(q.window) === name(window ?? '')) || null;
}

export function byPressure(a: {forecast?: QuotaForecast|null, pct?: number}, b: {forecast?: QuotaForecast|null, pct?: number}): number {
  const rank = (card: {forecast?: QuotaForecast|null}): number => RANK[card.forecast?.verdict ?? ''] || 0;
  const full = (card: {forecast?: QuotaForecast|null}): number => {
    const t = Date.parse(card.forecast?.full_at ?? '');
    return Number.isFinite(t) ? t : Infinity;
  };
  return rank(b) - rank(a) || (full(a) - full(b)) || (b.pct || 0) - (a.pct || 0);
}

export function moment(ms: number, nowMs: number, round: boolean = true): string {
  const ahead = Math.abs(ms - nowMs);
  const grain = !round || ahead < HOUR ? 60e3 : ahead < 24 * HOUR ? 300e3 : HOUR;
  const d = new Date(Math.round(ms / grain) * grain);
  if (instanceDayKey(d) === instanceDayKey(new Date(nowMs))) return formatHourMinute(d);
  return ahead < 6.5 * 24 * HOUR ? formatShortDayTime(d) : formatDateTime(d);
}

export function forecastSentence(f: QuotaForecast|null|undefined, resetsAt: string|null|undefined, nowMs: number, startsAt: string|null = null, { reset: saysReset = true }: {reset?: boolean} = {}): {text: string, sub: string, tone: string}|null {
  if (!f) return null;
  const ms = (iso: string|null|undefined): number|null => (iso ? Date.parse(iso) : null);
  const reset = ms(resetsAt);
  if (reset == null || reset <= nowMs) return null;
  const at = ms(f.full_at), earliest = ms(f.full_earliest), latest = ms(f.full_latest);
  const say = (t: number): string => moment(t, nowMs);
  const today = instanceDayKey(new Date(nowMs));
  const aside = (t: number): string => (instanceDayKey(new Date(t)) === today && instanceDayKey(new Date(at ?? reset)) !== today
    ? tp('quota.today', { heure: say(t) }) : say(t));
  const back = saysReset ? tp('quota.resets', { quand: moment(reset, nowMs, false) }) : null;
  const end = f.points && f.points.length ? f.points[f.points.length - 1] : null;
  const about = end == null ? null : tp('quota.about', { pct: formatPercent(Math.min(100, Math.round(end[2])), 0) });
  const join = (...parts: Array<string|null|undefined>): string => parts.filter(Boolean).join(' · ');
  switch (f.verdict) {
    case 'full':
      return { text: tp('quota.full', { quand: moment(reset, nowMs, false) }), sub: '', tone: 'bad' };
    case 'runs_out':
      if (at == null || at <= nowMs) return { text: tp('quota.already_full'), sub: join(back), tone: 'bad' };
      return { text: tp('quota.runs_out', { quand: say(at) }), tone: 'bad',
        sub: join(tp('quota.between', { de: aside(Math.max(earliest ?? at, nowMs)), a: aside(latest ?? at) }), back) };
    case 'likely_runs_out':
      if (at == null || at <= nowMs) return { text: tp('quota.already_full'), sub: join(back), tone: 'bad' };
      return { text: tp('quota.likely_runs_out', { quand: say(at) }), tone: 'warn',
        sub: join(earliest == null ? null : tp('quota.earliest', { quand: aside(Math.max(earliest, nowMs)) }), back) };
    case 'likely_holds':
      if (startsAt && end) return { text: range(end, reset), tone: 'warn',
        sub: earliest == null ? '' : tp('quota.at_worst', { quand: aside(Math.max(earliest, nowMs)) }) };
      return { text: tp('quota.likely_holds', { quand: moment(reset, nowMs, false) }), tone: 'warn',
        sub: join(about, earliest == null ? null : tp('quota.at_worst', { quand: aside(Math.max(earliest, nowMs)) })) };
    case 'holds':
      if (startsAt && end) return { text: range(end, reset), sub: tp('quota.at_this_pace'), tone: 'calm' };
      return { text: tp('quota.holds', { quand: moment(reset, nowMs, false) }), sub: about || '', tone: 'calm' };
    default:
      return null;
  }
}

/** A reset at midnight falls on the next day regardless of timezone. */
const lastDay = (reset: number): number => reset - 2 * HOUR - 1;

function range([, low, , high]: [number, number, number, number], reset: number): string {
  const de = Math.floor(low), a = Math.min(100, Math.ceil(high)), jour = formatDayMonth(new Date(lastDay(reset)));
  return a <= de ? tp('quota.month_level', { pct: formatPercent(a, 0), jour })
    : tp('quota.month_range', { de: formatDecimal(de, 0), a: formatPercent(a, 0), jour });
}

// Finest step in hours keeping the curve as light as a week's.
const STEPS = [4, 8, 12, 24];

export function periodBurn(entry: ForecastEntry|null|undefined, quota: QuotaWindow|null|undefined, nowMs: number): {points: Array<number|null>, step: number, days: number}|null {
  const start = entry && entry.starts_at ? Date.parse(entry.starts_at) : null;
  if (!entry || start == null || !(start < nowMs)) return null;
  const hours = (nowMs - start) / HOUR;
  const step = STEPS.find((s) => hours / s <= BUCKETS_WEEK) || STEPS[STEPS.length - 1];
  const n = Math.max(2, Math.ceil(hours / step));
  const origin = nowMs - n * step * HOUR;
  const at = (ms: number): number => Math.max(0, Math.min(n - 1, Math.floor((ms - origin) / (step * HOUR))));
  const points = new Array(n).fill(0);

  const read = [[start, 0], ...(entry.readings || []).map(([s, p]) => [s * 1000, p])];
  const measured = Date.parse(quota && quota.measured_at ? quota.measured_at : ''), level = Number(quota?.utilization ?? NaN);
  if (measured > read[read.length - 1][0] && Number.isFinite(level)) read.push([measured, level]);

  const gaps = (entry.gaps || []).map(([a, b]) => [a * 1000, b * 1000])
    .concat([[origin - 1, read.length > 1 ? read[1][0] : nowMs], [read[read.length - 1][0], nowMs]]);
  for (let i = 0; i < n; i++) {
    const from = origin + i * step * HOUR;
    if (gaps.some(([a, b]) => from > a && from + step * HOUR <= b)) points[i] = null;
  }
  for (let k = 1; k < read.length; k++) {
    const [from, before] = read[k - 1], [to, after] = read[k];
    const rise = after >= before ? after - before : before - after > 1 && after < before / 2 ? after : 0;
    if (rise && !points.slice(at(from), at(to) + 1).includes(null)) points[at(to)] += rise;
  }
  return { points, step, days: Math.ceil(hours / 24) };
}

