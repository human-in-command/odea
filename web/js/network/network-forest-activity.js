// @ts-check

import { api } from '../core/core.js';
import { stampedActivity } from './network-forest-columns-pure.js';

const EVERY_MS = 60000;
const SINCE_MIN = 7 * 24 * 60;
const STEP_MIN = 10;

/** @type {Map<string, import('./network-forest-columns-pure.js').Stamped[]>} */
export const activity = new Map();
let reading = false, readAt = -Infinity;

/**
 * @param {number} nowMs
 */
export function readActivity(nowMs) {
  if (reading || nowMs - readAt < EVERY_MS) return;
  readAt = nowMs;
  reading = true;
  api('GET', `/api/v3/activity/history?since=${SINCE_MIN}&step=${STEP_MIN}`).then((/** @type {any} */ r) => {
    activity.clear();
    for (const s of r?.sessions || []) activity.set(s.code, stampedActivity(s.slices || []));
  }).catch(() => {}).finally(() => {
    reading = false;
  });
}
