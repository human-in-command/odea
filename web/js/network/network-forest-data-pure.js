// @ts-check

import { formatHourMinute } from '../core/formats-pure.js';
import { clamp } from './network-forest-camera-pure.js';

export const FIRST_DEFAULT_MINUTES = -840;
export const BAR_REACH_MINUTES = -43200;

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
 * @param {number} nowMs
 * @returns {number} the offset of the zone from UTC at the instant, in milliseconds
 */
export function zoneOffsetMs(nowMs) {
  return -new Date(nowMs).getTimezoneOffset() * 60000;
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
