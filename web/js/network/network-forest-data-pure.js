// @ts-check

import { formatHourMinute } from '../core/formats-pure.js';
import { clamp, mod } from './network-forest-camera-pure.js';

export const FIRST_DEFAULT_MINUTES = -840;
export const BAR_REACH_MINUTES = -43200;
export const PAST_MINUTES = -0.5;
export const KEY_STEP_MINUTES = 5;
export const KEY_SHIFT_MINUTES = 30;
export const KEY_PAGE_MINUTES = 60;

/**
 * @param {number} sinceMs the start of the period the screen holds, or NaN
 * @param {number} nowMs
 * @returns {number} the earliest instant of the bar, in minutes before now
 */
export function barFirst(sinceMs, nowMs) {
  if (!Number.isFinite(sinceMs) || sinceMs >= nowMs) return FIRST_DEFAULT_MINUTES;
  return clamp((sinceMs - nowMs) / 60000, BAR_REACH_MINUTES, -1);
}

/**
 * @param {number} minute
 * @param {number} first
 * @returns {number} the place of an instant on the bar, from 0 (first) to 1 (now)
 */
export function barPart(minute, first) {
  return clamp(1 - minute / first, 0, 1);
}

/**
 * @param {number} part
 * @param {number} first
 * @returns {number} the instant at a place of the bar, in minutes
 */
export function minuteOfPart(part, first) {
  return first * (1 - clamp(part, 0, 1));
}

/**
 * @param {number} nowMs
 * @returns {number} the offset of the zone from UTC at the instant, in milliseconds
 */
export function zoneOffsetMs(nowMs) {
  return -new Date(nowMs).getTimezoneOffset() * 60000;
}

/**
 * @param {number} first
 * @param {number} nowMs
 * @param {number} offsetMs
 * @returns {{ minute: number, part: number, label: boolean }[]} the hours of the bar, each on a whole hour of the clock; the even ones carry a label
 */
export function barHourMarks(first, nowMs, offsetMs) {
  const clock = Math.round((nowMs + offsetMs) / 60000);
  const out = [];
  for (let m = first + mod(-clock - first, 60); m <= 0; m += 60) {
    const hour = Math.round((clock + m) / 60);
    out.push({ minute: m, part: barPart(m, first), label: hour % 2 === 0 });
  }
  return out;
}

/**
 * @param {string} key
 * @param {boolean} shift
 * @param {number} goal the instant asked for, in minutes
 * @param {number} first
 * @returns {number | null} the instant the key asks for, or null when it is not a key of the bar
 */
export function keyMinute(key, shift, goal, first) {
  const short = shift ? KEY_SHIFT_MINUTES : KEY_STEP_MINUTES;
  switch (key) {
    case 'ArrowLeft':
    case 'ArrowDown':
      return clamp(goal - short, first, 0);
    case 'ArrowRight':
    case 'ArrowUp':
      return clamp(goal + short, first, 0);
    case 'PageDown':
      return clamp(goal - KEY_PAGE_MINUTES, first, 0);
    case 'PageUp':
      return clamp(goal + KEY_PAGE_MINUTES, first, 0);
    case 'Home':
      return first;
    case 'End':
      return 0;
    default:
      return null;
  }
}

/**
 * @param {number} minute
 * @returns {boolean} whether the instant is in the past, where the "now" button stands
 */
export function isPast(minute) {
  return minute < PAST_MINUTES;
}

/**
 * @param {number} minute the instant, in minutes before now
 * @param {number} nowMs
 * @param {string} languageCode
 * @returns {string} the hour of the instant, as the screen writes it
 */
export function hourLabel(minute, nowMs, languageCode) {
  return formatHourMinute(new Date(nowMs + minute * 60000), languageCode);
}
