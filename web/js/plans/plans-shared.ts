/*
 * Leaf module: never imports `plans.js`, `plans-tiles.js` or `plans-popover.js`.
 */

import { ago, parse, span } from '../core/core.js';
import { shortDueDate } from '../participants/model-selection-pure.ts';
import { tp } from '../i18n/i18n-pure.js';
import { QUOTA_RELIABILITY_KEYS, QUOTA_WINDOW_KEYS } from './account-quota-pure.ts';

const WINDOW_KEY: Record<string, string> = QUOTA_WINDOW_KEYS;
const RELIABILITY_KEY: Record<string, string> = QUOTA_RELIABILITY_KEYS;
const TAG: Record<string, string> = { '5h': '5 h' };

export const SVG_NS = 'http://www.w3.org/2000/svg';

export const UI_ENTRY_KEYS: WeakMap<object, string> = new WeakMap();

export function entryKey(item: import('./account-quota-pure.ts').RibbonEntry): string {
  const registered = item && UI_ENTRY_KEYS.get(item);
  if (registered) return registered;
  const id = item && item.cs && item.cs[0] && item.cs[0].id;
  return id == null ? item.provider ?? '' : `${item.provider}:${id}`;
}

export const windowName = (f: string): string => (WINDOW_KEY[f] ? tp(WINDOW_KEY[f]) : f);
export const reliabilityLabel = (f: string): string => (RELIABILITY_KEY[f] ? tp(RELIABILITY_KEY[f]) : f);

export const tagLabel = (f: string): string => (
  f === 'week' ? tp('machines.week_short')
    : (f === 'jour' || f === 'day') ? tp('machines.day_short')
      : (f === 'cycle' || f === 'month') ? tp('machines.month')
        : TAG[f] || f
);

export function dueDate(iso: string|null|undefined): string|null {
  const d = parse(iso);
  if (!d) return null;
  const s = (d.getTime() - Date.now()) / 1000;
  return s > 0 ? tp('machines.due_in', { duree: span(s) }) : tp('machines.past_reset', { ago: ago(iso) });
}

export function compactDue(iso: string|null|undefined, nowMs: number): string|null {
  const s = shortDueDate(iso, nowMs);
  if (!s) return null;
  return s.replace(/\u00a0min$/, 'm').replace(/\u00a0h$/, 'h').replace(/\u00a0j$/, 'j').replace(/\u00a0/g, '');
}

export function chevronSvg(up: boolean): SVGSVGElement {
  const svg = document.createElementNS(SVG_NS, 'svg');
  svg.setAttribute('viewBox', '0 0 16 16');
  svg.setAttribute('aria-hidden', 'true');
  const p = document.createElementNS(SVG_NS, 'path');
  p.setAttribute('d', up ? 'M3.5 10 8 5.5 12.5 10' : 'M3.5 6 8 10.5 12.5 6');
  svg.appendChild(p);
  return svg;
}

export function chevronHorizSvg(right: boolean): SVGSVGElement {
  const svg = document.createElementNS(SVG_NS, 'svg');
  svg.setAttribute('viewBox', '0 0 16 16');
  svg.setAttribute('aria-hidden', 'true');
  const p = document.createElementNS(SVG_NS, 'path');
  p.setAttribute('d', right ? 'M6 3.5 10.5 8 6 12.5' : 'M10 3.5 5.5 8 10 12.5');
  svg.appendChild(p);
  return svg;
}
