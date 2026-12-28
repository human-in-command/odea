
export type WakeupRow = {
  number?: number;
  next_at?: string|null;
  body?: string;
};

/** Legacy `{a, texte}` fields kept alongside `{at, body}` for backward compatibility. */
export type WakeupTipRow = {
  a?: string|null;
  at?: string|null;
  body?: string|null;
  texte?: string|null;
  recurring?: boolean|null;
};

export type ShareBanner = {
  proche: WakeupRow;
  others: number;
};

import { instanceTimeOf } from './wakeups-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';

// Infinity sorts missing/unreadable dates after all valid deadlines.
const momentOf = (iso: string|null|undefined): number => {
  const n = typeof iso === 'string' ? Date.parse(iso) : NaN;
  return Number.isNaN(n) ? Infinity : n;
};

export function theNearest(wakeups: WakeupRow[]|null|undefined): WakeupRow|null {
  let closest = null;
  let tot = Infinity;
  for (const r of wakeups || []) {
    if (!r || !r.next_at) continue;
    const t = momentOf(r.next_at);
    if (t < tot) { closest = r; tot = t; }
  }
  return closest;
}

export function shareBanner(wakeups: WakeupRow[]|null|undefined): ShareBanner|null {
  const activeOnes = (wakeups || []).filter((r) => r && r.next_at);
  const closest = theNearest(activeOnes);
  return closest ? { proche: closest, others: activeOnes.length - 1 } : null;
}

export function dateOrTime(nextTime: string|null|undefined, now?: Date|null|undefined): string {
  const t = momentOf(nextTime);
  if (t === Infinity) return '';
  const d = instanceTimeOf(new Date(t));
  const todayKey = instanceTimeOf(now || new Date()).date;
  if (d.date === todayKey) return d.time;
  const jm = `${d.date.slice(8, 10)}/${d.date.slice(5, 7)}`;
  return d.date.slice(0, 4) === todayKey.slice(0, 4) ? jm : `${jm}/${d.date.slice(0, 4)}`;
}

export function dateTime(nextTime: string|null|undefined, now?: Date|null|undefined): string {
  const t = momentOf(nextTime);
  if (t === Infinity) return '';
  const d = instanceTimeOf(new Date(t));
  const todayKey = instanceTimeOf(now || new Date()).date;
  const jm = `${d.date.slice(8, 10)}/${d.date.slice(5, 7)}`;
  const day = d.date.slice(0, 4) === todayKey.slice(0, 4) ? jm : `${jm}/${d.date.slice(0, 4)}`;
  return `${day} ${d.time}`;
}

export function sortActiveWakeups(wakeups: WakeupRow[]|null|undefined): WakeupRow[] {
  return (wakeups || []).slice().sort((a, b) => {
    const ta = momentOf(a && a.next_at);
    const tb = momentOf(b && b.next_at);
    if (ta !== tb) return ta - tb;
    return (Number(a && a.number) || 0) - (Number(b && b.number) || 0);
  });
}

export function shortBody(body: string|null|undefined, max: number = 60): string {
  const s = String(body || '').replace(/\s+/g, ' ').trim();
  if (s.length <= max) return s;
  const cut = s.slice(0, max - 1);
  const sp = cut.lastIndexOf(' ');
  return (sp >= max * 0.6 ? cut.slice(0, sp) : cut).replace(/[\s.,;:!?—-]+$/, '') + '…';
}

export function wakeupTip(pr: WakeupTipRow|null|undefined, now?: Date|null|undefined, max: number = 48): string {
  const at = pr && (pr.at || pr.a);
  if (!at) return '';
  const d = dateOrTime(at, now);
  if (!d) return '';
  const whenAt = d.includes(':') ? tp('rev.at_x', { quand: d })
    : tp('rev.on_x_at', { quand: d, heure: dateTime(at, now).slice(-5) });
  const body = shortBody(pr.body || pr.texte, max);
  const freq = pr.recurring === true ? tp('rev.tip_recurring')
    : pr.recurring === false ? tp('rev.tip_once') : '';
  return tp('rev.tip_when', { quand: whenAt }) + (body ? ` — ${body}` : '') + freq;
}
