// @ts-check
/*
 * Odea v2 — network-step-pure.js: a step of the time bar in the City and the Forest. The places
 * are those of the whole period, so the scene keeps what it drew: a step only gives it the values
 * of the slice shown.
 *
 * Pure logic: neither DOM nor network.
 */

import { markThen } from './network-city-places-pure.js';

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
