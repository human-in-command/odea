// @ts-check

import { tn } from '../i18n/i18n-pure.js';
import { histogram } from './network-strip-pure.js';

/**
 * @param {({series?: number[]|null, buckets: number,
 *   threads?: import('./network-strip-pure.js').StripThread[]|null})|null|undefined} w
 */
export function timelineSeries(w) {
  if (!w) return [];
  if (Array.isArray(w.series) && w.series.length === w.buckets) return w.series.slice();
  return histogram(w.threads, w.buckets);
}

/**
 * @param {number} total @param {number} drawn
 */
export function drawnText(total, drawn) {
  if (!(drawn < total)) return '';
  return tn('net.drawn', drawn);
}
