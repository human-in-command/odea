/*
 * Odea v2 — the user's interface, network-forest.js:
 * the stems of the forest of time, as copies of the column shape to draw in lots: where each
 * column of the city stands, the hours of its session one above the other.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { forestStem } from './network-forest-pure.js';
import { CITY_WIDTHS } from './network-city-places-pure.js';
import { shownOf } from './network-sieve.js';
import { replayCut } from './network-timeline.js';
import { replaySlice } from './network-pure.js';
import { graph } from './network-graph.js';

/** The width of a stem, in city column widths: at rest, and what a full half hour adds. */
const REST = 0.22, WORK = 0.9;

/** The project colors of the stems, kept from one frame to the next. */
const tints = new Map();

/** The project color of a session, whatever its state. */
function tint(/** @type {any} */ v) {
  const name = String(v.sph.userData.col);
  let color = tints.get(name);
  if (!color) tints.set(name, color = v.colonne.material.color.clone().set(v.sph.userData.col));
  return color;
}

/** What the stems were last drawn from. */
let drawn = '';

/**
 * The copies of the stems, or null when they have not changed since the last call.
 *
 * @param {any[]} columns the objects of the sessions, their columns placed and painted
 * @param {boolean} fresh no stem is on screen: give them whatever happened before
 */
export function forestCopies(columns, fresh) {
  const minute = 60000, now = Math.floor(Date.now() / minute) * minute;
  const slice = /** @type {any} */ (replayCut() === null ? null : replaySlice(/** @type {any} */ (graph).dernierOv?.window, replayCut(), now));
  const at = slice ? Math.min(slice.finMs, now) : now;
  let key = `${now}|${at}`;
  const shown = [];
  for (const v of columns) {
    const sess = v.n.sess;
    if (!sess || v.veiled || !Number.isFinite(v.n.x)) continue;
    const top = (v.n.y || 0) + v.colonne.position.y, color = tint(v);
    const fade = shownOf(v.n.id) * (v.dim ? 0.25 : 1);
    const wide = CITY_WIDTHS[v.n.__rank || 0];
    key += `;${v.n.id},${v.n.x.toFixed(1)},${v.n.z.toFixed(1)},${top.toFixed(1)},${color.getHex()},${fade.toFixed(2)},${wide},${sess.work_half_hours}`;
    shown.push({ v, sess, top, color, fade, wide });
  }
  if (!fresh && key === drawn) return null;
  drawn = key;
  const copies = [];
  for (const { v, sess, top, color, fade, wide } of shown) {
    for (const s of forestStem(sess.work_half_hours, Date.parse(sess.started_at), now, at)) {
      const width = (/** @type {number} */ share) => wide * (REST + WORK * Math.sqrt(share));
      copies.push({ x: v.n.x, y: s.to * top, z: v.n.z, w: width(s.below), wTop: width(s.above),
        h: (s.to - s.from) * top, color, opacity: (s.lit ? 0.85 : 0.5) * fade });
    }
  }
  return copies;
}
