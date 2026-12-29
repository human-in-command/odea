import { tn, tp } from '../i18n/i18n-pure.ts';
import { maxText } from '../sessions/sessions-gauges-pure.ts';
import type { SessionMetrics } from '../sessions/session-row-pure.ts';
import { histogram } from './network-strip-pure.ts';

export function timelineSeries(w: ({series?: number[]|null, buckets: number, threads?: import('./network-strip-pure.ts').StripThread[]|null})|null|undefined) {
  if (!w) return [];
  if (Array.isArray(w.series) && w.series.length === w.buckets) return w.series.slice();
  return histogram(w.threads, w.buckets);
}

export function drawnText(total: number, drawn: number) {
  if (!(drawn < total)) return '';
  return tn('net.drawn', drawn);
}

export function cumulativeContextLabel(m: SessionMetrics | null | undefined): string {
  const val = maxText(m?.context_used);
  return val ? tp('net.ctx_cumul_value', { val }) : tp('ss.ctx_unmeasurable');
}

export function cumulativeContextDetail(m: SessionMetrics | null | undefined): string {
  const val = maxText(m?.context_used);
  return val ? tp('net.ctx_cumul_line', { val }) : tp('net.ctx_cumul_tip');
}
