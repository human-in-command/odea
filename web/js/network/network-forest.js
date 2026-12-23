/*
 * Odea v2 — the user's interface, network-forest.js:
 * the stems of the forest of time, as copies of the column shape to draw in lots: where each
 * column of the city stands, the hours of its session one above the other, a branch from its
 * launcher's stem, a flat head where it ended, and the light on those at work.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { forestEnd, forestSpan } from './network-forest-pure.js';
import { endOf, forestLots } from './network-forest-lots-pure.js';
import { shownOf } from './network-sieve.js';
import { replayCut } from './network-timeline.js';
import { replaySlice } from './network-pure.js';
import { paletteScene } from './network-palette.js';
import { graph } from './network-graph.js';

/** The project colors of the stems, kept from one frame to the next. */
const tints = new Map();

/** The project color of a session, whatever its state. */
function tint(/** @type {any} */ v) {
  const name = String(v.sph.userData.col);
  let color = tints.get(name);
  if (!color) tints.set(name, color = v.colonne.material.color.clone().set(v.sph.userData.col));
  return color;
}

/** The instant at the top: the replayed one, else now, to the minute. */
function shownAt() {
  const minute = 60000, now = Math.floor(Date.now() / minute) * minute;
  const slice = /** @type {any} */ (replayCut() === null ? null : replaySlice(/** @type {any} */ (graph).dernierOv?.window, replayCut(), now));
  return { now, at: slice ? Math.min(slice.finMs, now) : now };
}

/** Where the stem of a session stops at the instant shown (`forestEnd`). */
export function stemEnd(/** @type {any} */ sess) {
  const { now, at } = shownAt();
  return forestEnd(endOf(sess), at, forestSpan(sess.work_half_hours?.length || 0, now));
}

/** What the stems were last drawn from, and when they were last looked at. */
let drawn = '', looked = 0, lookedAt = 0;

/**
 * The copies of the stems and the places of the lights, or null when they have not changed
 * since the last call.
 *
 * @param {any[]} columns the objects of the sessions, their columns placed and painted
 * @param {boolean} fresh no stem is on screen: give them whatever happened before
 */
export function forestCopies(columns, fresh) {
  // nothing on a stem changes faster than a fade: ten looks a second are enough, and at once
  // when the instant shown moves
  const { now, at } = shownAt(), look = Math.floor(performance.now() / 100);
  if (!fresh && look === looked && at === lookedAt) return null;
  looked = look; lookedAt = at;
  let key = `${now}|${at}`;
  const shown = [];
  for (const v of columns) {
    const sess = v.n.sess;
    if (!sess || v.veiled || !Number.isFinite(v.n.x)) continue;
    const top = (v.n.y || 0) + v.colonne.position.y, color = tint(v), works = !!v.travaille;
    const fade = shownOf(v.n.id) * (v.dim ? 0.25 : 1);
    const rank = v.n.__rank || 0;
    key += `;${v.n.id},${v.n.x.toFixed(1)},${v.n.z.toFixed(1)},${top.toFixed(1)},${color.getHex()},${fade.toFixed(2)},${rank},${works},${sess.ended_at},${sess.work_half_hours}`;
    shown.push({ id: v.n.id, sess, x: v.n.x, z: v.n.z, rank, top, color, fade, works });
  }
  // the nodes of ended sessions stand where their stems stop: the hours are read on the tallest
  const full = shown.reduce((most, s) => Math.max(most, s.top), 0);
  for (const s of shown) s.top = full;
  if (!fresh && key === drawn) return null;
  drawn = key;
  // a head stands out from its stem: toward white on a dark ground, toward black on a light one
  const ground = shown[0]?.color.clone().set(paletteScene().fond);
  const ink = shown[0]?.color.clone().setScalar(ground.r + ground.g + ground.b < 1.5 ? 1 : 0);
  return { ...forestLots(shown, now, at, ink, paletteScene().clair), full, at,
    span: forestSpan(shown[0]?.sess.work_half_hours?.length || 0, now) };
}
