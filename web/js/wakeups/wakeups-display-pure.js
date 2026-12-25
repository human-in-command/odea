// @ts-check

/**
 * @typedef {object} WakeupRow
 * @property {number} [number]
 * @property {string|null} [next_at]
 * @property {string} [body]
 */

/**
 * Legacy `{a, texte}` fields kept alongside `{at, body}` for backward compatibility.
 * @typedef {object} WakeupTipRow
 * @property {string|null} [a]
 * @property {string|null} [at]
 * @property {string|null} [body]
 * @property {string|null} [texte]
 * @property {boolean|null} [recurring]
 */

/**
 * @typedef {object} ShareBanner
 * @property {WakeupRow} proche
 * @property {number} others
 */

import { parisOf } from './wakeups-pure.js';
import { tp } from '../i18n/i18n-pure.js';

// Infinity sorts missing/unreadable dates after all valid deadlines.
/** @param {string|null|undefined} iso @returns {number} */
const momentOf = (iso) => {
  const n = typeof iso === 'string' ? Date.parse(iso) : NaN;
  return Number.isNaN(n) ? Infinity : n;
};

/** @param {WakeupRow[]|null|undefined} wakeups @returns {WakeupRow|null} */
export function theNearest(wakeups) {
  let closest = null;
  let tot = Infinity;
  for (const r of wakeups || []) {
    if (!r || !r.next_at) continue;
    const t = momentOf(r.next_at);
    if (t < tot) { closest = r; tot = t; }
  }
  return closest;
}

/** @param {WakeupRow[]|null|undefined} wakeups @returns {ShareBanner|null} */
export function shareBanner(wakeups) {
  const activeOnes = (wakeups || []).filter((r) => r && r.next_at);
  const closest = theNearest(activeOnes);
  return closest ? { proche: closest, others: activeOnes.length - 1 } : null;
}

/** @param {string|null|undefined} nextTime @param {Date|null|undefined} [now] @returns {string} */
export function dateOrTime(nextTime, now) {
  const t = momentOf(nextTime);
  if (t === Infinity) return '';
  const d = parisOf(new Date(t));
  const todayKey = parisOf(now || new Date()).date;
  if (d.date === todayKey) return d.time;
  const jm = `${d.date.slice(8, 10)}/${d.date.slice(5, 7)}`;
  return d.date.slice(0, 4) === todayKey.slice(0, 4) ? jm : `${jm}/${d.date.slice(0, 4)}`;
}

/** @param {string|null|undefined} nextTime @param {Date|null|undefined} [now] @returns {string} */
export function dateTime(nextTime, now) {
  const t = momentOf(nextTime);
  if (t === Infinity) return '';
  const d = parisOf(new Date(t));
  const todayKey = parisOf(now || new Date()).date;
  const jm = `${d.date.slice(8, 10)}/${d.date.slice(5, 7)}`;
  const day = d.date.slice(0, 4) === todayKey.slice(0, 4) ? jm : `${jm}/${d.date.slice(0, 4)}`;
  return `${day} ${d.time}`;
}

/** @param {WakeupRow[]|null|undefined} wakeups @returns {WakeupRow[]} */
export function sortActiveWakeups(wakeups) {
  return (wakeups || []).slice().sort((a, b) => {
    const ta = momentOf(a && a.next_at);
    const tb = momentOf(b && b.next_at);
    if (ta !== tb) return ta - tb;
    return (Number(a && a.number) || 0) - (Number(b && b.number) || 0);
  });
}

/** @param {string|null|undefined} body @param {number} [max] @returns {string} */
export function shortBody(body, max = 60) {
  const s = String(body || '').replace(/\s+/g, ' ').trim();
  if (s.length <= max) return s;
  const cut = s.slice(0, max - 1);
  const sp = cut.lastIndexOf(' ');
  return (sp >= max * 0.6 ? cut.slice(0, sp) : cut).replace(/[\s.,;:!?—-]+$/, '') + '…';
}

/** @param {WakeupTipRow|null|undefined} pr @param {Date|null|undefined} [now] @param {number} [max] @returns {string} */
export function wakeupTip(pr, now, max = 48) {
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
