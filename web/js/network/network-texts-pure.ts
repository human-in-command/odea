import { tn } from '../i18n/i18n-pure.ts';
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
