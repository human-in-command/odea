// @ts-check

import { markThen } from './network-city-places-pure.js';
import { columnHead } from './network-g5-measures-pure.js';

const REST_MS = 250, REST_IMAGES = 10;

/**
 * Require both elapsed time and frame count so slow machines do not mistake lag for rest.
 * @param {number} images @param {number} ms
 */
export function barRests(images, ms) {
  return images >= REST_IMAGES && ms >= REST_MS;
}

/**
 * @param {Iterable<any>} visuals
 * @param {(sess: any) => number} valueOf
 * @param {any} measures
 */
export function stepHeights(visuals, valueOf, measures) {
  for (const v of visuals) {
    const n = v.n;
    if (!n.sess || !n.__g5 || !Number.isFinite(n.fy)) continue;
    const y = columnHead(valueOf(n.sess), measures).y;
    n.__g5.y = n.y = n.fy = y;
    v.grp.position.y = y;
  }
}

/**
 * Entering or leaving replay changes drawn links and requires a rebuild.
 * @param {{built: unknown, ov: unknown, cut: number|null, city: boolean, dragging: boolean}} s
 */
export function canStep({ built, ov, cut, city, dragging }) {
  return !!ov && built === ov && cut !== null && city && !dragging;
}

/**
 * @param {{sessions: any[], threads: any[]}} drawn
 * @param {number} atMs @param {number} nowMs
 * @param {{thread: (t: any) => number, live: (t: any) => number,
 }} heat
 */
export function stepValues({ sessions, threads }, atMs, nowMs, heat) {
  markThen(sessions, atMs, nowMs);
  for (const t of threads) { t.__temp = heat.thread(t); t.__viv = heat.live(t); }
}
