// @ts-check
/*
 * Odea v2 — network-step-pure.js: a step of the time bar in the City and the Forest. The places
 * are those of the whole period, so the scene keeps what it drew: a step only gives it the values
 * of the slice shown.
 *
 * Pure logic: neither DOM nor network.
 */

import { markThen } from './network-city-places-pure.js';
import { columnHead } from './network-g5-measures-pure.js';

/** Without a step for that long, and that many images, the bar rests. */
const REST_MS = 250, REST_IMAGES = 10;

/**
 * Whether the bar rests: a while and several images without a step, so that a loaded machine
 * never takes a slow image for a rest.
 *
 * @param {number} images @param {number} ms since the last step
 */
export function barRests(images, ms) {
  return images >= REST_IMAGES && ms >= REST_MS;
}

/**
 * While the bar moves: the sessions take the height of the slice shown, on the places they
 * already have.
 *
 * @param {Iterable<any>} visuals the objects of the sessions
 * @param {(sess: any) => number} valueOf the height of a session, 0 to 100
 * @param {any} measures those of the layout, with the height of the rendering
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
 * Whether a step of the time bar can keep the scene as built: it shows the read the scene was
 * built from in replay, the rendering keeps its places, and nothing is being dragged.
 * Entering and leaving the replay change which lines are drawn: those rebuild.
 *
 * @param {{built: unknown, ov: unknown, cut: number|null, city: boolean, dragging: boolean}} s
 */
export function canStep({ built, ov, cut, city, dragging }) {
  return !!ov && built === ov && cut !== null && city && !dragging;
}

/**
 * What a step changes in the values of the scene: the work and the birth of each session, the
 * heat and liveliness of each thread, and the heat of each line carrying its own series.
 *
 * @param {{sessions: any[], threads: any[], links: any[]}} drawn
 * @param {number} atMs the end of the slice shown @param {number} nowMs
 * @param {{thread: (t: any) => number, live: (t: any) => number,
 *   series: (series: any) => number}} heat
 */
export function stepValues({ sessions, threads, links }, atMs, nowMs, heat) {
  markThen(sessions, atMs, nowMs);
  for (const t of threads) { t.__temp = heat.thread(t); t.__viv = heat.live(t); }
  for (const l of links) if (l.series) l.__temp = heat.series(l.series);
}
